package admin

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

const adminSecret = "admin-flow-secret"

// The acting admin is user 1.
type adminFlow struct {
	t    *testing.T
	mux  *http.ServeMux
	mock sqlmock.Sqlmock
	svc  *Service
}

func newAdminFlow(t *testing.T) *adminFlow {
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
	svc := NewService(NewRepository(db))
	Register(mux, middleware.Guard{Secret: adminSecret}, svc)
	return &adminFlow{t: t, mux: mux, mock: mock, svc: svc}
}

func (f *adminFlow) as(role, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	tok, err := security.IssueToken(adminSecret, 1, role, "access", time.Hour)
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

func (f *adminFlow) admin(method, path, body string) *httptest.ResponseRecorder {
	return f.as(middleware.RoleAdmin, method, path, body)
}

func code(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, want, rec.Body.String())
	}
}

var userColumns = []string{"id", "email", "role", "status", "first", "last", "created", "last_login"}

// expectGetUser expects the user detail lookup for id with the given role.
func (f *adminFlow) expectGetUser(id int64, role, status string) {
	f.mock.ExpectQuery(`FROM users u JOIN roles r ON r.id=u.role_id LEFT JOIN profiles p ON p.user_id=u.id\s+WHERE u.id = \?`).
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows(userColumns).AddRow(id, "u@example.test", role, status, "Ann", "Lee", time.Now(), nil))
	// The same query also reports firebase_linked (#35); its arguments are id twice.
	f.mock.ExpectQuery(`SELECT COUNT\(\*\), COALESCE\(SUM\(grand_total\),0\),`).WithArgs(id, id).
		WillReturnRows(sqlmock.NewRows([]string{"n", "s", "linked"}).AddRow(2, 1580.0, false))
}

func TestAdminRoutesRejectOtherRoles(t *testing.T) {
	f := newAdminFlow(t)
	code(t, f.as(middleware.RoleInstructor, http.MethodGet, "/api/v1/admin/dashboard", ""), http.StatusForbidden)
}

func TestAdminDashboard(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`SELECT\s+\(SELECT COUNT\(\*\) FROM users\)`).
		WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e", "f", "g", "h"}).AddRow(100, 80, 10, 25, 3, 99000.0, 120000.0, 2))
	rec := f.as(middleware.RoleSuperAdmin, http.MethodGet, "/api/v1/admin/dashboard", "")
	code(t, rec, http.StatusOK)
	var d Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.UsersTotal != 100 || d.CoursesPending != 3 || d.GMV != 120000 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
}

func TestAdminDashboardDatabaseError(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`FROM users`).WillReturnError(errors.New("down"))
	code(t, f.admin(http.MethodGet, "/api/v1/admin/dashboard", ""), http.StatusInternalServerError)
}

func TestModerationQueue(t *testing.T) {
	t.Run("reported courses", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`WHERE EXISTS \(SELECT 1 FROM reports`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "t", "i", "c", "p", "s", "r", "l", "o", "u"}).
				AddRow(10, "Go", "Ann Lee", "programming", 990.0, "published", "", 5, 2, time.Now()))
		rec := f.admin(http.MethodGet, "/api/v1/admin/courses/pending?status=reported", "")
		code(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), `"open_reports":2`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("unknown status", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodGet, "/api/v1/admin/courses/pending?status=deleted", ""), http.StatusUnprocessableEntity)
	})
}

func TestApproveCourse(t *testing.T) {
	t.Run("publishes and audits", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT status FROM courses WHERE id = \? FOR UPDATE`).WithArgs(int64(10)).
			WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("pending_review"))
		f.mock.ExpectExec(`UPDATE courses SET status='published'`).WithArgs(int64(10)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "course.approve", "course", int64(10), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectExec(`INSERT INTO notifications .*คอร์สได้รับอนุมัติแล้ว`).WithArgs("course_approved", int64(10)).WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/10/approve", ""), http.StatusOK)
	})
	t.Run("not in review is 409", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT status FROM courses`).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("draft"))
		f.mock.ExpectRollback()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/10/approve", ""), http.StatusConflict)
	})
	t.Run("unknown course is 404", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT status FROM courses`).WillReturnError(sql.ErrNoRows)
		f.mock.ExpectRollback()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/10/approve", ""), http.StatusNotFound)
	})
	t.Run("bad id", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/abc/approve", ""), http.StatusBadRequest)
	})
}

func TestRejectCourse(t *testing.T) {
	t.Run("rejects with reason", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT status FROM courses`).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("pending_review"))
		f.mock.ExpectExec(`UPDATE courses SET status='rejected', rejected_reason=\?`).WithArgs("Audio is missing", int64(10)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "course.reject", "course", int64(10), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectExec(`INSERT INTO notifications .*คอร์สยังไม่ผ่านการตรวจ`).WithArgs("course_rejected", "Audio is missing", int64(10)).WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/10/reject", `{"reason":" Audio is missing "}`), http.StatusOK)
	})
	t.Run("reason required", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/10/reject", `{"reason":"x"}`), http.StatusUnprocessableEntity)
	})
	t.Run("bad json", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/10/reject", `{`), http.StatusBadRequest)
	})
	t.Run("bad id", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/courses/0/reject", `{"reason":"abc"}`), http.StatusBadRequest)
	})
}

