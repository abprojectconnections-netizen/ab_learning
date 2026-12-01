package instructor

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/ablearning/api/internal/httpx"
)

// QuizQuestionInput is one question of the course quiz as the owner edits it.
// The answer key (CorrectIndex) is only ever returned to the course owner.
type QuizQuestionInput struct {
	Question     string   `json:"question"`
	Options      []string `json:"options"`
	CorrectIndex int      `json:"correct_index"`
}

// QuizInput is the GET/PUT /instructor/courses/{id}/quiz body.
type QuizInput struct {
	ID           int64               `json:"id,omitempty"`
	LessonID     *int64              `json:"lesson_id"`
	Title        string              `json:"title"`
	PassScorePct float64             `json:"pass_score_pct"`
	Questions    []QuizQuestionInput `json:"questions"`
}

const (
	maxQuizQuestions = 50
	maxQuizOptions   = 6
)

var choiceIDs = []string{"a", "b", "c", "d", "e", "f"}

func validateQuiz(in *QuizInput) error {
	in.Title = strings.TrimSpace(in.Title)
	if l := len([]rune(in.Title)); l < 3 || l > 200 {
		return invalid("title must be 3-200 characters")
	}
	if in.PassScorePct <= 0 || in.PassScorePct > 100 {
		return invalid("pass_score_pct must be between 1 and 100")
	}
	if len(in.Questions) == 0 || len(in.Questions) > maxQuizQuestions {
		return invalid(fmt.Sprintf("a quiz needs 1-%d questions", maxQuizQuestions))
	}
	for i := range in.Questions {
		q := &in.Questions[i]
		q.Question = strings.TrimSpace(q.Question)
		if q.Question == "" || len([]rune(q.Question)) > 2000 {
			return invalid(fmt.Sprintf("question %d: text is required (max 2000 characters)", i+1))
		}
		if len(q.Options) < 2 || len(q.Options) > maxQuizOptions {
			return invalid(fmt.Sprintf("question %d: needs 2-%d options", i+1, maxQuizOptions))
		}
		for j := range q.Options {
			q.Options[j] = strings.TrimSpace(q.Options[j])
			if q.Options[j] == "" || len([]rune(q.Options[j])) > 500 {
				return invalid(fmt.Sprintf("question %d: option %d is required (max 500 characters)", i+1, j+1))
			}
		}
		if q.CorrectIndex < 0 || q.CorrectIndex >= len(q.Options) {
			return invalid(fmt.Sprintf("question %d: correct_index must point to an option", i+1))
		}
	}
	return nil
}

// CourseQuiz returns the owner's course quiz with its answer key.
func (s *Service) CourseQuiz(userID, courseID int64) (QuizInput, error) {
	id, err := s.instructorID(userID)
	if err != nil {
		return QuizInput{}, err
	}
	m, err := s.repo.CourseMeta(courseID)
	if err != nil {
		return QuizInput{}, err
	}
	if m.InstructorID != id {
		return QuizInput{}, ErrForbidden
	}
	return s.repo.CourseQuiz(courseID)
}

// SaveCourseQuiz creates or replaces the course quiz. Like lessons, it can
// only change while the course is a draft or was rejected, so learners never
// see a quiz change under them.
func (s *Service) SaveCourseQuiz(userID, courseID int64, in QuizInput) (QuizInput, error) {
	if err := validateQuiz(&in); err != nil {
		return QuizInput{}, err
	}
	id, err := s.instructorID(userID)
	if err != nil {
		return QuizInput{}, err
	}
	m, err := s.repo.CourseMeta(courseID)
	if err := s.ownedEditable(id, m, err); err != nil {
		return QuizInput{}, err
	}
	if in.LessonID != nil {
		lm, err := s.repo.CourseMetaByLesson(*in.LessonID)
		if errors.Is(err, ErrNotFound) || (err == nil && lm.ID != courseID) {
			return QuizInput{}, invalid("lesson_id must be a lesson of this course")
		}
		if err != nil {
			return QuizInput{}, err
		}
	}
	return s.repo.SaveCourseQuiz(courseID, in)
}

