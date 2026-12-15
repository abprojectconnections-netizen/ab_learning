package instructor

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/media"
	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

const flowSecret = "instructor-flow-secret"

type flow struct {
	t    *testing.T
	mux  *http.ServeMux
	mock sqlmock.Sqlmock
}

func newFlow(t *testing.T) *flow {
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
	mux := http.NewServeMux()
	Register(mux, middleware.Guard{Secret: flowSecret}, NewService(NewRepository(db)), Uploader{Dir: t.TempDir()})
	return &flow{t: t, mux: mux, mock: mock}
}

func (f *flow) call(method, path, body string) *httptest.ResponseRecorder {
	return f.callAs(middleware.RoleInstructor, method, path, body)
}

func (f *flow) callAs(role, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	tok, err := security.IssueToken(flowSecret, 5, role, "access", time.Hour)
	if err != nil {
		f.t.Fatal(err)
	}
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

// instructor expects the approved-instructor lookup for user 5 -> instructor 50.
func (f *flow) instructor() {
	f.mock.ExpectQuery(`SELECT id FROM instructors`).WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(50)))
}

func (f *flow) meta(query string, owner int64, status string) {
	f.mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"id", "instructor_id", "status"}).AddRow(int64(10), owner, status))
}

var courseColumns = []string{"id", "title", "slug", "description", "thumb", "price", "discount", "level", "language",
	"status", "rejected", "category_id", "category", "students", "rating", "lessons", "duration", "created", "updated"}

func courseRow(status, description string) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows(courseColumns).AddRow(int64(10), "Go Basics", "go-basics-abc123", description, "", 990.0, 790.0,
		"beginner", "th", status, "", int64(1), "programming", 0, 0.0, 2, 30, now, now)
}

func (f *flow) getCourse(status, description string) {
	f.mock.ExpectQuery(`FROM courses c JOIN categories cat ON cat.id = c.category_id\s+WHERE c.id = \?`).
		WithArgs(int64(10), int64(50)).WillReturnRows(courseRow(status, description))
	f.mock.ExpectQuery(`FROM course_sections s LEFT JOIN lessons l`).WithArgs(int64(10)).
		WillReturnRows(sqlmock.NewRows([]string{"sid", "cid", "stitle", "ssort", "lid", "ltitle", "ltype", "lurl", "dur", "prev", "lsort"}).
			AddRow(1, 10, "Intro", 1, 100, "Welcome", "video", "/uploads/videos/a.mp4", 60, true, 1).
			AddRow(1, 10, "Intro", 1, 101, "Notes", "article", "", 0, false, 2).
			AddRow(2, 10, "Empty", 2, nil, nil, nil, nil, nil, nil, nil))
}

func expectCode(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, code, rec.Body.String())
	}
}

func TestInstructorRoutesRequireInstructorRole(t *testing.T) {
	f := newFlow(t)
	expectCode(t, f.callAs(middleware.RoleLearner, http.MethodGet, "/api/v1/instructor/courses", ""), http.StatusForbidden)
}

func TestPendingInstructorIsForbidden(t *testing.T) {
	f := newFlow(t)
	f.mock.ExpectQuery(`SELECT id FROM instructors`).WillReturnError(sql.ErrNoRows)
	rec := f.call(http.MethodGet, "/api/v1/instructor/dashboard", "")
	expectCode(t, rec, http.StatusForbidden)
	if !strings.Contains(rec.Body.String(), "awaiting admin approval") {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestInstructorDashboard(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	now = func() time.Time { return time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC) } // 1 Dec 01:00 in Thailand
	t.Cleanup(func() { now = time.Now })
	f.mock.ExpectQuery(`SELECT COALESCE\(SUM\(oi.price\),0\), COALESCE\(SUM\(IF\(o.created_at >= \?`).
		WithArgs(time.Date(2026, 11, 30, 17, 0, 0, 0, time.UTC), int64(50)).
		WillReturnRows(sqlmock.NewRows([]string{"s", "m"}).AddRow(4200.0, 790.0))
	f.mock.ExpectQuery(`FROM courses WHERE instructor_id = \?`).WithArgs(int64(50)).
		WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d"}).AddRow(3, 2, 40, 4.5))
	f.mock.ExpectQuery(`AVG\(e.progress_pct\)`).WithArgs(int64(50)).
		WillReturnRows(sqlmock.NewRows([]string{"a"}).AddRow(37.5))
	f.mock.ExpectQuery(`ORDER BY student_count DESC LIMIT 3`).WithArgs(int64(50)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "s", "r"}).AddRow(10, "Go Basics", 30, 4.6))
	rec := f.call(http.MethodGet, "/api/v1/instructor/dashboard", "")
	expectCode(t, rec, http.StatusOK)
	var d Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.RevenueTotal != 4200 || d.RevenueMonth != 790 || d.CoursesPublished != 2 || d.CompletionAvgPct != 37.5 || len(d.TopCourses) != 1 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
}

