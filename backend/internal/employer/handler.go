package employer

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/platform"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func userIDFromContext(ctx context.Context) (int64, bool) {
	principal, ok := middleware.PrincipalFrom(ctx)
	return principal.UserID, ok
}

// RegisterRoutes wires this domain's endpoints onto mux. `guard` is the
// full middleware chain: requireAuth THEN RequireRole("EMPLOYER") — see
// cmd/api/main.go for how it's composed.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, guard func(http.Handler) http.Handler) {
	mux.Handle("GET /api/v1/employer/dashboard", guard(http.HandlerFunc(h.dashboard)))
	mux.Handle("GET /api/v1/employer/top-applicants", guard(http.HandlerFunc(h.topApplicants)))
	mux.Handle("GET /api/v1/employer/jobs", guard(http.HandlerFunc(h.jobs)))
	mux.Handle("POST /api/v1/employer/jobs", guard(http.HandlerFunc(h.createJob)))
	mux.Handle("GET /api/v1/employer/applications", guard(http.HandlerFunc(h.applications)))
	mux.Handle("PUT /api/v1/employer/applications/{id}", guard(http.HandlerFunc(h.updateApplication)))
	mux.Handle("PUT /api/v1/employer/jobs/{id}", guard(http.HandlerFunc(h.setJobStatus)))
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}

	dashboard, err := h.service.Dashboard(r.Context(), userID)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, dashboard)
}

func (h *Handler) topApplicants(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}

	list, err := h.service.TopApplicants(r.Context(), userID)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, list)
}

func (h *Handler) jobs(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}
	items, err := h.service.Jobs(r.Context(), userID)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) createJob(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}
	var in CreateJobInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, platform.ErrValidation("invalid request body"))
		return
	}
	item, err := h.service.CreateJob(r.Context(), userID, in)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) applications(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}
	items, err := h.service.Applications(r.Context(), userID)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) updateApplication(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}
	id, err := platform.ParseID(r.PathValue("id"), "application")
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, platform.ErrValidation("invalid request body"))
		return
	}
	if err := h.service.UpdateApplication(r.Context(), userID, id, in.Status); err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": in.Status})
}

func (h *Handler) setJobStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}
	jobID, err := platform.ParseID(r.PathValue("id"), "job")
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	// {"status": ...} opens/closes the job; {"title", "location",
	// "description"} edits its details; both may be sent together.
	var body struct {
		Status      string  `json:"status"`
		Title       *string `json:"title"`
		Location    string  `json:"location"`
		Description string  `json:"description"`
	}
	if err := platform.DecodeJSON(r, &body); err != nil {
		platform.WriteError(w, platform.ErrValidation("invalid JSON body"))
		return
	}
	if body.Title != nil {
		in := CreateJobInput{Title: *body.Title, Location: body.Location, Description: body.Description}
		if err := h.service.UpdateJob(r.Context(), userID, jobID, in); err != nil {
			platform.WriteError(w, err)
			return
		}
		if body.Status == "" {
			platform.WriteJSON(w, http.StatusOK, map[string]string{"title": strings.TrimSpace(*body.Title)})
			return
		}
	}
	if err := h.service.SetJobStatus(r.Context(), userID, jobID, body.Status); err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": body.Status})
}

// RegisterJobBoard mounts the learner-facing job board: the open job list is
// public; listing your applications and applying need a signed-in user.
func (h *Handler) RegisterJobBoard(mux *http.ServeMux, signedIn func(http.Handler) http.Handler) {
	mux.HandleFunc("GET /api/v1/jobs", h.openJobs)
	mux.Handle("GET /api/v1/me/job-applications", signedIn(http.HandlerFunc(h.myApplications)))
	mux.Handle("POST /api/v1/jobs/{id}/apply", signedIn(http.HandlerFunc(h.apply)))
}

func (h *Handler) openJobs(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 200 {
		limit = v
	}
	jobs, err := h.service.OpenJobs(r.Context(), limit)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, jobs)
}

func (h *Handler) myApplications(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}
	ids, err := h.service.AppliedJobIDs(r.Context(), userID)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"job_ids": ids})
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		platform.WriteError(w, platform.ErrUnauthorized)
		return
	}
	jobID, err := platform.ParseID(r.PathValue("id"), "job")
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	id, err := h.service.Apply(r.Context(), userID, jobID)
	if err != nil {
		platform.WriteError(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, map[string]int64{"application_id": id})
}
