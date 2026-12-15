package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ablearning/api/internal/database"
	"github.com/ablearning/api/internal/notification"
)

var (
	ErrNotFound = errors.New("not found")
	ErrState    = errors.New("invalid state for this action")
	// ErrProvider means the payment provider refused or could not be reached;
	// nothing was recorded and the refund can be retried.
	ErrProvider = errors.New("payment provider refund failed; nothing was recorded, retry later")
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Dashboard() (Dashboard, error) {
	var d Dashboard
	err := r.db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM users),
		(SELECT COUNT(*) FROM users u JOIN roles r ON r.id=u.role_id WHERE r.code='LEARNER'),
		(SELECT COUNT(*) FROM users u JOIN roles r ON r.id=u.role_id WHERE r.code='INSTRUCTOR'),
		(SELECT COUNT(*) FROM courses WHERE status='published'),
		(SELECT COUNT(*) FROM courses WHERE status='pending_review'),
		COALESCE((SELECT SUM(amount) FROM payments WHERE status='success'),0)
		  - COALESCE((SELECT SUM(amount) FROM refunds WHERE status='processed'),0),
		COALESCE((SELECT SUM(grand_total) FROM orders WHERE status IN ('paid','refunded')),0),
		(SELECT COUNT(*) FROM reports WHERE status='open')`).
		Scan(&d.UsersTotal, &d.Learners, &d.Instructors, &d.CoursesPublished, &d.CoursesPending, &d.Revenue, &d.GMV, &d.OpenReports)
	return d, err
}

// ---- moderation ----------------------------------------------------------

func (r *Repository) ModerationList(status string) ([]ModerationCourse, error) {
	q := `SELECT c.id, c.title, TRIM(CONCAT(COALESCE(p.first_name,''),' ',COALESCE(p.last_name,''))), cat.slug, c.price,
		c.status, COALESCE(c.rejected_reason,''),
		(SELECT COUNT(*) FROM lessons l JOIN course_sections s ON s.id=l.section_id WHERE s.course_id=c.id),
		(SELECT COUNT(*) FROM reports rp WHERE rp.target_type='course' AND rp.target_id=c.id AND rp.status='open'),
		c.updated_at
		FROM courses c JOIN instructors i ON i.id=c.instructor_id
		LEFT JOIN profiles p ON p.user_id=i.user_id JOIN categories cat ON cat.id=c.category_id `
	var args []any
	if status == "reported" {
		q += `WHERE EXISTS (SELECT 1 FROM reports rp WHERE rp.target_type='course' AND rp.target_id=c.id AND rp.status='open') `
	} else {
		q += `WHERE c.status = ? `
		args = append(args, status)
	}
	rows, err := r.db.Query(q+`ORDER BY c.updated_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModerationCourse{}
	for rows.Next() {
		var m ModerationCourse
		if err := rows.Scan(&m.ID, &m.Title, &m.Instructor, &m.Category, &m.Price, &m.Status, &m.RejectedReason,
			&m.LessonCount, &m.OpenReports, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Moderate transitions a pending_review course to published/rejected and
// writes the audit log atomically.
func (r *Repository) Moderate(courseID, adminID int64, approve bool, reason string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRow(`SELECT status FROM courses WHERE id = ? FOR UPDATE`, courseID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "pending_review" {
		return ErrState
	}
	action := "course.approve"
	if approve {
		_, err = tx.Exec(`UPDATE courses SET status='published', published_at=NOW(), rejected_reason=NULL WHERE id=?`, courseID)
	} else {
		action = "course.reject"
		_, err = tx.Exec(`UPDATE courses SET status='rejected', rejected_reason=? WHERE id=?`, reason, courseID)
	}
	if err != nil {
		return err
	}
	if err := audit(tx, adminID, action, "course", courseID, map[string]any{"reason": reason}); err != nil {
		return err
	}
	if err := notification.CourseModerated(context.Background(), tx, courseID, approve, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// PendingInstructors returns instructor accounts that have not been verified.
func (r *Repository) PendingInstructors() ([]PendingInstructor, error) {
	rows, err := r.db.Query(`SELECT i.id, u.id, u.email,
        COALESCE(p.first_name,''), COALESCE(p.last_name,''), u.created_at
        FROM instructors i
        JOIN users u ON u.id = i.user_id
        LEFT JOIN profiles p ON p.user_id = u.id
        WHERE i.verified_at IS NULL AND u.status = 'active'
        ORDER BY u.created_at ASC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PendingInstructor, 0)
	for rows.Next() {
		var item PendingInstructor
		if err := rows.Scan(&item.ID, &item.UserID, &item.Email,
			&item.FirstName, &item.LastName, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ApproveInstructor atomically verifies an instructor and writes an audit entry.
func (r *Repository) ApproveInstructor(instructorID, adminID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var verified sql.NullTime
	if err := tx.QueryRow(`SELECT verified_at FROM instructors WHERE id = ? FOR UPDATE`,
		instructorID).Scan(&verified); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if verified.Valid {
		return ErrState
	}
	if _, err := tx.Exec(`UPDATE instructors SET verified_at = NOW() WHERE id = ?`, instructorID); err != nil {
		return err
	}
	// A learner who applied (POST /api/v1/me/instructor-application) becomes an
	// instructor; other roles (e.g. an admin with an instructor profile) stay.
	if _, err := tx.Exec(`UPDATE users u JOIN instructors i ON i.user_id = u.id
		SET u.role_id = (SELECT id FROM roles WHERE code = 'INSTRUCTOR')
		WHERE i.id = ? AND u.role_id = (SELECT id FROM roles WHERE code = 'LEARNER')`, instructorID); err != nil {
		return err
	}
	if err := audit(tx, adminID, "instructor.verify", "instructor", instructorID,
		map[string]any{"verified": true}); err != nil {
		return err
	}
	if err := notification.InstructorApproved(context.Background(), tx, instructorID); err != nil {
		return err
	}
	return tx.Commit()
}

func audit(tx *sql.Tx, actor int64, action, targetType string, targetID int64, meta map[string]any) error {
	b, _ := json.Marshal(meta)
	_, err := tx.Exec(`INSERT INTO audit_logs (actor_id, action, target_type, target_id, metadata) VALUES (?,?,?,?,?)`,
		actor, action, targetType, targetID, string(b))
	return err
}

// ---- users ---------------------------------------------------------------

const userCols = `u.id, u.email, r.code, u.status, COALESCE(p.first_name,''), COALESCE(p.last_name,''), u.created_at, u.last_login_at`
const userFrom = ` FROM users u JOIN roles r ON r.id=u.role_id LEFT JOIN profiles p ON p.user_id=u.id `

func scanUser(sc interface{ Scan(...any) error }) (User, error) {
	var u User
	var last sql.NullTime
	err := sc.Scan(&u.ID, &u.Email, &u.Role, &u.Status, &u.FirstName, &u.LastName, &u.CreatedAt, &last)
	if last.Valid {
		t := last.Time
		u.LastLoginAt = &t
	}
	return u, err
}

func (r *Repository) ListUsers(f UserFilter) ([]User, error) {
	where := []string{"1=1"}
	var args []any
	if f.Role != "" {
		where = append(where, "r.code = ?")
		args = append(args, f.Role)
	}
	if f.Status != "" {
		where = append(where, "u.status = ?")
		args = append(args, f.Status)
	}
	if f.Query != "" {
		where = append(where, "(u.email LIKE ? OR p.first_name LIKE ? OR p.last_name LIKE ?)")
		l := database.Like(f.Query)
		args = append(args, l, l, l)
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := r.db.Query(`SELECT `+userCols+userFrom+` WHERE `+strings.Join(where, " AND ")+` ORDER BY u.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *Repository) GetUser(id int64) (UserDetail, error) {
	u, err := scanUser(r.db.QueryRow(`SELECT `+userCols+userFrom+` WHERE u.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return UserDetail{}, ErrNotFound
	}
	if err != nil {
		return UserDetail{}, err
	}
	d := UserDetail{User: u}
	err = r.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(grand_total),0),
		COALESCE((SELECT firebase_uid IS NOT NULL FROM users WHERE id = ?), 0)
		FROM orders WHERE user_id = ? AND status IN ('paid','refunded')`, id, id).
		Scan(&d.OrdersCount, &d.TotalSpent, &d.FirebaseLinked)
	return d, err
}

// UnlinkFirebase removes the link between an account and its Firebase user,
// so the next Firebase sign-in with a verified email links again (e.g. after
// the person deleted and re-created their Firebase account). The previous
// Firebase UID is kept in the audit log.
func (r *Repository) UnlinkFirebase(id, adminID int64, reason string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var uid sql.NullString
	err = tx.QueryRow(`SELECT firebase_uid FROM users WHERE id = ? FOR UPDATE`, id).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !uid.Valid {
		return fmt.Errorf("%w: the account is not linked to a Firebase user", ErrState)
	}
	if _, err := tx.Exec(`UPDATE users SET firebase_uid = NULL WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit(tx, adminID, "user.firebase_unlink", "user", id,
		map[string]any{"previous_firebase_uid": uid.String, "reason": reason}); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateUser applies role/status changes and audits them.
func (r *Repository) UpdateUser(id, adminID int64, in UserUpdate) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ? FOR UPDATE`, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	meta := map[string]any{}
	if in.Role != nil {
		res, err := tx.Exec(`UPDATE users SET role_id = (SELECT id FROM roles WHERE code = ?) WHERE id = ?`, *in.Role, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			// role code unknown -> subquery NULL violates NOT NULL and errors above; unchanged value is fine
		}
		meta["role"] = *in.Role
	}
	if in.Status != nil {
		if _, err := tx.Exec(`UPDATE users SET status = ? WHERE id = ?`, *in.Status, id); err != nil {
			return err
		}
		meta["status"] = *in.Status
	}
	if err := audit(tx, adminID, "user.update", "user", id, meta); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) RoleExists(code string) (bool, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM roles WHERE code = ? AND code <> 'GUEST'`, code).Scan(&n)
	return n > 0, err
}

func (r *Repository) Suspend(id, adminID int64, reason string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE users SET status='suspended' WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var c int
		_ = tx.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ?`, id).Scan(&c)
		if c == 0 {
			return ErrNotFound
		}
	}
	if err := audit(tx, adminID, "user.suspend", "user", id, map[string]any{"reason": reason}); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- payments ------------------------------------------------------------

func (r *Repository) ListPayments(status string) ([]Payment, error) {
	q := `SELECT p.id, o.order_code, u.email, p.amount,
		COALESCE((SELECT SUM(rf.amount) FROM refunds rf WHERE rf.payment_id=p.id AND rf.status='processed'),0),
		p.method, p.status, o.status, p.paid_at
		FROM payments p JOIN orders o ON o.id=p.order_id JOIN users u ON u.id=o.user_id `
	var args []any
	if status != "" {
		q += `WHERE p.status = ? `
		args = append(args, status)
	}
	rows, err := r.db.Query(q+`ORDER BY p.id DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Payment{}
	for rows.Next() {
		var p Payment
		var paid sql.NullTime
		if err := rows.Scan(&p.ID, &p.OrderCode, &p.UserEmail, &p.Amount, &p.RefundedAmount, &p.Method, &p.Status, &p.OrderStatus, &paid); err != nil {
			return nil, err
		}
		if paid.Valid {
			t := paid.Time
			p.PaidAt = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Refund records a processed refund. Row-locks the payment so concurrent
// requests cannot refund more than was paid. (Actual gateway money movement
// is a Phase 4 concern — this records the platform-side state.)
// Refund records a refund. With a provider refunder the money is returned
// through the provider inside the same transaction (payment row locked), so a
// failed provider call records nothing. The idempotency key depends only on the
// payment, the amount already refunded and this amount: a retry after a lost
// commit returns the provider's existing refund instead of a second one.
func (r *Repository) Refund(paymentID, adminID int64, req RefundRequest, refunder ProviderRefunder) (RefundResult, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return RefundResult{}, err
	}
	defer tx.Rollback()

	var orderID int64
	var amount float64
	var status string
	err = tx.QueryRow(`SELECT order_id, amount, status FROM payments WHERE id = ? FOR UPDATE`, paymentID).Scan(&orderID, &amount, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return RefundResult{}, ErrNotFound
	}
	if err != nil {
		return RefundResult{}, err
	}
	if status != "success" {
		return RefundResult{}, ErrState
	}
	var already float64
	if err := tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM refunds WHERE payment_id = ? AND status='processed'`, paymentID).Scan(&already); err != nil {
		return RefundResult{}, err
	}
	remaining := amount - already
	refund := remaining
	if req.Amount != nil {
		refund = *req.Amount
	}
	if refund <= 0 || refund > remaining+1e-9 {
		return RefundResult{}, ErrState
	}
	providerRefundID := ""
	if refunder != nil {
		var providerPaymentID sql.NullString
		err := tx.QueryRow(`SELECT JSON_UNQUOTE(JSON_EXTRACT(payload, '$.data.object.id')) FROM payment_events
			WHERE payment_id = ? AND provider = ? AND event_type = 'payment.succeeded' AND error IS NULL
			ORDER BY id DESC LIMIT 1`, paymentID, refunder.RefundProvider()).Scan(&providerPaymentID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && providerPaymentID.String == "") {
			return RefundResult{}, fmt.Errorf("%w: no %s payment is recorded for this payment", ErrState, refunder.RefundProvider())
		}
		if err != nil {
			return RefundResult{}, err
		}
		key := fmt.Sprintf("refund-%d-%d-%d", paymentID, toMinor(already), toMinor(refund))
		providerRefundID, err = refunder.RefundPayment(context.Background(), providerPaymentID.String, toMinor(refund), key)
		if err != nil {
			return RefundResult{}, fmt.Errorf("%w: %v", ErrProvider, err)
		}
	}
	res, err := tx.Exec(`INSERT INTO refunds (payment_id, amount, reason, status, processed_by) VALUES (?,?,?,'processed',?)`,
		paymentID, refund, req.Reason, adminID)
	if err != nil {
		return RefundResult{}, err
	}
	rid, _ := res.LastInsertId()
	total := already + refund
	orderStatus := "paid"
	if total >= amount-1e-9 {
		orderStatus = "refunded"
		if _, err := tx.Exec(`UPDATE orders SET status='refunded' WHERE id = ?`, orderID); err != nil {
			return RefundResult{}, err
		}
		// A full refund ends access to the order's courses. The enrollment is
		// kept as 'dropped' so progress and certificates are not lost and a
		// new purchase reactivates it. Partial refunds keep access.
		if _, err := tx.Exec(`UPDATE enrollments e
			JOIN orders o ON o.user_id = e.user_id
			JOIN order_items oi ON oi.order_id = o.id AND oi.course_id = e.course_id
			SET e.status = 'dropped'
			WHERE o.id = ? AND e.status <> 'dropped'`, orderID); err != nil {
			return RefundResult{}, err
		}
	}
	if err := notification.Refunded(context.Background(), tx, orderID, refund, orderStatus == "refunded"); err != nil {
		return RefundResult{}, err
	}
	if err := audit(tx, adminID, "payment.refund", "payment", paymentID, map[string]any{"amount": refund, "reason": req.Reason, "provider_refund_id": providerRefundID}); err != nil {
		return RefundResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return RefundResult{}, err
	}
	return RefundResult{RefundID: rid, PaymentID: paymentID, Amount: refund, TotalRefunded: total, OrderStatus: orderStatus, ProviderRefundID: providerRefundID}, nil
}

func toMinor(v float64) int64 {
	return int64(math.Round(v * 100))
}

// SalesToday is the number and total of successful payments today (UTC).
type SalesToday struct {
	Count int     `json:"count"`
	Total float64 `json:"total"`
}

func (r *Repository) SalesToday() (SalesToday, error) {
	var out SalesToday
	err := r.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount),0) FROM payments
		WHERE status = 'success' AND paid_at >= UTC_DATE()`).Scan(&out.Count, &out.Total)
	return out, err
}