func TestInstructorDashboardDatabaseError(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.mock.ExpectQuery(`FROM order_items`).WillReturnError(errors.New("down"))
	expectCode(t, f.call(http.MethodGet, "/api/v1/instructor/dashboard", ""), http.StatusInternalServerError)
}

func TestInstructorRevenueHistory(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.mock.ExpectQuery(`FROM creator_payouts WHERE instructor_id = \?`).WithArgs(int64(50)).
		WillReturnRows(sqlmock.NewRows([]string{"g", "f", "n", "p", "o"}).AddRow(1000.0, 200.0, 800.0, 300.0, 500.0))
	f.mock.ExpectQuery(`ORDER BY period_start DESC`).WithArgs(int64(50)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "s", "e", "g", "f", "n", "st", "paid"}).
			AddRow(1, "2026-10-01", "2026-10-31", 600.0, 120.0, 480.0, "paid", time.Now()).
			AddRow(2, "2026-11-01", "2026-11-30", 400.0, 80.0, 320.0, "pending", nil))
	rec := f.call(http.MethodGet, "/api/v1/instructor/revenue", "")
	expectCode(t, rec, http.StatusOK)
	var rev Revenue
	if err := json.Unmarshal(rec.Body.Bytes(), &rev); err != nil {
		t.Fatal(err)
	}
	if rev.Net != 800 || len(rev.Payouts) != 2 || rev.Payouts[0].PaidAt == nil || rev.Payouts[1].PaidAt != nil {
		t.Fatalf("unexpected revenue: %+v", rev)
	}
}

func TestInstructorSalesHidesBuyerLastName(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.mock.ExpectQuery(`FROM order_items oi`).WithArgs(int64(50), 5).
		WillReturnRows(sqlmock.NewRows([]string{"id", "d", "cid", "t", "f", "l", "a", "s"}).
			AddRow(1, "2026-11-30T10:00:00Z", 10, "Go Basics", "Somchai", "Jaidee", 790.0, "paid"))
	rec := f.call(http.MethodGet, "/api/v1/instructor/sales?limit=5", "")
	expectCode(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), "Somchai J.") || strings.Contains(rec.Body.String(), "Jaidee") {
		t.Errorf("buyer name not masked: %s", rec.Body.String())
	}
}

func TestPayoutRequestBadJSON(t *testing.T) {
	f := newFlow(t)
	expectCode(t, f.call(http.MethodPost, "/api/v1/instructor/payouts", "{"), http.StatusBadRequest)
}

func TestListCoursesByStatus(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.mock.ExpectQuery(`WHERE c.instructor_id = \? AND c.status = \?`).WithArgs(int64(50), "draft").
		WillReturnRows(courseRow("draft", "desc"))
	rec := f.call(http.MethodGet, "/api/v1/instructor/courses?status=draft", "")
	expectCode(t, rec, http.StatusOK)
	var out []Course
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].DiscountPrice == nil || *out[0].DiscountPrice != 790 {
		t.Fatalf("unexpected courses: %+v", out)
	}
}

func TestGetCourseWithCurriculum(t *testing.T) {
	media.Configure(media.NewSigner("test", time.Hour))
	t.Cleanup(func() { media.Configure(nil) })
	f := newFlow(t)
	f.instructor()
	f.getCourse("draft", "desc")
	rec := f.call(http.MethodGet, "/api/v1/instructor/courses/10", "")
	expectCode(t, rec, http.StatusOK)
	var c Course
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Sections) != 2 || len(c.Sections[0].Lessons) != 2 || len(c.Sections[1].Lessons) != 0 {
		t.Fatalf("unexpected sections: %+v", c.Sections)
	}
	if v := c.Sections[0].Lessons[0].VideoURL; !strings.Contains(v, "sig=") {
		t.Errorf("owner's video URL should be signed, got %q", v)
	}
}

