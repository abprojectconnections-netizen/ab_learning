package review

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

const reviewSecret = "review-http-secret"

func reviewMux(t *testing.T) (*http.ServeMux, sqlmock.Sqlmock) {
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
	mux := http.NewServeMux()
	Register(mux, middleware.Guard{Secret: reviewSecret}, NewRepository(db))
	return mux, mock
}

func reviewReq(t *testing.T, mux *http.ServeMux, method, path, role, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		tok, err := security.IssueToken(reviewSecret, 7, role, "access", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestReviewListHTTP(t *testing.T) {
	mux, mock := reviewMux(t)
	mock.ExpectQuery(`FROM courses WHERE id = \? AND status = 'published'`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	mock.ExpectQuery(`SELECT COALESCE\(AVG\(rating\), 0\), COUNT\(\*\) FROM reviews`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"a", "c"}).AddRow(4.5, 2))
	mock.ExpectQuery(`FROM reviews r LEFT JOIN profiles`).WithArgs(int64(3), 5, 5).
		WillReturnRows(sqlmock.NewRows([]string{"id", "r", "c", "n", "t"}).AddRow(9, 5, "great", "Ann L", time.Now()))
	rec := reviewReq(t, mux, http.MethodGet, "/api/v1/courses/3/reviews?limit=5&page=2", "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"rating_count":2`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if rec := reviewReq(t, mux, http.MethodGet, "/api/v1/courses/x/reviews", "", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", rec.Code)
	}
	mock.ExpectQuery(`FROM courses WHERE id = \?`).WillReturnError(errors.New("down"))
	if rec := reviewReq(t, mux, http.MethodGet, "/api/v1/courses/3/reviews", "", ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
}

func TestWriteOwnReviewHTTP(t *testing.T) {
	mux, mock := reviewMux(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM enrollments`).WithArgs(int64(7), int64(3)).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(1))
	mock.ExpectExec(`INSERT INTO reviews`).WithArgs(int64(3), int64(7), 5, "great").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE courses SET`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if rec := reviewReq(t, mux, http.MethodPut, "/api/v1/courses/3/reviews/me", middleware.RoleLearner, `{"rating":5,"comment":" great "}`); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`FROM enrollments`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(0))
	mock.ExpectRollback()
	if rec := reviewReq(t, mux, http.MethodPut, "/api/v1/courses/3/reviews/me", middleware.RoleLearner, `{"rating":4}`); rec.Code != http.StatusForbidden {
		t.Errorf("not enrolled: %d", rec.Code)
	}
	for body, code := range map[string]int{`{"rating":9}`: http.StatusUnprocessableEntity, `{`: http.StatusBadRequest} {
		if rec := reviewReq(t, mux, http.MethodPut, "/api/v1/courses/3/reviews/me", middleware.RoleLearner, body); rec.Code != code {
			t.Errorf("body %s: %d, want %d", body, rec.Code, code)
		}
	}
	if rec := reviewReq(t, mux, http.MethodPut, "/api/v1/courses/x/reviews/me", middleware.RoleLearner, `{"rating":4}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", rec.Code)
	}
	if rec := reviewReq(t, mux, http.MethodPut, "/api/v1/courses/3/reviews/me", "", `{"rating":4}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
}

func TestDeleteOwnReviewHTTP(t *testing.T) {
	mux, mock := reviewMux(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM reviews WHERE course_id = \? AND user_id = \?`).WithArgs(int64(3), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE courses SET`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if rec := reviewReq(t, mux, http.MethodDelete, "/api/v1/courses/3/reviews/me", middleware.RoleLearner, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if rec := reviewReq(t, mux, http.MethodDelete, "/api/v1/courses/x/reviews/me", middleware.RoleLearner, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", rec.Code)
	}
	mock.ExpectBegin().WillReturnError(errors.New("down"))
	if rec := reviewReq(t, mux, http.MethodDelete, "/api/v1/courses/3/reviews/me", middleware.RoleLearner, ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
}

func TestModerateReviewHTTP(t *testing.T) {
	mux, mock := reviewMux(t)
	if rec := reviewReq(t, mux, http.MethodDelete, "/api/v1/admin/reviews/9", middleware.RoleLearner, ""); rec.Code != http.StatusForbidden {
		t.Errorf("learner: %d", rec.Code)
	}
	if rec := reviewReq(t, mux, http.MethodDelete, "/api/v1/admin/reviews/x", middleware.RoleAdmin, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", rec.Code)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT course_id FROM reviews WHERE id = \? FOR UPDATE`).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(3)))
	mock.ExpectExec(`DELETE FROM reviews WHERE id = \?`).WithArgs(int64(9)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE courses SET`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(7), int64(9), int64(3)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if rec := reviewReq(t, mux, http.MethodDelete, "/api/v1/admin/reviews/9", middleware.RoleSuperAdmin, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT course_id FROM reviews`).WillReturnError(errors.New("down"))
	mock.ExpectRollback()
	if rec := reviewReq(t, mux, http.MethodDelete, "/api/v1/admin/reviews/9", middleware.RoleAdmin, ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
}

func TestAdminRecentReviews(t *testing.T) {
	mux, mock := reviewMux(t)
	mock.ExpectQuery(`FROM reviews r\s+JOIN courses c .* AND \(r.comment LIKE \? OR c.title LIKE \? OR u.email LIKE \?\) AND r.rating <= \? ORDER BY r.id DESC LIMIT \?`).
		WithArgs(`%50\%%`, `%50\%%`, `%50\%%`, 2, 200).
		WillReturnRows(sqlmock.NewRows([]string{"id", "cid", "title", "name", "email", "rating", "comment", "at"}).
			AddRow(5, 3, "Go 101", "Ann L", "ann@example.test", 1, "spam 50%", time.Now()))
	rec := reviewReq(t, mux, http.MethodGet, "/api/v1/admin/reviews?q=50%25&max_rating=2", middleware.RoleAdmin, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"course_title":"Go 101"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	mock.ExpectQuery(`FROM reviews r`).WithArgs(200).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if rec := reviewReq(t, mux, http.MethodGet, "/api/v1/admin/reviews", middleware.RoleSuperAdmin, ""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty %d %s", rec.Code, rec.Body.String())
	}
	if rec := reviewReq(t, mux, http.MethodGet, "/api/v1/admin/reviews", middleware.RoleLearner, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("learner %d", rec.Code)
	}
	mock.ExpectQuery(`FROM reviews r`).WillReturnError(sql.ErrConnDone)
	if rec := reviewReq(t, mux, http.MethodGet, "/api/v1/admin/reviews", middleware.RoleAdmin, ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("db %d", rec.Code)
	}
}
