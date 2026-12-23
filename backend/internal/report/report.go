// Package report lets signed-in users report a course, a course question or
// an answer, and lets admins with report.manage review the queue: dismiss a
// report, mark it reviewed, or remove the reported question or answer.
//
// Rows live in the reports table (target_type 'course', 'post' = question,
// 'comment' = answer). Closing a report closes every open report on the same
// target, notifies the reporters and is written to audit_logs.
package report

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ablearning/api/internal/discussion"
	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/notification"
)

var (
	ErrValidation = errors.New("validation failed")
	ErrNotFound   = errors.New("not found")
	ErrForbidden  = errors.New("you cannot see this content, so you cannot report it")
	ErrClosed     = errors.New("this report is already closed")
)

// Target types a user can report.
const (
	TargetCourse   = "course"
	TargetQuestion = "post"
	TargetAnswer   = "comment"
)

// Input is the body of a new report.
type Input struct {
	TargetType string `json:"target_type"`
	TargetID   int64  `json:"target_id"`
	Reason     string `json:"reason"`
}

func (in *Input) Validate() error {
	in.Reason = strings.TrimSpace(in.Reason)
	switch {
	case in.TargetType != TargetCourse && in.TargetType != TargetQuestion && in.TargetType != TargetAnswer:
		return errors.Join(ErrValidation, errors.New("target_type must be course, post or comment"))
	case in.TargetID <= 0:
		return errors.Join(ErrValidation, errors.New("target_id is required"))
	case utf8.RuneCountInString(in.Reason) < 3:
		return errors.Join(ErrValidation, errors.New("reason must be at least 3 characters"))
	case utf8.RuneCountInString(in.Reason) > 500:
		return errors.Join(ErrValidation, errors.New("reason must be at most 500 characters"))
	}
	return nil
}

// Action closes a report.
type Action struct {
	// Status is "reviewed" (acted on), "dismissed" (nothing wrong) or
	// "remove" (delete the reported question or answer, then reviewed).
	Status string `json:"status"`
	Note   string `json:"note"`
}

func (a *Action) Validate() error {
	a.Note = strings.TrimSpace(a.Note)
	if a.Status != "reviewed" && a.Status != "dismissed" && a.Status != "remove" {
		return errors.Join(ErrValidation, errors.New("status must be reviewed, dismissed or remove"))
	}
	if utf8.RuneCountInString(a.Note) > 500 {
		return errors.Join(ErrValidation, errors.New("note must be at most 500 characters"))
	}
	return nil
}

// Report is one row of the admin queue.
type Report struct {
	ID            int64      `json:"id"`
	TargetType    string     `json:"target_type"`
	TargetID      int64      `json:"target_id"`
	TargetTitle   string     `json:"target_title"`
	TargetExists  bool       `json:"target_exists"`
	CourseID      int64      `json:"course_id"`
	QuestionID    int64      `json:"question_id"`
	Reason        string     `json:"reason"`
	ReporterName  string     `json:"reporter_name"`
	ReporterEmail string     `json:"reporter_email"`
	Status        string     `json:"status"`
	ReviewNote    string     `json:"review_note"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// courseOf finds the course a target belongs to, and checks that the caller
// can see it: a published course for anyone signed in, a question or answer
// only for people in that course's Q&A.
func courseOf(ctx context.Context, tx *sql.Tx, in Input, p middleware.Principal) error {
	var courseID int64
	var query string
	switch in.TargetType {
	case TargetCourse:
		var status string
		err := tx.QueryRowContext(ctx, `SELECT status FROM courses WHERE id = ?`, in.TargetID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && status != "published") {
			return ErrNotFound
		}
		return err
	case TargetQuestion:
		query = `SELECT course_tag_id FROM community_posts WHERE id = ? AND course_tag_id IS NOT NULL`
	default:
		query = `SELECT cp.course_tag_id FROM comments cm JOIN community_posts cp ON cp.id = cm.post_id
			WHERE cm.id = ? AND cp.course_tag_id IS NOT NULL`
	}
	err := tx.QueryRowContext(ctx, query, in.TargetID).Scan(&courseID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	switch err := discussion.CheckAccess(ctx, tx, courseID, p); {
	case errors.Is(err, discussion.ErrForbidden):
		return ErrForbidden
	case errors.Is(err, discussion.ErrNotFound):
		return ErrNotFound
	default:
		return err
	}
}

// File records a report and notifies the admins. Reporting the same target
// again while the first report is open returns the existing one.
func (r *Repository) File(ctx context.Context, p middleware.Principal, in Input) (id int64, created bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	if err := courseOf(ctx, tx, in, p); err != nil {
		return 0, false, err
	}
	err = tx.QueryRowContext(ctx, `SELECT id FROM reports WHERE reporter_id = ? AND target_type = ? AND target_id = ? AND status = 'open' LIMIT 1`,
		p.UserID, in.TargetType, in.TargetID).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO reports (reporter_id, target_type, target_id, reason) VALUES (?, ?, ?, ?)`,
		p.UserID, in.TargetType, in.TargetID, in.Reason)
	if err != nil {
		return 0, false, err
	}
	if id, err = res.LastInsertId(); err != nil {
		return 0, false, err
	}
	if err := notification.ReportFiled(ctx, tx, id); err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}

