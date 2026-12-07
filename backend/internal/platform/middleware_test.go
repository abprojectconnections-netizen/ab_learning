package platform

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeVerifier struct{}

func (fakeVerifier) Verify(token string) (int64, string, error) {
	if token == "good" {
		return 42, "ADMIN", nil
	}
	return 0, "", errors.New("invalid")
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRequireAuthAndRole(t *testing.T) {
	var gotID int64
	var gotRole string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID, _ = UserIDFromContext(r.Context())
		gotRole, _ = RoleFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	auth := RequireAuth(fakeVerifier{})

	for name, header := range map[string]string{"missing": "", "not bearer": "Basic abc", "empty": "Bearer ", "invalid": "Bearer bad"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		if rec := serve(auth(inner), req); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer good")
	if rec := serve(auth(RequireRole("ADMIN", "SUPER_ADMIN")(inner)), req); rec.Code != http.StatusNoContent {
		t.Fatalf("allowed role: status %d", rec.Code)
	}
	if gotID != 42 || gotRole != "ADMIN" {
		t.Errorf("context = %d/%q", gotID, gotRole)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer good")
	if rec := serve(auth(RequireRole("LEARNER")(inner)), req); rec.Code != http.StatusForbidden {
		t.Errorf("wrong role: status %d, want 403", rec.Code)
	}

	// RequireRole without RequireAuth in front has no role on the context.
	if rec := serve(RequireRole("ADMIN")(inner), httptest.NewRequest(http.MethodGet, "/", nil)); rec.Code != http.StatusUnauthorized {
		t.Errorf("no auth: status %d, want 401", rec.Code)
	}
}

func TestRecoverTurnsPanicInto500(t *testing.T) {
	h := Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := serve(h, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "INTERNAL_ERROR") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestLoggingKeepsStatus(t *testing.T) {
	h := Logging(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	if rec := serve(h, httptest.NewRequest(http.MethodGet, "/x", nil)); rec.Code != http.StatusTeapot {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	called := false
	h := CORS("http://localhost:5173")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true }))
	rec := serve(h, httptest.NewRequest(http.MethodOptions, "/", nil))
	if rec.Code != http.StatusNoContent || called {
		t.Fatalf("preflight: status %d, handler called %v", rec.Code, called)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Errorf("origin header = %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
	serve(h, httptest.NewRequest(http.MethodGet, "/", nil))
	if !called {
		t.Error("GET should reach the handler")
	}
}

func TestWriteErrorAndJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, ErrNotFound("nope"))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"NOT_FOUND"`) {
		t.Errorf("app error: %d %s", rec.Code, rec.Body.String())
	}
	if ErrNotFound("nope").Error() != "nope" {
		t.Error("Error() should return the message")
	}
	rec = httptest.NewRecorder()
	WriteError(rec, errors.New("raw database failure"))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "database") {
		t.Errorf("raw errors must not leak: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	WriteJSON(rec, http.StatusNoContent, nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("nil payload: %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	WriteJSON(rec, http.StatusOK, func() {}) // not encodable: logged, not panicking
	if rec.Code != http.StatusOK {
		t.Errorf("status %d", rec.Code)
	}
}

func TestDecodeJSONRejectsUnknownFieldsAndBadJSON(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	if err := DecodeJSON(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}`)), &dst); err != nil || dst.Name != "a" {
		t.Fatalf("valid body: %v %+v", err, dst)
	}
	for _, body := range []string{`{"name":"a","role":"ADMIN"}`, `{`} {
		err := DecodeJSON(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &dst)
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != http.StatusBadRequest {
			t.Errorf("body %s: err = %v", body, err)
		}
	}
}
