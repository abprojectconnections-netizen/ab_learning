package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"github.com/ablearning/api/internal/firebaseauth"
	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

type fakeVerifier struct {
	id  firebaseauth.Identity
	err error
}

func (f fakeVerifier) Verify(context.Context, string) (firebaseauth.Identity, error) {
	return f.id, f.err
}

const testSecret = "test-secret-test-secret-test-secret"

func firebaseService(t *testing.T, id firebaseauth.Identity) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	svc, mock := newMockService(t)
	return svc.WithFirebase(fakeVerifier{id: id}), mock
}

func userRows(id int64, email, role, status string) *sqlmock.Rows {
	return sqlmock.NewRows(userCols).AddRow(id, email, role, "Ada", "Lee", "", "", "h", status, false)
}

func expectSession(mock sqlmock.Sqlmock, userID int64) {
	mock.ExpectExec("UPDATE users SET last_login_at").WithArgs(userID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO refresh_tokens").WillReturnResult(sqlmock.NewResult(1, 1))
}

var verifiedAda = firebaseauth.Identity{UID: "fb-1", Email: "ada@example.test", EmailVerified: true, Name: "Ada Lee"}

func TestFirebaseLoginDisabledWithoutVerifier(t *testing.T) {
	svc, _ := newMockService(t)
	if _, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "x"}); !errors.Is(err, ErrFirebaseDisabled) {
		t.Fatalf("err = %v, want ErrFirebaseDisabled", err)
	}
}

func TestFirebaseLoginRejectsInvalidToken(t *testing.T) {
	svc, mock := newMockService(t)
	svc.WithFirebase(fakeVerifier{err: firebaseauth.ErrInvalidToken})
	if _, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "bad"}); !errors.Is(err, ErrFirebaseToken) {
		t.Fatalf("err = %v, want ErrFirebaseToken", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFirebaseLoginRequiresEmail(t *testing.T) {
	svc, _ := firebaseService(t, firebaseauth.Identity{UID: "fb-1"})
	if _, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "t"}); !errors.Is(err, ErrFirebaseNoEmail) {
		t.Fatalf("err = %v, want ErrFirebaseNoEmail", err)
	}
}

func TestFirebaseLoginUsesLinkedAccountAndItsMySQLRole(t *testing.T) {
	svc, mock := firebaseService(t, verifiedAda)
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").
		WillReturnRows(userRows(9, "ada@example.test", "ADMIN", "active"))
	expectSession(mock, 9)

	resp, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "t"})
	if err != nil {
		t.Fatalf("FirebaseLogin: %v", err)
	}
	if resp.User.Role != "ADMIN" || resp.RefreshToken == "" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	c, err := security.ParseToken(testSecret, resp.AccessToken, "access")
	if err != nil || c.Sub != 9 || c.Role != "ADMIN" {
		t.Fatalf("access token claims = %+v, %v", c, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFirebaseLoginLinksExistingAccountWhenEmailVerified(t *testing.T) {
	svc, mock := firebaseService(t, verifiedAda)
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").WillReturnRows(sqlmock.NewRows(userCols))
	mock.ExpectQuery("WHERE u.email = ?").WithArgs("ada@example.test").
		WillReturnRows(userRows(4, "ada@example.test", "INSTRUCTOR", "active"))
	mock.ExpectExec("UPDATE users SET firebase_uid = \\?").WithArgs("fb-1", int64(4)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("WHERE u.id = ?").WithArgs(int64(4)).
		WillReturnRows(userRows(4, "ada@example.test", "INSTRUCTOR", "active"))
	expectSession(mock, 4)

	resp, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "t"})
	if err != nil {
		t.Fatalf("FirebaseLogin: %v", err)
	}
	if resp.User.ID != 4 || resp.User.Role != "INSTRUCTOR" {
		t.Fatalf("unexpected user: %+v", resp.User)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFirebaseLoginRefusesToLinkUnverifiedEmail(t *testing.T) {
	unverified := verifiedAda
	unverified.EmailVerified = false
	svc, mock := firebaseService(t, unverified)
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").WillReturnRows(sqlmock.NewRows(userCols))
	mock.ExpectQuery("WHERE u.email = ?").WithArgs("ada@example.test").
		WillReturnRows(userRows(4, "ada@example.test", "ADMIN", "active"))

	if _, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "t"}); !errors.Is(err, ErrEmailNotVerified) {
		t.Fatalf("err = %v, want ErrEmailNotVerified", err)
	}
	// No UPDATE was attempted: the account stays unlinked.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFirebaseLoginConflictWhenAccountLinkedElsewhere(t *testing.T) {
	svc, mock := firebaseService(t, verifiedAda)
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").WillReturnRows(sqlmock.NewRows(userCols))
	mock.ExpectQuery("WHERE u.email = ?").WithArgs("ada@example.test").
		WillReturnRows(userRows(4, "ada@example.test", "ADMIN", "active"))
	mock.ExpectExec("UPDATE users SET firebase_uid = \\?").WithArgs("fb-1", int64(4)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	if _, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "t"}); !errors.Is(err, ErrFirebaseLinkConflict) {
		t.Fatalf("err = %v, want ErrFirebaseLinkConflict", err)
	}
}

