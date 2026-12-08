package corporate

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

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

const testSecret = "corp-test-secret"

type harness struct {
	t    *testing.T
	mux  *http.ServeMux
	mock sqlmock.Sqlmock
}

func newHarness(t *testing.T) *harness {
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
	Register(mux, middleware.Guard{Secret: testSecret}, NewService(NewRepository(db)))
	return &harness{t: t, mux: mux, mock: mock}
}

func (h *harness) do(method, path, role, body string) *httptest.ResponseRecorder {
	h.t.Helper()
	tok, err := security.IssueToken(testSecret, 7, role, "access", time.Hour)
	if err != nil {
		h.t.Fatal(err)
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
	h.mux.ServeHTTP(rec, req)
	return rec
}

func (h *harness) expectOrg(orgID int64) {
	h.mock.ExpectQuery(`SELECT organization_id FROM organization_users`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).AddRow(orgID))
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, code, rec.Body.String())
	}
}

func TestDashboardComputesKPIs(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectQuery(`SELECT name, training_budget FROM organizations`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"name", "training_budget"}).AddRow("Acme", 50000.0))
	h.mock.ExpectQuery(`COUNT\(DISTINCT ou.user_id\)`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e"}).AddRow(10, 4, 8, 2, 12.0))
	h.mock.ExpectQuery(`GROUP BY 1 ORDER BY 1`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"d", "n", "p"}).AddRow("Sales", 6, 55.5).AddRow("Unassigned", 4, 0.0))

	rec := h.do(http.MethodGet, "/api/v1/corporate/dashboard", middleware.RoleCorpManager, "")
	wantStatus(t, rec, http.StatusOK)
	var d Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Organization != "Acme" || len(d.KPIs) != 5 || len(d.Departments) != 2 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
	if d.KPIs[2].Value != "25%" || d.KPIs[4].Value != "฿50000" {
		t.Errorf("completion/budget KPI = %q / %q", d.KPIs[2].Value, d.KPIs[4].Value)
	}
}

func TestDashboardWithoutOrganizationIs404(t *testing.T) {
	h := newHarness(t)
	h.mock.ExpectQuery(`SELECT organization_id FROM organization_users`).WillReturnError(sql.ErrNoRows)
	wantStatus(t, h.do(http.MethodGet, "/api/v1/corporate/dashboard", middleware.RoleCorpAdmin, ""), http.StatusNotFound)
}

func TestDashboardDatabaseErrorIs500(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectQuery(`SELECT name, training_budget`).WillReturnError(errors.New("boom"))
	wantStatus(t, h.do(http.MethodGet, "/api/v1/corporate/dashboard", middleware.RoleCorpAdmin, ""), http.StatusInternalServerError)
}

func TestEmployeesFiltersAndEscapesSearch(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectQuery(`FROM organization_users ou`).
		WithArgs(int64(3), `%50\%\_x%`, `%50\%\_x%`, `%50\%\_x%`, "Sales", "active", 10, 10).
		WillReturnRows(sqlmock.NewRows([]string{"id", "uid", "name", "email", "dept", "role", "status", "enr", "done", "avg"}).
			AddRow(1, 11, "Ann Lee", "ann@example.test", "Sales", "employee", "active", 3, 1, 40.0))
	rec := h.do(http.MethodGet, "/api/v1/corporate/employees?q=50%25_x&department=Sales&status=active&limit=10&page=2", middleware.RoleCorpManager, "")
	wantStatus(t, rec, http.StatusOK)
	var out []Employee
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Email != "ann@example.test" || out[0].CoursesComplete != 1 {
		t.Fatalf("unexpected employees: %+v", out)
	}
}

func TestEmployeesRejectsUnknownStatus(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	wantStatus(t, h.do(http.MethodGet, "/api/v1/corporate/employees?status=gone", middleware.RoleCorpAdmin, ""), http.StatusUnprocessableEntity)
}

