package notification

import (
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

const notifySecret = "notification-http-secret"

func notifyMux(t *testing.T) (*http.ServeMux, sqlmock.Sqlmock) {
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
	Register(mux, middleware.Guard{Secret: notifySecret}, NewRepository(db))
	return mux, mock
}

func notifyReq(t *testing.T, mux *http.ServeMux, method, path string, signedIn bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if signedIn {
		tok, err := security.IssueToken(notifySecret, 7, middleware.RoleLearner, "access", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestNotificationsHTTP(t *testing.T) {
	mux, mock := notifyMux(t)
	if rec := notifyReq(t, mux, http.MethodGet, "/api/v1/notifications", false); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}

	mock.ExpectQuery(`is_read = 0 ORDER BY id DESC`).WithArgs(int64(7), 10, 10).
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "title", "body", "is_read", "created_at"}).
			AddRow(int64(3), "order_paid", "Paid", "", false, time.Now()))
	mock.ExpectQuery(`SELECT COUNT`).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(1))
	rec := notifyReq(t, mux, http.MethodGet, "/api/v1/notifications?unread=true&limit=10&page=2", true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unread_count":1`) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	mock.ExpectQuery(`SELECT id, type, title`).WillReturnError(errors.New("down"))
	if rec := notifyReq(t, mux, http.MethodGet, "/api/v1/notifications", true); rec.Code != http.StatusInternalServerError {
		t.Errorf("list db error: %d", rec.Code)
	}

	mock.ExpectExec(`WHERE user_id = \? AND is_read = 0`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 4))
	if rec := notifyReq(t, mux, http.MethodPost, "/api/v1/notifications/read-all", true); rec.Code != http.StatusNoContent {
		t.Errorf("read-all: %d", rec.Code)
	}
	mock.ExpectExec(`WHERE user_id = \? AND is_read = 0`).WillReturnError(errors.New("down"))
	if rec := notifyReq(t, mux, http.MethodPost, "/api/v1/notifications/read-all", true); rec.Code != http.StatusInternalServerError {
		t.Errorf("read-all db error: %d", rec.Code)
	}

	mock.ExpectExec(`WHERE id = \? AND user_id = \?`).WithArgs(int64(3), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	if rec := notifyReq(t, mux, http.MethodPost, "/api/v1/notifications/3/read", true); rec.Code != http.StatusNoContent {
		t.Errorf("read one: %d", rec.Code)
	}
	mock.ExpectExec(`WHERE id = \? AND user_id = \?`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT COUNT`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(0))
	if rec := notifyReq(t, mux, http.MethodPost, "/api/v1/notifications/9/read", true); rec.Code != http.StatusNotFound {
		t.Errorf("someone else's: %d", rec.Code)
	}
	mock.ExpectExec(`WHERE id = \? AND user_id = \?`).WillReturnError(errors.New("down"))
	if rec := notifyReq(t, mux, http.MethodPost, "/api/v1/notifications/3/read", true); rec.Code != http.StatusInternalServerError {
		t.Errorf("read one db error: %d", rec.Code)
	}
	if rec := notifyReq(t, mux, http.MethodPost, "/api/v1/notifications/x/read", true); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", rec.Code)
	}
}
