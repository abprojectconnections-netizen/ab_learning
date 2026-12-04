package auth

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ablearning/api/internal/firebaseauth"
	"github.com/ablearning/api/internal/security"
)

var (
	// ErrFirebaseDisabled means FIREBASE_PROJECT_ID is not configured.
	ErrFirebaseDisabled = errors.New("firebase sign-in is not enabled")
	// ErrFirebaseToken covers any ID token the verifier rejects.
	ErrFirebaseToken = errors.New("invalid firebase token")
	// ErrEmailNotVerified blocks linking an existing account to a Firebase
	// user whose email has not been verified (account takeover protection).
	ErrEmailNotVerified = errors.New("email is not verified")
	// ErrFirebaseLinkConflict means the email's account is already linked to
	// another Firebase user.
	ErrFirebaseLinkConflict = errors.New("account is linked to a different firebase user")
	// ErrFirebaseNoEmail rejects Firebase users without an email address.
	ErrFirebaseNoEmail = errors.New("firebase account has no email address")
)

// FirebaseLoginRequest exchanges a Firebase ID token for an API session.
// first_name/last_name are used only when a new account is created.
type FirebaseLoginRequest struct {
	IDToken   string `json:"id_token"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	meta      clientMeta
}

// WithFirebase enables POST /api/v1/auth/firebase with the given verifier.
func (s *Service) WithFirebase(v firebaseauth.Verifier) *Service {
	s.firebase = v
	return s
}

// FirebaseLogin signs in a Firebase user. Roles always come from MySQL:
//  1. a user already linked to the Firebase UID signs in;
//  2. otherwise an existing user with the same email is linked, but only
//     when Firebase reports the email as verified;
//  3. otherwise a new LEARNER account is created and linked.
func (s *Service) FirebaseLogin(ctx context.Context, req FirebaseLoginRequest) (AuthTokenResponse, error) {
	if s.firebase == nil {
		return AuthTokenResponse{}, ErrFirebaseDisabled
	}
	id, err := s.firebase.Verify(ctx, strings.TrimSpace(req.IDToken))
	if err != nil {
		return AuthTokenResponse{}, ErrFirebaseToken
	}
	if id.Email == "" {
		return AuthTokenResponse{}, ErrFirebaseNoEmail
	}

	u, err := s.firebaseUser(id, req)
	if err != nil {
		return AuthTokenResponse{}, err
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

func (s *Service) firebaseUser(id firebaseauth.Identity, req FirebaseLoginRequest) (userRow, error) {
	u, err := s.repo.ByFirebaseUID(id.UID)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return userRow{}, err
	}

	existing, err := s.repo.ByEmail(id.Email)
	switch {
	case err == nil:
		if !id.EmailVerified {
			return userRow{}, ErrEmailNotVerified
		}
		linked, err := s.repo.LinkFirebaseUID(existing.ID, id.UID)
		if err != nil {
			return userRow{}, err
		}
		if !linked {
			return userRow{}, ErrFirebaseLinkConflict
		}
		return s.repo.ByID(existing.ID)
	case !errors.Is(err, ErrNotFound):
		return userRow{}, err
	}

	first, last := firebaseNames(id, req)
	// Password login stays unusable until the user sets one via reset.
	random, err := security.RandomToken(32)
	if err != nil {
		return userRow{}, err
	}
	hash, err := security.HashPassword(random)
	if err != nil {
		return userRow{}, err
	}
	newID, err := s.repo.CreateFirebaseUser(id.UID, id.Email, id.EmailVerified, first, last, hash)
	if errors.Is(err, ErrEmailTaken) {
		// A concurrent request created or linked the account first.
		if u, err := s.repo.ByFirebaseUID(id.UID); err == nil {
			return u, nil
		}
		return userRow{}, ErrFirebaseLinkConflict
	}
	if err != nil {
		return userRow{}, err
	}
	return s.repo.ByID(newID)
}

// firebaseNames prefers names sent by the app, then the Firebase display
// name, then the email's local part. Each part is at most 100 characters.
func firebaseNames(id firebaseauth.Identity, req FirebaseLoginRequest) (string, string) {
	first, last := strings.TrimSpace(req.FirstName), strings.TrimSpace(req.LastName)
	if first == "" && last == "" && id.Name != "" {
		parts := strings.Fields(id.Name)
		first = parts[0]
		last = strings.Join(parts[1:], " ")
	}
	if first == "" {
		first = strings.SplitN(id.Email, "@", 2)[0]
	}
	return truncateRunes(first, 100), truncateRunes(last, 100)
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
