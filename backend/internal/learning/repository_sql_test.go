package learning

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
)

func repoMock(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet sql expectations: %v", err)
		}
		db.Close()
	})
	return NewRepository(db), mock
}

var enrollmentRow = []string{"id", "user_id", "course_id", "progress", "status", "last", "enrolled", "completed"}

var lessonRow = []string{"id", "section_id", "course_id", "section_title", "title", "type", "video", "dur", "sort", "preview"}

func TestRepoCreateEnrollment(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectExec(`INSERT INTO enrollments`).WithArgs(int64(7), int64(1)).WillReturnResult(sqlmock.NewResult(30, 1))
	mock.ExpectQuery(`WHERE e.id = \?`).WithArgs(int64(30)).
		WillReturnRows(sqlmock.NewRows(enrollmentRow).AddRow(30, 7, 1, 0.0, "in_progress", 11, time.Now(), time.Now()))
	e, err := r.CreateEnrollment(context.Background(), 7, 1)
	if err != nil || e.ID != 30 || e.LastLessonID == nil || e.CompletedAt == nil {
		t.Fatalf("CreateEnrollment = %+v, %v", e, err)
	}
}

func TestRepoCreateEnrollmentDuplicate(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectExec(`INSERT INTO enrollments`).WillReturnError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry"})
	if _, err := r.CreateEnrollment(context.Background(), 7, 1); !errors.Is(err, ErrAlreadyEnrolled) {
		t.Fatalf("err = %v, want ErrAlreadyEnrolled", err)
	}
}

func TestRepoCreateEnrollmentOtherError(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectExec(`INSERT INTO enrollments`).WillReturnError(errors.New("down"))
	if _, err := r.CreateEnrollment(context.Background(), 7, 1); err == nil || errors.Is(err, ErrAlreadyEnrolled) {
		t.Fatalf("err = %v", err)
	}
}

func TestRepoFindEnrollmentByIDMissing(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`WHERE e.id = \?`).WillReturnError(sql.ErrNoRows)
	if _, err := r.FindEnrollmentByID(context.Background(), 9); !errors.Is(err, ErrEnrollmentNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestRepoListEnrolledCourses(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`FROM enrollments e\s+JOIN courses c`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"eid", "cid", "title", "slug", "thumb", "instructor", "level", "pct", "status", "last", "enrolled", "completed", "total", "done"}).
			AddRow(30, 1, "Go", "go", "/uploads/images/a.png", "Ann", "beginner", 50.0, "in_progress", 11, time.Now(), nil, 4, 2).
			AddRow(31, 2, "SQL", "sql", nil, "Bo", "advanced", 100.0, "completed", nil, time.Now(), time.Now(), 3, 3))
	out, err := r.ListEnrolledCourses(context.Background(), 7)
	if err != nil || len(out) != 2 {
		t.Fatalf("ListEnrolledCourses = %+v, %v", out, err)
	}
	if out[0].ThumbnailURL == nil || out[0].LastLessonID == nil || out[0].CompletedAt != nil ||
		out[1].ThumbnailURL != nil || out[1].CompletedAt == nil {
		t.Errorf("nullable columns mapped wrongly: %+v", out)
	}
}