func TestAddEmployeeValidation(t *testing.T) {
	cases := map[string]string{
		"bad email":  `{"email":"nope"}`,
		"admin role": `{"email":"a@example.test","role_in_org":"admin"}`,
		"long dept":  `{"email":"a@example.test","department":"` + strings.Repeat("d", 151) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.expectOrg(3)
			wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/employees", middleware.RoleCorpAdmin, body), http.StatusUnprocessableEntity)
		})
	}
}

func TestAddEmployeeBadJSONIs400(t *testing.T) {
	h := newHarness(t)
	wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/employees", middleware.RoleCorpAdmin, `{`), http.StatusBadRequest)
}

func TestAddEmployeeSuccess(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectBegin()
	h.mock.ExpectQuery(`SELECT id FROM users WHERE email`).WithArgs("new@example.test").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(21)))
	h.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM organization_users`).WithArgs(int64(21)).
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	h.mock.ExpectExec(`INSERT INTO organization_users`).WithArgs(int64(3), int64(21), "Ops", "manager").
		WillReturnResult(sqlmock.NewResult(5, 1))
	h.mock.ExpectExec(`UPDATE organizations SET employee_count`).WithArgs(int64(3), int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	h.mock.ExpectCommit()
	h.mock.ExpectQuery(`FROM organization_users ou`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "uid", "name", "email", "dept", "role", "status", "enr", "done", "avg"}).
			AddRow(5, 21, "", "new@example.test", "Ops", "manager", "active", 0, 0, 0.0))
	rec := h.do(http.MethodPost, "/api/v1/corporate/employees", middleware.RoleCorpAdmin,
		`{"email":"  NEW@example.test ","department":" Ops ","role_in_org":"manager"}`)
	wantStatus(t, rec, http.StatusCreated)
	if !strings.Contains(rec.Body.String(), `"role_in_org":"manager"`) {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestAddEmployeeUnknownUserIs404(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectBegin()
	h.mock.ExpectQuery(`SELECT id FROM users WHERE email`).WillReturnError(sql.ErrNoRows)
	h.mock.ExpectRollback()
	wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/employees", middleware.RoleCorpAdmin, `{"email":"x@example.test"}`), http.StatusNotFound)
}

func TestAddEmployeeAlreadyInOrganizationIs409(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectBegin()
	h.mock.ExpectQuery(`SELECT id FROM users WHERE email`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(21)))
	h.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM organization_users`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	h.mock.ExpectRollback()
	wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/employees", middleware.RoleCorpAdmin, `{"email":"x@example.test"}`), http.StatusConflict)
}

func TestManagerCannotAddEmployee(t *testing.T) {
	h := newHarness(t)
	wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/employees", middleware.RoleCorpManager, `{"email":"x@example.test"}`), http.StatusForbidden)
}

func TestUpdateEmployee(t *testing.T) {
	t.Run("updates and recounts", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectExec(`UPDATE organization_users SET`).WithArgs(nil, "inactive", int64(9), int64(3)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		h.mock.ExpectExec(`UPDATE organizations SET employee_count`).WillReturnResult(sqlmock.NewResult(0, 1))
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/employees/9", middleware.RoleCorpAdmin, `{"status":"inactive"}`), http.StatusOK)
	})
	t.Run("missing row is 404", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectExec(`UPDATE organization_users SET`).WillReturnResult(sqlmock.NewResult(0, 0))
		h.mock.ExpectQuery(`SELECT 1 FROM organization_users`).WithArgs(int64(9), int64(3)).WillReturnError(sql.ErrNoRows)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/employees/9", middleware.RoleCorpAdmin, `{"department":"Ops"}`), http.StatusNotFound)
	})
	t.Run("invalid status is 422", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/employees/9", middleware.RoleCorpAdmin, `{"status":"fired"}`), http.StatusUnprocessableEntity)
	})
	t.Run("long department is 422", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/employees/9", middleware.RoleCorpAdmin,
			`{"department":"`+strings.Repeat("d", 151)+`"}`), http.StatusUnprocessableEntity)
	})
	t.Run("bad id is 400", func(t *testing.T) {
		h := newHarness(t)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/employees/abc", middleware.RoleCorpAdmin, `{}`), http.StatusBadRequest)
	})
	t.Run("bad json is 400", func(t *testing.T) {
		h := newHarness(t)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/employees/9", middleware.RoleCorpAdmin, `{`), http.StatusBadRequest)
	})
}