// List returns the admin queue, newest first. status "" or "all" lists every
// report; otherwise only that status.
func (r *Repository) List(ctx context.Context, status string, limit int) ([]Report, error) {
	q := `SELECT rp.id, rp.target_type, rp.target_id,
		COALESCE(CASE rp.target_type
			WHEN 'course' THEN c.title
			WHEN 'post' THEN NULLIF(qp.title, '')
			WHEN 'comment' THEN LEFT(cm.content, 200) END, ''),
		CASE rp.target_type WHEN 'course' THEN c.id IS NOT NULL WHEN 'post' THEN qp.id IS NOT NULL
			WHEN 'comment' THEN cm.id IS NOT NULL ELSE FALSE END,
		COALESCE(CASE rp.target_type WHEN 'course' THEN c.id WHEN 'post' THEN qp.course_tag_id WHEN 'comment' THEN ap.course_tag_id END, 0),
		COALESCE(CASE rp.target_type WHEN 'post' THEN qp.id WHEN 'comment' THEN cm.post_id END, 0),
		rp.reason,
		TRIM(CONCAT(COALESCE(pr.first_name, ''), ' ', COALESCE(pr.last_name, ''))), u.email,
		rp.status, COALESCE(rp.review_note, ''), rp.reviewed_at, rp.created_at
		FROM reports rp
		JOIN users u ON u.id = rp.reporter_id
		LEFT JOIN profiles pr ON pr.user_id = rp.reporter_id
		LEFT JOIN courses c ON rp.target_type = 'course' AND c.id = rp.target_id
		LEFT JOIN community_posts qp ON rp.target_type = 'post' AND qp.id = rp.target_id
		LEFT JOIN comments cm ON rp.target_type = 'comment' AND cm.id = rp.target_id
		LEFT JOIN community_posts ap ON ap.id = cm.post_id`
	args := []any{}
	if status != "" && status != "all" {
		q += ` WHERE rp.status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY rp.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		var v Report
		var reviewedAt sql.NullTime
		if err := rows.Scan(&v.ID, &v.TargetType, &v.TargetID, &v.TargetTitle, &v.TargetExists, &v.CourseID, &v.QuestionID,
			&v.Reason, &v.ReporterName, &v.ReporterEmail, &v.Status, &v.ReviewNote, &reviewedAt, &v.CreatedAt); err != nil {
			return nil, err
		}
		if reviewedAt.Valid {
			v.ReviewedAt = &reviewedAt.Time
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Resolve closes a report and every other open report on the same target.
// With "remove" it first deletes the reported question or answer. It returns
// how many reports were closed.
func (r *Repository) Resolve(ctx context.Context, reportID, adminID int64, a Action) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var targetType, status string
	var targetID int64
	err = tx.QueryRowContext(ctx, `SELECT target_type, target_id, status FROM reports WHERE id = ? FOR UPDATE`, reportID).
		Scan(&targetType, &targetID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if status != "open" {
		return 0, ErrClosed
	}
	final, action := a.Status, "report."+a.Status
	if a.Status == "remove" {
		if targetType != TargetQuestion && targetType != TargetAnswer {
			return 0, errors.Join(ErrValidation, errors.New("only questions and answers can be removed here; reject a course from course review"))
		}
		if _, err := discussion.Remove(ctx, tx, targetType, targetID); err != nil {
			return 0, err
		}
		final, action = "reviewed", "report.remove"
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM reports WHERE target_type = ? AND target_id = ? AND status = 'open' FOR UPDATE`,
		targetType, targetID)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := notification.ReportsResolved(ctx, tx, ids, a.Status == "remove"); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reports SET status = ?, reviewed_by = ?, reviewed_at = NOW(), review_note = NULLIF(?, '')
		WHERE target_type = ? AND target_id = ? AND status = 'open'`, final, adminID, a.Note, targetType, targetID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_logs (actor_id, action, target_type, target_id, metadata)
		VALUES (?, ?, ?, ?, JSON_OBJECT('report_id', ?, 'reports_closed', ?, 'note', ?))`,
		adminID, action, targetType, targetID, reportID, len(ids), a.Note); err != nil {
		return 0, err
	}
	return len(ids), tx.Commit()
}