func TestGetCourseNotOwnedIs404(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.mock.ExpectQuery(`FROM courses c JOIN categories`).WillReturnError(sql.ErrNoRows)
	expectCode(t, f.call(http.MethodGet, "/api/v1/instructor/courses/10", ""), http.StatusNotFound)
}

func TestCourseRoutesRejectBadIDs(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/instructor/courses/x"},
		{http.MethodPut, "/api/v1/instructor/courses/x"},
		{http.MethodDelete, "/api/v1/instructor/courses/x"},
		{http.MethodPost, "/api/v1/instructor/courses/x/submit"},
		{http.MethodPut, "/api/v1/course-sections/x"},
		{http.MethodDelete, "/api/v1/course-sections/x"},
		{http.MethodPut, "/api/v1/lessons/x"},
		{http.MethodDelete, "/api/v1/lessons/x"},
	} {
		f := newFlow(t)
		expectCode(t, f.call(tc.method, tc.path, `{}`), http.StatusBadRequest)
	}
}

func TestCourseWritesRejectBadJSON(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/instructor/courses"},
		{http.MethodPut, "/api/v1/instructor/courses/10"},
		{http.MethodPost, "/api/v1/course-sections"},
		{http.MethodPut, "/api/v1/course-sections/1"},
		{http.MethodPost, "/api/v1/lessons"},
		{http.MethodPut, "/api/v1/lessons/1"},
	} {
		f := newFlow(t)
		expectCode(t, f.call(tc.method, tc.path, `{`), http.StatusBadRequest)
	}
}

func TestCreateCourse(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.mock.ExpectExec(`INSERT INTO courses`).
		WithArgs(int64(50), int64(1), "Go Basics", sqlmock.AnyArg(), "desc", "beginner", "th", nil, 990.0, 790.0).
		WillReturnResult(sqlmock.NewResult(10, 1))
	f.getCourse("draft", "desc")
	rec := f.call(http.MethodPost, "/api/v1/instructor/courses",
		`{"title":" Go Basics ","description":"desc","category_id":1,"price":990,"discount_price":790}`)
	expectCode(t, rec, http.StatusCreated)
}

func TestCreateCourseUnknownCategoryIs422(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.mock.ExpectExec(`INSERT INTO courses`).WillReturnError(errors.New("Error 1452: Cannot add or update a child row"))
	expectCode(t, f.call(http.MethodPost, "/api/v1/instructor/courses", `{"title":"Go Basics","category_id":999}`), http.StatusUnprocessableEntity)
}

func TestCreateCourseValidationSkipsDatabase(t *testing.T) {
	f := newFlow(t)
	expectCode(t, f.call(http.MethodPost, "/api/v1/instructor/courses", `{"title":"Go"}`), http.StatusUnprocessableEntity)
}

func TestUpdateCourse(t *testing.T) {
	t.Run("draft course updates", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "draft")
		f.mock.ExpectExec(`UPDATE courses SET category_id`).WillReturnResult(sqlmock.NewResult(0, 1))
		f.getCourse("draft", "desc")
		expectCode(t, f.call(http.MethodPut, "/api/v1/instructor/courses/10", `{"title":"Go Basics","category_id":1,"thumbnail_url":"/uploads/images/a.png"}`), http.StatusOK)
	})
	t.Run("published course is locked", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "published")
		expectCode(t, f.call(http.MethodPut, "/api/v1/instructor/courses/10", `{"title":"Go Basics","category_id":1}`), http.StatusConflict)
	})
	t.Run("someone else's course is forbidden", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 51, "draft")
		expectCode(t, f.call(http.MethodPut, "/api/v1/instructor/courses/10", `{"title":"Go Basics","category_id":1}`), http.StatusForbidden)
	})
	t.Run("unknown category is 422", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "rejected")
		f.mock.ExpectExec(`UPDATE courses SET category_id`).WillReturnError(errors.New("Error 1452"))
		expectCode(t, f.call(http.MethodPut, "/api/v1/instructor/courses/10", `{"title":"Go Basics","category_id":9}`), http.StatusUnprocessableEntity)
	})
}

