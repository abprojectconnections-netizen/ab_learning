package auth

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/middleware"
)

var (
	// ErrAlreadyApplied: the user already has an instructor profile/application.
	ErrAlreadyApplied = errors.New("an instructor application already exists")
	// ErrNotLearner: only learners apply; other roles are managed by admins.
	ErrNotLearner = errors.New("only learners can apply to become instructors")
	// ErrApplicationText: the experience text is too short or too long.
	ErrApplicationText = errors.New("experience must be 20-2000 characters")
)

// InstructorApplication is the caller's application status:
// none | pending | approved.
type InstructorApplication struct {
	Status string `json:"status"`
}

// ApplicationStatus reads the caller's application: an instructors row with
// verified_at NULL is pending, with verified_at set it is approved.
func (r *Repository) ApplicationStatus(userID int64) (string, error) {
	var verified sql.NullTime
	err := r.db.QueryRow(`SELECT verified_at FROM instructors WHERE user_id = ?`, userID).Scan(&verified)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "none", nil
	case err != nil:
		return "", err
	case verified.Valid:
		return "approved", nil
	default:
		return "pending", nil
	}
}

// CreateApplication stores a pending application (one per user).
func (r *Repository) CreateApplication(userID int64, note string) error {
	_, err := r.db.Exec(`INSERT INTO instructors (user_id, application_note, applied_at, verified_at)
		VALUES (?, ?, UTC_TIMESTAMP(), NULL)`, userID, note)
	if isDuplicate(err) {
		return ErrAlreadyApplied
	}
	return err
}

// ApplyInstructor lets a learner apply; an admin approves it with
// POST /api/v1/admin/instructors/{id}/approve, which grants the INSTRUCTOR role.
func (s *Service) ApplyInstructor(userID int64, role, experience string) (InstructorApplication, error) {
	if role != middleware.RoleLearner {
		return InstructorApplication{}, ErrNotLearner
	}
	note := strings.TrimSpace(experience)
	if n := utf8.RuneCountInString(note); n < 20 || n > 2000 {
		return InstructorApplication{}, ErrApplicationText
	}
	if err := s.repo.CreateApplication(userID, note); err != nil {
		return InstructorApplication{}, err
	}
	return InstructorApplication{Status: "pending"}, nil
}

func (h *Handler) instructorApplication(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	status, err := h.svc.repo.ApplicationStatus(p.UserID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	httpx.JSON(w, http.StatusOK, InstructorApplication{Status: status})
}

func (h *Handler) applyInstructor(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	var req struct {
		Experience string `json:"experience"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := h.svc.ApplyInstructor(p.UserID, p.Role, req.Experience)
	switch {
	case errors.Is(err, ErrApplicationText):
		httpx.Error(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, ErrNotLearner):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrAlreadyApplied):
		httpx.Error(w, http.StatusConflict, err.Error())
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, "internal error")
	default:
		httpx.JSON(w, http.StatusCreated, out)
	}
}
