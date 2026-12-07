package learning

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ablearning/api/internal/platform"
)

// tokenAs is a fake verifier: the bearer token is "user-<id>".
type tokenAs struct{}

func (tokenAs) Verify(token string) (int64, string, error) {
	switch token {
	case "user-7":
		return 7, "LEARNER", nil
	case "user-8":
		return 8, "LEARNER", nil
	}
	return 0, "", errors.New("bad token")
}

func learningMux(store *fakeStore, paid bool) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(NewService(store, fakePurchases{paid: paid}, nil)).RegisterRoutes(mux, platform.RequireAuth(tokenAs{}))
	return mux
}

func hit(mux *http.ServeMux, method, path, token, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func status(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, want, rec.Body.String())
	}
}

func TestLearningRoutesNeedAToken(t *testing.T) {
	mux := learningMux(newFakeStore(), false)
	for _, p := range []string{"/api/v1/me/courses", "/api/v1/enrollments/1", "/api/v1/lessons/1", "/api/v1/me/courses/1/progress"} {
		status(t, hit(mux, http.MethodGet, p, "", ""), http.StatusUnauthorized)
		status(t, hit(mux, http.MethodGet, p, "forged", ""), http.StatusUnauthorized)
	}
}

func TestEnrollHTTPFlow(t *testing.T) {
	store := newFakeStore()
	store.addCourse(1, "published", 0, nil)
	store.addLesson(1, 11, false)
	store.addLesson(1, 12, false)
	mux := learningMux(store, false)

	status(t, hit(mux, http.MethodPost, "/api/v1/enrollments", "user-7", `{"course_id":1}`), http.StatusCreated)
	// Retrying is safe and answers 200.
	status(t, hit(mux, http.MethodPost, "/api/v1/enrollments", "user-7", `{"course_id":1}`), http.StatusOK)

	rec := hit(mux, http.MethodGet, "/api/v1/me/courses", "user-7", "")
	status(t, rec, http.StatusOK)

	id := store.byUserCourse[[2]int64{7, 1}]
	status(t, hit(mux, http.MethodGet, "/api/v1/enrollments/"+itoa(id), "user-7", ""), http.StatusOK)
	// Another learner cannot read it.
	status(t, hit(mux, http.MethodGet, "/api/v1/enrollments/"+itoa(id), "user-8", ""), http.StatusNotFound)

	status(t, hit(mux, http.MethodGet, "/api/v1/lessons/11", "user-7", ""), http.StatusOK)
	rec = hit(mux, http.MethodPost, "/api/v1/lessons/11/progress", "user-7", `{"watched_seconds":30,"status":"completed"}`)
	status(t, rec, http.StatusOK)

	rec = hit(mux, http.MethodGet, "/api/v1/me/courses/1/progress", "user-7", "")
	status(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"completed_lesson_ids":[11]`) {
		t.Errorf("progress body = %s", rec.Body.String())
	}
}

func TestEnrollHTTPRefusesEnrollingSomeoneElse(t *testing.T) {
	store := newFakeStore()
	store.addCourse(1, "published", 0, nil)
	status(t, hit(learningMux(store, false), http.MethodPost, "/api/v1/enrollments", "user-7", `{"course_id":1,"user_id":8}`), http.StatusForbidden)
}

func TestEnrollHTTPPaidCourseNeedsPurchase(t *testing.T) {
	store := newFakeStore()
	store.addCourse(1, "published", 990, nil)
	rec := hit(learningMux(store, false), http.MethodPost, "/api/v1/enrollments", "user-7", `{"course_id":1}`)
	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("status = %d, want a 4xx (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestLearningHTTPBadInput(t *testing.T) {
	mux := learningMux(newFakeStore(), false)
	status(t, hit(mux, http.MethodPost, "/api/v1/enrollments", "user-7", `{`), http.StatusBadRequest)
	status(t, hit(mux, http.MethodGet, "/api/v1/enrollments/x", "user-7", ""), http.StatusBadRequest)
	status(t, hit(mux, http.MethodGet, "/api/v1/lessons/x", "user-7", ""), http.StatusBadRequest)
	status(t, hit(mux, http.MethodPost, "/api/v1/lessons/x/progress", "user-7", `{}`), http.StatusBadRequest)
	status(t, hit(mux, http.MethodPost, "/api/v1/lessons/1/progress", "user-7", `{`), http.StatusBadRequest)
	status(t, hit(mux, http.MethodGet, "/api/v1/me/courses/x/progress", "user-7", ""), http.StatusBadRequest)
}

func TestLearningHTTPNotEnrolled(t *testing.T) {
	store := newFakeStore()
	store.addCourse(1, "published", 0, nil)
	store.addLesson(1, 11, false)
	mux := learningMux(store, false)
	for _, rec := range []*httptest.ResponseRecorder{
		hit(mux, http.MethodGet, "/api/v1/lessons/11", "user-7", ""),
		hit(mux, http.MethodPost, "/api/v1/lessons/11/progress", "user-7", `{"watched_seconds":5}`),
		hit(mux, http.MethodGet, "/api/v1/me/courses/1/progress", "user-7", ""),
	} {
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("status = %d, want a 4xx (body: %s)", rec.Code, rec.Body.String())
		}
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
