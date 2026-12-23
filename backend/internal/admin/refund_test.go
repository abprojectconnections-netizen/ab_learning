package admin

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

type fakeRefunder struct {
	gotID  string
	gotAmt int64
	gotKey string
	err    error
}

func (f *fakeRefunder) RefundProvider() string { return "stripe" }

func (f *fakeRefunder) RefundPayment(_ context.Context, id string, amt int64, key string) (string, error) {
	f.gotID, f.gotAmt, f.gotKey = id, amt, key
	if f.err != nil {
		return "", f.err
	}
	return "re_9", nil
}

func expectRefundable(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT order_id, amount, status FROM payments").WithArgs(int64(60)).
		WillReturnRows(sqlmock.NewRows([]string{"order_id", "amount", "status"}).AddRow(int64(50), 700.0, "success"))
	mock.ExpectQuery("SELECT COALESCE\\(SUM\\(amount\\),0\\) FROM refunds").WithArgs(int64(60)).
		WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow(200.0))
}

func TestRefundThroughProviderRecordsProviderRefund(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	expectRefundable(mock)
	mock.ExpectQuery("FROM payment_events").WithArgs(int64(60), "stripe").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("pi_7"))
	mock.ExpectExec("INSERT INTO refunds").WillReturnResult(sqlmock.NewResult(5, 1))
	mock.ExpectExec("UPDATE orders SET status='refunded'").WithArgs(int64(50)).WillReturnResult(sqlmock.NewResult(0, 1))
	// A full refund ends course access but keeps the enrollment row.
	mock.ExpectExec("UPDATE enrollments e .*SET e.status = 'dropped'").WithArgs(int64(50)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO notifications .*สิทธิ์เข้าเรียนคอร์สนี้สิ้นสุดลง").WithArgs("refund", sqlmock.AnyArg(), int64(50)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	f := &fakeRefunder{}
	res, err := NewService(NewRepository(db)).WithRefunder(f).Refund(60, 1, RefundRequest{Reason: "duplicate order"})
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if f.gotID != "pi_7" || f.gotAmt != 50000 || f.gotKey != "refund-60-20000-50000" {
		t.Fatalf("provider call: %+v", f)
	}
	if res.ProviderRefundID != "re_9" || res.Amount != 500 || res.OrderStatus != "refunded" {
		t.Fatalf("result: %+v", res)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRefundProviderFailureRecordsNothing(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	expectRefundable(mock)
	mock.ExpectQuery("FROM payment_events").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("pi_7"))
	mock.ExpectRollback() // no refund row, no order update, no audit row

	f := &fakeRefunder{err: errors.New("stripe down")}
	if _, err := NewService(NewRepository(db)).WithRefunder(f).Refund(60, 1, RefundRequest{Reason: "duplicate order"}); !errors.Is(err, ErrProvider) {
		t.Fatalf("got %v, want ErrProvider", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRefundWithoutProviderPaymentIsRefused(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	expectRefundable(mock)
	mock.ExpectQuery("FROM payment_events").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectRollback()

	f := &fakeRefunder{}
	if _, err := NewService(NewRepository(db)).WithRefunder(f).Refund(60, 1, RefundRequest{Reason: "duplicate order"}); !errors.Is(err, ErrState) {
		t.Fatalf("got %v, want ErrState", err)
	}
	if f.gotID != "" {
		t.Fatal("provider must not be called")
	}
}

// A partial refund keeps the order paid and the learner keeps course access:
// no order or enrollment update runs.
func TestPartialRefundKeepsCourseAccess(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	expectRefundable(mock) // paid 700, already refunded 200
	mock.ExpectExec("INSERT INTO refunds").WillReturnResult(sqlmock.NewResult(6, 1))
	mock.ExpectExec("INSERT INTO notifications .*คืนเงิน").WithArgs("refund", sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	amount := 100.0
	res, err := NewService(NewRepository(db)).Refund(60, 1, RefundRequest{Amount: &amount, Reason: "goodwill"})
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if res.OrderStatus != "paid" || res.TotalRefunded != 300 {
		t.Fatalf("result: %+v", res)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
