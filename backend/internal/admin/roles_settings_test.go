package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/middleware"
)

func TestRolesList(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`SELECT code, description FROM permissions`).
		WillReturnRows(sqlmock.NewRows([]string{"code", "d"}).AddRow("payment.refund", "Refunds").AddRow("role.manage", "Roles"))
	f.mock.ExpectQuery(`SELECT r.code, r.name_th, r.name_en`).
		WillReturnRows(sqlmock.NewRows([]string{"code", "th", "en", "n", "p"}).
			AddRow("ADMIN", "ผู้ดูแล", "Admin", 2, "payment.refund").
			AddRow("LEARNER", "ผู้เรียน", "Learner", 9, "").
			AddRow("SUPER_ADMIN", "สูงสุด", "Super", 1, ""))
	rec := f.as(middleware.RoleSuperAdmin, http.MethodGet, "/api/v1/admin/roles", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var v RolesView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Roles) != 3 || v.Roles[0].Permissions[0] != "payment.refund" || len(v.Roles[1].Permissions) != 0 {
		t.Fatalf("%+v", v.Roles)
	}
	if !v.Roles[2].Locked || len(v.Roles[2].Permissions) != 2 || v.NonGrantable[0] != "role.manage" {
		t.Fatalf("super admin must be locked with every permission: %+v", v)
	}
}

func TestSetRolePermissions(t *testing.T) {
	permRows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "code"}).AddRow(1, "payment.read").AddRow(2, "payment.refund").AddRow(3, "audit.read")
	}
	t.Run("diff is applied and audited", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT id FROM roles WHERE code = \? FOR UPDATE`).WithArgs("ADMIN").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(6))
		f.mock.ExpectQuery(`SELECT id, code FROM permissions`).WillReturnRows(permRows())
		f.mock.ExpectQuery(`SELECT p.code FROM role_permissions`).WithArgs(int64(6)).
			WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("payment.read").AddRow("payment.refund"))
		f.mock.ExpectExec(`INSERT INTO role_permissions`).WithArgs(int64(6), int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`DELETE FROM role_permissions`).WithArgs(int64(6), int64(2)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "role.permissions.update", "role", int64(6), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		f.mock.ExpectQuery(`SELECT p.code FROM role_permissions rp JOIN roles r`).WithArgs("ADMIN").
			WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("audit.read").AddRow("payment.read"))
		rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/roles/admin/permissions", `{"permissions":["payment.read","audit.read"]}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"audit.read","payment.read"`) {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("no change writes no audit", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT id FROM roles`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(6))
		f.mock.ExpectQuery(`SELECT id, code FROM permissions`).WillReturnRows(permRows())
		f.mock.ExpectQuery(`SELECT p.code FROM role_permissions`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("audit.read"))
		f.mock.ExpectCommit()
		f.mock.ExpectQuery(`SELECT p.code FROM role_permissions rp JOIN roles r`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("audit.read"))
		rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/roles/ADMIN/permissions", `{"permissions":["audit.read"]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("unknown permission is 422", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT id FROM roles`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(6))
		f.mock.ExpectQuery(`SELECT id, code FROM permissions`).WillReturnRows(permRows())
		f.mock.ExpectRollback()
		rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/roles/ADMIN/permissions", `{"permissions":["nope"]}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("unknown role is 404", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT id FROM roles`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
		f.mock.ExpectRollback()
		rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/roles/GHOST/permissions", `{"permissions":[]}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	for name, c := range map[string]struct {
		path, body string
		want       int
	}{
		"super admin role is locked":   {"/api/v1/admin/roles/SUPER_ADMIN/permissions", `{"permissions":[]}`, http.StatusConflict},
		"role.manage is not grantable": {"/api/v1/admin/roles/ADMIN/permissions", `{"permissions":["role.manage"]}`, http.StatusUnprocessableEntity},
		"permissions is required":      {"/api/v1/admin/roles/ADMIN/permissions", `{}`, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAdminFlow(t)
			if rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, c.path, c.body); rec.Code != c.want {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestMyPermissions(t *testing.T) {
	f := newAdminFlow(t)
	f.mock.ExpectQuery(`SELECT p.code FROM role_permissions rp JOIN roles r`).WithArgs("EMPLOYER").
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("job.manage"))
	rec := f.as(middleware.RoleEmployer, http.MethodGet, "/api/v1/me/permissions", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"permissions":["job.manage"]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	f.mock.ExpectQuery(`SELECT code FROM permissions ORDER BY code`).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow("a").AddRow("b"))
	rec = f.as(middleware.RoleSuperAdmin, http.MethodGet, "/api/v1/me/permissions", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `["a","b"]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestPermissionChecker(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM role_permissions`).WithArgs("ADMIN", "payment.refund").
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	ok, err := NewPermissionChecker(db).RoleHasPermission(context.Background(), "ADMIN", "payment.refund")
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
}

func settingsRows() *sqlmock.Rows {
	at := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{"k", "v", "d", "at", "by"}).
		AddRow("auth.access_token_minutes", "15", "Access token", at, "").
		AddRow("payments.mode", `"sandbox"`, "Mode", at, "").
		AddRow("platform.fee_percent", "20", "Fee", at, "super@x").
		AddRow("uploads.max_video_mb", "500", "Video", at, "")
}

