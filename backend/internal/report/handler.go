package report

import (
	"errors"
	"log"
	"net/http"

	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/middleware"
)

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrClosed):
		httpx.Error(w, http.StatusConflict, err.Error())
	default:
		log.Printf("report: %v", err)
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	}
}

func Register(mux *http.ServeMux, guard middleware.Guard, repo *Repository) {
	mux.Handle("POST /api/v1/reports", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		var in Input
		if err := httpx.Decode(w, r, &in); err != nil {
			httpx.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := in.Validate(); err != nil {
			fail(w, err)
			return
		}
		id, created, err := repo.File(r.Context(), p, in)
		if err != nil {
			fail(w, err)
			return
		}
		status := http.StatusCreated
		if !created {
			status = http.StatusOK
		}
		httpx.JSON(w, status, map[string]any{"id": id, "created": created})
	}))
	mux.Handle("GET /api/v1/admin/reports", guard.RequirePermission("report.manage", func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		if status == "" {
			status = "open"
		}
		if status != "open" && status != "reviewed" && status != "dismissed" && status != "all" {
			httpx.Error(w, http.StatusUnprocessableEntity, "status must be open, reviewed, dismissed or all")
			return
		}
		out, err := repo.List(r.Context(), status, httpx.QueryInt(r, "limit", 100, 1, 200))
		if err != nil {
			fail(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, out)
	}, middleware.RoleAdmin, middleware.RoleSuperAdmin))
	mux.Handle("POST /api/v1/admin/reports/{id}/resolve", guard.RequirePermission("report.manage", func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		id, ok := httpx.PathID(r, "id")
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "invalid id")
			return
		}
		var a Action
		if err := httpx.Decode(w, r, &a); err != nil {
			httpx.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.Validate(); err != nil {
			fail(w, err)
			return
		}
		n, err := repo.Resolve(r.Context(), id, p.UserID, a)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"closed": n})
	}, middleware.RoleAdmin, middleware.RoleSuperAdmin))
}
