package notification

// In-app notifications for business events. Each function inserts the rows
// with INSERT ... SELECT, so the caller passes only ids, and is meant to run
// inside the caller's transaction: the notification exists exactly when the
// event it describes was committed.

import (
	"context"
	"database/sql"
)

// Execer is satisfied by *sql.Tx and *sql.DB.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Notification types (notifications.type).
const (
	TypeOrderPaid          = "order_paid"
	TypeOrderFailed        = "order_failed"
	TypeSale               = "sale"
	TypeRefund             = "refund"
	TypeCourseApproved     = "course_approved"
	TypeCourseRejected     = "course_rejected"
	TypeCourseSubmitted    = "admin_task"
	TypeInstructorApproved = "instructor_approved"
	TypePayoutPaid         = "payout_paid"
	TypeApplication        = "application"
	TypeApplicationStatus  = "application_status"
	TypeQuestion           = "question"
	TypeAnswer             = "answer"
	TypeReportResolved     = "report_resolved"
)

func run(ctx context.Context, ex Execer, query string, args ...any) error {
	_, err := ex.ExecContext(ctx, query, args...)
	return err
}

const courseTitles = `LEFT(GROUP_CONCAT(c.title ORDER BY c.title SEPARATOR ', '), 400)`

// OrderPaid tells the buyer the courses are open, and each instructor that
// one of their courses was sold.
func OrderPaid(ctx context.Context, ex Execer, orderID int64) error {
	if err := run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT o.user_id, ?, 'ชำระเงินสำเร็จ', CONCAT('เริ่มเรียนได้แล้ว: ', `+courseTitles+`)
		FROM orders o JOIN order_items oi ON oi.order_id = o.id JOIN courses c ON c.id = oi.course_id
		WHERE o.id = ? GROUP BY o.user_id`, TypeOrderPaid, orderID); err != nil {
		return err
	}
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT i.user_id, ?, 'มียอดขายใหม่', CONCAT('มีผู้ซื้อคอร์สของคุณ: ', `+courseTitles+`)
		FROM order_items oi JOIN courses c ON c.id = oi.course_id JOIN instructors i ON i.id = c.instructor_id
		WHERE oi.order_id = ? GROUP BY i.user_id`, TypeSale, orderID)
}

// OrderFailed tells the buyer the payment did not go through.
func OrderFailed(ctx context.Context, ex Execer, orderID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT o.user_id, ?, 'ชำระเงินไม่สำเร็จ', CONCAT('คำสั่งซื้อ #', o.id, ' ยังไม่ได้ชำระ ลองชำระใหม่ได้จากหน้าคอร์ส: ', `+courseTitles+`)
		FROM orders o JOIN order_items oi ON oi.order_id = o.id JOIN courses c ON c.id = oi.course_id
		WHERE o.id = ? GROUP BY o.user_id, o.id`, TypeOrderFailed, orderID)
}

// Refunded tells the buyer about a refund. A full refund also ends access.
func Refunded(ctx context.Context, ex Execer, orderID int64, amount float64, full bool) error {
	body := `CONCAT('คืนเงิน ', FORMAT(?, 2), ' บาท สำหรับคำสั่งซื้อ #', o.id, ' แล้ว')`
	if full {
		body = `CONCAT('คืนเงิน ', FORMAT(?, 2), ' บาท สำหรับคำสั่งซื้อ #', o.id, ' แล้ว สิทธิ์เข้าเรียนคอร์สนี้สิ้นสุดลง ความคืบหน้าเดิมยังเก็บไว้หากซื้อใหม่')`
	}
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT o.user_id, ?, 'คืนเงินแล้ว', `+body+` FROM orders o WHERE o.id = ?`, TypeRefund, amount, orderID)
}

// CourseModerated tells the instructor the review result.
func CourseModerated(ctx context.Context, ex Execer, courseID int64, approved bool, reason string) error {
	if approved {
		return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
			SELECT i.user_id, ?, 'คอร์สได้รับอนุมัติแล้ว', LEFT(CONCAT('"', c.title, '" เผยแพร่แล้ว ผู้เรียนเห็นและซื้อได้'), 500)
			FROM courses c JOIN instructors i ON i.id = c.instructor_id WHERE c.id = ?`, TypeCourseApproved, courseID)
	}
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT i.user_id, ?, 'คอร์สยังไม่ผ่านการตรวจ', LEFT(CONCAT('"', c.title, '" เหตุผล: ', ?, ' แก้ไขแล้วส่งตรวจใหม่ได้'), 500)
		FROM courses c JOIN instructors i ON i.id = c.instructor_id WHERE c.id = ?`, TypeCourseRejected, reason, courseID)
}

// CourseSubmitted tells every active admin that a course waits for review.
func CourseSubmitted(ctx context.Context, ex Execer, courseID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT u.id, ?, 'มีคอร์สรอตรวจ', LEFT(CONCAT('"', c.title, '" ส่งเข้ามาให้ตรวจ'), 500)
		FROM users u JOIN roles r ON r.id = u.role_id JOIN courses c ON c.id = ?
		WHERE r.code IN ('ADMIN', 'SUPER_ADMIN') AND u.status = 'active'`, TypeCourseSubmitted, courseID)
}

// InstructorApproved tells a new instructor they can publish.
func InstructorApproved(ctx context.Context, ex Execer, instructorID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT i.user_id, ?, 'ยืนยันตัวตนผู้สอนแล้ว', 'คุณสร้างคอร์สและส่งตรวจเพื่อเผยแพร่ได้แล้ว'
		FROM instructors i WHERE i.id = ?`, TypeInstructorApproved, instructorID)
}