type storedChoice struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// CourseQuiz loads the first quiz of a course with its answer key.
func (r *Repository) CourseQuiz(courseID int64) (QuizInput, error) {
	var q QuizInput
	var lesson sql.NullInt64
	err := r.db.QueryRow(`SELECT id, lesson_id, title, pass_score_pct FROM quizzes WHERE course_id = ? ORDER BY id LIMIT 1`, courseID).
		Scan(&q.ID, &lesson, &q.Title, &q.PassScorePct)
	if errors.Is(err, sql.ErrNoRows) {
		return q, ErrNotFound
	}
	if err != nil {
		return q, err
	}
	if lesson.Valid {
		q.LessonID = &lesson.Int64
	}
	rows, err := r.db.Query(`SELECT question, choices, correct_choice FROM quiz_questions WHERE quiz_id = ? ORDER BY sort_order, id`, q.ID)
	if err != nil {
		return q, err
	}
	defer rows.Close()
	q.Questions = []QuizQuestionInput{}
	for rows.Next() {
		var text, correct string
		var raw []byte
		if err := rows.Scan(&text, &raw, &correct); err != nil {
			return q, err
		}
		var choices []storedChoice
		if err := json.Unmarshal(raw, &choices); err != nil {
			return q, fmt.Errorf("quiz %d: invalid choices JSON: %w", q.ID, err)
		}
		item := QuizQuestionInput{Question: text, CorrectIndex: -1}
		for i, c := range choices {
			item.Options = append(item.Options, c.Text)
			if c.ID == correct {
				item.CorrectIndex = i
			}
		}
		q.Questions = append(q.Questions, item)
	}
	return q, rows.Err()
}

// SaveCourseQuiz upserts the course quiz and replaces its questions in one
// transaction.
func (r *Repository) SaveCourseQuiz(courseID int64, in QuizInput) (QuizInput, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return QuizInput{}, err
	}
	defer tx.Rollback()

	var quizID int64
	err = tx.QueryRow(`SELECT id FROM quizzes WHERE course_id = ? ORDER BY id LIMIT 1 FOR UPDATE`, courseID).Scan(&quizID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.Exec(`INSERT INTO quizzes (course_id, lesson_id, title, pass_score_pct) VALUES (?,?,?,?)`,
			courseID, in.LessonID, in.Title, in.PassScorePct)
		if err != nil {
			return QuizInput{}, err
		}
		if quizID, err = res.LastInsertId(); err != nil {
			return QuizInput{}, err
		}
	case err != nil:
		return QuizInput{}, err
	default:
		if _, err := tx.Exec(`UPDATE quizzes SET lesson_id = ?, title = ?, pass_score_pct = ? WHERE id = ?`,
			in.LessonID, in.Title, in.PassScorePct, quizID); err != nil {
			return QuizInput{}, err
		}
		if _, err := tx.Exec(`DELETE FROM quiz_questions WHERE quiz_id = ?`, quizID); err != nil {
			return QuizInput{}, err
		}
	}
	for i, q := range in.Questions {
		choices := make([]storedChoice, len(q.Options))
		for j, o := range q.Options {
			choices[j] = storedChoice{ID: choiceIDs[j], Text: o}
		}
		raw, err := json.Marshal(choices)
		if err != nil {
			return QuizInput{}, err
		}
		if _, err := tx.Exec(`INSERT INTO quiz_questions (quiz_id, question, choices, correct_choice, sort_order) VALUES (?,?,?,?,?)`,
			quizID, q.Question, raw, choiceIDs[q.CorrectIndex], i+1); err != nil {
			return QuizInput{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return QuizInput{}, err
	}
	in.ID = quizID
	return in, nil
}

func (h *Handler) getQuiz(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	q, err := h.svc.CourseQuiz(uid(r), id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, q)
}

func (h *Handler) saveQuiz(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in QuizInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	q, err := h.svc.SaveCourseQuiz(uid(r), id, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, q)
}
