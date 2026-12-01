package instructor

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestBuyerNameHidesLastName(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"Ada", "Lovelace"}: "Ada L.",
		{"สมชาย", "ใจดี"}:   "สมชาย ใ.",
		{"Ada", ""}:         "Ada",
		{"", ""}:            "",
	} {
		if got := buyerName(in[0], in[1]); got != want {
			t.Errorf("buyerName(%q,%q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestRequestPayoutValidatesAmountBeforeDatabase(t *testing.T) {
	s := &Service{}
	for _, amt := range []float64{0, -10, 10_000_001, 10.555} {
		if _, err := s.RequestPayout(1, PayoutRequest{Amount: amt}); !errors.Is(err, ErrValidation) {
			t.Errorf("amount %v: got %v", amt, err)
		}
	}
}

// expectSummary mocks the summary queries: fee 20%, min 500, gross 5000,
// reserved 1000, paid out 1000 -> earned 4000, balance 2000.
func expectSummary(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("FROM app_settings").WithArgs("platform.fee_percent").
		WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow("20"))
	mock.ExpectQuery("FROM app_settings").WithArgs("payouts.min_amount").
		WillReturnRows(sqlmock.NewRows([]string{"v"}))
	mock.ExpectQuery("FROM order_items oi").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"g"}).AddRow(5000.0))
	mock.ExpectQuery("FROM creator_payouts").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"r", "p"}).AddRow(1000.0, 1000.0))
}

func TestRevenueSummary(t *testing.T) {
	s, mock := svcWithMock(t)
	expectInstructor(mock, 1, 7)
	expectSummary(mock)
	got, err := s.RevenueSummary(1)
	if err != nil {
		t.Fatal(err)
	}
	want := RevenueSummary{Gross: 5000, FeePercent: 20, Earned: 4000, Reserved: 1000, PaidOut: 1000, Balance: 2000, MinPayout: 500}
	if got != want {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
}

func payoutTx(t *testing.T) (*Service, sqlmock.Sqlmock) {
	s, mock := svcWithMock(t)
	expectInstructor(mock, 1, 7)
	mock.ExpectBegin()
	mock.ExpectQuery("FROM instructors WHERE id = \\? FOR UPDATE").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	expectSummary(mock)
	return s, mock
}

func TestRequestPayoutLimits(t *testing.T) {
	for name, amt := range map[string]float64{"below minimum": 100, "above balance": 2500} {
		s, mock := payoutTx(t)
		mock.ExpectRollback()
		if _, err := s.RequestPayout(1, PayoutRequest{Amount: amt}); !errors.Is(err, ErrValidation) {
			t.Errorf("%s: got %v", name, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRequestPayoutRecordsPendingPayout(t *testing.T) {
	s, mock := payoutTx(t)
	mock.ExpectExec("INSERT INTO creator_payouts").WithArgs(int64(7), 1500.0, 1500.0).
		WillReturnResult(sqlmock.NewResult(9, 1))
	mock.ExpectCommit()
	out, err := s.RequestPayout(1, PayoutRequest{Amount: 1500})
	if err != nil {
		t.Fatal(err)
	}
	if out.Reserved != 2500 || out.Balance != 500 {
		t.Fatalf("after payout: %+v", out)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
