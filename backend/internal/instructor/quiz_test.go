package instructor

import (
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func validQuiz() QuizInput {
	return QuizInput{Title: " Final quiz ", PassScorePct: 70, Questions: []QuizQuestionInput{
		{Question: " 1+1? ", Options: []string{" 1 ", "2"}, CorrectIndex: 1},
	}}
}

func TestValidateQuiz(t *testing.T) {
	q := validQuiz()
	if err := validateQuiz(&q); err != nil || q.Title != "Final quiz" || q.Questions[0].Options[0] != "1" {
		t.Fatalf("valid quiz: %v %+v", err, q)
	}
	for name, mut := range map[string]func(*QuizInput){
		"short title":      func(q *QuizInput) { q.Title = "ab" },
		"zero pass":        func(q *QuizInput) { q.PassScorePct = 0 },
		"pass over 100":    func(q *QuizInput) { q.PassScorePct = 101 },
		"no questions":     func(q *QuizInput) { q.Questions = nil },
		"too many":         func(q *QuizInput) { q.Questions = make([]QuizQuestionInput, 51) },
		"empty question":   func(q *QuizInput) { q.Questions[0].Question = " " },
		"one option":       func(q *QuizInput) { q.Questions[0].Options = []string{"x"} },
		"seven options":    func(q *QuizInput) { q.Questions[0].Options = strings.Split("a,b,c,d,e,f,g", ",") },
		"blank option":     func(q *QuizInput) { q.Questions[0].Options[1] = "" },
		"correct too big":  func(q *QuizInput) { q.Questions[0].CorrectIndex = 2 },
		"correct negative": func(q *QuizInput) { q.Questions[0].CorrectIndex = -1 },
	} {
		q := validQuiz()
		mut(&q)
		if err := validateQuiz(&q); !errors.Is(err, ErrValidation) {
			t.Errorf("%s: got %v, want ErrValidation", name, err)
		}
	}
}

func quizSvc(t *testing.T, owner int64, status string) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	s, mock := svcWithMock(t)
	expectInstructor(mock, 1, 7)
	expectMeta(mock, 10, owner, status)
	return s, mock
}

func TestSaveCourseQuizOwnershipAndState(t *testing.T) {
	s, _ := quizSvc(t, 99, "draft")
	if _, err := s.SaveCourseQuiz(1, 10, validQuiz()); !errors.Is(err, ErrForbidden) {
		t.Errorf("other instructor: %v", err)
	}
	s, _ = quizSvc(t, 7, "published")
	if _, err := s.SaveCourseQuiz(1, 10, validQuiz()); !errors.Is(err, ErrLocked) {
		t.Errorf("published course: %v", err)
	}
}

func TestSaveCourseQuizRejectsLessonOfAnotherCourse(t *testing.T) {
	s, mock := quizSvc(t, 7, "draft")
	mock.ExpectQuery("FROM lessons l").WithArgs(int64(55)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "instructor_id", "status"}).AddRow(int64(11), int64(7), "draft"))
	q := validQuiz()
	lesson := int64(55)
	q.LessonID = &lesson
	if _, err := s.SaveCourseQuiz(1, 10, q); !errors.Is(err, ErrValidation) {
		t.Fatalf("got %v, want ErrValidation", err)
	}
}

func TestSaveCourseQuizCreatesQuizAndQuestions(t *testing.T) {
	s, mock := quizSvc(t, 7, "draft")
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM quizzes WHERE course_id").WithArgs(int64(10)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectExec("INSERT INTO quizzes").WillReturnResult(sqlmock.NewResult(5, 1))
	mock.ExpectExec("INSERT INTO quiz_questions").
		WithArgs(int64(5), "1+1?", []byte(`[{"id":"a","text":"1"},{"id":"b","text":"2"}]`), "b", int64(1)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	out, err := s.SaveCourseQuiz(1, 10, validQuiz())
	if err != nil || out.ID != 5 {
		t.Fatalf("SaveCourseQuiz = %+v, %v", out, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSaveCourseQuizReplacesExistingQuestions(t *testing.T) {
	s, mock := quizSvc(t, 7, "rejected")
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM quizzes WHERE course_id").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(5)))
	mock.ExpectExec("UPDATE quizzes SET").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM quiz_questions WHERE quiz_id").WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec("INSERT INTO quiz_questions").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if _, err := s.SaveCourseQuiz(1, 10, validQuiz()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCourseQuizReturnsAnswerKeyToOwner(t *testing.T) {
	s, mock := quizSvc(t, 7, "published")
	mock.ExpectQuery("SELECT id, lesson_id, title, pass_score_pct FROM quizzes").WithArgs(int64(10)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "lesson_id", "title", "pass"}).AddRow(int64(5), nil, "Final", 70.0))
	mock.ExpectQuery("SELECT question, choices, correct_choice FROM quiz_questions").WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"q", "c", "k"}).AddRow("1+1?", []byte(`[{"id":"a","text":"1"},{"id":"b","text":"2"}]`), "b"))
	q, err := s.CourseQuiz(1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if q.ID != 5 || len(q.Questions) != 1 || q.Questions[0].CorrectIndex != 1 || q.Questions[0].Options[1] != "2" {
		t.Fatalf("quiz: %+v", q)
	}

	s, mock = quizSvc(t, 99, "draft")
	if _, err := s.CourseQuiz(1, 10); !errors.Is(err, ErrForbidden) {
		t.Fatalf("other instructor must not read the answer key: %v", err)
	}
	_ = mock
}
