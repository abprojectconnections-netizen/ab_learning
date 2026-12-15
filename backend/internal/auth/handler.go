package auth

import (
	"errors"
	"log"
	"net/http"

	"github.com/ablearning/api/internal/clientip"
	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/middleware"
)

type Handler struct {
	svc *Service
	t   *Throttle // nil: no auth-specific limits (tests)
}

// Register mounts the auth routes. Pass a Throttle (NewThrottle) to limit
// password guessing and reset-email abuse.
func Register(mux *http.ServeMux, guard middleware.Guard, svc *Service, throttle ...*Throttle) {
	h := &Handler{svc: svc}
	if len(throttle) > 0 {
		h.t = throttle[0]
	}
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.HandleFunc("POST /api/v1/auth/register", h.register)
	mux.HandleFunc("POST /api/v1/auth/firebase", h.firebaseLogin)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", h.logout)
	mux.Handle("POST /api/v1/auth/logout-all", guard.Require(h.logoutAll))
	mux.HandleFunc("POST /api/v1/auth/password/forgot", h.forgotPassword)
	mux.HandleFunc("POST /api/v1/auth/password/reset", h.resetPassword)
	mux.Handle("PUT /api/v1/me/password", guard.Require(h.changePassword))
	mux.Handle("GET /api/v1/me", guard.Require(h.me))
	mux.Handle("PUT /api/v1/me", guard.Require(h.updateMe))
	mux.Handle("GET /api/v1/me/instructor-application", guard.Require(h.instructorApplication))
	mux.Handle("POST /api/v1/me/instructor-application", guard.Require(h.applyInstructor))
}

// metaFrom records who is calling. The IP comes from clientip, which only
// believes X-Forwarded-For from a configured trusted proxy.
func metaFrom(r *http.Request) clientMeta {
	return clientMeta{UserAgent: r.UserAgent(), IP: clientip.From(r)}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	req.meta = metaFrom(r)
	account := normalizeEmail(req.Identifier)
	if h.t != nil {
		if d := max(h.t.loginIP.retryAfter(req.meta.IP), h.t.loginAccount.retryAfter(account)); d > 0 {
			log.Printf("auth: login throttled (ip=%s)", req.meta.IP)
			tooMany(w, d)
			return
		}
	}
	resp, err := h.svc.Login(req)
	if h.t != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			h.t.loginIP.add(req.meta.IP)
			h.t.loginAccount.add(account)
		} else if err == nil {
			h.t.loginAccount.reset(account)
		}
	}
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		httpx.Error(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, ErrAccountInactive):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	default:
		httpx.JSON(w, http.StatusOK, resp)
	}
}

func (h *Handler) firebaseLogin(w http.ResponseWriter, r *http.Request) {
	var req FirebaseLoginRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	req.meta = metaFrom(r)
	if h.t != nil {
		if d := h.t.loginIP.retryAfter(req.meta.IP); d > 0 {
			tooMany(w, d)
			return
		}
	}
	resp, err := h.svc.FirebaseLogin(r.Context(), req)
	if h.t != nil && errors.Is(err, ErrFirebaseToken) {
		h.t.loginIP.add(req.meta.IP)
	}
	switch {
	case errors.Is(err, ErrFirebaseDisabled):
		httpx.Error(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, ErrFirebaseToken):
		httpx.Error(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, ErrEmailNotVerified), errors.Is(err, ErrAccountInactive):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrFirebaseLinkConflict):
		httpx.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrFirebaseNoEmail):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		log.Printf("auth: firebase login failed: %v", err)
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	default:
		httpx.JSON(w, http.StatusOK, resp)
	}
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	req.meta = metaFrom(r)
	if h.t != nil {
		if d := h.t.register.retryAfter(req.meta.IP); d > 0 {
			tooMany(w, d)
			return
		}
		h.t.register.add(req.meta.IP)
	}
	resp, err := h.svc.Register(req)
	switch {
	case errors.Is(err, ErrValidation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, err.Error())
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	default:
		httpx.JSON(w, http.StatusCreated, resp)
	}
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := h.svc.Refresh(req.RefreshToken, metaFrom(r))
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	u, err := h.svc.Me(p.UserID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "user not found")
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	var req UpdateProfileRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := h.svc.UpdateMe(p.UserID, req)
	switch {
	case errors.Is(err, ErrValidation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "user not found")
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	default:
		httpx.JSON(w, http.StatusOK, toUserResponse(u))
	}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.Logout(req.RefreshToken); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	if err := h.svc.LogoutAll(p.UserID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// forgotPassword answers 202 whether or not the email exists.
func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req ForgotPasswordRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	send := true
	if h.t != nil {
		ip := clientip.From(r)
		if d := h.t.forgotIP.retryAfter(ip); d > 0 {
			tooMany(w, d)
			return
		}
		h.t.forgotIP.add(ip)
		// Per address: answer the same way, but stop sending more emails so
		// the endpoint cannot be used to flood someone's inbox.
		email := normalizeEmail(req.Email)
		if h.t.forgotEmail.retryAfter(email) > 0 {
			send = false
		} else {
			h.t.forgotEmail.add(email)
		}
	}
	if send {
		if err := h.svc.ForgotPassword(req.Email); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal error")
			return
		}
	}
	httpx.JSON(w, http.StatusAccepted, map[string]string{
		"message": "If the account exists, password reset instructions have been sent.",
	})
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req ResetPasswordRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := clientip.From(r)
	if h.t != nil {
		if d := h.t.resetIP.retryAfter(ip); d > 0 {
			tooMany(w, d)
			return
		}
	}
	err := h.svc.ResetPassword(req.Token, req.NewPassword)
	if h.t != nil && errors.Is(err, ErrInvalidResetToken) {
		h.t.resetIP.add(ip)
	}
	switch {
	case errors.Is(err, ErrValidation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrInvalidResetToken):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	var req ChangePasswordRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	err := h.svc.ChangePassword(p.UserID, req.CurrentPassword, req.NewPassword)
	switch {
	case errors.Is(err, ErrValidation):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrWrongPassword):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "user not found")
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
