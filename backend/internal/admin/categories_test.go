package admin

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"github.com/ablearning/api/internal/middleware"
)

func TestCategoryValidate(t *testing.T) {
	in := CategoryInput{NameTH: " การตลาด ", NameEN: "Digital Marketing & Ads"}
	if err := in.Validate(); err != nil || in.Slug != "digital-marketing-ads" || in.NameTH != "การตลาด" {
		t.Fatalf("%v %+v", err, in)
	}
	for _, bad := range []CategoryInput{
		{NameEN: "x", Slug: "x"},
		{NameTH: "x", Slug: "x"},
		{NameTH: "x", NameEN: "x", Slug: "Bad Slug"},
		{NameTH: "x", NameEN: "x", Slug: "a--b"},
		{NameTH: strings.Repeat("ก", 101), NameEN: "x", Slug: "x"},
		{NameTH: "x", NameEN: "!!!"},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestCategoryCRUD(t *testing.T) {
	t.Run("list with course counts", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`SELECT c.id, c.name_th, c.name_en, c.slug,`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "th", "en", "slug", "n"}).AddRow(1, "โปรแกรม", "Programming", "programming", 12))
		rec := f.as(middleware.RoleAdmin, http.MethodGet, "/api/v1/admin/categories", "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"course_count":12`) {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("create audits", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`INSERT INTO categories`).WithArgs("ข้อมูล", "Data", "data").WillReturnResult(sqlmock.NewResult(9, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "category.create", "category", int64(9), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		rec := f.as(middleware.RoleAdmin, http.MethodPost, "/api/v1/admin/categories", `{"name_th":"ข้อมูล","name_en":"Data"}`)
		if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"slug":"data"`) {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("duplicate slug is 409", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectExec(`INSERT INTO categories`).WillReturnError(&mysql.MySQLError{Number: 1062})
		f.mock.ExpectRollback()
		if rec := f.as(middleware.RoleAdmin, http.MethodPost, "/api/v1/admin/categories", `{"name_th":"ก","name_en":"Data"}`); rec.Code != http.StatusConflict {
			t.Fatalf("%d", rec.Code)
		}
	})
	t.Run("validation and auth", func(t *testing.T) {
		f := newAdminFlow(t)
		if rec := f.as(middleware.RoleAdmin, http.MethodPost, "/api/v1/admin/categories", `{"name_en":"Data"}`); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("validation %d", rec.Code)
		}
		if rec := f.as(middleware.RoleAdmin, http.MethodPost, "/api/v1/admin/categories", `nope`); rec.Code != http.StatusBadRequest {
			t.Fatalf("json %d", rec.Code)
		}
		if rec := f.as(middleware.RoleInstructor, http.MethodPost, "/api/v1/admin/categories", `{"name_th":"ก","name_en":"Data"}`); rec.Code != http.StatusForbidden {
			t.Fatalf("instructor %d", rec.Code)
		}
	})
	t.Run("update", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM categories WHERE id = \?`).WithArgs(int64(4)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
		f.mock.ExpectExec(`UPDATE categories SET name_th = \?, name_en = \?, slug = \? WHERE id = \?`).
			WithArgs("ออกแบบ", "Design", "design", int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "category.update", "category", int64(4), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		if rec := f.as(middleware.RoleAdmin, http.MethodPut, "/api/v1/admin/categories/4", `{"name_th":"ออกแบบ","name_en":"Design","slug":"design"}`); rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		f2 := newAdminFlow(t)
		f2.mock.ExpectBegin()
		f2.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM categories`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		f2.mock.ExpectRollback()
		if rec := f2.as(middleware.RoleAdmin, http.MethodPut, "/api/v1/admin/categories/4", `{"name_th":"ก","name_en":"D"}`); rec.Code != http.StatusNotFound {
			t.Fatalf("missing %d", rec.Code)
		}
		f3 := newAdminFlow(t)
		f3.mock.ExpectBegin()
		f3.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM categories`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
		f3.mock.ExpectExec(`UPDATE categories`).WillReturnError(&mysql.MySQLError{Number: 1062})
		f3.mock.ExpectRollback()
		if rec := f3.as(middleware.RoleAdmin, http.MethodPut, "/api/v1/admin/categories/4", `{"name_th":"ก","name_en":"D"}`); rec.Code != http.StatusConflict {
			t.Fatalf("dup %d", rec.Code)
		}
	})
	t.Run("delete only when unused", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT slug FROM categories WHERE id = \? FOR UPDATE`).WithArgs(int64(4)).WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("old"))
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM courses WHERE category_id = \?`).WithArgs(int64(4)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		f.mock.ExpectExec(`DELETE FROM categories WHERE id = \?`).WithArgs(int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(1), "category.delete", "category", int64(4), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		if rec := f.as(middleware.RoleSuperAdmin, http.MethodDelete, "/api/v1/admin/categories/4", ""); rec.Code != http.StatusNoContent {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		used := newAdminFlow(t)
		used.mock.ExpectBegin()
		used.mock.ExpectQuery(`SELECT slug FROM categories`).WillReturnRows(sqlmock.NewRows([]string{"s"}).AddRow("old"))
		used.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM courses`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(3))
		used.mock.ExpectRollback()
		rec := used.as(middleware.RoleAdmin, http.MethodDelete, "/api/v1/admin/categories/4", "")
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "3 course(s)") {
			t.Fatalf("in use %d %s", rec.Code, rec.Body.String())
		}
		missing := newAdminFlow(t)
		missing.mock.ExpectBegin()
		missing.mock.ExpectQuery(`SELECT slug FROM categories`).WillReturnError(sql.ErrNoRows)
		missing.mock.ExpectRollback()
		if rec := missing.as(middleware.RoleAdmin, http.MethodDelete, "/api/v1/admin/categories/4", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("missing %d", rec.Code)
		}
		if rec := missing.as(middleware.RoleAdmin, http.MethodDelete, "/api/v1/admin/categories/x", ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad id %d", rec.Code)
		}
	})
	t.Run("database errors", func(t *testing.T) {
		f := newAdminFlow(t)
		f.mock.ExpectQuery(`SELECT c.id`).WillReturnError(sql.ErrConnDone)
		if rec := f.as(middleware.RoleAdmin, http.MethodGet, "/api/v1/admin/categories", ""); rec.Code != http.StatusInternalServerError {
			t.Fatalf("%d", rec.Code)
		}
	})
}
