package clientip

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func req(remote string, xff ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = remote
	for _, v := range xff {
		r.Header.Add("X-Forwarded-For", v)
	}
	return r
}

func TestIP(t *testing.T) {
	res, err := Parse("172.16.0.0/12, 10.0.0.5")
	if err != nil {
		t.Fatal(err)
	}
	none, _ := Parse("")
	cases := []struct {
		name string
		r    *Resolver
		req  *http.Request
		want string
	}{
		{"no proxy trusted ignores header", none, req("203.0.113.9:5000", "198.51.100.1"), "203.0.113.9"},
		{"untrusted peer ignores spoofed header", res, req("203.0.113.9:5000", "198.51.100.1"), "203.0.113.9"},
		{"trusted proxy gives client", res, req("172.18.0.3:5000", "198.51.100.1"), "198.51.100.1"},
		{"spoofed left entries are ignored", res, req("172.18.0.3:5000", "1.2.3.4, 198.51.100.1"), "198.51.100.1"},
		{"trusted hops are skipped", res, req("172.18.0.3:5000", "198.51.100.1, 10.0.0.5"), "198.51.100.1"},
		{"multiple header lines", res, req("172.18.0.3:5000", "198.51.100.1", "10.0.0.5"), "198.51.100.1"},
		{"no header keeps proxy address", res, req("172.18.0.3:5000"), "172.18.0.3"},
		{"malformed hop stops", res, req("172.18.0.3:5000", "garbage"), "172.18.0.3"},
		{"ipv6 client", res, req("172.18.0.3:5000", "2001:db8::1"), "2001:db8::1"},
		{"bare remote addr", none, req("203.0.113.9"), "203.0.113.9"},
	}
	for _, c := range cases {
		if got := c.r.IP(c.req); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParse(t *testing.T) {
	if _, err := Parse("not-an-ip"); err == nil {
		t.Fatal("invalid entry accepted")
	}
	all, _ := Parse("0.0.0.0/0")
	if !all.TrustsEverything() {
		t.Fatal("0.0.0.0/0 must count as trusting everything")
	}
	some, _ := Parse("10.0.0.0/8")
	if some.TrustsEverything() {
		t.Fatal("10.0.0.0/8 is not everything")
	}
}

func TestMiddlewareAndFrom(t *testing.T) {
	res, _ := Parse("172.16.0.0/12")
	var got string
	h := res.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = From(r) }))
	h.ServeHTTP(httptest.NewRecorder(), req("172.18.0.3:1", "198.51.100.7"))
	if got != "198.51.100.7" {
		t.Fatalf("From = %q", got)
	}
	if ip := From(req("203.0.113.1:9")); ip != "203.0.113.1" {
		t.Fatalf("From without middleware = %q", ip)
	}
}
