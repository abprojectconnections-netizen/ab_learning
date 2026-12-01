package media

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func signer(at time.Time) *Signer {
	s := NewSigner("unit-test-secret", time.Hour)
	s.now = func() time.Time { return at }
	return s
}

func TestSignAndVerify(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s := signer(t0)
	signed := s.Sign("/uploads/videos/abc.mp4")
	u, err := url.Parse(signed)
	if err != nil || u.Path != "/uploads/videos/abc.mp4" || u.Query().Get("sig") == "" {
		t.Fatalf("signed = %q", signed)
	}
	if !s.Valid(u.Path, u.Query()) {
		t.Fatal("fresh signature must be valid")
	}
	if s.Valid("/uploads/videos/other.mp4", u.Query()) {
		t.Fatal("signature must be bound to the path")
	}
	q := u.Query()
	q.Set("exp", "9999999999")
	if s.Valid(u.Path, q) {
		t.Fatal("changing the expiry must break the signature")
	}
	if signer(t0.Add(2*time.Hour)).Valid(u.Path, u.Query()) {
		t.Fatal("expired signature must be rejected")
	}
	if NewSigner("other-secret", time.Hour).Valid(u.Path, u.Query()) {
		t.Fatal("another key must not validate")
	}
	if s.Valid(u.Path, url.Values{"exp": {q.Get("exp")}, "sig": {"zz"}}) {
		t.Fatal("non-hex signature must be rejected")
	}
}

func TestSignLeavesUnprotectedURLsAlone(t *testing.T) {
	s := signer(time.Now())
	for _, u := range []string{"", "/uploads/images/a.png", "https://cdn.example.test/v.mp4"} {
		if got := s.Sign(u); got != u {
			t.Errorf("Sign(%q) = %q", u, got)
		}
	}
	// Re-signing a signed URL replaces the old signature instead of stacking.
	again := s.Sign(s.Sign("/uploads/videos/a.mp4"))
	if strings.Count(again, "sig=") != 1 {
		t.Fatalf("re-signed = %q", again)
	}
}

func TestStripSignature(t *testing.T) {
	if got := StripSignature("/uploads/videos/a.mp4?exp=1&sig=ab"); got != "/uploads/videos/a.mp4" {
		t.Fatal(got)
	}
	if got := StripSignature("https://cdn.example.test/a.mp4?token=1"); got != "https://cdn.example.test/a.mp4?token=1" {
		t.Fatal("external URLs keep their query")
	}
}

func TestProtectHandler(t *testing.T) {
	s := signer(time.Now())
	h := s.Protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	get := func(target string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		return rec.Code
	}
	if get("/uploads/videos/a.mp4") != http.StatusForbidden {
		t.Error("unsigned video must be forbidden")
	}
	if get(s.Sign("/uploads/videos/a.mp4")) != http.StatusOK {
		t.Error("signed video must be served")
	}
	if get("/uploads/images/a.png") != http.StatusOK {
		t.Error("images stay public")
	}
}

func TestSignURLWithoutConfigurationIsUnchanged(t *testing.T) {
	Configure(nil)
	if SignURL("/uploads/videos/a.mp4") != "/uploads/videos/a.mp4" {
		t.Fatal("no signer configured: unchanged")
	}
	Configure(signer(time.Now()))
	defer Configure(nil)
	if !strings.Contains(SignURL("/uploads/videos/a.mp4"), "sig=") {
		t.Fatal("configured signer must sign")
	}
}
