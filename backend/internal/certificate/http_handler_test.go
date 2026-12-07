package certificate

import (
	"bytes"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/platform"
)

type certVerifier struct{}

func (certVerifier) Verify(token string) (int64, string, error) {
	if token == "learner" {
		return 7, "LEARNER", nil
	}
	return 0, "", errors.New("bad token")
}

func certMux(t *testing.T) (*http.ServeMux, sqlmock.Sqlmock) {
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
	NewHTTPHandler(NewSQLRepository(db)).RegisterRoutes(mux, platform.RequireAuth(certVerifier{}))
	return mux, mock
}

func certGet(mux *http.ServeMux, path string, signedIn bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if signedIn {
		req.Header.Set("Authorization", "Bearer learner")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

var recordCols = []string{"id", "course_id", "code", "title", "issued"}

func TestListCertificatesHTTP(t *testing.T) {
	mux, mock := certMux(t)
	issued := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`WHERE e.user_id = \?\s+ORDER BY c.issued_at DESC`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows(recordCols).AddRow(3, 10, "ABL-AAAA-1111", "Go Basics", issued).AddRow(4, 11, "ABL-BBBB-2222", "SQL", nil))
	rec := certGet(mux, "/api/v1/certificates", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"pdf_url":"/api/v1/certificates/3/download"`) || !strings.Contains(body, `"issued_at":"2026-11-30T10:00:00Z"`) {
		t.Errorf("body = %s", body)
	}
}

func TestListCertificatesErrors(t *testing.T) {
	mux, mock := certMux(t)
	if rec := certGet(mux, "/api/v1/certificates", false); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
	mock.ExpectQuery(`FROM certificates c`).WillReturnError(errors.New("down"))
	if rec := certGet(mux, "/api/v1/certificates", true); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
	mock.ExpectQuery(`FROM certificates c`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	if rec := certGet(mux, "/api/v1/certificates", true); rec.Code != http.StatusInternalServerError {
		t.Errorf("scan error: %d", rec.Code)
	}
}

func TestDownloadCertificatePDF(t *testing.T) {
	mux, mock := certMux(t)
	mock.ExpectQuery(`WHERE e.user_id = \? AND c.id = \?`).WithArgs(int64(7), int64(3)).
		WillReturnRows(sqlmock.NewRows(recordCols).AddRow(3, 10, "ABL-AAAA-1111", "การเขียนโปรแกรม Go", time.Now()))
	rec := certGet(mux, "/api/v1/certificates/3/download", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("not a PDF: %q %q", rec.Header().Get("Content-Type"), rec.Body.Bytes()[:8])
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "certificate-3.pdf") {
		t.Errorf("disposition = %q", rec.Header().Get("Content-Disposition"))
	}
}

func TestDownloadCertificateErrors(t *testing.T) {
	mux, mock := certMux(t)
	if rec := certGet(mux, "/api/v1/certificates/3/download", false); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
	for _, id := range []string{"x", "0", "-4"} {
		if rec := certGet(mux, "/api/v1/certificates/"+id+"/download", true); rec.Code != http.StatusBadRequest {
			t.Errorf("id %s: %d", id, rec.Code)
		}
	}
	// Someone else's certificate looks the same as a missing one.
	mock.ExpectQuery(`WHERE e.user_id = \? AND c.id = \?`).WillReturnError(sql.ErrNoRows)
	if rec := certGet(mux, "/api/v1/certificates/9/download", true); rec.Code != http.StatusNotFound {
		t.Errorf("missing: %d", rec.Code)
	}
	mock.ExpectQuery(`WHERE e.user_id = \? AND c.id = \?`).WillReturnError(errors.New("down"))
	if rec := certGet(mux, "/api/v1/certificates/9/download", true); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
}

func TestPrintableASCII(t *testing.T) {
	if got := printableASCII("Go 101 — ไทย"); got != "Go 101 ? ???" {
		t.Errorf("printableASCII = %q", got)
	}
}

func TestVerifyEndpoint(t *testing.T) {
	mux, mock := certMux(t)
	mock.ExpectQuery(`WHERE c.certificate_code = \?`).WithArgs("ABL-AAAA-1111").
		WillReturnRows(sqlmock.NewRows([]string{"code", "cid", "title", "first", "last", "issued"}).
			AddRow("ABL-AAAA-1111", 10, "Go Basics", "Ann", "Lee", time.Now()))
	rec := certGet(mux, "/api/v1/certificate-verifications/abl-aaaa-1111", false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"learner_name":"Ann Lee"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	mock.ExpectQuery(`WHERE c.certificate_code = \?`).WillReturnError(sql.ErrNoRows)
	if rec := certGet(mux, "/api/v1/certificate-verifications/ABL-NONE-0000", false); rec.Code != http.StatusNotFound {
		t.Errorf("unknown code: %d", rec.Code)
	}
	mock.ExpectQuery(`WHERE c.certificate_code = \?`).WillReturnError(errors.New("down"))
	if rec := certGet(mux, "/api/v1/certificate-verifications/ABL-NONE-0001", false); rec.Code != http.StatusInternalServerError {
		t.Errorf("db error: %d", rec.Code)
	}
}
