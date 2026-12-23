package report

import (
	"context"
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

const secret = "report-test-secret"

type perms map[string]bool

func (p perms) RoleHasPermission(_ context.Context, role, perm string) (bool, error) {
	return p[role+"/"+perm], nil
}

func setup(t *testing.T, checker middleware.PermissionChecker) (*http.ServeMux, sqlmock.Sqlmock) {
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
	Register(mux, middleware.Guard{Secret: secret, Perms: checker}, NewRepository(db))
	return mux, mock
}

func call(t *testing.T, mux *http.ServeMux, method, path, role, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		tok, err := security.IssueToken(secret, 7, role, "access", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

var ok = sqlmock.NewResult(1, 1)

func TestValidation(t *testing.T) {
	bad := []Input{
		{TargetType: "user", TargetID: 1, Reason: "spam spam"},
		{TargetType: "course", TargetID: 0, Reason: "spam spam"},
		{TargetType: "course", TargetID: 1, Reason: " x "},
		{TargetType: "post", TargetID: 1, Reason: strings.Repeat("ก", 501)},
	}
	for _, in := range bad {
		if err := in.Validate(); !errors.Is(err, ErrValidation) {
			t.Errorf("%+v: want validation error, got %v", in, err)
		}
	}
	for _, a := range []Action{{Status: "open"}, {Status: "dismissed", Note: strings.Repeat("a", 501)}} {
		if err := a.Validate(); !errors.Is(err, ErrValidation) {
			t.Errorf("%+v: want validation error, got %v", a.Status, err)
		}
	}
}

func TestFileCourseReportNotifiesAdmins(t *testing.T) {
	mux, mock := setup(t, nil)
	if rec := call(t, mux, "POST", "/api/v1/reports", "", `{}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM courses WHERE id = \?`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("published"))
	mock.ExpectQuery(`SELECT id FROM reports WHERE reporter_id = \? AND target_type = \? AND target_id = \? AND status = 'open'`).
		WithArgs(int64(7), "course", int64(3)).WillReturnError(sql.ErrNoRows)
	mock.ExpectExec(`INSERT INTO reports \(reporter_id, target_type, target_id, reason\)`).
		WithArgs(int64(7), "course", int64(3), "เนื้อหาล้าสมัย").WillReturnResult(sqlmock.NewResult(12, 1))
	mock.ExpectExec(`INSERT INTO notifications .*'มีรายงานเนื้อหาใหม่'.*r.code IN \('ADMIN', 'SUPER_ADMIN'\)`).
		WithArgs("admin_task", int64(12)).WillReturnResult(ok)
	mock.ExpectCommit()
	rec := call(t, mux, "POST", "/api/v1/reports", "LEARNER", `{"target_type":"course","target_id":3,"reason":" เนื้อหาล้าสมัย "}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"id":12`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestFileTwiceReturnsTheOpenReport(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM courses`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("published"))
	mock.ExpectQuery(`SELECT id FROM reports WHERE reporter_id`).WithArgs(int64(7), "course", int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(12))
	mock.ExpectRollback()
	rec := call(t, mux, "POST", "/api/v1/reports", "LEARNER", `{"target_type":"course","target_id":3,"reason":"spam!"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created":false`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestFileRejectsUnpublishedAndHiddenTargets(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT status FROM courses`).WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("draft"))
	mock.ExpectRollback()
	if rec := call(t, mux, "POST", "/api/v1/reports", "LEARNER", `{"target_type":"course","target_id":3,"reason":"spam!"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("draft course: %d", rec.Code)
	}

	// An answer in a course the caller is not enrolled in.
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT cp.course_tag_id FROM comments cm JOIN community_posts cp`).WithArgs(int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(3))
	mock.ExpectQuery(`SELECT i.user_id,`).WithArgs(int64(7), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"u", "e"}).AddRow(99, 0))
	mock.ExpectRollback()
	if rec := call(t, mux, "POST", "/api/v1/reports", "LEARNER", `{"target_type":"comment","target_id":11,"reason":"rude words"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("outsider: %d", rec.Code)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT course_tag_id FROM community_posts WHERE id = \?`).WithArgs(int64(5)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	if rec := call(t, mux, "POST", "/api/v1/reports", "LEARNER", `{"target_type":"post","target_id":5,"reason":"rude words"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("missing question: %d", rec.Code)
	}
	if rec := call(t, mux, "POST", "/api/v1/reports", "LEARNER", `{"target_type":"user","target_id":5,"reason":"rude words"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("user target: %d", rec.Code)
	}
}

func TestAdminListNeedsPermission(t *testing.T) {
	mux, mock := setup(t, perms{"ADMIN/report.manage": true})
	if rec := call(t, mux, "GET", "/api/v1/admin/reports", "LEARNER", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("learner: %d", rec.Code)
	}
	if rec := call(t, mux, "GET", "/api/v1/admin/reports?status=bogus", "ADMIN", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad status: %d", rec.Code)
	}
	now := time.Now()
	mock.ExpectQuery(`FROM reports rp .* WHERE rp.status = \? ORDER BY rp.id DESC LIMIT \?`).WithArgs("open", 100).
		WillReturnRows(sqlmock.NewRows([]string{"id", "tt", "tid", "title", "exists", "course", "q", "reason", "name", "email", "status", "note", "rat", "cat"}).
			AddRow(12, "comment", 11, "rude", true, 3, 5, "rude words", "Ann L", "ann@example.test", "open", "", nil, now).
			AddRow(13, "post", 6, "", false, 0, 0, "spam!", "", "bob@example.test", "reviewed", "done", now, now))
	rec := call(t, mux, "GET", "/api/v1/admin/reports", "ADMIN", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"question_id":5`) ||
		!strings.Contains(rec.Body.String(), `"target_exists":false`) || !strings.Contains(rec.Body.String(), `"reviewed_at":null`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	mux, _ = setup(t, perms{})
	if rec := call(t, mux, "GET", "/api/v1/admin/reports", "ADMIN", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("admin without permission: %d", rec.Code)
	}
}

func expectOpenReport(mock sqlmock.Sqlmock, targetType string, targetID int64, status string) {
	mock.ExpectQuery(`SELECT target_type, target_id, status FROM reports WHERE id = \? FOR UPDATE`).WithArgs(int64(12)).
		WillReturnRows(sqlmock.NewRows([]string{"t", "id", "s"}).AddRow(targetType, targetID, status))
}

func TestResolveRemoveClosesEveryReportOnTheTarget(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectBegin()
	expectOpenReport(mock, "comment", 11, "open")
	mock.ExpectQuery(`SELECT post_id FROM comments WHERE id = \? FOR UPDATE`).WithArgs(int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow(5))
	mock.ExpectExec(`DELETE FROM comments WHERE id = \?`).WithArgs(int64(11)).WillReturnResult(ok)
	mock.ExpectExec(`UPDATE community_posts SET comment_count`).WithArgs(int64(5)).WillReturnResult(ok)
	mock.ExpectQuery(`SELECT id FROM reports WHERE target_type = \? AND target_id = \? AND status = 'open' FOR UPDATE`).
		WithArgs("comment", int64(11)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(12).AddRow(14))
	mock.ExpectExec(`INSERT INTO notifications .*'ขอบคุณที่ช่วยรายงาน', 'เราตรวจสอบแล้วและนำเนื้อหานั้นออกแล้ว'.*WHERE rp.id IN \(\?,\?\)`).
		WithArgs("report_resolved", int64(12), int64(14)).WillReturnResult(ok)
	mock.ExpectExec(`UPDATE reports SET status = \?, reviewed_by = \?, reviewed_at = NOW\(\)`).
		WithArgs("reviewed", int64(7), "ลบแล้ว", "comment", int64(11)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(7), "report.remove", "comment", int64(11), int64(12), 2, "ลบแล้ว").WillReturnResult(ok)
	mock.ExpectCommit()
	rec := call(t, mux, "POST", "/api/v1/admin/reports/12/resolve", "ADMIN", `{"status":"remove","note":"ลบแล้ว"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"closed":2`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestResolveDismiss(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectBegin()
	expectOpenReport(mock, "course", 3, "open")
	mock.ExpectQuery(`SELECT id FROM reports WHERE target_type`).WithArgs("course", int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(12))
	mock.ExpectExec(`INSERT INTO notifications .*ไม่พบสิ่งที่ผิดกฎ`).WithArgs("report_resolved", int64(12)).WillReturnResult(ok)
	mock.ExpectExec(`UPDATE reports SET status`).WithArgs("dismissed", int64(7), "", "course", int64(3)).WillReturnResult(ok)
	mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(7), "report.dismissed", "course", int64(3), int64(12), 1, "").WillReturnResult(ok)
	mock.ExpectCommit()
	if rec := call(t, mux, "POST", "/api/v1/admin/reports/12/resolve", "SUPER_ADMIN", `{"status":"dismissed"}`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestResolveRefusals(t *testing.T) {
	mux, mock := setup(t, nil)
	// Courses are not removed from here.
	mock.ExpectBegin()
	expectOpenReport(mock, "course", 3, "open")
	mock.ExpectRollback()
	if rec := call(t, mux, "POST", "/api/v1/admin/reports/12/resolve", "ADMIN", `{"status":"remove"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("remove course: %d", rec.Code)
	}
	// Already closed.
	mock.ExpectBegin()
	expectOpenReport(mock, "post", 5, "dismissed")
	mock.ExpectRollback()
	if rec := call(t, mux, "POST", "/api/v1/admin/reports/12/resolve", "ADMIN", `{"status":"reviewed"}`); rec.Code != http.StatusConflict {
		t.Fatalf("closed: %d", rec.Code)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT target_type, target_id, status FROM reports`).WithArgs(int64(12)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	if rec := call(t, mux, "POST", "/api/v1/admin/reports/12/resolve", "ADMIN", `{"status":"reviewed"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("missing: %d", rec.Code)
	}
	if rec := call(t, mux, "POST", "/api/v1/admin/reports/12/resolve", "ADMIN", `{"status":"maybe"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad status: %d", rec.Code)
	}
	if rec := call(t, mux, "POST", "/api/v1/admin/reports/x/resolve", "ADMIN", `{"status":"reviewed"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", rec.Code)
	}
}