func TestRepoListEnrolledCoursesError(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`FROM enrollments e`).WillReturnError(errors.New("down"))
	if _, err := r.ListEnrolledCourses(context.Background(), 7); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoFindCourseForEnrollment(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`SELECT id, title, price, discount_price, status`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "t", "p", "d", "s"}).AddRow(1, "Go", 990.0, 0.0, "published"))
	c, err := r.FindCourseForEnrollment(context.Background(), 1)
	if err != nil || c.DiscountPrice == nil || c.EffectivePrice() != 0 {
		t.Fatalf("course = %+v, %v (a zero discount means free)", c, err)
	}

	mock.ExpectQuery(`SELECT id, title, price, discount_price, status`).WillReturnError(sql.ErrNoRows)
	if _, err := r.FindCourseForEnrollment(context.Background(), 2); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("err = %v", err)
	}
	mock.ExpectQuery(`SELECT id, title, price, discount_price, status`).WillReturnError(errors.New("down"))
	if _, err := r.FindCourseForEnrollment(context.Background(), 3); err == nil || errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestRepoFindLesson(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`WHERE l.id = \?`).WithArgs(int64(11)).
		WillReturnRows(sqlmock.NewRows(lessonRow).AddRow(11, 1, 1, "Intro", "Welcome", "video", "/uploads/videos/a.mp4", 60, 1, true))
	l, err := r.FindLesson(context.Background(), 11)
	if err != nil || l.VideoURL == nil || !l.IsPreview {
		t.Fatalf("lesson = %+v, %v", l, err)
	}
	mock.ExpectQuery(`WHERE l.id = \?`).WillReturnError(sql.ErrNoRows)
	if _, err := r.FindLesson(context.Background(), 12); !errors.Is(err, ErrLessonNotFound) {
		t.Fatalf("err = %v", err)
	}
	mock.ExpectQuery(`WHERE l.id = \?`).WillReturnError(errors.New("down"))
	if _, err := r.FindLesson(context.Background(), 13); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoListCourseLessons(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`WHERE s.course_id = \?\s+ORDER BY s.sort_order`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows(lessonRow).
			AddRow(11, 1, 1, "Intro", "Welcome", "video", "/uploads/videos/a.mp4", 60, 1, true).
			AddRow(12, 1, 1, "Intro", "Notes", "article", nil, 0, 2, false))
	out, err := r.ListCourseLessons(context.Background(), 1)
	if err != nil || len(out) != 2 || out[1].VideoURL != nil {
		t.Fatalf("lessons = %+v, %v", out, err)
	}
	mock.ExpectQuery(`WHERE s.course_id = \?`).WillReturnError(errors.New("down"))
	if _, err := r.ListCourseLessons(context.Background(), 1); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoFindLessonProgress(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`FROM lesson_progress\s+WHERE enrollment_id = \? AND lesson_id = \?`).WithArgs(int64(30), int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"l", "s", "w", "c"}).AddRow(11, "completed", 60, time.Now()))
	p, err := r.FindLessonProgress(context.Background(), 30, 11)
	if err != nil || p.Status != "completed" || p.CompletedAt == nil {
		t.Fatalf("progress = %+v, %v", p, err)
	}
	mock.ExpectQuery(`FROM lesson_progress`).WillReturnError(sql.ErrNoRows)
	p, err = r.FindLessonProgress(context.Background(), 30, 12)
	if err != nil || p.Status != LessonNotStarted || p.LessonID != 12 {
		t.Fatalf("unopened lesson = %+v, %v", p, err)
	}
	mock.ExpectQuery(`FROM lesson_progress`).WillReturnError(errors.New("down"))
	if _, err := r.FindLessonProgress(context.Background(), 30, 13); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoSaveLessonProgress(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectExec(`INSERT INTO lesson_progress`).WithArgs(int64(30), int64(11), LessonCompleted, 60, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	if err := r.SaveLessonProgress(context.Background(), 30, 11, 60, LessonCompleted); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`INSERT INTO lesson_progress`).WithArgs(int64(30), int64(12), "in_progress", 10, nil).
		WillReturnError(errors.New("down"))
	if err := r.SaveLessonProgress(context.Background(), 30, 12, 10, "in_progress"); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoCounters(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM lessons l`).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(4))
	mock.ExpectQuery(`SELECT COUNT\(\*\)\s+FROM lesson_progress`).WithArgs(int64(30)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(3))
	if n, err := r.CountCourseLessons(context.Background(), 1); err != nil || n != 4 {
		t.Fatalf("CountCourseLessons = %d, %v", n, err)
	}
	if n, err := r.CountCompletedLessons(context.Background(), 30); err != nil || n != 3 {
		t.Fatalf("CountCompletedLessons = %d, %v", n, err)
	}
	mock.ExpectQuery(`FROM lessons l`).WillReturnError(errors.New("down"))
	mock.ExpectQuery(`FROM lesson_progress`).WillReturnError(errors.New("down"))
	if _, err := r.CountCourseLessons(context.Background(), 1); err == nil {
		t.Fatal("want error")
	}
	if _, err := r.CountCompletedLessons(context.Background(), 30); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoUpdateEnrollmentProgress(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectExec(`UPDATE enrollments`).WithArgs(75.0, "in_progress", int64(11), "in_progress", int64(30)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := r.UpdateEnrollmentProgress(context.Background(), 30, 75, "in_progress", 11); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`UPDATE enrollments`).WillReturnError(errors.New("down"))
	if err := r.UpdateEnrollmentProgress(context.Background(), 30, 100, "completed", 12); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoListCompletedLessonIDs(t *testing.T) {
	r, mock := repoMock(t)
	mock.ExpectQuery(`SELECT lesson_id FROM lesson_progress`).WithArgs(int64(30)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11).AddRow(12))
	ids, err := r.ListCompletedLessonIDs(context.Background(), 30)
	if err != nil || len(ids) != 2 {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	mock.ExpectQuery(`SELECT lesson_id FROM lesson_progress`).WillReturnError(errors.New("down"))
	if _, err := r.ListCompletedLessonIDs(context.Background(), 30); err == nil {
		t.Fatal("want error")
	}
}
