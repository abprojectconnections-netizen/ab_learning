// Package discussion is course Q&A: enrolled learners ask questions in a
// course, the course's instructor and other learners answer.
//
// Questions are community_posts rows with course_tag_id set to the course,
// answers are comments rows. Only people taking part in the course can read
// or write: learners with an enrollment that is not dropped, the course's
// instructor, and admins.
package discussion

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/notification"
)

var (
	ErrValidation = errors.New("validation failed")
	ErrNotFound   = errors.New("not found")
	ErrForbidden  = errors.New("only learners enrolled in this course and its instructor can use its Q&A")
	ErrNotAllowed = errors.New("you can only delete your own posts")
)

// Question is a course question as the list and detail views show it.
type Question struct {
	ID          int64     `json:"id"`
	CourseID    int64     `json:"course_id"`
	CourseTitle string    `json:"course_title"`
	Title       string    `json:"title"`
	Content     string    `json:"content"`
	AuthorName  string    `json:"author_name"`
	AnswerCount int       `json:"answer_count"`
	Answered    bool      `json:"answered_by_instructor"`
	IsMine      bool      `json:"is_mine"`
	CreatedAt   time.Time `json:"created_at"`
}

// Answer is one reply to a question.
type Answer struct {
	ID           int64     `json:"id"`
	Content      string    `json:"content"`
	AuthorName   string    `json:"author_name"`
	IsInstructor bool      `json:"is_instructor"`
	IsMine       bool      `json:"is_mine"`
	CreatedAt    time.Time `json:"created_at"`
}

// Thread is a question with its answers, oldest first.
type Thread struct {
	Question Question `json:"question"`
	Answers  []Answer `json:"answers"`
}

// Page is one page of questions.
type Page struct {
	Items []Question `json:"items"`
	Total int        `json:"total"`
}

// QuestionInput is the body of a new question.
type QuestionInput struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (in *QuestionInput) Validate() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Content = strings.TrimSpace(in.Content)
	switch {
	case in.Title == "":
		return errors.Join(ErrValidation, errors.New("title is required"))
	case utf8.RuneCountInString(in.Title) > 200:
		return errors.Join(ErrValidation, errors.New("title must be at most 200 characters"))
	case in.Content == "":
		return errors.Join(ErrValidation, errors.New("content is required"))
	case utf8.RuneCountInString(in.Content) > 5000:
		return errors.Join(ErrValidation, errors.New("content must be at most 5000 characters"))
	}
	return nil
}

// AnswerInput is the body of a new answer.
type AnswerInput struct {
	Content string `json:"content"`
}

