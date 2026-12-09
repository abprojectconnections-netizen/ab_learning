package auth

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ablearning/api/internal/firebaseauth"
	"github.com/ablearning/api/internal/security"
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrAccountInactive    = errors.New("account is suspended or deactivated")
	ErrValidation         = errors.New("validation failed")
)

type Service struct {
	repo     *Repository
	secret   string
	notify   ResetNotifier
	firebase firebaseauth.Verifier
}

func NewService(repo *Repository, secret string) *Service {
	return &Service{repo: repo, secret: secret}
}

// tokens issues a short-lived access JWT and an opaque refresh token. Only the
// SHA-256 hash of the refresh token is stored, in the given rotation family.
func (s *Service) tokens(u userRow, family string, meta clientMeta) (AuthTokenResponse, error) {
	access, err := security.IssueToken(s.secret, u.ID, u.Role, "access", accessTTL)
	if err != nil {
		return AuthTokenResponse{}, err
	}
	refresh, err := security.RandomToken(32)
	if err != nil {
		return AuthTokenResponse{}, err
	}
	if err := s.repo.CreateRefresh(u.ID, hashToken(refresh), family, time.Now().UTC().Add(refreshTTL), meta); err != nil {
		return AuthTokenResponse{}, err
	}
	return AuthTokenResponse{AccessToken: access, RefreshToken: refresh, User: toUserResponse(u.User)}, nil
}

func (s *Service) Login(req LoginRequest) (AuthTokenResponse, error) {
	identifier := strings.ToLower(strings.TrimSpace(req.Identifier))
	if identifier == "" || req.Password == "" {
		return AuthTokenResponse{}, ErrInvalidCredentials
	}
	u, err := s.repo.ByEmail(identifier)
	if err != nil {
		// Same error for unknown user and wrong password (no user enumeration).
		return AuthTokenResponse{}, ErrInvalidCredentials
	}
	if !security.VerifyPassword(req.Password, u.PasswordHash) {
		return AuthTokenResponse{}, ErrInvalidCredentials
	}
	if u.Status != "active" {
		return AuthTokenResponse{}, ErrAccountInactive
	}
	s.repo.TouchLogin(u.ID)
	family, err := newUUID()
	if err != nil {
		return AuthTokenResponse{}, err
	}
	return s.tokens(u, family, req.meta)
}

func (s *Service) Register(req RegisterRequest) (AuthTokenResponse, error) {
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Role = strings.ToUpper(strings.TrimSpace(req.Role))
	if _, err := mail.ParseAddress(req.Email); err != nil {
		return AuthTokenResponse{}, errors.Join(ErrValidation, errors.New("a valid email is required"))
	}
	if req.FirstName == "" || req.LastName == "" {
		return AuthTokenResponse{}, errors.Join(ErrValidation, errors.New("first_name and last_name are required"))
	}
	if utf8.RuneCountInString(req.FirstName) > 100 || utf8.RuneCountInString(req.LastName) > 100 {
		return AuthTokenResponse{}, errors.Join(ErrValidation, errors.New("names must be at most 100 characters"))
	}
	if len(req.Password) < 8 {
		return AuthTokenResponse{}, errors.Join(ErrValidation, errors.New("password must be at least 8 characters"))
	}
	// Public self-registration is intentionally limited to learner/instructor.
	if req.Role == "" {
		req.Role = "LEARNER"
	}
	if req.Role != "LEARNER" && req.Role != "INSTRUCTOR" {
		return AuthTokenResponse{}, errors.Join(ErrValidation, errors.New("role must be LEARNER or INSTRUCTOR"))
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return AuthTokenResponse{}, err
	}
	id, err := s.repo.CreateUser(req, hash, req.Role)
	if err != nil {
		return AuthTokenResponse{}, err
	}
	u, err := s.repo.ByID(id)
	if err != nil {
		return AuthTokenResponse{}, err
	}
	family, err := newUUID()
	if err != nil {
		return AuthTokenResponse{}, err
	}
	return s.tokens(u, family, req.meta)
}

func (s *Service) Me(id int64) (User, error) {
	u, err := s.repo.ByID(id)
	return u.User, err
}

// UpdateMe edits the signed-in user's display name and returns the fresh user.
func (s *Service) UpdateMe(id int64, req UpdateProfileRequest) (User, error) {
	first := strings.TrimSpace(req.FirstName)
	last := strings.TrimSpace(req.LastName)
	if first == "" || last == "" {
		return User{}, errors.Join(ErrValidation, errors.New("first_name and last_name are required"))
	}
	if utf8.RuneCountInString(first) > 100 || utf8.RuneCountInString(last) > 100 {
		return User{}, errors.Join(ErrValidation, errors.New("first_name and last_name must be at most 100 characters"))
	}
	if req.Bio != nil {
		b := strings.TrimSpace(*req.Bio)
		if utf8.RuneCountInString(b) > 2000 {
			return User{}, errors.Join(ErrValidation, errors.New("bio must be at most 2000 characters"))
		}
		req.Bio = &b
	}
	if req.AvatarURL != nil && !ValidAvatarURL(*req.AvatarURL) {
		return User{}, errors.Join(ErrValidation, errors.New("avatar_url must be an uploaded image (/uploads/images/...) or empty"))
	}
	if err := s.repo.UpdateProfile(id, first, last, req.Bio, req.AvatarURL); err != nil {
		return User{}, err
	}
	return s.Me(id)
}

var avatarPath = regexp.MustCompile(`^/uploads/images/[A-Za-z0-9_-]+\.(png|jpg|jpeg|gif|webp)$`)

// ValidAvatarURL accepts only images uploaded through this API (or "" to clear),
// so a profile can never point at an arbitrary external or script URL.
func ValidAvatarURL(u string) bool { return u == "" || avatarPath.MatchString(u) }

// SetAvatar stores the URL of an avatar the API has just uploaded.
func (s *Service) SetAvatar(id int64, url string) (User, error) {
	if !ValidAvatarURL(url) || url == "" {
		return User{}, errors.Join(ErrValidation, errors.New("invalid avatar"))
	}
	if err := s.repo.SetAvatar(id, url); err != nil {
		return User{}, err
	}
	return s.Me(id)
}

// TokenLifetimes returns the access and refresh token lifetimes (shown
// read-only on the admin settings screen).
func TokenLifetimes() (access, refresh time.Duration) { return accessTTL, refreshTTL }
