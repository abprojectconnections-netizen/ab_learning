package firebaseauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const project = "demo-project"

var now = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

type signer struct {
	kid string
	key *rsa.PrivateKey
	pem string
}

func newSigner(t *testing.T, kid string) signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "securetoken.test"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return signer{kid: kid, key: key, pem: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

func validClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss":            "https://securetoken.google.com/" + project,
		"aud":            project,
		"sub":            "firebase-uid-1",
		"iat":            now.Add(-time.Minute).Unix(),
		"exp":            now.Add(time.Hour).Unix(),
		"auth_time":      now.Add(-time.Minute).Unix(),
		"email":          "Ada@Example.test",
		"email_verified": true,
		"name":           " Ada Lee ",
	}
}

func (s signer) sign(t *testing.T, c jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tok.Header["kid"] = s.kid
	out, err := tok.SignedString(s.key)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func certServer(t *testing.T, fetches *int32, signers ...signer) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(fetches, 1)
		body := map[string]string{}
		for _, s := range signers {
			body[s.kid] = s.pem
		}
		w.Header().Set("Cache-Control", "public, max-age=600")
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testVerifier(url string) *GoogleVerifier {
	v := NewGoogleVerifier(project, nil)
	v.certsURL = url
	v.now = func() time.Time { return now }
	return v
}

func TestGoogleVerifierAcceptsValidToken(t *testing.T) {
	s := newSigner(t, "k1")
	var fetches int32
	v := testVerifier(certServer(t, &fetches, s).URL)

	id, err := v.Verify(context.Background(), s.sign(t, validClaims()))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if id.UID != "firebase-uid-1" || id.Email != "ada@example.test" || !id.EmailVerified || id.Name != "Ada Lee" {
		t.Fatalf("unexpected identity: %+v", id)
	}
	// Second call uses the cached certificates.
	if _, err := v.Verify(context.Background(), s.sign(t, validClaims())); err != nil {
		t.Fatalf("second Verify: %v", err)
	}
	if fetches != 1 {
		t.Fatalf("certificates fetched %d times, want 1 (cached)", fetches)
	}
}

func TestGoogleVerifierRejectsBadTokens(t *testing.T) {
	good := newSigner(t, "k1")
	other := newSigner(t, "k1") // same kid, different key: forged signature
	var fetches int32
	v := testVerifier(certServer(t, &fetches, good).URL)

	mutate := func(f func(jwt.MapClaims)) string {
		c := validClaims()
		f(c)
		return good.sign(t, c)
	}
	unknownKid := newSigner(t, "k-unknown")
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, validClaims())
	hs.Header["kid"] = "k1"
	hsToken, _ := hs.SignedString([]byte("secret"))
	none := jwt.NewWithClaims(jwt.SigningMethodNone, validClaims())
	none.Header["kid"] = "k1"
	noneToken, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)

	cases := map[string]string{
		"empty":            "",
		"garbage":          "not.a.token",
		"forged":           other.sign(t, validClaims()),
		"unknown kid":      unknownKid.sign(t, validClaims()),
		"hs256":            hsToken,
		"alg none":         noneToken,
		"wrong audience":   mutate(func(c jwt.MapClaims) { c["aud"] = "other-project" }),
		"wrong issuer":     mutate(func(c jwt.MapClaims) { c["iss"] = "https://securetoken.google.com/other-project" }),
		"empty subject":    mutate(func(c jwt.MapClaims) { c["sub"] = "" }),
		"expired":          mutate(func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Hour).Unix() }),
		"issued later":     mutate(func(c jwt.MapClaims) { c["iat"] = now.Add(time.Hour).Unix() }),
		"no auth_time":     mutate(func(c jwt.MapClaims) { delete(c, "auth_time") }),
		"future auth_time": mutate(func(c jwt.MapClaims) { c["auth_time"] = now.Add(time.Hour).Unix() }),
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(context.Background(), token); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("Verify = %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestGoogleVerifierRefetchesOnKeyRotation(t *testing.T) {
	oldKey := newSigner(t, "old")
	newKey := newSigner(t, "new")
	var fetches int32
	current := []signer{oldKey}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&fetches, 1)
		body := map[string]string{}
		for _, s := range current {
			body[s.kid] = s.pem
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	v := testVerifier(srv.URL)

	if _, err := v.Verify(context.Background(), oldKey.sign(t, validClaims())); err != nil {
		t.Fatalf("old key: %v", err)
	}
	current = []signer{oldKey, newKey}
	if _, err := v.Verify(context.Background(), newKey.sign(t, validClaims())); err != nil {
		t.Fatalf("rotated key: %v", err)
	}
	if fetches != 2 {
		t.Fatalf("fetches = %d, want 2", fetches)
	}
}

func TestEmulatorVerifierChecksClaims(t *testing.T) {
	v := EmulatorVerifier{ProjectID: project, Now: func() time.Time { return now }}
	none := jwt.NewWithClaims(jwt.SigningMethodNone, validClaims())
	token, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	id, err := v.Verify(context.Background(), token)
	if err != nil || id.UID != "firebase-uid-1" {
		t.Fatalf("Verify = %+v, %v", id, err)
	}

	c := validClaims()
	c["aud"] = "other-project"
	bad, _ := jwt.NewWithClaims(jwt.SigningMethodNone, c).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := v.Verify(context.Background(), bad); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong audience = %v, want ErrInvalidToken", err)
	}
}
