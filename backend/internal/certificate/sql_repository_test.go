package certificate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

type certificateCodeMatcher struct{}

func (certificateCodeMatcher) Match(value driver.Value) bool {
	code, ok := value.(string)
	return ok && regexp.MustCompile(`^AB-[A-F0-9]{32}$`).MatchString(code)
}

func TestIssueForEnrollmentRequiresCompletedEnrollment(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT status FROM enrollments WHERE id = ?")).
		WithArgs(int64(12)).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("in_progress"))

	_, err = NewSQLRepository(db).IssueForEnrollment(context.Background(), 12)
	if !errors.Is(err, ErrEnrollmentIncomplete) {
		t.Fatalf("expected incomplete enrollment error, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestIssueForEnrollmentReturnsStableIDOnDuplicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT status FROM enrollments WHERE id = ?")).
		WithArgs(int64(12)).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("completed"))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO certificates (enrollment_id, certificate_code)\n\t\tVALUES (?, ?)\n\t\tON DUPLICATE KEY UPDATE id = LAST_INSERT_ID(id)")).
		WithArgs(int64(12), certificateCodeMatcher{}).
		WillReturnResult(sqlmock.NewResult(47, 1))

	id, err := NewSQLRepository(db).IssueForEnrollment(context.Background(), 12)
	if err != nil {
		t.Fatal(err)
	}
	if id != 47 {
		t.Fatalf("expected id 47, got %d", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyByCodeJoinsLearnerName(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	issued := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	mock.ExpectQuery("WHERE c.certificate_code = \\?").WithArgs("AB-1234").
		WillReturnRows(sqlmock.NewRows([]string{"code", "course_id", "title", "first", "last", "issued"}).
			AddRow("AB-1234", int64(3), "Go basics", "Ada", nil, issued))

	v, err := NewSQLRepository(db).VerifyByCode(context.Background(), "AB-1234")
	if err != nil {
		t.Fatal(err)
	}
	if v.LearnerName != "Ada" || v.CourseID != 3 || v.IssuedAt != "2026-11-30T08:00:00Z" {
		t.Fatalf("verification: %+v", v)
	}

	mock.ExpectQuery("WHERE c.certificate_code = \\?").WithArgs("NOPE").
		WillReturnRows(sqlmock.NewRows([]string{"code", "course_id", "title", "first", "last", "issued"}))
	if _, err := NewSQLRepository(db).VerifyByCode(context.Background(), "NOPE"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unknown code: %v", err)
	}
}

func TestVerifyHandlerRejectsMalformedCodesWithoutQuery(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mux := http.NewServeMux()
	NewHTTPHandler(NewSQLRepository(db)).RegisterRoutes(mux, func(h http.Handler) http.Handler { return h })
	for _, code := range []string{"a%20b", "AB_1", strings.Repeat("A", 41), "%27%20OR%201%3D1"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/certificate-verifications/"+code, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%q: status %d, want 404", code, rec.Code)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