func (in *AnswerInput) Validate() error {
	in.Content = strings.TrimSpace(in.Content)
	switch {
	case in.Content == "":
		return errors.Join(ErrValidation, errors.New("content is required"))
	case utf8.RuneCountInString(in.Content) > 5000:
		return errors.Join(ErrValidation, errors.New("content must be at most 5000 characters"))
	}
	return nil
}

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func isAdmin(role string) bool {
	return role == middleware.RoleAdmin || role == middleware.RoleSuperAdmin
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// access says whether the caller may use a course's Q&A, and whether they
// are its instructor. A course that does not exist is ErrNotFound.
func access(ctx context.Context, q querier, courseID int64, p middleware.Principal) (instructor bool, err error) {
	var instructorUser int64
	var enrolled int
	err = q.QueryRowContext(ctx, `SELECT i.user_id,
		(SELECT COUNT(*) FROM enrollments e WHERE e.course_id = c.id AND e.user_id = ? AND e.status <> 'dropped')
		FROM courses c JOIN instructors i ON i.id = c.instructor_id WHERE c.id = ?`, p.UserID, courseID).
		Scan(&instructorUser, &enrolled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	instructor = instructorUser == p.UserID
	if !instructor && enrolled == 0 && !isAdmin(p.Role) {
		return false, ErrForbidden
	}
	return instructor, nil
}

const authorName = `COALESCE(NULLIF(TRIM(CONCAT(COALESCE(pr.first_name, ''), ' ', COALESCE(pr.last_name, ''))), ''), 'ผู้ใช้')`

// questionCols reads a Question; the first argument is the caller's user id.
const questionCols = `cp.id, cp.course_tag_id, c.title, COALESCE(cp.title, ''), cp.content, ` + authorName + `,
	cp.comment_count,
	EXISTS (SELECT 1 FROM comments cm WHERE cm.post_id = cp.id AND cm.user_id = i.user_id),
	cp.user_id = ?, cp.created_at
	FROM community_posts cp
	JOIN courses c ON c.id = cp.course_tag_id
	JOIN instructors i ON i.id = c.instructor_id
	LEFT JOIN profiles pr ON pr.user_id = cp.user_id`

func scanQuestion(sc interface{ Scan(...any) error }) (Question, error) {
	var q Question
	err := sc.Scan(&q.ID, &q.CourseID, &q.CourseTitle, &q.Title, &q.Content, &q.AuthorName,
		&q.AnswerCount, &q.Answered, &q.IsMine, &q.CreatedAt)
	return q, err
}

const unansweredFilter = ` AND NOT EXISTS (SELECT 1 FROM comments cm WHERE cm.post_id = cp.id AND cm.user_id = i.user_id)`

func (r *Repository) list(ctx context.Context, where string, args []any, userID int64, limit, offset int) (Page, error) {
	out := Page{Items: []Question{}}
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM community_posts cp
		JOIN courses c ON c.id = cp.course_tag_id JOIN instructors i ON i.id = c.instructor_id WHERE `+where, args...).
		Scan(&out.Total); err != nil {
		return Page{}, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+questionCols+` WHERE `+where+` ORDER BY cp.id DESC LIMIT ? OFFSET ?`,
		append(append([]any{userID}, args...), limit, offset)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return Page{}, err
		}
		out.Items = append(out.Items, q)
	}
	return out, rows.Err()
}

// List returns a course's questions, newest first. With unanswered set, only
// questions the instructor has not replied to.
func (r *Repository) List(ctx context.Context, courseID int64, p middleware.Principal, unanswered bool, limit, offset int) (Page, error) {
	if _, err := access(ctx, r.db, courseID, p); err != nil {
		return Page{}, err
	}
	where := `cp.course_tag_id = ?`
	if unanswered {
		where += unansweredFilter
	}
	return r.list(ctx, where, []any{courseID}, p.UserID, limit, offset)
}

// Inbox returns questions across all of an instructor's courses.
func (r *Repository) Inbox(ctx context.Context, userID int64, unanswered bool, limit, offset int) (Page, error) {
	where := `i.user_id = ? AND cp.user_id <> i.user_id`
	if unanswered {
		where += unansweredFilter
	}
	return r.list(ctx, where, []any{userID}, userID, limit, offset)
}

// Ask posts a question and notifies the instructor in the same transaction.
func (r *Repository) Ask(ctx context.Context, courseID int64, p middleware.Principal, in QuestionInput) (Question, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Question{}, err
	}
	defer tx.Rollback()
	if _, err := access(ctx, tx, courseID, p); err != nil {
		return Question{}, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO community_posts (user_id, title, content, course_tag_id) VALUES (?, ?, ?, ?)`,
		p.UserID, in.Title, in.Content, courseID)
	if err != nil {
		return Question{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Question{}, err
	}
	if err := notification.QuestionAsked(ctx, tx, id); err != nil {
		return Question{}, err
	}
	q, err := scanQuestion(tx.QueryRowContext(ctx, `SELECT `+questionCols+` WHERE cp.id = ?`, p.UserID, id))
	if err != nil {
		return Question{}, err
	}
	return q, tx.Commit()
}

// courseOf returns the course a question belongs to.
func courseOf(ctx context.Context, q querier, questionID int64, lock bool) (courseID, authorID int64, err error) {
	query := `SELECT course_tag_id, user_id FROM community_posts WHERE id = ? AND course_tag_id IS NOT NULL`
	if lock {
		query += ` FOR UPDATE`
	}
	err = q.QueryRowContext(ctx, query, questionID).Scan(&courseID, &authorID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, ErrNotFound
	}
	return courseID, authorID, err
}

// Get returns a question with its answers.
func (r *Repository) Get(ctx context.Context, questionID int64, p middleware.Principal) (Thread, error) {
	courseID, _, err := courseOf(ctx, r.db, questionID, false)
	if err != nil {
		return Thread{}, err
	}
	if _, err := access(ctx, r.db, courseID, p); err != nil {
		return Thread{}, err
	}
	q, err := scanQuestion(r.db.QueryRowContext(ctx, `SELECT `+questionCols+` WHERE cp.id = ?`, p.UserID, questionID))
	if err != nil {
		return Thread{}, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT cm.id, cm.content, `+authorName+`, cm.user_id = i.user_id, cm.user_id = ?, cm.created_at
		FROM comments cm
		JOIN community_posts cp ON cp.id = cm.post_id
		JOIN courses c ON c.id = cp.course_tag_id
		JOIN instructors i ON i.id = c.instructor_id
		LEFT JOIN profiles pr ON pr.user_id = cm.user_id
		WHERE cm.post_id = ? ORDER BY cm.id`, p.UserID, questionID)
	if err != nil {
		return Thread{}, err
	}
	defer rows.Close()
	t := Thread{Question: q, Answers: []Answer{}}
	for rows.Next() {
		var a Answer
		if err := rows.Scan(&a.ID, &a.Content, &a.AuthorName, &a.IsInstructor, &a.IsMine, &a.CreatedAt); err != nil {
			return Thread{}, err
		}
		t.Answers = append(t.Answers, a)
	}
	return t, rows.Err()
}

// Reply adds an answer, keeps comment_count in step and notifies the asker,
// all in one transaction.
func (r *Repository) Reply(ctx context.Context, questionID int64, p middleware.Principal, in AnswerInput) (Answer, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Answer{}, err
	}
	defer tx.Rollback()
	courseID, _, err := courseOf(ctx, tx, questionID, true)
	if err != nil {
		return Answer{}, err
	}
	instructor, err := access(ctx, tx, courseID, p)
	if err != nil {
		return Answer{}, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO comments (post_id, user_id, content) VALUES (?, ?, ?)`, questionID, p.UserID, in.Content)
	if err != nil {
		return Answer{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Answer{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE community_posts SET comment_count = comment_count + 1 WHERE id = ?`, questionID); err != nil {
		return Answer{}, err
	}
	if err := notification.QuestionAnswered(ctx, tx, id); err != nil {
		return Answer{}, err
	}
	a := Answer{ID: id, Content: in.Content, IsInstructor: instructor, IsMine: true}
	if err := tx.QueryRowContext(ctx, `SELECT `+authorName+`, cm.created_at FROM comments cm
		LEFT JOIN profiles pr ON pr.user_id = cm.user_id WHERE cm.id = ?`, id).Scan(&a.AuthorName, &a.CreatedAt); err != nil {
		return Answer{}, err
	}
	return a, tx.Commit()
}

// canDelete: authors delete their own posts, the instructor moderates their
// course, admins with discussion.moderate moderate everything. Deletions by
// anyone but the author are written to the audit log.
func canDelete(ctx context.Context, q querier, courseID, authorID int64, p middleware.Principal, adminMay bool) (moderated bool, err error) {
	if authorID == p.UserID {
		return false, nil
	}
	if isAdmin(p.Role) {
		if !adminMay {
			return false, ErrNotAllowed
		}
		return true, nil
	}
	instructor, err := access(ctx, q, courseID, p)
	if err != nil {
		return false, err
	}
	if !instructor {
		return false, ErrNotAllowed
	}
	return true, nil
}

func audit(ctx context.Context, tx *sql.Tx, actorID int64, action, target string, targetID, courseID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_logs (actor_id, action, target_type, target_id, metadata)
		VALUES (?, ?, ?, ?, JSON_OBJECT('course_id', ?))`, actorID, action, target, targetID, courseID)
	return err
}

// DeleteQuestion removes a question and its answers.
func (r *Repository) DeleteQuestion(ctx context.Context, questionID int64, p middleware.Principal, adminMay bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	courseID, authorID, err := courseOf(ctx, tx, questionID, true)
	if err != nil {
		return err
	}
	moderated, err := canDelete(ctx, tx, courseID, authorID, p, adminMay)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM community_posts WHERE id = ?`, questionID); err != nil {
		return err
	}
	if moderated {
		if err := audit(ctx, tx, p.UserID, "question.delete", "question", questionID, courseID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteAnswer removes one answer and keeps comment_count in step.
func (r *Repository) DeleteAnswer(ctx context.Context, answerID int64, p middleware.Principal, adminMay bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var questionID, courseID, authorID int64
	err = tx.QueryRowContext(ctx, `SELECT cm.post_id, cp.course_tag_id, cm.user_id FROM comments cm
		JOIN community_posts cp ON cp.id = cm.post_id
		WHERE cm.id = ? AND cp.course_tag_id IS NOT NULL FOR UPDATE`, answerID).Scan(&questionID, &courseID, &authorID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	moderated, err := canDelete(ctx, tx, courseID, authorID, p, adminMay)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, answerID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE community_posts SET comment_count = GREATEST(comment_count, 1) - 1 WHERE id = ?`, questionID); err != nil {
		return err
	}
	if moderated {
		if err := audit(ctx, tx, p.UserID, "answer.delete", "answer", answerID, courseID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Querier is satisfied by *sql.DB and *sql.Tx.
type Querier = querier

// CheckAccess returns nil when the caller may use the course's Q&A:
// ErrNotFound for a missing course, ErrForbidden for outsiders.
func CheckAccess(ctx context.Context, q Querier, courseID int64, p middleware.Principal) error {
	_, err := access(ctx, q, courseID, p)
	return err
}

// Remove deletes a question (with its answers) or a single answer as a
// moderation action, keeping comment_count in step. It does not check
// permissions or write the audit log: the caller does both.
func Remove(ctx context.Context, tx *sql.Tx, targetType string, id int64) (bool, error) {
	switch targetType {
	case "post":
		res, err := tx.ExecContext(ctx, `DELETE FROM community_posts WHERE id = ? AND course_tag_id IS NOT NULL`, id)
		if err != nil {
			return false, err
		}
		n, _ := res.RowsAffected()
		return n > 0, nil
	case "comment":
		var postID int64
		err := tx.QueryRowContext(ctx, `SELECT post_id FROM comments WHERE id = ? FOR UPDATE`, id).Scan(&postID)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, id); err != nil {
			return false, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE community_posts SET comment_count = GREATEST(comment_count, 1) - 1 WHERE id = ?`, postID)
		return err == nil, err
	}
	return false, ErrValidation
}
