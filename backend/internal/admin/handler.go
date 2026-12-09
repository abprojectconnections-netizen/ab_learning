package admin

import (
	"errors"
	"log"
	"net/http"

	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/middleware"
)

type Handler struct{ svc *Service }

func Register(mux *http.ServeMux, guard middleware.Guard, svc *Service) {
	h := &Handler{svc: svc}
	// Every admin route checks the caller's role and a permission from
	// role_permissions, so the super admin can revoke an action per role.
	adm := func(perm string, fn http.HandlerFunc) http.Handler {
		return guard.RequirePermission(perm, fn, middleware.RoleAdmin, middleware.RoleSuperAdmin)
	}
	anyAdmin := func(fn http.HandlerFunc) http.Handler {
		return guard.Require(fn, middleware.RoleAdmin, middleware.RoleSuperAdmin)
	}

	mux.Handle("GET /api/v1/admin/dashboard", anyAdmin(h.dashboard))
	mux.Handle("GET /api/v1/admin/sales/today", anyAdmin(h.salesToday))
	mux.Handle("GET /api/v1/admin/instructors/pending", adm("instructor.approve", h.pendingInstructors))
	mux.Handle("POST /api/v1/admin/instructors/{id}/approve", adm("instructor.approve", h.approveInstructor))
	mux.Handle("GET /api/v1/admin/courses/pending", adm("course.approve", h.moderation))
	mux.Handle("POST /api/v1/admin/courses/{id}/approve", adm("course.approve", h.approve))
	mux.Handle("POST /api/v1/admin/courses/{id}/reject", adm("course.approve", h.reject))
	mux.Handle("GET /api/v1/admin/users", adm("user.read", h.listUsers))
	mux.Handle("GET /api/v1/admin/users/{id}", adm("user.read", h.getUser))
	mux.Handle("PUT /api/v1/admin/users/{id}", adm("user.manage", h.updateUser))
	mux.Handle("POST /api/v1/admin/users/{id}/suspend", adm("user.manage", h.suspend))
	mux.Handle("POST /api/v1/admin/users/{id}/firebase-unlink", adm("user.manage", h.unlinkFirebase))
	mux.Handle("GET /api/v1/admin/payments", adm("payment.read", h.listPayments))
	mux.Handle("GET /api/v1/admin/payments/reconciliation", adm("payment.read", h.reconciliation))
	mux.Handle("POST /api/v1/admin/payments/{id}/refund", adm("payment.refund", h.refund))
	mux.Handle("GET /api/v1/admin/audit-logs", adm("audit.read", h.listAudit))
	mux.Handle("GET /api/v1/admin/payouts", adm("payout.manage", h.listPayouts))
	mux.Handle("POST /api/v1/admin/payouts/{id}/paid", adm("payout.manage", h.markPayoutPaid))
	mux.Handle("GET /api/v1/admin/categories", adm("category.manage", h.listCategories))
	mux.Handle("POST /api/v1/admin/categories", adm("category.manage", h.createCategory))
	mux.Handle("PUT /api/v1/admin/categories/{id}", adm("category.manage", h.updateCategory))
	mux.Handle("DELETE /api/v1/admin/categories/{id}", adm("category.manage", h.deleteCategory))
	mux.Handle("GET /api/v1/admin/settings", adm("settings.manage", h.listSettings))
	mux.Handle("PUT /api/v1/admin/settings/{key}", adm("settings.manage", h.updateSetting))
	mux.Handle("GET /api/v1/admin/roles", adm("role.manage", h.listRoles))
	mux.Handle("PUT /api/v1/admin/roles/{code}/permissions", adm("role.manage", h.setRolePermissions))
	// Lets the app show only the tabs the signed-in user may use.
	mux.Handle("GET /api/v1/me/permissions", guard.Require(h.myPermissions))
}

func actorRole(r *http.Request) string {
	p, _ := middleware.PrincipalFrom(r.Context())
	return p.Role
}

func adminID(r *http.Request) int64 {
	p, _ := middleware.PrincipalFrom(r.Context())
	return p.UserID
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrInUse):
		httpx.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrState):
		httpx.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrSelf), errors.Is(err, ErrNotAllowed):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrProvider):
		log.Printf("admin: %v", err)
		httpx.Error(w, http.StatusBadGateway, ErrProvider.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	}
}

func idParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
	}
	return id, ok
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Dashboard()
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *Handler) moderation(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Moderation(r.URL.Query().Get("status"))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if err := h.svc.Approve(id, adminID(r)); err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "published"})
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req RejectRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.Reject(id, adminID(r), req.Reason); err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "rejected"})
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := httpx.QueryInt(r, "limit", 50, 1, 200)
	page := httpx.QueryInt(r, "page", 1, 1, 100000)
	out, err := h.svc.ListUsers(UserFilter{Role: q.Get("role"), Status: q.Get("status"), Query: q.Get("q"),
		Limit: limit, Offset: (page - 1) * limit})
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	u, err := h.svc.GetUser(id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in UserUpdate
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.AuthorizeUserChange(actorRole(r), id, in.Role != nil); err != nil {
		fail(w, err)
		return
	}
	u, err := h.svc.UpdateUser(id, adminID(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) suspend(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req SuspendRequest
	_ = httpx.Decode(w, r, &req) // reason optional; empty body allowed
	if err := h.svc.AuthorizeUserChange(actorRole(r), id, false); err != nil {
		fail(w, err)
		return
	}
	u, err := h.svc.Suspend(id, adminID(r), req.Reason)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) unlinkFirebase(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req SuspendRequest // {"reason": "..."}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.AuthorizeUserChange(actorRole(r), id, false); err != nil {
		fail(w, err)
		return
	}
	u, err := h.svc.UnlinkFirebase(id, adminID(r), req.Reason)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) listPayments(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListPayments(r.URL.Query().Get("status"))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) refund(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req RefundRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := h.svc.Refund(id, adminID(r), req)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) pendingInstructors(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PendingInstructors()
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) approveInstructor(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if err := h.svc.ApproveInstructor(id, adminID(r)); err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "verified", "instructor_id": id})
}

func (h *Handler) listAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := httpx.QueryInt(r, "limit", 50, 1, 200)
	page := httpx.QueryInt(r, "page", 1, 1, 100000)
	out, err := h.svc.ListAudit(AuditFilter{Action: q.Get("action"), ActorID: httpx.QueryInt(r, "actor_id", 0, 0, 1<<30),
		Limit: limit, Offset: (page - 1) * limit})
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) reconciliation(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Reconciliation()
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) salesToday(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SalesToday()
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