func TestInstructorApproval(t *testing.T) {
	t.Run("lists pending", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`WHERE i.verified_at IS NULL`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "uid", "email", "f", "l", "c"}).AddRow(4, 40, "i@example.test", "Ian", "", time.Now()))
		rec := f.admin(http.MethodGet, "/api/v1/admin/instructors/pending", "")
		code(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), "i@example.test") {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("verifies and audits", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT verified_at FROM instructors WHERE id = \? FOR UPDATE`).WithArgs(int64(4)).
			WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow(nil))
		f.mock.ExpectExec(`UPDATE instructors SET verified_at = NOW\(\)`).WithArgs(int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`UPDATE users u JOIN instructors i .* code = 'INSTRUCTOR'.* code = 'LEARNER'`).WithArgs(int64(4)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "instructor.verify", "instructor", int64(4), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectExec(`INSERT INTO notifications`).WithArgs("instructor_approved", int64(4)).WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/instructors/4/approve", ""), http.StatusOK)
	})
	t.Run("already verified is 409", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT verified_at FROM instructors`).WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow(time.Now()))
		f.mock.ExpectRollback()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/instructors/4/approve", ""), http.StatusConflict)
	})
	t.Run("unknown instructor is 404", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT verified_at FROM instructors`).WillReturnError(sql.ErrNoRows)
		f.mock.ExpectRollback()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/instructors/4/approve", ""), http.StatusNotFound)
	})
}

func TestListUsersWithFilters(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`WHERE 1=1 AND r.code = \? AND u.status = \? AND \(u.email LIKE \?`).
		WithArgs("LEARNER", "active", "%ann%", "%ann%", "%ann%", 20, 20).
		WillReturnRows(sqlmock.NewRows(userColumns).
			AddRow(5, "ann@example.test", "LEARNER", "active", "Ann", "Lee", time.Now(), time.Now()).
			AddRow(6, "anna@example.test", "LEARNER", "active", "Anna", "", time.Now(), nil))
	rec := f.admin(http.MethodGet, "/api/v1/admin/users?role=LEARNER&status=active&q=ann&limit=20&page=2", "")
	code(t, rec, http.StatusOK)
	var out []User
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].LastLoginAt == nil || out[1].LastLoginAt != nil {
		t.Fatalf("unexpected users: %+v", out)
	}
}

func TestGetUserDetail(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		f := newAdminFlow(t)
		f.expectGetUser(5, "LEARNER", "active")
		rec := f.admin(http.MethodGet, "/api/v1/admin/users/5", "")
		code(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), `"orders_count":2`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("missing", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnError(sql.ErrNoRows)
		code(t, f.admin(http.MethodGet, "/api/v1/admin/users/5", ""), http.StatusNotFound)
	})
	t.Run("bad id", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodGet, "/api/v1/admin/users/-1", ""), http.StatusBadRequest)
	})
}

func TestAdminCanSuspendLearnerStatus(t *testing.T) {
	f := newAdminFlow(t)
	f.expectGetUser(5, "LEARNER", "active") // authorization check
	f.mock.ExpectBegin()
	f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE id = \? FOR UPDATE`).WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	f.mock.ExpectExec(`UPDATE users SET status = \?`).WithArgs("suspended", int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "user.update", "user", int64(5), `{"status":"suspended"}`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	f.mock.ExpectCommit()
	f.expectGetUser(5, "LEARNER", "suspended")
	code(t, f.admin(http.MethodPut, "/api/v1/admin/users/5", `{"status":"suspended"}`), http.StatusOK)
}

func TestAdminCannotChangeRoles(t *testing.T) {
	f := newAdminFlow(t)
	code(t, f.admin(http.MethodPut, "/api/v1/admin/users/5", `{"role":"ADMIN"}`), http.StatusForbidden)
}

func TestAdminCannotTouchAnotherAdmin(t *testing.T) {
	f := newAdminFlow(t)
	f.expectGetUser(2, "ADMIN", "active")
	code(t, f.admin(http.MethodPut, "/api/v1/admin/users/2", `{"status":"suspended"}`), http.StatusForbidden)
}

func TestSuperAdminChangesRole(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM roles WHERE code = \?`).WithArgs("INSTRUCTOR").
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	f.mock.ExpectBegin()
	f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE id = \? FOR UPDATE`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	f.mock.ExpectExec(`UPDATE users SET role_id = \(SELECT id FROM roles WHERE code = \?\)`).WithArgs("INSTRUCTOR", int64(5)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectExec(`INSERT INTO audit_logs`).WillReturnResult(sqlmock.NewResult(1, 1))
	f.mock.ExpectCommit()
	f.expectGetUser(5, "INSTRUCTOR", "active")
	code(t, f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/users/5", `{"role":"INSTRUCTOR"}`), http.StatusOK)
}

func TestUpdateUnknownUserIs404(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectBegin()
	f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE id = \? FOR UPDATE`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	f.mock.ExpectRollback()
	code(t, f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/users/99", `{"status":"active"}`), http.StatusNotFound)
}

func TestUpdateUserBadRequests(t *testing.T) {
	f := newAdminFlow(t)
	code(t, f.admin(http.MethodPut, "/api/v1/admin/users/x", `{}`), http.StatusBadRequest)
	code(t, f.admin(http.MethodPut, "/api/v1/admin/users/5", `{`), http.StatusBadRequest)
}

func TestSuspendUser(t *testing.T) {
	t.Run("suspends and audits", func(t *testing.T) {
		f := newAdminFlow(t)
		f.expectGetUser(5, "LEARNER", "active")
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`UPDATE users SET status='suspended'`).WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "user.suspend", "user", int64(5), `{"reason":"spam"}`).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		f.expectGetUser(5, "LEARNER", "suspended")
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/5/suspend", `{"reason":" spam "}`), http.StatusOK)
	})
	t.Run("unknown user", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`UPDATE users SET status='suspended'`).WillReturnResult(sqlmock.NewResult(0, 0))
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE id = \?`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		f.mock.ExpectRollback()
		code(t, f.as(middleware.RoleSuperAdmin, http.MethodPost, "/api/v1/admin/users/99/suspend", ""), http.StatusNotFound)
	})
	t.Run("own account", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.as(middleware.RoleSuperAdmin, http.MethodPost, "/api/v1/admin/users/1/suspend", ""), http.StatusForbidden)
	})
	t.Run("bad id", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/x/suspend", ""), http.StatusBadRequest)
	})
}

