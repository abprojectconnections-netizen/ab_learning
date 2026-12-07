package quiz

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/platform"
)

type quizVerifier struct{}

func (quizVerifier) Verify(token string) (int64, string, error) {
	if token == "learner" {
		return 7, "LEARNER", nil
	}
	return 0, "", errors.New("bad token")
}

func quizMux(store Store, enrolled bool) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(NewService(store, fakeEnrollments{enrolled: enrolled})).RegisterRoutes(mux, platform.RequireAuth(quizVerifier{}))
	return mux
}

func quizCall(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	req.Header.Set("Authorization", "Bearer learner")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, want, rec.Body.String())
	}
}

func TestQuizHTTPFlow(t *testing.T) {
	store := newFakeStore()
	q, qs := twoQuestionQuiz()
	store.addQuiz(q, qs...)
	mux := quizMux(store, true)

	rec := quizCall(mux, http.MethodGet, "/api/v1/quizzes/1", "")
	expect(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "correct") {
		t.Errorf("quiz payload leaks answers: %s", rec.Body.String())
	}
	expect(t, quizCall(mux, http.MethodGet, "/api/v1/courses/10/quiz", ""), http.StatusOK)

	rec = quizCall(mux, http.MethodPost, "/api/v1/quizzes/1/submit", `{"answers":{"100":"a","101":"b"}}`)
	expect(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"passed":true`) {
		t.Errorf("submit body = %s", rec.Body.String())
	}
	rec = quizCall(mux, http.MethodGet, "/api/v1/quizzes/1/attempts", "")
	expect(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"score_pct":100`) {
		t.Errorf("history body = %s", rec.Body.String())
	}
}

func TestQuizHTTPErrors(t *testing.T) {
	store := newFakeStore()
	q, qs := twoQuestionQuiz()
	store.addQuiz(q, qs...)
	mux := quizMux(store, false)

	expect(t, quizCall(mux, http.MethodGet, "/api/v1/quizzes/x", ""), http.StatusBadRequest)
	expect(t, quizCall(mux, http.MethodGet, "/api/v1/courses/x/quiz", ""), http.StatusBadRequest)
	expect(t, quizCall(mux, http.MethodPost, "/api/v1/quizzes/x/submit", `{}`), http.StatusBadRequest)
	expect(t, quizCall(mux, http.MethodPost, "/api/v1/quizzes/1/submit", `{`), http.StatusBadRequest)
	expect(t, quizCall(mux, http.MethodGet, "/api/v1/quizzes/x/attempts", ""), http.StatusBadRequest)
	expect(t, quizCall(mux, http.MethodGet, "/api/v1/quizzes/99", ""), http.StatusNotFound)
	expect(t, quizCall(mux, http.MethodGet, "/api/v1/courses/99/quiz", ""), http.StatusNotFound)
	expect(t, quizCall(mux, http.MethodGet, "/api/v1/quizzes/99/attempts", ""), http.StatusNotFound)
	// Not enrolled in the course.
	expect(t, quizCall(mux, http.MethodPost, "/api/v1/quizzes/1/submit", `{"answers":{"100":"a"}}`), http.StatusForbidden)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/quizzes/1", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	expect(t, rec, http.StatusUnauthorized)
}

// ---- MySQL repository ----

func quizRepo(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet sql expectations: %v", err)
		}
		db.Close()
	})
	return NewRepository(db), mock
}

var quizCols = []string{"id", "course_id", "lesson_id", "title", "pass"}

