package courses

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

var catalogCols = []string{
	"id", "title", "slug", "description", "thumbnail_url", "price", "discount_price",
	"rating_avg", "rating_count", "student_count", "level", "status", "category", "instructor_id", "instructor_name",
}

func catalogMux(t *testing.T) (*http.ServeMux, sqlmock.Sqlmock) {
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
	Register(mux, NewService(NewRepository(db)))
	return mux, mock
}

func browse(mux *http.ServeMux, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func publishedCourse() *sqlmock.Rows {
	return sqlmock.NewRows(catalogCols).
		AddRow(1, "Go Backend", "go-backend", "desc", "", 990.0, 790.0, 4.8, 37, 120, "beginner", "published", "programming", 7, "Alex")
}

func TestCatalogListFiltersAndPaging(t *testing.T) {
	mux, mock := catalogMux(t)
	mock.ExpectQuery(`cat.slug = \? AND c.level = \? AND \(c.title LIKE \?`).
		WithArgs("programming", "beginner", "%go%", "%go%", 10, 10).
		WillReturnRows(publishedCourse())
	rec := browse(mux, "/api/v1/courses?category=programming&level=beginner&q=+go+&limit=10&page=2")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"discount_price":790`) || !strings.Contains(rec.Body.String(), `"rating_count":37`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	// /search is the same listing.
	mock.ExpectQuery(`WHERE c.status = 'published' ORDER BY`).WithArgs(20, 0).WillReturnRows(sqlmock.NewRows(catalogCols))
	if rec := browse(mux, "/api/v1/search"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty search: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCatalogListErrors(t *testing.T) {
	mux, mock := catalogMux(t)
	mock.ExpectQuery(`FROM courses c`).WillReturnError(errors.New("down"))
	if rec := browse(mux, "/api/v1/courses"); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
	mock.ExpectQuery(`FROM courses c`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	if rec := browse(mux, "/api/v1/courses"); rec.Code != http.StatusInternalServerError {
		t.Errorf("scan error: %d", rec.Code)
	}
}

func TestCourseDetailHTTP(t *testing.T) {
	mux, mock := catalogMux(t)
	mock.ExpectQuery(`WHERE c.id = \? AND c.status = 'published'`).WithArgs(int64(1)).WillReturnRows(publishedCourse())
	if rec := browse(mux, "/api/v1/courses/1"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"display_name":"Alex"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	mock.ExpectQuery(`WHERE c.id = \?`).WillReturnRows(sqlmock.NewRows(catalogCols))
	if rec := browse(mux, "/api/v1/courses/2"); rec.Code != http.StatusNotFound {
		t.Errorf("draft/missing course: %d", rec.Code)
	}
	mock.ExpectQuery(`WHERE c.id = \?`).WillReturnError(errors.New("down"))
	if rec := browse(mux, "/api/v1/courses/3"); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
	if rec := browse(mux, "/api/v1/courses/abc"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", rec.Code)
	}
}

func TestCurriculumHTTP(t *testing.T) {
	mux, mock := catalogMux(t)
	mock.ExpectQuery(`WHERE c.id = \?`).WithArgs(int64(1)).WillReturnRows(publishedCourse())
	mock.ExpectQuery(`FROM course_sections s`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"sid", "stitle", "lid", "ltitle", "ltype", "dur", "url", "preview"}).
			AddRow(1, "Basics", 10, "Intro", "video", 60, "/uploads/videos/a.mp4", true))
	if rec := browse(mux, "/api/v1/courses/1/curriculum"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"is_preview":true`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	// Unpublished course: no curriculum is exposed.
	mock.ExpectQuery(`WHERE c.id = \?`).WillReturnRows(sqlmock.NewRows(catalogCols))
	if rec := browse(mux, "/api/v1/courses/2/curriculum"); rec.Code != http.StatusNotFound {
		t.Errorf("unpublished: %d", rec.Code)
	}
	mock.ExpectQuery(`WHERE c.id = \?`).WillReturnRows(publishedCourse())
	mock.ExpectQuery(`FROM course_sections s`).WillReturnError(errors.New("down"))
	if rec := browse(mux, "/api/v1/courses/1/curriculum"); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
	if rec := browse(mux, "/api/v1/courses/x/curriculum"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", rec.Code)
	}
}

func TestCategoriesHTTP(t *testing.T) {
	mux, mock := catalogMux(t)
	mock.ExpectQuery(`FROM categories ORDER BY id`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "th", "en", "slug"}).AddRow(1, "โปรแกรมมิ่ง", "Programming", "programming"))
	if rec := browse(mux, "/api/v1/categories"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"slug":"programming"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	mock.ExpectQuery(`FROM categories`).WillReturnError(errors.New("down"))
	if rec := browse(mux, "/api/v1/categories"); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
	mock.ExpectQuery(`FROM categories`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	if rec := browse(mux, "/api/v1/categories"); rec.Code != http.StatusInternalServerError {
		t.Errorf("scan error: %d", rec.Code)
	}
}
