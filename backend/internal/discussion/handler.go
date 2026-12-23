package discussion

import (
	"errors"
	"log"
	"net/http"

	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/middleware"
)

// ModeratePermission lets an admin role delete any question or answer.
const ModeratePermission = "discussion.moderate"

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrNotAllowed):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not found")
	default:
		log.Printf("discussion: %v", err)
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	}
}

func Register(mux *http.ServeMux, guard middleware.Guard, repo *Repository) {
	// adminMay reports whether an admin caller holds discussion.moderate.
	// SUPER_ADMIN always does, as with every permission check.
	adminMay := func(r *http.Request, p middleware.Principal) (bool, error) {
		if p.Role == middleware.RoleSuperAdmin || guard.Perms == nil {
			return isAdmin(p.Role), nil
		}
		if p.Role != middleware.RoleAdmin {
			return false, nil
		}
		return guard.Perms.RoleHasPermission(r.Context(), p.Role, ModeratePermission)
	}
	pathID := func(w http.ResponseWriter, r *http.Request) (int64, bool) {
		id, ok := httpx.PathID(r, "id")
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "invalid id")
		}
		return id, ok
	}
	page := func(r *http.Request) (limit, offset int) {
		limit = httpx.QueryInt(r, "limit", 20, 1, 100)
		return limit, (httpx.QueryInt(r, "page", 1, 1, 100000) - 1) * limit
	}

	mux.Handle("GET /api/v1/courses/{id}/questions", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		limit, offset := page(r)
		out, err := repo.List(r.Context(), id, p, r.URL.Query().Get("unanswered") == "true", limit, offset)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, out)
	}))
	mux.Handle("POST /api/v1/courses/{id}/questions", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var in QuestionInput
		if err := httpx.Decode(w, r, &in); err != nil {
			httpx.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := in.Validate(); err != nil {
			fail(w, err)
			return
		}
		q, err := repo.Ask(r.Context(), id, p, in)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.JSON(w, http.StatusCreated, q)
	}))
	mux.Handle("GET /api/v1/questions/{id}", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		t, err := repo.Get(r.Context(), id, p)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, t)
	}))
	mux.Handle("POST /api/v1/questions/{id}/answers", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var in AnswerInput
		if err := httpx.Decode(w, r, &in); err != nil {
			httpx.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := in.Validate(); err != nil {
			fail(w, err)
			return
		}
		a, err := repo.Reply(r.Context(), id, p, in)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.JSON(w, http.StatusCreated, a)
	}))
	mux.Handle("DELETE /api/v1/questions/{id}", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		may, err := adminMay(r, p)
		if err == nil {
			err = repo.DeleteQuestion(r.Context(), id, p, may)
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("DELETE /api/v1/answers/{id}", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		may, err := adminMay(r, p)
		if err == nil {
			err = repo.DeleteAnswer(r.Context(), id, p, may)
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("GET /api/v1/instructor/questions", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		limit, offset := page(r)
		out, err := repo.Inbox(r.Context(), p.UserID, r.URL.Query().Get("unanswered") == "true", limit, offset)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, out)
	}, middleware.RoleInstructor))
}
