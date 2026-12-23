package notification

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestEventsInsertForTheRightRecipients(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	ok := sqlmock.NewResult(1, 1)

	mock.ExpectExec(`INSERT INTO notifications .*SELECT o.user_id, \?, 'ชำระเงินสำเร็จ'.*WHERE o.id = \? GROUP BY o.user_id`).WithArgs(TypeOrderPaid, int64(4)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*SELECT i.user_id, \?, 'มียอดขายใหม่'.*GROUP BY i.user_id`).WithArgs(TypeSale, int64(4)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*'ชำระเงินไม่สำเร็จ'`).WithArgs(TypeOrderFailed, int64(5)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*สิทธิ์เข้าเรียนคอร์สนี้สิ้นสุดลง`).WithArgs(TypeRefund, 990.0, int64(6)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*คืนเงิน .* แล้ว'\) FROM orders`).WithArgs(TypeRefund, 100.0, int64(6)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*คอร์สได้รับอนุมัติแล้ว`).WithArgs(TypeCourseApproved, int64(10)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*คอร์สยังไม่ผ่านการตรวจ`).WithArgs(TypeCourseRejected, "no audio", int64(10)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*r.code IN \('ADMIN', 'SUPER_ADMIN'\) AND u.status = 'active'`).WithArgs(TypeCourseSubmitted, int64(10)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*FROM instructors i WHERE i.id = \?`).WithArgs(TypeInstructorApproved, int64(3)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*FROM creator_payouts p`).WithArgs(TypePayoutPaid, int64(8)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*JOIN employers e ON e.id = j.employer_id`).WithArgs(TypeApplication, int64(42)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*FROM job_applications a JOIN jobs j`).WithArgs(TypeApplicationStatus, "ยินดีด้วย คุณได้รับการคัดเลือก", int64(42)).WillReturnResult(ok)

	steps := []error{
		OrderPaid(ctx, db, 4),
		OrderFailed(ctx, db, 5),
		Refunded(ctx, db, 6, 990, true),
		Refunded(ctx, db, 6, 100, false),
		CourseModerated(ctx, db, 10, true, ""),
		CourseModerated(ctx, db, 10, false, "no audio"),
		CourseSubmitted(ctx, db, 10),
		InstructorApproved(ctx, db, 3),
		PayoutPaid(ctx, db, 8),
		JobApplied(ctx, db, 42),
		ApplicationStatus(ctx, db, 42, "hired"),
		// "submitted" is not a change the applicant needs to hear about.
		ApplicationStatus(ctx, db, 42, "submitted"),
	}
	for i, err := range steps {
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderPaidStopsOnError(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectExec(`INSERT INTO notifications`).WillReturnError(errors.New("down"))
	if err := OrderPaid(context.Background(), db, 4); err == nil {
		t.Fatal("expected the error so the caller's transaction rolls back")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestQuestionEvents(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	ok := sqlmock.NewResult(1, 1)
	mock.ExpectExec(`INSERT INTO notifications .*'มีคำถามใหม่ในคอร์ส'.*WHERE cp.id = \? AND i.user_id <> cp.user_id`).WithArgs(TypeQuestion, int64(5)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*SELECT cp.user_id.*WHERE cm.id = \? AND cp.user_id <> cm.user_id`).WithArgs(TypeAnswer, int64(11)).WillReturnResult(ok)
	if err := QuestionAsked(context.Background(), db, 5); err != nil {
		t.Fatal(err)
	}
	if err := QuestionAnswered(context.Background(), db, 11); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReportEvents(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	ok := sqlmock.NewResult(1, 1)
	mock.ExpectExec(`INSERT INTO notifications .*'มีรายงานเนื้อหาใหม่'.*u.id <> rp.reporter_id`).WithArgs(TypeCourseSubmitted, int64(3)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO notifications .*ไม่พบสิ่งที่ผิดกฎ.*IN \(\?\)`).WithArgs(TypeReportResolved, int64(3)).WillReturnResult(ok)
	ctx := context.Background()
	if err := ReportFiled(ctx, db, 3); err != nil {
		t.Fatal(err)
	}
	if err := ReportsResolved(ctx, db, []int64{3}, false); err != nil {
		t.Fatal(err)
	}
	if err := ReportsResolved(ctx, db, nil, true); err != nil { // nothing to do, no query
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
