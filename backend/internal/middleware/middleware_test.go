package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ablearning/api/internal/security"
)

const secret = "middleware-test-secret-middleware-test"

func serve(t *testing.T, h http.Handler, authz string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func token(t *testing.T, role, typ string, ttl time.Duration) string {
	t.Helper()
	tok, err := security.IssueToken(secret, 7, role, typ, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + tok
}

func TestGuardAuthentication(t *testing.T) {
	var seen Principal
	h := Guard{Secret: secret}.Require(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = PrincipalFrom(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	cases := []struct {
		name  string
		authz string
		want  int
	}{
		{"no header", "", 401},
		{"not a bearer scheme", "Basic abc", 401},
		{"garbage token", "Bearer nope", 401},
		{"expired token", token(t, "LEARNER", "access", -time.Minute), 401},
		{"refresh token is not accepted", token(t, "LEARNER", "refresh", time.Minute), 401},
		{"valid token", token(t, "LEARNER", "access", time.Minute), 200},
	}
	for _, c := range cases {
		if got := serve(t, h, c.authz).Code; got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
	if seen.UserID != 7 || seen.Role != "LEARNER" {
		t.Fatalf("principal not placed in context: %+v", seen)
	}
}

func TestGuardRoleAuthorization(t *testing.T) {
	h := Guard{Secret: secret}.Require(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}, RoleAdmin, RoleSuperAdmin)

	for role, want := range map[string]int{
		RoleAdmin: 204, RoleSuperAdmin: 204,
		RoleLearner: 403, RoleInstructor: 403, RoleEmployer: 403, RoleCorpAdmin: 403, RoleCorpManager: 403,
	} {
		if got := serve(t, h, token(t, role, "access", time.Minute)).Code; got != want {
			t.Errorf("role %s: status %d, want %d", role, got, want)
		}
	}
}

func TestCommonSetsCORSAndHandlesPreflight(t *testing.T) {
	called := false
	h := Common("https://app.example.test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodOptions, "/x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || called {
		t.Fatalf("preflight: status %d, handler called=%v", rec.Code, called)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.test" {
		t.Fatalf("Allow-Origin = %q", got)
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatal("Authorization must be an allowed header")
	}
}

func TestCommonRecoversFromPanic(t *testing.T) {
	h := Common("*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("boom") }))
	rec := serve(t, h, "")
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "internal error") {
		t.Fatalf("panic must become a JSON 500, got %d %q", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Fatal("panic details must not leak to the client")
	}
}

type fakePerms map[string]bool

func (f fakePerms) RoleHasPermission(_ context.Context, role, perm string) (bool, error) {
	if role == "BROKEN" {
		return false, errors.New("db down")
	}
	return f[role+"/"+perm], nil
}

func TestRequirePermission(t *testing.T) {
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	g := Guard{Secret: secret, Perms: fakePerms{"ADMIN/payment.refund": true}}
	h := g.RequirePermission("payment.refund", ok, RoleAdmin, RoleSuperAdmin, "BROKEN")
	cases := []struct {
		name, role string
		want       int
	}{
		{"granted", RoleAdmin, 200},
		{"super admin bypasses the table", RoleSuperAdmin, 200},
		{"role not allowed", RoleLearner, 403},
		{"checker error", "BROKEN", 500},
	}
	for _, c := range cases {
		if got := serve(t, h, token(t, c.role, "access", time.Minute)).Code; got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
	revoked := Guard{Secret: secret, Perms: fakePerms{}}.RequirePermission("payment.refund", ok, RoleAdmin)
	if got := serve(t, revoked, token(t, RoleAdmin, "access", time.Minute)).Code; got != 403 {
		t.Errorf("revoked: status %d, want 403", got)
	}
	noChecker := Guard{Secret: secret}.RequirePermission("payment.refund", ok, RoleAdmin)
	if got := serve(t, noChecker, token(t, RoleAdmin, "access", time.Minute)).Code; got != 200 {
		t.Errorf("no checker: status %d, want 200", got)
	}
	if got := serve(t, h, "").Code; got != 401 {
		t.Errorf("anonymous: status %d, want 401", got)
	}
}

func TestCommonCORSAllowsIdempotencyKey(t *testing.T) {
	h := Common("https://app.example.test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/checkout", nil)
	req.Header.Set("Origin", "https://app.example.test")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Fatalf("checkout sends Idempotency-Key; allowed headers = %q", rec.Header().Get("Access-Control-Allow-Headers"))
	}
}

func TestCommonCORSOriginList(t *testing.T) {
	h := Common("https://app.example.test, https://admin.example.test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for origin, want := range map[string]string{
		"https://admin.example.test": "https://admin.example.test",
		"https://app.example.test":   "https://app.example.test",
		"https://evil.example.test":  "",
	} {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("Origin %s: Allow-Origin = %q, want %q", origin, got, want)
		}
		if rec.Header().Get("Vary") != "Origin" {
			t.Errorf("Origin %s: responses that depend on Origin must send Vary: Origin", origin)
		}
	}
}