// PayoutPaid tells the instructor their payout was transferred.
func PayoutPaid(ctx context.Context, ex Execer, payoutID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT i.user_id, ?, 'โอนเงินรายได้แล้ว', CONCAT('โอนเงิน ', FORMAT(p.net_amount, 2), ' บาท เรียบร้อยแล้ว')
		FROM creator_payouts p JOIN instructors i ON i.id = p.instructor_id WHERE p.id = ?`, TypePayoutPaid, payoutID)
}

// JobApplied tells the employer about a new applicant.
func JobApplied(ctx context.Context, ex Execer, applicationID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT e.user_id, ?, 'มีผู้สมัครงานใหม่', LEFT(CONCAT('มีผู้สมัครตำแหน่ง "', j.title, '"'), 500)
		FROM job_applications a JOIN jobs j ON j.id = a.job_id JOIN employers e ON e.id = j.employer_id
		WHERE a.id = ?`, TypeApplication, applicationID)
}

var applicationStatusText = map[string]string{
	"reviewed":    "ผู้ประกาศงานดูใบสมัครของคุณแล้ว",
	"shortlisted": "คุณผ่านการคัดเลือกเบื้องต้น",
	"rejected":    "ใบสมัครของคุณไม่ผ่านการคัดเลือกในครั้งนี้",
	"hired":       "ยินดีด้วย คุณได้รับการคัดเลือก",
}

// ApplicationStatus tells the applicant their application moved.
func ApplicationStatus(ctx context.Context, ex Execer, applicationID int64, status string) error {
	text, ok := applicationStatusText[status]
	if !ok {
		return nil
	}
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT a.user_id, ?, 'อัปเดตใบสมัครงาน', LEFT(CONCAT(?, ': "', j.title, '"'), 500)
		FROM job_applications a JOIN jobs j ON j.id = a.job_id WHERE a.id = ?`, TypeApplicationStatus, text, applicationID)
}

// QuestionAsked tells the course's instructor that a learner asked a question,
// unless the instructor asked it.
func QuestionAsked(ctx context.Context, ex Execer, postID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT i.user_id, ?, 'มีคำถามใหม่ในคอร์ส', LEFT(CONCAT(c.title, ': ', COALESCE(NULLIF(cp.title, ''), cp.content)), 500)
		FROM community_posts cp JOIN courses c ON c.id = cp.course_tag_id JOIN instructors i ON i.id = c.instructor_id
		WHERE cp.id = ? AND i.user_id <> cp.user_id`, TypeQuestion, postID)
}

// QuestionAnswered tells whoever asked the question that someone answered,
// unless they answered it themselves.
func QuestionAnswered(ctx context.Context, ex Execer, commentID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT cp.user_id, ?,
		       IF(i.user_id = cm.user_id, 'ผู้สอนตอบคำถามของคุณแล้ว', 'มีคำตอบใหม่ในคำถามของคุณ'),
		       LEFT(CONCAT(c.title, ': ', COALESCE(NULLIF(cp.title, ''), cp.content)), 500)
		FROM comments cm JOIN community_posts cp ON cp.id = cm.post_id
		JOIN courses c ON c.id = cp.course_tag_id JOIN instructors i ON i.id = c.instructor_id
		WHERE cm.id = ? AND cp.user_id <> cm.user_id`, TypeAnswer, commentID)
}

// ReportFiled tells active admins that content was reported.
func ReportFiled(ctx context.Context, ex Execer, reportID int64) error {
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT u.id, ?, 'มีรายงานเนื้อหาใหม่', LEFT(CONCAT('เหตุผล: ', rp.reason), 500)
		FROM users u JOIN roles r ON r.id = u.role_id JOIN reports rp ON rp.id = ?
		WHERE r.code IN ('ADMIN', 'SUPER_ADMIN') AND u.status = 'active' AND u.id <> rp.reporter_id`, TypeCourseSubmitted, reportID)
}

// ReportsResolved thanks everyone whose open report on a target was just
// closed. Call it before the reports' status is changed.
func ReportsResolved(ctx context.Context, ex Execer, reportIDs []int64, removed bool) error {
	if len(reportIDs) == 0 {
		return nil
	}
	body := "'เราตรวจสอบแล้วและไม่พบสิ่งที่ผิดกฎของแพลตฟอร์ม'"
	if removed {
		body = "'เราตรวจสอบแล้วและนำเนื้อหานั้นออกแล้ว'"
	}
	args := []any{TypeReportResolved}
	marks := make([]byte, 0, len(reportIDs)*2)
	for i, id := range reportIDs {
		if i > 0 {
			marks = append(marks, ',')
		}
		marks = append(marks, '?')
		args = append(args, id)
	}
	return run(ctx, ex, `INSERT INTO notifications (user_id, type, title, body)
		SELECT DISTINCT rp.reporter_id, ?, 'ขอบคุณที่ช่วยรายงาน', `+body+`
		FROM reports rp WHERE rp.id IN (`+string(marks)+`)`, args...)
}
