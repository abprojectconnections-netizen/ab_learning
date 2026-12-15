package auth

import (
	"context"
	"database/sql/driver"
	"errors"

	"database/sql"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/ablearning/api/internal/firebaseauth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ablearning/api/internal/middleware"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

// newThrottledFlow uses small limits: 3 failures per account, 5 per IP,
// 2 sign-ups / reset requests per IP, 2 emails per address, 2 bad tokens.
func newThrottledFlow(t *testing.T) (*authFlow, *fakeClock) {
	f := newAuthFlow(t)
	clock := &fakeClock{t: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
	th := &Throttle{
		loginIP:      newCounter(5, 15*time.Minute),
		loginAccount: newCounter(3, 15*time.Minute),
		register:     newCounter(2, time.Hour),
		forgotIP:     newCounter(2, 15*time.Minute),
		forgotEmail:  newCounter(2, time.Hour),
		resetIP:      newCounter(2, 15*time.Minute),
	}
	for _, c := range []*counter{th.loginIP, th.loginAccount, th.register, th.forgotIP, th.forgotEmail, th.resetIP} {
		c.now = clock.now
	}
	f.mux = http.NewServeMux()
	Register(f.mux, middleware.Guard{Secret: flowSecret}, f.svc, th)
	return f, clock
}

func (f *authFlow) sendFrom(ip, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":4000"
	req.Header.Set("X-Forwarded-For", "203.0.113.250") // not trusted: ignored
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func badLogin(f *authFlow, ip, email string) *httptest.ResponseRecorder {
	return f.sendFrom(ip, "/api/v1/auth/login", `{"identifier":"`+email+`","password":"wrong-pass"}`)
}

func TestLoginLocksAccountAfterRepeatedFailures(t *testing.T) {
	f, clock := newThrottledFlow(t)
	hash := mustHash(t, "Password123!")
	for i := 0; i < 3; i++ {
		f.mock.ExpectQuery(`WHERE u.email = \?`).WithArgs("a@x.test").WillReturnRows(activeUserRows(hash))
		want(t, badLogin(f, "198.51.100.1", "A@x.test"), http.StatusUnauthorized)
	}
	// Locked: even from another IP, and even with the right password, with
	// no database lookup.
	rec := f.sendFrom("198.51.100.2", "/api/v1/auth/login", `{"identifier":"a@x.test","password":"Password123!"}`)
	want(t, rec, http.StatusTooManyRequests)
	if rec.Header().Get("Retry-After") != "900" {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	// Another account from the first IP still works (IP limit is 5).
	f.mock.ExpectQuery(`WHERE u.email = \?`).WithArgs("b@x.test").WillReturnError(sql.ErrNoRows)
	want(t, badLogin(f, "198.51.100.1", "b@x.test"), http.StatusUnauthorized)

	// The lock ends with the window.
	clock.t = clock.t.Add(15 * time.Minute)
	f.mock.ExpectQuery(`WHERE u.email = \?`).WithArgs("a@x.test").WillReturnRows(activeUserRows(hash))
	want(t, badLogin(f, "198.51.100.3", "a@x.test"), http.StatusUnauthorized)
}

func TestLoginSuccessClearsAccountFailures(t *testing.T) {
	f, _ := newThrottledFlow(t)
	hash := mustHash(t, "Password123!")
	for i := 0; i < 2; i++ {
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnRows(activeUserRows(hash))
		want(t, badLogin(f, "198.51.100.1", "a@x.test"), http.StatusUnauthorized)
	}
	f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnRows(activeUserRows(hash))
	f.mock.ExpectExec(`UPDATE users SET last_login_at`).WillReturnResult(sqlmockResult())
	f.mock.ExpectExec(`INSERT INTO refresh_tokens`).WillReturnResult(sqlmockResult())
	want(t, f.sendFrom("198.51.100.1", "/api/v1/auth/login", `{"identifier":"a@x.test","password":"Password123!"}`), http.StatusOK)
	// Two more failures do not lock (the counter restarted).
	for i := 0; i < 2; i++ {
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnRows(activeUserRows(hash))
		want(t, badLogin(f, "198.51.100.1", "a@x.test"), http.StatusUnauthorized)
	}
}

func TestLoginLimitsFailuresPerIP(t *testing.T) {
	f, _ := newThrottledFlow(t)
	for i := 0; i < 5; i++ {
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnError(sql.ErrNoRows)
		want(t, badLogin(f, "198.51.100.9", "user"+string(rune('a'+i))+"@x.test"), http.StatusUnauthorized)
	}
	want(t, badLogin(f, "198.51.100.9", "fresh@x.test"), http.StatusTooManyRequests)
	// Spoofing X-Forwarded-For does not help: the header is not trusted.
	want(t, badLogin(f, "198.51.100.9", "other@x.test"), http.StatusTooManyRequests)
}

func TestForgotPasswordLimits(t *testing.T) {
	f, _ := newThrottledFlow(t)
	f.mock.ExpectQuery(`WHERE u.email = \?`).WithArgs("v@x.test").WillReturnError(sql.ErrNoRows)
	want(t, f.sendFrom("198.51.100.1", "/api/v1/auth/password/forgot", `{"email":"v@x.test"}`), http.StatusAccepted)
	f.mock.ExpectQuery(`WHERE u.email = \?`).WithArgs("v@x.test").WillReturnError(sql.ErrNoRows)
	want(t, f.sendFrom("198.51.100.2", "/api/v1/auth/password/forgot", `{"email":"V@x.test"}`), http.StatusAccepted)
	// Third request for the same address: same answer, nothing sent (no lookup).
	want(t, f.sendFrom("198.51.100.3", "/api/v1/auth/password/forgot", `{"email":"v@x.test"}`), http.StatusAccepted)
	// Per IP: the first IP may ask twice, then 429.
	f.mock.ExpectQuery(`WHERE u.email = \?`).WithArgs("w@x.test").WillReturnError(sql.ErrNoRows)
	want(t, f.sendFrom("198.51.100.1", "/api/v1/auth/password/forgot", `{"email":"w@x.test"}`), http.StatusAccepted)
	want(t, f.sendFrom("198.51.100.1", "/api/v1/auth/password/forgot", `{"email":"z@x.test"}`), http.StatusTooManyRequests)
}

func TestResetAndRegisterLimits(t *testing.T) {
	f, _ := newThrottledFlow(t)
	for i := 0; i < 2; i++ {
		want(t, f.sendFrom("198.51.100.1", "/api/v1/auth/password/reset", `{"token":"","new_password":"NewPass123!"}`), http.StatusBadRequest)
	}
	want(t, f.sendFrom("198.51.100.1", "/api/v1/auth/password/reset", `{"token":"guess","new_password":"NewPass123!"}`), http.StatusTooManyRequests)

	for i := 0; i < 2; i++ {
		want(t, f.sendFrom("198.51.100.4", "/api/v1/auth/register", `{"email":"bad"}`), http.StatusUnprocessableEntity)
	}
	want(t, f.sendFrom("198.51.100.4", "/api/v1/auth/register", `{"email":"bad"}`), http.StatusTooManyRequests)
}

func TestFirebaseLoginCountsBadTokens(t *testing.T) {
	f, _ := newThrottledFlow(t)
	f.svc.WithFirebase(rejectingVerifier{})
	for i := 0; i < 5; i++ {
		want(t, f.sendFrom("198.51.100.7", "/api/v1/auth/firebase", `{"id_token":"x"}`), http.StatusUnauthorized)
	}
	want(t, f.sendFrom("198.51.100.7", "/api/v1/auth/firebase", `{"id_token":"x"}`), http.StatusTooManyRequests)
}

func TestCounterNilAndEmptyKeysAreAllowed(t *testing.T) {
	var c *counter
	c.add("k")
	c.reset("k")
	if c.retryAfter("k") != 0 {
		t.Fatal("nil counter must allow")
	}
	c2 := newCounter(1, time.Minute)
	c2.add("")
	if c2.retryAfter("") != 0 {
		t.Fatal("empty key must allow")
	}
	if NewThrottle().loginAccount.limit != 10 {
		t.Fatal("production account limit changed")
	}
}

type rejectingVerifier struct{}

func (rejectingVerifier) Verify(context.Context, string) (firebaseauth.Identity, error) {
	return firebaseauth.Identity{}, errors.New("bad token")
}

func sqlmockResult() driver.Result { return sqlmock.NewResult(1, 1) }