func TestListPayments(t *testing.T) {
	t.Run("filters by status", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`WHERE p.status = \?`).WithArgs("success").
			WillReturnRows(sqlmock.NewRows([]string{"id", "code", "email", "amt", "ref", "m", "s", "os", "paid"}).
				AddRow(1, "ORD-1", "a@example.test", 990.0, 0.0, "card", "success", "paid", time.Now()).
				AddRow(2, "ORD-2", "b@example.test", 500.0, 0.0, "promptpay", "success", "paid", nil))
		rec := f.admin(http.MethodGet, "/api/v1/admin/payments?status=success", "")
		code(t, rec, http.StatusOK)
		var out []Payment
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out) != 2 || out[0].PaidAt == nil || out[1].PaidAt != nil {
			t.Fatalf("unexpected payments: %+v", out)
		}
	})
	t.Run("bad status", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodGet, "/api/v1/admin/payments?status=lost", ""), http.StatusUnprocessableEntity)
	})
}

func TestRefundHTTPValidation(t *testing.T) {
	f := newAdminFlow(t)
	code(t, f.admin(http.MethodPost, "/api/v1/admin/payments/x/refund", `{}`), http.StatusBadRequest)
	code(t, f.admin(http.MethodPost, "/api/v1/admin/payments/1/refund", `{`), http.StatusBadRequest)
	code(t, f.admin(http.MethodPost, "/api/v1/admin/payments/1/refund", `{"reason":"no"}`), http.StatusUnprocessableEntity)
	code(t, f.admin(http.MethodPost, "/api/v1/admin/payments/1/refund", `{"reason":"duplicate","amount":-5}`), http.StatusUnprocessableEntity)
}