func TestSettingsList(t *testing.T) {
	f := newAdminFlow(t)
	f.svc.WithFixedSettings(map[string]FixedSetting{
		"uploads.max_video_mb": {Value: 800, Source: "env:MAX_VIDEO_MB"},
		"payments.mode":        {Value: "sandbox", Source: "env:PAYMENT_MODE"},
	})
	f.mock.ExpectQuery(`SELECT s.setting_key`).WillReturnRows(settingsRows())
	rec := f.as(middleware.RoleSuperAdmin, http.MethodGet, "/api/v1/admin/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var out []Setting
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	got := map[string]Setting{}
	for _, s := range out {
		got[s.Key] = s
	}
	if s := got["platform.fee_percent"]; !s.Editable || *s.Max != 90 || s.UpdatedBy != "super@x" {
		t.Errorf("fee: %+v", s)
	}
	if s := got["payments.mode"]; s.Editable || s.ManagedBy != "locked" || s.Note == "" {
		t.Errorf("mode must be locked: %+v", s)
	}
	if s := got["uploads.max_video_mb"]; s.Editable || s.ManagedBy != "env:MAX_VIDEO_MB" || string(s.Value) != "800" {
		t.Errorf("video must show the effective env value: %+v", s)
	}
	if s := got["auth.access_token_minutes"]; s.Editable || s.ManagedBy != "code" {
		t.Errorf("token: %+v", s)
	}
}

func TestSettingsUpdate(t *testing.T) {
	t.Run("valid number is stored and audited", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT setting_value FROM app_settings WHERE setting_key = \? FOR UPDATE`).WithArgs("platform.fee_percent").
			WillReturnRows(sqlmock.NewRows([]string{"v"}).AddRow("20"))
		f.mock.ExpectExec(`UPDATE app_settings SET setting_value`).WithArgs("25.5", int64(1), "platform.fee_percent").WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "setting.update", "setting", int64(0), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/settings/platform.fee_percent", `{"value":25.5}`)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	for name, c := range map[string]struct {
		key, body string
		want      int
	}{
		"out of range":       {"platform.fee_percent", `{"value":95}`, http.StatusUnprocessableEntity},
		"negative":           {"payouts.min_amount", `{"value":-1}`, http.StatusUnprocessableEntity},
		"not a number":       {"platform.fee_percent", `{"value":"20"}`, http.StatusUnprocessableEntity},
		"missing value":      {"platform.fee_percent", `{}`, http.StatusBadRequest},
		"payments.mode lock": {"payments.mode", `{"value":"live"}`, http.StatusConflict},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAdminFlow(t)
			if rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/settings/"+c.key, c.body); rec.Code != c.want {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
	t.Run("read-only key is 409", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM app_settings`).WithArgs("auth.refresh_token_days").WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
		if rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/settings/auth.refresh_token_days", `{"value":1}`); rec.Code != http.StatusConflict {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("unknown key is 404", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM app_settings`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		if rec := f.as(middleware.RoleSuperAdmin, http.MethodPut, "/api/v1/admin/settings/nope", `{"value":1}`); rec.Code != http.StatusNotFound {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
}
