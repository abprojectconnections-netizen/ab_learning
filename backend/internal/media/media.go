// Package media protects uploaded lesson videos with signed, expiring URLs.
//
// Videos live under /uploads/videos/ and are served only with a valid
// "exp" + "sig" query (HMAC-SHA256 over the path and expiry). The API hands
// out signed URLs only to people allowed to watch: preview lessons for
// everyone, other lessons for enrolled learners and the course owner.
// Images (/uploads/images/: thumbnails, avatars) stay public.
package media

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ProtectedPrefix is the URL path whose files need a signature.
const ProtectedPrefix = "/uploads/videos/"

// Signer creates and checks signed media URLs.
type Signer struct {
	key []byte
	ttl time.Duration
	now func() time.Time
}

// NewSigner derives a dedicated key from secret, so the signing key differs
// from the JWT key even though both come from the same configured secret.
func NewSigner(secret string, ttl time.Duration) *Signer {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("ab-learning/media-url-signing/v1"))
	return &Signer{key: m.Sum(nil), ttl: ttl, now: time.Now}
}

func (s *Signer) mac(path string, exp int64) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(path))
	m.Write([]byte{0})
	m.Write([]byte(strconv.FormatInt(exp, 10)))
	return m.Sum(nil)
}

// Sign returns u with a signature when it is a protected path; anything else
// (external URLs, images, empty) is returned unchanged.
func (s *Signer) Sign(u string) string {
	path := StripSignature(u)
	if !strings.HasPrefix(path, ProtectedPrefix) {
		return u
	}
	exp := s.now().Add(s.ttl).Unix()
	return path + "?exp=" + strconv.FormatInt(exp, 10) + "&sig=" + hex.EncodeToString(s.mac(path, exp))
}

// Valid reports whether a request for path carries a live, matching signature.
func (s *Signer) Valid(path string, q url.Values) bool {
	exp, err := strconv.ParseInt(q.Get("exp"), 10, 64)
	if err != nil || s.now().Unix() > exp {
		return false
	}
	sig, err := hex.DecodeString(q.Get("sig"))
	if err != nil {
		return false
	}
	return hmac.Equal(sig, s.mac(path, exp))
}

// Protect wraps the uploads file server: protected paths need a valid
// signature (403 otherwise); the rest is served as before.
func (s *Signer) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, ProtectedPrefix) && !s.Valid(r.URL.Path, r.URL.Query()) {
			http.Error(w, "this media link is invalid or has expired", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// StripSignature removes a signature query from a protected URL, so a signed
// URL sent back by a client is never stored.
func StripSignature(u string) string {
	if strings.HasPrefix(u, ProtectedPrefix) {
		if i := strings.IndexByte(u, '?'); i >= 0 {
			return u[:i]
		}
	}
	return u
}

var (
	mu      sync.RWMutex
	current *Signer
)

// Configure installs the process-wide signer used by SignURL.
func Configure(s *Signer) {
	mu.Lock()
	current = s
	mu.Unlock()
}

// SignURL signs u with the configured signer (unchanged when none is set).
func SignURL(u string) string {
	mu.RLock()
	s := current
	mu.RUnlock()
	if s == nil || u == "" {
		return u
	}
	return s.Sign(u)
}
