package auth

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

func applicationRequest(t *testing.T, svc *Service, role, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, middleware.Guard{Secret: testSecret}, svc)
	tok, err := security.IssueToken(testSecret, 7, role, "access", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api/v1/me/instructor-application", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const experience = `{"experience":"สอน Flutter และ Go มา 5 ปี ในบริษัทซอฟต์แวร์"}`

func TestInstructorApplicationStatus(t *testing.T) {
	for want, row := range map[string]*sqlmock.Rows{
		`"none"`:     sqlmock.NewRows([]string{"v"}),
		`"pending"`:  sqlmock.NewRows([]string{"v"}).AddRow(nil),
		`"approved"`: sqlmock.NewRows([]string{"v"}).AddRow(time.Now()),
	} {
		svc, mock := newMockService(t)
		mock.ExpectQuery(`SELECT verified_at FROM instructors WHERE user_id = \?`).WithArgs(int64(7)).WillReturnRows(row)
		rec := applicationRequest(t, svc, middleware.RoleLearner, http.MethodGet, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("want %s: %d %s", want, rec.Code, rec.Body.String())
		}
	}
	svc, mock := newMockService(t)
	mock.ExpectQuery(`SELECT verified_at FROM instructors`).WillReturnError(sql.ErrConnDone)
	if rec := applicationRequest(t, svc, middleware.RoleLearner, http.MethodGet, ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("db error = %d", rec.Code)
	}
}

func TestApplyInstructor(t *testing.T) {
	t.Run("learner applies", func(t *testing.T) {
		svc, mock := newMockService(t)
		mock.ExpectExec(`INSERT INTO instructors \(user_id, application_note, applied_at, verified_at\)`).
			WithArgs(int64(7), "สอน Flutter และ Go มา 5 ปี ในบริษัทซอฟต์แวร์").WillReturnResult(sqlmock.NewResult(3, 1))
		rec := applicationRequest(t, svc, middleware.RoleLearner, http.MethodPost, experience)
		if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"pending"`) {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("only once", func(t *testing.T) {
		svc, mock := newMockService(t)
		mock.ExpectExec(`INSERT INTO instructors`).WillReturnError(&mysql.MySQLError{Number: 1062})
		if rec := applicationRequest(t, svc, middleware.RoleLearner, http.MethodPost, experience); rec.Code != http.StatusConflict {
			t.Fatalf("duplicate = %d", rec.Code)
		}
	})
	t.Run("rejections", func(t *testing.T) {
		svc, _ := newMockService(t)
		cases := []struct {
			role, body string
			want       int
		}{
			{middleware.RoleInstructor, experience, http.StatusForbidden},
			{middleware.RoleAdmin, experience, http.StatusForbidden},
			{middleware.RoleLearner, `{"experience":"สั้นไป"}`, http.StatusUnprocessableEntity},
			{middleware.RoleLearner, `{"experience":"` + strings.Repeat("ก", 2001) + `"}`, http.StatusUnprocessableEntity},
			{middleware.RoleLearner, `nope`, http.StatusBadRequest},
		}
		for _, c := range cases {
			if rec := applicationRequest(t, svc, c.role, http.MethodPost, c.body); rec.Code != c.want {
				t.Errorf("%s %q = %d, want %d", c.role, c.body[:min(len(c.body), 30)], rec.Code, c.want)
			}
		}
	})
	t.Run("database error", func(t *testing.T) {
		svc, mock := newMockService(t)
		mock.ExpectExec(`INSERT INTO instructors`).WillReturnError(sql.ErrConnDone)
		if rec := applicationRequest(t, svc, middleware.RoleLearner, http.MethodPost, experience); rec.Code != http.StatusInternalServerError {
			t.Fatalf("db error = %d", rec.Code)
		}
	})
}