func TestRepoFindQuiz(t *testing.T) {
	r, mock := quizRepo(t)
	ctx := context.Background()
	mock.ExpectQuery(`FROM quizzes\s+WHERE id = \?`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(quizCols).AddRow(1, 10, 5, "Go", 70.0))
	if q, err := r.FindQuizByID(ctx, 1); err != nil || q.LessonID == nil || *q.LessonID != 5 {
		t.Fatalf("FindQuizByID = %+v, %v", q, err)
	}
	mock.ExpectQuery(`FROM quizzes\s+WHERE id = \?`).WillReturnError(sql.ErrNoRows)
	if _, err := r.FindQuizByID(ctx, 2); !errors.Is(err, ErrQuizNotFound) {
		t.Fatalf("err = %v", err)
	}
	mock.ExpectQuery(`FROM quizzes\s+WHERE id = \?`).WillReturnError(errors.New("down"))
	if _, err := r.FindQuizByID(ctx, 3); err == nil || errors.Is(err, ErrQuizNotFound) {
		t.Fatalf("err = %v", err)
	}

	mock.ExpectQuery(`WHERE course_id = \?\s+ORDER BY \(lesson_id IS NULL\) DESC`).WithArgs(int64(10)).
		WillReturnRows(sqlmock.NewRows(quizCols).AddRow(1, 10, nil, "Go", 70.0))
	if q, err := r.FindQuizByCourse(ctx, 10); err != nil || q.LessonID != nil {
		t.Fatalf("FindQuizByCourse = %+v, %v", q, err)
	}
	mock.ExpectQuery(`WHERE course_id = \?`).WillReturnError(sql.ErrNoRows)
	if _, err := r.FindQuizByCourse(ctx, 11); !errors.Is(err, ErrQuizNotFound) {
		t.Fatalf("err = %v", err)
	}
	mock.ExpectQuery(`WHERE course_id = \?`).WillReturnError(errors.New("down"))
	if _, err := r.FindQuizByCourse(ctx, 12); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoListQuestions(t *testing.T) {
	r, mock := quizRepo(t)
	cols := []string{"id", "quiz_id", "q", "choices", "correct", "skill", "sort"}
	mock.ExpectQuery(`FROM quiz_questions`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(100, 1, "Which?", []byte(`[{"id":"a","text":"func"}]`), "a", "Language", 1))
	qs, err := r.ListQuestions(context.Background(), 1)
	if err != nil || len(qs) != 1 || qs[0].Choices[0].Text != "func" {
		t.Fatalf("ListQuestions = %+v, %v", qs, err)
	}
	mock.ExpectQuery(`FROM quiz_questions`).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(101, 1, "Bad", []byte(`not json`), "a", "", 1))
	if _, err := r.ListQuestions(context.Background(), 1); err == nil {
		t.Fatal("corrupt choices must fail")
	}
	mock.ExpectQuery(`FROM quiz_questions`).WillReturnError(errors.New("down"))
	if _, err := r.ListQuestions(context.Background(), 1); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoAttempts(t *testing.T) {
	r, mock := quizRepo(t)
	ctx := context.Background()
	mock.ExpectExec(`INSERT INTO quiz_attempts`).
		WithArgs(int64(1), int64(7), []byte(`{"100":"a"}`), 100.0, true, []byte(`{"Language":100}`)).
		WillReturnResult(sqlmock.NewResult(55, 1))
	id, err := r.SaveAttempt(ctx, 1, 7, map[string]string{"100": "a"}, 100, true, map[string]float64{"Language": 100})
	if err != nil || id != 55 {
		t.Fatalf("SaveAttempt = %d, %v", id, err)
	}
	mock.ExpectExec(`INSERT INTO quiz_attempts`).WillReturnError(errors.New("down"))
	if _, err := r.SaveAttempt(ctx, 1, 7, nil, 0, false, nil); err == nil {
		t.Fatal("want error")
	}

	cols := []string{"id", "quiz_id", "user_id", "score", "passed", "breakdown", "at"}
	mock.ExpectQuery(`ORDER BY attempted_at DESC`).WithArgs(int64(1), int64(7)).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow(55, 1, 7, 100.0, true, []byte(`{"Language":100}`), time.Now()).
			AddRow(54, 1, 7, 50.0, false, nil, time.Now()))
	list, err := r.ListAttempts(ctx, 1, 7)
	if err != nil || len(list) != 2 || list[1].SkillBreakdown == nil {
		t.Fatalf("ListAttempts = %+v, %v", list, err)
	}
	mock.ExpectQuery(`ORDER BY attempted_at DESC`).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(56, 1, 7, 10.0, false, []byte(`{bad`), time.Now()))
	if _, err := r.ListAttempts(ctx, 1, 7); err == nil {
		t.Fatal("corrupt breakdown must fail")
	}
	mock.ExpectQuery(`ORDER BY attempted_at DESC`).WillReturnError(errors.New("down"))
	if _, err := r.ListAttempts(ctx, 1, 7); err == nil {
		t.Fatal("want error")
	}

	mock.ExpectQuery(`ORDER BY passed DESC, score_pct DESC`).WithArgs(int64(1), int64(7)).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(55, 1, 7, 100.0, true, []byte(`{}`), time.Now()))
	if a, err := r.FindBestAttempt(ctx, 1, 7); err != nil || !a.Passed {
		t.Fatalf("FindBestAttempt = %+v, %v", a, err)
	}
	mock.ExpectQuery(`ORDER BY passed DESC`).WillReturnError(sql.ErrNoRows)
	if _, err := r.FindBestAttempt(ctx, 1, 8); !errors.Is(err, ErrNoAttemptYet) {
		t.Fatalf("err = %v", err)
	}
}