func TestListPathsIncludesCourses(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	now := time.Now()
	h.mock.ExpectQuery(`FROM learning_paths WHERE organization_id`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "goal", "deadline", "status", "created_at"}).
			AddRow(2, "Onboarding", "", "2027-01-31", "active", now).
			AddRow(1, "Draft", "", nil, "draft", now))
	h.mock.ExpectQuery(`FROM learning_path_courses`).WithArgs(int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title"}).AddRow(5, "Go Basics"))
	h.mock.ExpectQuery(`FROM learning_path_courses`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title"}))
	rec := h.do(http.MethodGet, "/api/v1/corporate/learning-paths", middleware.RoleCorpManager, "")
	wantStatus(t, rec, http.StatusOK)
	var out []LearningPath
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Deadline == nil || *out[0].Deadline != "2027-01-31" || len(out[0].Courses) != 1 ||
		out[1].Deadline != nil || len(out[1].Courses) != 0 {
		t.Fatalf("unexpected paths: %+v", out)
	}
}

func TestCreatePathValidation(t *testing.T) {
	cases := map[string]string{
		"empty name":       `{"name":"  ","course_ids":[1]}`,
		"long goal":        `{"name":"P","goal":"` + strings.Repeat("g", 301) + `","course_ids":[1]}`,
		"bad deadline":     `{"name":"P","deadline":"31/01/2027","course_ids":[1]}`,
		"bad status":       `{"name":"P","status":"archived","course_ids":[1]}`,
		"active no course": `{"name":"P"}`,
		"duplicate":        `{"name":"P","course_ids":[1,1]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.expectOrg(3)
			wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/learning-paths", middleware.RoleCorpAdmin, body), http.StatusUnprocessableEntity)
		})
	}
}

func TestCreatePathSuccess(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectBegin()
	h.mock.ExpectQuery(`SELECT 1 FROM courses WHERE id = \? AND status = 'published'`).WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"x"}).AddRow(1))
	h.mock.ExpectExec(`INSERT INTO learning_paths`).WillReturnResult(sqlmock.NewResult(12, 1))
	h.mock.ExpectExec(`INSERT INTO learning_path_courses`).WithArgs(int64(12), int64(5)).WillReturnResult(sqlmock.NewResult(1, 1))
	h.mock.ExpectCommit()
	rec := h.do(http.MethodPost, "/api/v1/corporate/learning-paths", middleware.RoleCorpAdmin,
		`{"name":"Onboarding","deadline":"2027-01-31","course_ids":[5]}`)
	wantStatus(t, rec, http.StatusCreated)
	if strings.TrimSpace(rec.Body.String()) != `{"id":12}` {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestCreateDraftPathWithoutCourses(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectBegin()
	h.mock.ExpectExec(`INSERT INTO learning_paths`).WillReturnResult(sqlmock.NewResult(13, 1))
	h.mock.ExpectCommit()
	wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/learning-paths", middleware.RoleCorpAdmin, `{"name":"Later","status":"draft"}`), http.StatusCreated)
}

func TestCreatePathUnpublishedCourseIs404(t *testing.T) {
	h := newHarness(t)
	h.expectOrg(3)
	h.mock.ExpectBegin()
	h.mock.ExpectQuery(`SELECT 1 FROM courses`).WillReturnError(sql.ErrNoRows)
	h.mock.ExpectRollback()
	wantStatus(t, h.do(http.MethodPost, "/api/v1/corporate/learning-paths", middleware.RoleCorpAdmin, `{"name":"P","course_ids":[99]}`), http.StatusNotFound)
}

func TestCorporateMe(t *testing.T) {
	t.Run("member", func(t *testing.T) {
		h := newHarness(t)
		h.mock.ExpectQuery(`FROM organization_users ou JOIN organizations o`).WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"oid", "name", "role", "status"}).AddRow(3, "Acme", "admin", "active"))
		rec := h.do(http.MethodGet, "/api/v1/corporate/me", middleware.RoleCorpAdmin, "")
		wantStatus(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), `"organization":"Acme"`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("not a member", func(t *testing.T) {
		h := newHarness(t)
		h.mock.ExpectQuery(`FROM organization_users ou JOIN organizations o`).WillReturnError(sql.ErrNoRows)
		wantStatus(t, h.do(http.MethodGet, "/api/v1/corporate/me", middleware.RoleCorpAdmin, ""), http.StatusNotFound)
	})
}

func TestSetPathStatusHTTP(t *testing.T) {
	t.Run("archives", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectExec(`UPDATE learning_paths SET status`).WithArgs("archived", int64(4), int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
		rec := h.do(http.MethodPut, "/api/v1/corporate/learning-paths/4", middleware.RoleCorpAdmin, `{"status":"archived"}`)
		wantStatus(t, rec, http.StatusOK)
	})
	t.Run("unchanged row still ok", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectExec(`UPDATE learning_paths SET status`).WillReturnResult(sqlmock.NewResult(0, 0))
		h.mock.ExpectQuery(`SELECT 1 FROM learning_paths`).WillReturnRows(sqlmock.NewRows([]string{"x"}).AddRow(1))
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/learning-paths/4", middleware.RoleCorpAdmin, `{"status":"active"}`), http.StatusOK)
	})
	t.Run("other org's path is 404", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectExec(`UPDATE learning_paths SET status`).WillReturnResult(sqlmock.NewResult(0, 0))
		h.mock.ExpectQuery(`SELECT 1 FROM learning_paths`).WillReturnError(sql.ErrNoRows)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/learning-paths/4", middleware.RoleCorpAdmin, `{"status":"active"}`), http.StatusNotFound)
	})
	t.Run("bad id", func(t *testing.T) {
		h := newHarness(t)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/learning-paths/x", middleware.RoleCorpAdmin, `{"status":"active"}`), http.StatusBadRequest)
	})
	t.Run("bad json", func(t *testing.T) {
		h := newHarness(t)
		wantStatus(t, h.do(http.MethodPut, "/api/v1/corporate/learning-paths/4", middleware.RoleCorpAdmin, `[`), http.StatusBadRequest)
	})
}

func TestMyLearningPaths(t *testing.T) {
	h := newHarness(t)
	h.mock.ExpectQuery(`FROM learning_paths lp`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "oid", "name", "goal", "deadline"}).AddRow(2, 3, "Onboarding", "Ship", nil))
	h.mock.ExpectQuery(`FROM learning_path_courses`).WithArgs(int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title"}).AddRow(5, "Go Basics"))
	rec := h.do(http.MethodGet, "/api/v1/me/learning-paths", middleware.RoleLearner, "")
	wantStatus(t, rec, http.StatusOK)
	var out []MyPath
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Deadline != nil || len(out[0].Courses) != 1 {
		t.Fatalf("unexpected: %+v", out)
	}
}

func TestMyLearningPathsDatabaseError(t *testing.T) {
	h := newHarness(t)
	h.mock.ExpectQuery(`FROM learning_paths lp`).WillReturnError(errors.New("down"))
	wantStatus(t, h.do(http.MethodGet, "/api/v1/me/learning-paths", middleware.RoleLearner, ""), http.StatusInternalServerError)
}

func TestEditPathHTTP(t *testing.T) {
	path := "/api/v1/corporate/learning-paths/4"
	t.Run("renames and replaces courses", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectBegin()
		h.mock.ExpectQuery(`SELECT status FROM learning_paths WHERE id = \? AND organization_id = \? FOR UPDATE`).WithArgs(int64(4), int64(3)).
			WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("active"))
		h.mock.ExpectExec(`UPDATE learning_paths SET name = \?, goal = \?, deadline = \? WHERE id = \?`).
			WithArgs("Onboarding v2", "Ship faster", "2027-01-31", int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
		h.mock.ExpectQuery(`SELECT course_id FROM learning_path_courses`).WithArgs(int64(4)).
			WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(5))
		h.mock.ExpectQuery(`SELECT 1 FROM courses WHERE id = \? AND status = 'published'`).WithArgs(int64(6)).
			WillReturnRows(sqlmock.NewRows([]string{"x"}).AddRow(1))
		h.mock.ExpectExec(`DELETE FROM learning_path_courses WHERE learning_path_id = \?`).WithArgs(int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
		h.mock.ExpectExec(`INSERT INTO learning_path_courses`).WithArgs(int64(4), int64(5)).WillReturnResult(sqlmock.NewResult(1, 1))
		h.mock.ExpectExec(`INSERT INTO learning_path_courses`).WithArgs(int64(4), int64(6)).WillReturnResult(sqlmock.NewResult(2, 1))
		h.mock.ExpectCommit()
		rec := h.do(http.MethodPut, path, middleware.RoleCorpAdmin, `{"name":" Onboarding v2 ","goal":"Ship faster","deadline":"2027-01-31","course_ids":[5,6]}`)
		wantStatus(t, rec, http.StatusOK)
	})
	t.Run("details only, then status", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectBegin()
		h.mock.ExpectQuery(`SELECT status FROM learning_paths`).WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("draft"))
		h.mock.ExpectExec(`UPDATE learning_paths SET name`).WithArgs("Path", "", nil, int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
		h.mock.ExpectCommit()
		h.expectOrg(3)
		h.mock.ExpectExec(`UPDATE learning_paths SET status`).WithArgs("archived", int64(4), int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
		wantStatus(t, h.do(http.MethodPut, path, middleware.RoleCorpAdmin, `{"name":"Path","deadline":"","status":"archived"}`), http.StatusOK)
	})
	t.Run("an active path keeps a course", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectBegin()
		h.mock.ExpectQuery(`SELECT status FROM learning_paths`).WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("active"))
		h.mock.ExpectExec(`UPDATE learning_paths SET name`).WillReturnResult(sqlmock.NewResult(0, 1))
		h.mock.ExpectRollback()
		wantStatus(t, h.do(http.MethodPut, path, middleware.RoleCorpAdmin, `{"name":"Path","course_ids":[]}`), http.StatusUnprocessableEntity)
	})
	t.Run("unpublished new course is 404", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectBegin()
		h.mock.ExpectQuery(`SELECT status FROM learning_paths`).WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("draft"))
		h.mock.ExpectExec(`UPDATE learning_paths SET name`).WillReturnResult(sqlmock.NewResult(0, 1))
		h.mock.ExpectQuery(`SELECT course_id FROM learning_path_courses`).WillReturnRows(sqlmock.NewRows([]string{"c"}))
		h.mock.ExpectQuery(`SELECT 1 FROM courses`).WillReturnError(sql.ErrNoRows)
		h.mock.ExpectRollback()
		wantStatus(t, h.do(http.MethodPut, path, middleware.RoleCorpAdmin, `{"name":"Path","course_ids":[9]}`), http.StatusNotFound)
	})
	t.Run("other organization's path is 404", func(t *testing.T) {
		h := newHarness(t)
		h.expectOrg(3)
		h.mock.ExpectBegin()
		h.mock.ExpectQuery(`SELECT status FROM learning_paths`).WillReturnError(sql.ErrNoRows)
		h.mock.ExpectRollback()
		wantStatus(t, h.do(http.MethodPut, path, middleware.RoleCorpAdmin, `{"name":"Path"}`), http.StatusNotFound)
	})
	t.Run("validation", func(t *testing.T) {
		for _, body := range []string{`{"name":" "}`, `{"name":"P","deadline":"31/01/2027"}`, `{"name":"P","course_ids":[1,1]}`,
			`{"name":"P","goal":"` + strings.Repeat("g", 301) + `"}`} {
			h := newHarness(t)
			h.expectOrg(3)
			wantStatus(t, h.do(http.MethodPut, path, middleware.RoleCorpAdmin, body), http.StatusUnprocessableEntity)
		}
	})
}
