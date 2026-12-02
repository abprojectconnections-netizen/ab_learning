package order

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

const orderSecret = "order-http-secret"

func TestOrderRoutesHTTP(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := http.NewServeMux()
	Register(mux, middleware.Guard{Secret: orderSecret}, NewRepository(db))
	tok, err := security.IssueToken(orderSecret, 7, middleware.RoleLearner, "access", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	call := func(path string, signedIn bool) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if signedIn {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := call("/api/v1/orders", false); code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", code)
	}
	if code := call("/api/v1/orders?status=lost", true); code != http.StatusUnprocessableEntity {
		t.Errorf("bad status: %d", code)
	}
	mock.ExpectQuery(`FROM orders`).WillReturnError(errors.New("down"))
	if code := call("/api/v1/orders", true); code != http.StatusInternalServerError {
		t.Errorf("list db error: %d", code)
	}
	if code := call("/api/v1/orders/x", true); code != http.StatusBadRequest {
		t.Errorf("bad id: %d", code)
	}
	mock.ExpectQuery(`FROM orders`).WillReturnError(errors.New("down"))
	if code := call("/api/v1/orders/5", true); code != http.StatusInternalServerError {
		t.Errorf("get db error: %d", code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