func TestReconciliationEndpoint(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`webhook_event_with_error`).
		WillReturnRows(sqlmock.NewRows([]string{"type", "pid", "code", "detail"}).AddRow("stale_pending", 3, "ORD-3", ""))
	rec := f.admin(http.MethodGet, "/api/v1/admin/payments/reconciliation", "")
	code(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), "stale_pending") {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestSalesTodayEndpoint(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`paid_at >= UTC_DATE\(\)`).WillReturnRows(sqlmock.NewRows([]string{"n", "s"}).AddRow(4, 3160.0))
	rec := f.admin(http.MethodGet, "/api/v1/admin/sales/today", "")
	code(t, rec, http.StatusOK)
	if strings.TrimSpace(rec.Body.String()) != `{"count":4,"total":3160}` {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestAuditLogEndpoint(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`FROM audit_logs`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "actor", "email", "action", "tt", "tid", "meta", "created"}).
			AddRow(1, 1, "admin@example.test", "user.suspend", "user", 5, `{"reason":"spam"}`, time.Now()))
	rec := f.admin(http.MethodGet, "/api/v1/admin/audit-logs?action=user.suspend&actor_id=1", "")
	code(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), "user.suspend") {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestAdminPayoutsEndpoints(t *testing.T) {
	t.Run("lists pending first", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`FROM creator_payouts cp`).WithArgs("pending", 100).
			WillReturnRows(sqlmock.NewRows([]string{"id", "iid", "name", "email", "amt", "s", "req", "paid"}).
				AddRow(7, 4, "Ian", "i@example.test", 1200.0, "pending", "2026-11-30", nil))
		rec := f.admin(http.MethodGet, "/api/v1/admin/payouts?status=pending", "")
		code(t, rec, http.StatusOK)
		if !strings.Contains(rec.Body.String(), `"instructor_name":"Ian"`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("paid rows carry paid_at", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`FROM creator_payouts cp`).WithArgs(100).
			WillReturnRows(sqlmock.NewRows([]string{"id", "iid", "name", "email", "amt", "s", "req", "paid"}).
				AddRow(6, 4, "Ian", "i@example.test", 800.0, "paid", "2026-10-31", time.Now()))
		code(t, f.admin(http.MethodGet, "/api/v1/admin/payouts", ""), http.StatusOK)
	})
	t.Run("bad status", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodGet, "/api/v1/admin/payouts?status=void", ""), http.StatusUnprocessableEntity)
	})
	t.Run("mark paid", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT status, net_amount FROM creator_payouts`).WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"s", "a"}).AddRow("pending", 1200.0))
		f.mock.ExpectExec(`UPDATE creator_payouts SET status = 'paid'`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "payout.mark_paid", "creator_payout", int64(7), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectExec(`INSERT INTO notifications .*FROM creator_payouts`).WithArgs("payout_paid", int64(7)).WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/payouts/7/paid", `{"reference":"KBANK-0001"}`), http.StatusOK)
	})
	t.Run("mark paid bad input", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/payouts/x/paid", `{}`), http.StatusBadRequest)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/payouts/7/paid", `{`), http.StatusBadRequest)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/payouts/7/paid", `{"reference":"x"}`), http.StatusUnprocessableEntity)
	})
}

func TestUnlinkFirebaseFlow(t *testing.T) {
	t.Run("unlinks, audits and returns the user", func(t *testing.T) {
		f := newAdminFlow(t)
		f.expectGetUser(5, "LEARNER", "active") // AuthorizeUserChange
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT firebase_uid FROM users WHERE id = \? FOR UPDATE`).WithArgs(int64(5)).
			WillReturnRows(sqlmock.NewRows([]string{"firebase_uid"}).AddRow("old-fb"))
		f.mock.ExpectExec(`UPDATE users SET firebase_uid = NULL`).WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).
			WithArgs(int64(1), "user.firebase_unlink", "user", int64(5), `{"previous_firebase_uid":"old-fb","reason":"new Firebase account"}`).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		f.expectGetUser(5, "LEARNER", "active")
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/5/firebase-unlink", `{"reason":" new Firebase account "}`), http.StatusOK)
	})
	t.Run("not linked", func(t *testing.T) {
		f := newAdminFlow(t)
		f.expectGetUser(5, "LEARNER", "active")
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT firebase_uid FROM users`).WithArgs(int64(5)).
			WillReturnRows(sqlmock.NewRows([]string{"firebase_uid"}).AddRow(nil))
		f.mock.ExpectRollback()
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/5/firebase-unlink", `{"reason":"again"}`), http.StatusConflict)
	})
	t.Run("reason required", func(t *testing.T) {
		f := newAdminFlow(t)
		f.expectGetUser(5, "LEARNER", "active")
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/5/firebase-unlink", `{"reason":" "}`), http.StatusUnprocessableEntity)
	})
	t.Run("another admin needs a super admin", func(t *testing.T) {
		f := newAdminFlow(t)
		f.expectGetUser(2, "ADMIN", "active")
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/2/firebase-unlink", `{"reason":"test"}`), http.StatusForbidden)
	})
	t.Run("own account and bad input", func(t *testing.T) {
		f := newAdminFlow(t)
		code(t, f.as(middleware.RoleSuperAdmin, http.MethodPost, "/api/v1/admin/users/1/firebase-unlink", `{"reason":"self"}`), http.StatusForbidden)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/x/firebase-unlink", `{"reason":"x"}`), http.StatusBadRequest)
		code(t, f.admin(http.MethodPost, "/api/v1/admin/users/5/firebase-unlink", `not json`), http.StatusBadRequest)
	})
}
