package employer

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

const employerSecret = "employer-flow-secret"

type empFlow struct {
	t    *testing.T
	mux  *http.ServeMux
	mock sqlmock.Sqlmock
}

func newEmpFlow(t *testing.T) *empFlow {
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
	Register(mux, middleware.Guard{Secret: employerSecret}, db)
	return &empFlow{t: t, mux: mux, mock: mock}
}

// send calls the API as user 9 with role; role "" means anonymous.
func (f *empFlow) send(role, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	if role != "" {
		tok, err := security.IssueToken(employerSecret, 9, role, "access", time.Hour)
		if err != nil {
			f.t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func (f *empFlow) employer(method, path, body string) *httptest.ResponseRecorder {
	return f.send(middleware.RoleEmployer, method, path, body)
}

func (f *empFlow) linked() {
	f.mock.ExpectQuery(employerLookup).WithArgs(int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "company_name"}).AddRow(int64(3), "Acme"))
}

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, code, rec.Body.String())
	}
}

func TestEmployerRoutesNeedEmployerRole(t *testing.T) {
	f := newEmpFlow(t)
	wantCode(t, f.send(middleware.RoleLearner, http.MethodGet, "/api/v1/employer/dashboard", ""), http.StatusForbidden)
	wantCode(t, f.send("", http.MethodGet, "/api/v1/employer/dashboard", ""), http.StatusUnauthorized)
}

func TestEmployerDashboardHTTP(t *testing.T) {
	f := newEmpFlow(t)
	f.linked()
	f.mock.ExpectQuery(`FROM jobs WHERE employer_id = \? AND status = 'open'`).
		WithArgs(int64(3), int64(3), int64(3), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d"}).AddRow(2, 10, 3, 1))
	rec := f.employer(http.MethodGet, "/api/v1/employer/dashboard", "")
	wantCode(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"company_name":"Acme"`) || !strings.Contains(rec.Body.String(), `"hired_count":1`) {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestTopApplicantsHTTP(t *testing.T) {
	f := newEmpFlow(t)
	f.linked()
	f.mock.ExpectQuery(`ORDER BY ja.match_score DESC`).WithArgs(int64(3), 5).
		WillReturnRows(sqlmock.NewRows([]string{"uid", "name", "headline", "score", "job"}).
			AddRow(20, "Ann", "Go dev", 92.5, "Backend Engineer").
			AddRow(21, "Bo", "", nil, "Backend Engineer"))
	rec := f.employer(http.MethodGet, "/api/v1/employer/top-applicants", "")
	wantCode(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"match_score":92.5`) || !strings.Contains(rec.Body.String(), `"match_score":0`) {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestTopApplicantsDatabaseError(t *testing.T) {
	f := newEmpFlow(t)
	f.linked()
	f.mock.ExpectQuery(`ORDER BY ja.match_score DESC`).WillReturnError(errors.New("down"))
	wantCode(t, f.employer(http.MethodGet, "/api/v1/employer/top-applicants", ""), http.StatusInternalServerError)
}

func TestEmployerJobsHTTP(t *testing.T) {
	t.Run("lists jobs", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectQuery(`FROM jobs WHERE employer_id = \? ORDER BY created_at DESC`).WithArgs(int64(3)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "t", "d", "l", "s", "c"}).AddRow(1, "Backend Engineer", "Go", "Bangkok", "open", time.Now()))
		rec := f.employer(http.MethodGet, "/api/v1/employer/jobs", "")
		wantCode(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), "Backend Engineer") {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("unlinked account", func(t *testing.T) {
		f := newEmpFlow(t)
		f.mock.ExpectQuery(employerLookup).WillReturnError(sql.ErrNoRows)
		wantCode(t, f.employer(http.MethodGet, "/api/v1/employer/jobs", ""), http.StatusNotFound)
	})
	t.Run("database error", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectQuery(`FROM jobs WHERE employer_id`).WillReturnError(errors.New("down"))
		wantCode(t, f.employer(http.MethodGet, "/api/v1/employer/jobs", ""), http.StatusInternalServerError)
	})
}

func TestCreateJobHTTP(t *testing.T) {
	t.Run("creates an open job", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectExec(`INSERT INTO jobs`).WithArgs(int64(3), "Backend Engineer", "Build APIs", "Bangkok").
			WillReturnResult(sqlmock.NewResult(15, 1))
		f.mock.ExpectQuery(`FROM jobs WHERE id = \? AND employer_id = \?`).WithArgs(int64(15), int64(3)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "t", "d", "l", "s", "c"}).AddRow(15, "Backend Engineer", "Build APIs", "Bangkok", "open", time.Now()))
		rec := f.employer(http.MethodPost, "/api/v1/employer/jobs", `{"title":" Backend Engineer ","description":"Build APIs","location":"Bangkok"}`)
		wantCode(t, rec, http.StatusCreated)
		if !strings.Contains(rec.Body.String(), `"id":15`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("bad body", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.employer(http.MethodPost, "/api/v1/employer/jobs", `{`), http.StatusBadRequest)
	})
	t.Run("insert fails", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectExec(`INSERT INTO jobs`).WillReturnError(errors.New("down"))
		wantCode(t, f.employer(http.MethodPost, "/api/v1/employer/jobs", `{"title":"Backend Engineer"}`), http.StatusInternalServerError)
	})
}

