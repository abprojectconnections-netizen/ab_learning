package mailer

import (
	"bufio"
	"encoding/base64"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// fakeSMTP is a minimal SMTP server that records one message.
type fakeSMTP struct {
	addr     string
	ext      []string
	commands chan string
	data     chan string
}

func startFakeSMTP(t *testing.T, ext ...string) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeSMTP{addr: ln.Addr().String(), ext: ext, commands: make(chan string, 50), data: make(chan string, 1)}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		w := func(s string) { conn.Write([]byte(s + "\r\n")) }
		w("220 fake ESMTP")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			f.commands <- line
			cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
			switch cmd {
			case "EHLO", "HELO":
				lines := append([]string{"fake"}, f.ext...)
				for i, l := range lines {
					sep := "-"
					if i == len(lines)-1 {
						sep = " "
					}
					w("250" + sep + l)
				}
			case "AUTH":
				w("235 ok")
			case "MAIL", "RCPT":
				w("250 ok")
			case "DATA":
				w("354 go")
				var b strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if l == ".\r\n" {
						break
					}
					b.WriteString(l)
				}
				f.data <- b.String()
				w("250 queued")
			case "QUIT":
				w("221 bye")
				return
			default:
				w("502 no")
			}
		}
	}()
	return f
}

func newTestSender(t *testing.T, f *fakeSMTP, tlsMode, user string) *SMTP {
	t.Helper()
	host, port, _ := net.SplitHostPort(f.addr)
	s, err := NewSMTP(Config{Host: host, Port: port, Username: user, Password: "pw", From: "AB Learning <no-reply@ablearning.test>", TLS: tlsMode})
	if err != nil {
		t.Fatal(err)
	}
	s.timeout = 5 * time.Second
	return s
}

func TestSendPlainTextUTF8(t *testing.T) {
	f := startFakeSMTP(t)
	s := newTestSender(t, f, TLSNone, "")
	if err := s.Send(Message{To: "learner@example.test", Subject: "รีเซ็ตรหัสผ่าน", Body: "บรรทัด 1\nline 2"}); err != nil {
		t.Fatalf("send: %v", err)
	}
	raw := <-f.data
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subj, _ := new(mimeDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if subj != "รีเซ็ตรหัสผ่าน" {
		t.Fatalf("subject = %q", subj)
	}
	if got := msg.Header.Get("To"); got != "<learner@example.test>" {
		t.Fatalf("to = %q", got)
	}
	var enc strings.Builder
	buf := make([]byte, 4096)
	n, _ := msg.Body.Read(buf)
	enc.Write(buf[:n])
	body, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(enc.String(), "\r\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "บรรทัด 1\r\nline 2" {
		t.Fatalf("body = %q", body)
	}
	var cmds []string
	for len(f.commands) > 0 {
		cmds = append(cmds, <-f.commands)
	}
	joined := strings.Join(cmds, "|")
	if !strings.Contains(joined, "MAIL FROM:<no-reply@ablearning.test>") || !strings.Contains(joined, "RCPT TO:<learner@example.test>") {
		t.Fatalf("commands = %v", cmds)
	}
}

func TestSendRequiresSTARTTLSWhenConfigured(t *testing.T) {
	f := startFakeSMTP(t) // no STARTTLS advertised
	s := newTestSender(t, f, TLSStartTLS, "")
	err := s.Send(Message{To: "a@example.test", Subject: "x", Body: "y"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("err = %v, want STARTTLS refusal", err)
	}
}

func TestSendAuthOnLocalhostWithoutTLS(t *testing.T) {
	f := startFakeSMTP(t, "AUTH PLAIN")
	host, port, _ := net.SplitHostPort(f.addr)
	_ = host
	s, err := NewSMTP(Config{Host: "localhost", Port: port, Username: "u", Password: "p", From: "no-reply@ablearning.test", TLS: TLSNone})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(Message{To: "a@example.test", Subject: "x", Body: "y"}); err != nil {
		t.Fatalf("send: %v", err)
	}
	<-f.data
}

func TestSendRejectsBadInput(t *testing.T) {
	s, err := NewSMTP(Config{Host: "127.0.0.1", Port: "1", From: "no-reply@ablearning.test", TLS: TLSNone})
	if err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"", "not-an-email", "a@example.test\r\nBcc: x@evil.test", "a@example.test, b@example.test"} {
		if err := s.Send(Message{To: to, Subject: "x", Body: "y"}); err == nil || !strings.Contains(err.Error(), "recipient") {
			t.Fatalf("to %q: err = %v", to, err)
		}
	}
	if _, err := s.build(&mail.Address{Address: "a@example.test"}, Message{Subject: "x\r\nBcc: e@evil.test"}); err == nil {
		t.Fatal("subject with line break accepted")
	}
}

func TestSendConnectError(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	host, port, _ := net.SplitHostPort(addr)
	s, _ := NewSMTP(Config{Host: host, Port: port, From: "no-reply@ablearning.test", TLS: TLSNone})
	if err := s.Send(Message{To: "a@example.test", Subject: "x", Body: "y"}); err == nil {
		t.Fatal("expected connect error")
	}
}

func TestNewSMTPValidation(t *testing.T) {
	if _, err := NewSMTP(Config{From: "a@b.test"}); err == nil {
		t.Fatal("empty host accepted")
	}
	if _, err := NewSMTP(Config{Host: "h", From: "a@b.test", TLS: "ssl"}); err == nil {
		t.Fatal("unknown TLS mode accepted")
	}
	if _, err := NewSMTP(Config{Host: "h", From: "not an address"}); err == nil {
		t.Fatal("bad from accepted")
	}
	s, err := NewSMTP(Config{Host: "h", From: "a@b.test"})
	if err != nil || s.cfg.Port != "587" || s.cfg.TLS != TLSStartTLS {
		t.Fatalf("defaults = %+v, %v", s, err)
	}
}

type captureSender struct{ got chan Message }

func (c captureSender) Send(m Message) error { c.got <- m; return nil }

func TestResetNotifierSendsLink(t *testing.T) {
	c := captureSender{got: make(chan Message, 1)}
	ResetNotifier(c, "https://app.example.test/")("learner@example.test", "tok+/=")
	select {
	case m := <-c.got:
		if m.To != "learner@example.test" {
			t.Fatalf("to = %q", m.To)
		}
		want := "https://app.example.test/#/reset-password?token=tok%2B%2F%3D"
		if !strings.Contains(m.Body, want) {
			t.Fatalf("body missing %q:\n%s", want, m.Body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no email sent")
	}
}

type mimeDecoder = mime.WordDecoder