func TestFirebaseLoginCreatesLearnerForNewEmail(t *testing.T) {
	unverified := verifiedAda
	unverified.EmailVerified = false // a new account does not need verification
	svc, mock := firebaseService(t, unverified)
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").WillReturnRows(sqlmock.NewRows(userCols))
	mock.ExpectQuery("WHERE u.email = ?").WithArgs("ada@example.test").WillReturnRows(sqlmock.NewRows(userCols))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO users .* WHERE code = 'LEARNER'").
		WithArgs("ada@example.test", "fb-1", sqlmock.AnyArg(), nil).
		WillReturnResult(sqlmock.NewResult(11, 1))
	mock.ExpectExec("INSERT INTO profiles").WithArgs(int64(11), "Grace", "Hopper").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	mock.ExpectQuery("WHERE u.id = ?").WithArgs(int64(11)).
		WillReturnRows(userRows(11, "ada@example.test", "LEARNER", "active"))
	expectSession(mock, 11)

	resp, err := svc.FirebaseLogin(context.Background(),
		FirebaseLoginRequest{IDToken: "t", FirstName: " Grace ", LastName: "Hopper"})
	if err != nil {
		t.Fatalf("FirebaseLogin: %v", err)
	}
	if resp.User.Role != "LEARNER" {
		t.Fatalf("new accounts must be learners, got %q", resp.User.Role)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFirebaseLoginRaceFallsBackToLinkedAccount(t *testing.T) {
	svc, mock := firebaseService(t, verifiedAda)
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").WillReturnRows(sqlmock.NewRows(userCols))
	mock.ExpectQuery("WHERE u.email = ?").WithArgs("ada@example.test").WillReturnRows(sqlmock.NewRows(userCols))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO users").WillReturnError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry"})
	mock.ExpectRollback()
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").
		WillReturnRows(userRows(12, "ada@example.test", "LEARNER", "active"))
	expectSession(mock, 12)

	resp, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "t"})
	if err != nil || resp.User.ID != 12 {
		t.Fatalf("FirebaseLogin = %+v, %v", resp.User, err)
	}
}

func TestFirebaseLoginRejectsSuspendedAccount(t *testing.T) {
	svc, mock := firebaseService(t, verifiedAda)
	mock.ExpectQuery("WHERE u.firebase_uid = ?").WithArgs("fb-1").
		WillReturnRows(userRows(9, "ada@example.test", "LEARNER", "suspended"))
	if _, err := svc.FirebaseLogin(context.Background(), FirebaseLoginRequest{IDToken: "t"}); !errors.Is(err, ErrAccountInactive) {
		t.Fatalf("err = %v, want ErrAccountInactive", err)
	}
}

func TestFirebaseNames(t *testing.T) {
	cases := []struct {
		id          firebaseauth.Identity
		req         FirebaseLoginRequest
		first, last string
	}{
		{firebaseauth.Identity{Email: "a@x.test", Name: "Ada King Lovelace"}, FirebaseLoginRequest{}, "Ada", "King Lovelace"},
		{firebaseauth.Identity{Email: "a@x.test", Name: "Ada"}, FirebaseLoginRequest{FirstName: "Grace", LastName: "Hopper"}, "Grace", "Hopper"},
		{firebaseauth.Identity{Email: "somchai@x.test"}, FirebaseLoginRequest{}, "somchai", ""},
		{firebaseauth.Identity{Email: "a@x.test"}, FirebaseLoginRequest{FirstName: strings.Repeat("ก", 150)}, strings.Repeat("ก", 100), ""},
	}
	for _, c := range cases {
		first, last := firebaseNames(c.id, c.req)
		if first != c.first || last != c.last {
			t.Errorf("firebaseNames(%+v, %+v) = %q %q, want %q %q", c.id, c.req, first, last, c.first, c.last)
		}
	}
}

func TestFirebaseLoginHandlerStatusCodes(t *testing.T) {
	unverified := verifiedAda
	unverified.EmailVerified = false
	cases := []struct {
		name   string
		svc    func(t *testing.T) *Service
		status int
	}{
		{"disabled", func(t *testing.T) *Service { s, _ := newMockService(t); return s }, http.StatusServiceUnavailable},
		{"bad token", func(t *testing.T) *Service {
			s, _ := newMockService(t)
			return s.WithFirebase(fakeVerifier{err: firebaseauth.ErrInvalidToken})
		}, http.StatusUnauthorized},
		{"unverified link", func(t *testing.T) *Service {
			s, mock := firebaseService(t, unverified)
			mock.ExpectQuery("WHERE u.firebase_uid = ?").WillReturnRows(sqlmock.NewRows(userCols))
			mock.ExpectQuery("WHERE u.email = ?").WillReturnRows(userRows(4, "ada@example.test", "ADMIN", "active"))
			return s
		}, http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mux := http.NewServeMux()
			Register(mux, middleware.Guard{Secret: testSecret}, c.svc(t))
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/firebase", strings.NewReader(`{"id_token":"t"}`))
			req.Header.Set("Content-Type", "application/json")
			mux.ServeHTTP(rec, req)
			if rec.Code != c.status {
				t.Fatalf("status = %d (%s), want %d", rec.Code, rec.Body.String(), c.status)
			}
		})
	}
}
