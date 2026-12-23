package payment

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/middleware"
)

func sandboxMux(t *testing.T) (*http.ServeMux, sqlmock.Sqlmock) {
	t.Helper()
	r, mock := newRepo(t)
	mux := http.NewServeMux()
	RegisterSandboxPay(mux, middleware.Guard{Secret: jwtSecret}, NewService(r, newGW(t)))
	return mux, mock
}

func expectPending(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(`SELECT p.provider_ref, p.amount FROM payments p`).WithArgs(int64(4), int64(5)).WillReturnRows(rows)
}

// Same statements as a real "payment.succeeded" webhook delivery.
func expectFulfil(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectExec("INSERT IGNORE INTO payment_events").
		WithArgs("sandbox", sqlmock.AnyArg(), "payment.succeeded", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(5, 1))
	expectPayment(mock, "pending")
	mock.ExpectExec("UPDATE payments SET status = 'success'").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE orders SET status = 'paid'").WithArgs(int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO enrollments .* ON DUPLICATE KEY UPDATE status = IF\\(enrollments.status = 'dropped'").WithArgs(int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO notifications").WithArgs("order_paid", int64(4)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO notifications").WithArgs("sale", int64(4)).WillReturnResult(sqlmock.NewResult(1, 1))
	expectEventDone(mock)
}

func TestSandboxPayFulfilsLikeTheWebhook(t *testing.T) {
	mux, mock := sandboxMux(t)
	expectPending(mock, sqlmock.NewRows([]string{"ref", "amount"}).AddRow("sbx_abc", 100.5))
	expectFulfil(mock)

	rec := do(mux, "POST", "/api/v1/sandbox/orders/4/pay", "", bearer(t))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSandboxPayFailedResult(t *testing.T) {
	mux, mock := sandboxMux(t)
	expectPending(mock, sqlmock.NewRows([]string{"ref", "amount"}).AddRow("sbx_abc", 100.5))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT IGNORE INTO payment_events").
		WithArgs("sandbox", sqlmock.AnyArg(), "payment.failed", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(5, 1))
	expectPayment(mock, "pending")
	mock.ExpectExec("UPDATE payments SET status = 'failed'").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE orders SET status = 'failed'").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO notifications").WithArgs("order_failed", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
	expectEventDone(mock)

	rec := do(mux, "POST", "/api/v1/sandbox/orders/4/pay", `{"result":"failed"}`,
		map[string]string{"Authorization": bearer(t)["Authorization"], "Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSandboxPayRejections(t *testing.T) {
	t.Run("someone else's or already paid order", func(t *testing.T) {
		mux, mock := sandboxMux(t)
		expectPending(mock, sqlmock.NewRows([]string{"ref", "amount"}))
		if rec := do(mux, "POST", "/api/v1/sandbox/orders/4/pay", "", bearer(t)); rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d", rec.Code)
		}
	})
	t.Run("needs a signed-in user", func(t *testing.T) {
		mux, _ := sandboxMux(t)
		if rec := do(mux, "POST", "/api/v1/sandbox/orders/4/pay", "", nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d", rec.Code)
		}
	})
	t.Run("bad input", func(t *testing.T) {
		mux, _ := sandboxMux(t)
		auth := map[string]string{"Authorization": bearer(t)["Authorization"], "Content-Type": "application/json"}
		if rec := do(mux, "POST", "/api/v1/sandbox/orders/x/pay", "", bearer(t)); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad id = %d", rec.Code)
		}
		if rec := do(mux, "POST", "/api/v1/sandbox/orders/4/pay", `{"result":"refund"}`, auth); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("bad result = %d", rec.Code)
		}
		if rec := do(mux, "POST", "/api/v1/sandbox/orders/4/pay", `nope`, auth); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad json = %d", rec.Code)
		}
	})
}

func TestSandboxPayRefusedWithStripe(t *testing.T) {
	g, err := NewStripeGateway("sandbox", stripeKey, stripeWhsec, "")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(nil, g)
	if _, err := s.SandboxPay(context.Background(), 5, 4, true); !errors.Is(err, ErrSandboxOnly) {
		t.Fatalf("err = %v, want ErrSandboxOnly", err)
	}
}