func TestDeleteDraftCourseHTTP(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "draft")
	f.mock.ExpectExec(`DELETE FROM courses WHERE id = \?`).WithArgs(int64(10)).WillReturnResult(sqlmock.NewResult(0, 1))
	expectCode(t, f.call(http.MethodDelete, "/api/v1/instructor/courses/10", ""), http.StatusNoContent)
}

func TestSubmitCourse(t *testing.T) {
	t.Run("ready course goes to review", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "draft")
		f.getCourse("draft", "A real description")
		f.mock.ExpectQuery(`SELECT COUNT\(\*\), COALESCE\(SUM\(l.type='video'`).WithArgs(int64(10)).
			WillReturnRows(sqlmock.NewRows([]string{"n", "m"}).AddRow(2, 0))
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`UPDATE courses SET status = 'pending_review', rejected_reason = NULL`).WithArgs(int64(10)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO notifications .*r.code IN \('ADMIN', 'SUPER_ADMIN'\)`).WithArgs("admin_task", int64(10)).
			WillReturnResult(sqlmock.NewResult(1, 2))
		f.mock.ExpectCommit()
		f.getCourse("pending_review", "A real description")
		rec := f.call(http.MethodPost, "/api/v1/instructor/courses/10/submit", "")
		expectCode(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), `"status":"pending_review"`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("needs a description", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "draft")
		f.getCourse("draft", "  ")
		expectCode(t, f.call(http.MethodPost, "/api/v1/instructor/courses/10/submit", ""), http.StatusUnprocessableEntity)
	})
	for name, counts := range map[string][2]int{"needs lessons": {0, 0}, "needs videos": {3, 1}} {
		counts := counts
		t.Run(name, func(t *testing.T) {
			f := newFlow(t)
			f.instructor()
			f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "rejected")
			f.getCourse("rejected", "desc")
			f.mock.ExpectQuery(`SELECT COUNT\(\*\), COALESCE`).WillReturnRows(sqlmock.NewRows([]string{"n", "m"}).AddRow(counts[0], counts[1]))
			expectCode(t, f.call(http.MethodPost, "/api/v1/instructor/courses/10/submit", ""), http.StatusUnprocessableEntity)
		})
	}
	t.Run("already in review is locked", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "pending_review")
		expectCode(t, f.call(http.MethodPost, "/api/v1/instructor/courses/10/submit", ""), http.StatusConflict)
	})
}

func TestSectionLifecycle(t *testing.T) {
	t.Run("create appends at the end", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`SELECT id, instructor_id, status FROM courses`, 50, "draft")
		f.mock.ExpectQuery(`SELECT COALESCE\(MAX\(sort_order\),0\)\+1 FROM course_sections`).WithArgs(int64(10)).
			WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(3))
		f.mock.ExpectExec(`INSERT INTO course_sections`).WithArgs(int64(10), "Advanced", 3).WillReturnResult(sqlmock.NewResult(7, 1))
		rec := f.call(http.MethodPost, "/api/v1/course-sections", `{"course_id":10,"title":" Advanced "}`)
		expectCode(t, rec, http.StatusCreated)
		if !strings.Contains(rec.Body.String(), `"sort_order":3`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("update with sort order", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`FROM course_sections s JOIN courses c`, 50, "draft")
		f.mock.ExpectExec(`UPDATE course_sections SET title=\?, sort_order=\?`).WithArgs("Renamed", 2, int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		expectCode(t, f.call(http.MethodPut, "/api/v1/course-sections/7", `{"title":"Renamed","sort_order":2}`), http.StatusNoContent)
	})
	t.Run("update title only", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`FROM course_sections s JOIN courses c`, 50, "draft")
		f.mock.ExpectExec(`UPDATE course_sections SET title=\? WHERE id=\?`).WithArgs("Renamed", int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		expectCode(t, f.call(http.MethodPut, "/api/v1/course-sections/7", `{"title":"Renamed"}`), http.StatusNoContent)
	})
	t.Run("delete recomputes duration", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`FROM course_sections s JOIN courses c`, 50, "draft")
		f.mock.ExpectExec(`DELETE FROM course_sections`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`UPDATE courses SET duration_minutes`).WithArgs(int64(10)).WillReturnResult(sqlmock.NewResult(0, 1))
		expectCode(t, f.call(http.MethodDelete, "/api/v1/course-sections/7", ""), http.StatusNoContent)
	})
	t.Run("unknown section is 404", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.mock.ExpectQuery(`FROM course_sections s JOIN courses c`).WillReturnError(sql.ErrNoRows)
		expectCode(t, f.call(http.MethodDelete, "/api/v1/course-sections/7", ""), http.StatusNotFound)
	})
}

func TestLessonLifecycle(t *testing.T) {
	t.Run("create video lesson", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`FROM course_sections s JOIN courses c`, 50, "draft")
		f.mock.ExpectQuery(`SELECT COALESCE\(MAX\(sort_order\),0\)\+1 FROM lessons`).WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
		f.mock.ExpectExec(`INSERT INTO lessons`).
			WithArgs(int64(7), "Welcome", "video", "/uploads/videos/a.mp4", 120, true, 1).
			WillReturnResult(sqlmock.NewResult(100, 1))
		f.mock.ExpectExec(`UPDATE courses SET duration_minutes`).WillReturnResult(sqlmock.NewResult(0, 1))
		rec := f.call(http.MethodPost, "/api/v1/lessons",
			`{"section_id":7,"title":"Welcome","video_url":"/uploads/videos/a.mp4?exp=1&sig=abc","duration_seconds":120,"is_preview":true}`)
		expectCode(t, rec, http.StatusCreated)
	})
	t.Run("update article lesson", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`FROM lessons l JOIN course_sections s`, 50, "draft")
		f.mock.ExpectExec(`UPDATE lessons SET title=\?`).
			WithArgs("Notes", "article", nil, 0, false, 0, 0, int64(100)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`UPDATE courses SET duration_minutes`).WillReturnResult(sqlmock.NewResult(0, 1))
		expectCode(t, f.call(http.MethodPut, "/api/v1/lessons/100", `{"title":"Notes","type":"article"}`), http.StatusNoContent)
	})
	t.Run("delete lesson", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`FROM lessons l JOIN course_sections s`, 50, "rejected")
		f.mock.ExpectExec(`DELETE FROM lessons`).WithArgs(int64(100)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`UPDATE courses SET duration_minutes`).WillReturnResult(sqlmock.NewResult(0, 1))
		expectCode(t, f.call(http.MethodDelete, "/api/v1/lessons/100", ""), http.StatusNoContent)
	})
	t.Run("lesson of published course is locked", func(t *testing.T) {
		f := newFlow(t)
		f.instructor()
		f.meta(`FROM lessons l JOIN course_sections s`, 50, "published")
		expectCode(t, f.call(http.MethodDelete, "/api/v1/lessons/100", ""), http.StatusConflict)
	})
	t.Run("invalid lesson type skips database", func(t *testing.T) {
		f := newFlow(t)
		expectCode(t, f.call(http.MethodPost, "/api/v1/lessons", `{"section_id":7,"title":"X","type":"podcast"}`), http.StatusUnprocessableEntity)
	})
}

func TestUploadRequiresApprovedInstructor(t *testing.T) {
	f := newFlow(t)
	f.mock.ExpectQuery(`SELECT id FROM instructors`).WillReturnError(sql.ErrNoRows)
	expectCode(t, f.call(http.MethodPost, "/api/v1/instructor/uploads/image", ""), http.StatusForbidden)
}

func TestUploadWithoutMultipartIsRejected(t *testing.T) {
	f := newFlow(t)
	f.instructor()
	rec := f.call(http.MethodPost, "/api/v1/instructor/uploads/video", `{}`)
	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("status = %d, want a 4xx (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestQuizRoutesRejectBadID(t *testing.T) {
	f := newFlow(t)
	expectCode(t, f.call(http.MethodGet, "/api/v1/instructor/courses/x/quiz", ""), http.StatusBadRequest)
	expectCode(t, f.call(http.MethodPut, "/api/v1/instructor/courses/x/quiz", `{}`), http.StatusBadRequest)
}