func TestEmployerApplicationsHTTP(t *testing.T) {
	t.Run("lists applications", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectQuery(`FROM job_applications ja JOIN jobs j`).WithArgs(int64(3)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "job", "uid", "name", "email", "title", "s", "at"}).
				AddRow(4, 1, 20, "Ann Lee", "ann@example.test", "Backend Engineer", "submitted", time.Now()))
		rec := f.employer(http.MethodGet, "/api/v1/employer/applications", "")
		wantCode(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), `"job_id":1`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("unlinked", func(t *testing.T) {
		f := newEmpFlow(t)
		f.mock.ExpectQuery(employerLookup).WillReturnError(sql.ErrNoRows)
		wantCode(t, f.employer(http.MethodGet, "/api/v1/employer/applications", ""), http.StatusNotFound)
	})
}

func TestUpdateApplicationHTTP(t *testing.T) {
	t.Run("shortlists", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`UPDATE job_applications ja JOIN jobs j`).WithArgs("shortlisted", int64(4), int64(3)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO notifications .*FROM job_applications a JOIN jobs j`).
			WithArgs("application_status", "คุณผ่านการคัดเลือกเบื้องต้น", int64(4)).WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/applications/4", `{"status":"shortlisted"}`), http.StatusOK)
	})
	t.Run("unchanged status is still ok", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`UPDATE job_applications`).WillReturnResult(sqlmock.NewResult(0, 0))
		f.mock.ExpectQuery(`SELECT 1 FROM job_applications`).WithArgs(int64(4), int64(3)).WillReturnRows(sqlmock.NewRows([]string{"x"}).AddRow(1))
		f.mock.ExpectCommit() // no notification when nothing changed
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/applications/4", `{"status":"hired"}`), http.StatusOK)
	})
	t.Run("bad id", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/applications/abc", `{"status":"hired"}`), http.StatusBadRequest)
	})
	t.Run("bad body", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/applications/4", `{`), http.StatusBadRequest)
	})
	t.Run("database error", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`UPDATE job_applications`).WillReturnError(errors.New("down"))
		f.mock.ExpectRollback()
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/applications/4", `{"status":"reviewed"}`), http.StatusInternalServerError)
	})
}

func TestSetJobStatusHTTP(t *testing.T) {
	t.Run("closes own job", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectQuery(`SELECT employer_id FROM jobs WHERE id = \?`).WithArgs(int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"e"}).AddRow(int64(3)))
		f.mock.ExpectExec(`UPDATE jobs SET status = \?`).WithArgs("closed", int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"status":"closed"}`), http.StatusOK)
	})
	t.Run("bad id", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/x", `{"status":"closed"}`), http.StatusBadRequest)
	})
	t.Run("bad body", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{`), http.StatusBadRequest)
	})
}

func TestPublicJobBoard(t *testing.T) {
	f := newEmpFlow(t)
	f.mock.ExpectQuery(`WHERE j.status = 'open'`).WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"id", "t", "l", "c", "type", "remote"}).
			AddRow(1, "Backend Engineer", "Bangkok", "Acme", "full_time", true))
	rec := f.send("", http.MethodGet, "/api/v1/jobs?limit=20", "")
	wantCode(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"is_remote":true`) {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestPublicJobBoardDatabaseError(t *testing.T) {
	f := newEmpFlow(t)
	f.mock.ExpectQuery(`WHERE j.status = 'open'`).WithArgs(100).WillReturnError(errors.New("down"))
	wantCode(t, f.send("", http.MethodGet, "/api/v1/jobs?limit=9999", ""), http.StatusInternalServerError)
}

func TestMyJobApplications(t *testing.T) {
	t.Run("lists applied job ids", func(t *testing.T) {
		f := newEmpFlow(t)
		f.mock.ExpectQuery(`SELECT job_id FROM job_applications WHERE user_id = \?`).WithArgs(int64(9)).
			WillReturnRows(sqlmock.NewRows([]string{"job_id"}).AddRow(1).AddRow(4))
		rec := f.send(middleware.RoleLearner, http.MethodGet, "/api/v1/me/job-applications", "")
		wantCode(t, rec, http.StatusOK)
		if strings.TrimSpace(rec.Body.String()) != `{"job_ids":[1,4]}` {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("needs sign in", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.send("", http.MethodGet, "/api/v1/me/job-applications", ""), http.StatusUnauthorized)
	})
	t.Run("database error", func(t *testing.T) {
		f := newEmpFlow(t)
		f.mock.ExpectQuery(`SELECT job_id FROM job_applications`).WillReturnError(errors.New("down"))
		wantCode(t, f.send(middleware.RoleLearner, http.MethodGet, "/api/v1/me/job-applications", ""), http.StatusInternalServerError)
	})
}

func TestApplyHTTP(t *testing.T) {
	t.Run("applies", func(t *testing.T) {
		f := newEmpFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT status FROM jobs WHERE id = \? FOR UPDATE`).WithArgs(int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("open"))
		f.mock.ExpectExec(`INSERT IGNORE INTO portfolios`).WithArgs(int64(9)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectQuery(`SELECT id FROM portfolios WHERE user_id = \?`).WithArgs(int64(9)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(30)))
		f.mock.ExpectExec(`INSERT IGNORE INTO job_applications`).WithArgs(int64(1), int64(9), int64(30)).
			WillReturnResult(sqlmock.NewResult(44, 1))
		f.mock.ExpectExec(`INSERT INTO notifications .*มีผู้สมัครงานใหม่`).WithArgs("application", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		rec := f.send(middleware.RoleLearner, http.MethodPost, "/api/v1/jobs/1/apply", "")
		wantCode(t, rec, http.StatusCreated)
		if strings.TrimSpace(rec.Body.String()) != `{"application_id":44}` {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("bad id", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.send(middleware.RoleLearner, http.MethodPost, "/api/v1/jobs/x/apply", ""), http.StatusBadRequest)
	})
	t.Run("needs sign in", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.send("", http.MethodPost, "/api/v1/jobs/1/apply", ""), http.StatusUnauthorized)
	})
}

func TestEditJobDetailsHTTP(t *testing.T) {
	t.Run("edits own job", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectExec(`UPDATE jobs SET title = \?, description = \?, location = \?\s+WHERE id = \? AND employer_id = \?`).
			WithArgs("Senior Go Dev", "Build APIs", "Chiang Mai", int64(1), int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
		rec := f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"title":" Senior Go Dev ","location":"Chiang Mai","description":"Build APIs"}`)
		wantCode(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), `"title":"Senior Go Dev"`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("edits and closes together", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectExec(`UPDATE jobs SET title`).WillReturnResult(sqlmock.NewResult(0, 1))
		f.linked()
		f.mock.ExpectQuery(`SELECT employer_id FROM jobs WHERE id = \?`).WillReturnRows(sqlmock.NewRows([]string{"e"}).AddRow(int64(3)))
		f.mock.ExpectExec(`UPDATE jobs SET status = \?`).WithArgs("closed", int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"title":"Go Dev","status":"closed"}`), http.StatusOK)
	})
	t.Run("unchanged save of own job is ok", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectExec(`UPDATE jobs SET title`).WillReturnResult(sqlmock.NewResult(0, 0))
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM jobs WHERE id = \? AND employer_id = \?`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"title":"Go Dev"}`), http.StatusOK)
	})
	t.Run("another employer's job is 404", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectExec(`UPDATE jobs SET title`).WillReturnResult(sqlmock.NewResult(0, 0))
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM jobs`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"title":"Go Dev"}`), http.StatusNotFound)
	})
	t.Run("validation", func(t *testing.T) {
		f := newEmpFlow(t)
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"title":"Go"}`), http.StatusBadRequest)
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"title":"Go Dev","location":"`+strings.Repeat("x", 151)+`"}`), http.StatusBadRequest)
	})
	t.Run("database error", func(t *testing.T) {
		f := newEmpFlow(t)
		f.linked()
		f.mock.ExpectExec(`UPDATE jobs SET title`).WillReturnError(errors.New("down"))
		wantCode(t, f.employer(http.MethodPut, "/api/v1/employer/jobs/1", `{"title":"Go Dev"}`), http.StatusInternalServerError)
	})
}
