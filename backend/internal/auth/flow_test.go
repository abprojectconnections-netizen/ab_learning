package auth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

const flowSecret = "test-secret-test-secret-test-secret"

type authFlow struct {
	t    *testing.T
	mux  *http.ServeMux
	svc  *Service
	mock sqlmock.Sqlmock
}

func newAuthFlow(t *testing.T) *authFlow {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet sql expectations: %v", err)
		}
		db.Close()
	})
	svc := NewService(NewRepository(db), flowSecret)
	mux := http.NewServeMux()
	Register(mux, middleware.Guard{Secret: flowSecret}, svc)
	return &authFlow{t: t, mux: mux, svc: svc, mock: mock}
}

// post sends body; signedIn adds an access token for user 7.
func (f *authFlow) send(method, path, body string, signedIn bool) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "flow-test")
	if signedIn {
		tok, err := security.IssueToken(flowSecret, 7, "LEARNER", "access", time.Hour)
		if err != nil {
			f.t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func want(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, code, rec.Body.String())
	}
}

func mustHash(t *testing.T, pw string) string {
	t.Helper()
	h, err := security.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLoginHTTP(t *testing.T) {
	hash := mustHash(t, "Password123!")
	t.Run("issues tokens and stores only the refresh hash", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.email = \?`).WithArgs("a@x.test").WillReturnRows(activeUserRows(hash))
		f.mock.ExpectExec(`UPDATE users SET last_login_at`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO refresh_tokens`).
			WithArgs(int64(7), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "flow-test", "192.0.2.1").
			WillReturnResult(sqlmock.NewResult(1, 1))
		rec := f.send(http.MethodPost, "/api/v1/auth/login", `{"identifier":" A@X.test ","password":"Password123!"}`, false)
		want(t, rec, http.StatusOK)
		var out AuthTokenResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.AccessToken == "" || out.RefreshToken == "" || out.User.Email != "a@x.test" {
			t.Fatalf("unexpected login response: %+v", out)
		}
	})
	t.Run("wrong password", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnRows(activeUserRows(hash))
		want(t, f.send(http.MethodPost, "/api/v1/auth/login", `{"identifier":"a@x.test","password":"nope-nope"}`, false), http.StatusUnauthorized)
	})
	t.Run("unknown user looks the same", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnError(sql.ErrNoRows)
		want(t, f.send(http.MethodPost, "/api/v1/auth/login", `{"identifier":"b@x.test","password":"Password123!"}`, false), http.StatusUnauthorized)
	})
	t.Run("suspended account", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnRows(sqlmock.NewRows(userCols).
			AddRow(int64(7), "a@x.test", "LEARNER", "A", "S", "", "", hash, "suspended", false))
		want(t, f.send(http.MethodPost, "/api/v1/auth/login", `{"identifier":"a@x.test","password":"Password123!"}`, false), http.StatusForbidden)
	})
	t.Run("token store failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnRows(activeUserRows(hash))
		f.mock.ExpectExec(`UPDATE users SET last_login_at`).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`INSERT INTO refresh_tokens`).WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPost, "/api/v1/auth/login", `{"identifier":"a@x.test","password":"Password123!"}`, false), http.StatusInternalServerError)
	})
	t.Run("bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/login", `{`, false), http.StatusBadRequest)
	})
}

func expectCreateUser(mock sqlmock.Sqlmock, role string) {
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE email = \?`).WithArgs("new@x.test", "", "").
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	mock.ExpectExec(`INSERT INTO users`).WithArgs("new@x.test", nil, sqlmock.AnyArg(), role).WillReturnResult(sqlmock.NewResult(8, 1))
	mock.ExpectExec(`INSERT INTO profiles`).WithArgs(int64(8), "New", "User").WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestRegisterHTTP(t *testing.T) {
	t.Run("learner", func(t *testing.T) {
		f := newAuthFlow(t)
		expectCreateUser(f.mock, "LEARNER")
		f.mock.ExpectCommit()
		f.mock.ExpectQuery(`WHERE u.id = \?`).WithArgs(int64(8)).WillReturnRows(sqlmock.NewRows(userCols).
			AddRow(int64(8), "new@x.test", "LEARNER", "New", "User", "", "", "h", "active", false))
		f.mock.ExpectExec(`INSERT INTO refresh_tokens`).WillReturnResult(sqlmock.NewResult(1, 1))
		want(t, f.send(http.MethodPost, "/api/v1/auth/register",
			`{"email":"New@x.test","first_name":"New","last_name":"User","password":"Password123!"}`, false), http.StatusCreated)
	})
	t.Run("instructor gets an unverified instructor row", func(t *testing.T) {
		f := newAuthFlow(t)
		expectCreateUser(f.mock, "INSTRUCTOR")
		f.mock.ExpectExec(`INSERT INTO instructors \(user_id, verified_at\) VALUES \(\?, NULL\)`).WithArgs(int64(8)).
			WillReturnResult(sqlmock.NewResult(1, 1))
		f.mock.ExpectCommit()
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnRows(sqlmock.NewRows(userCols).
			AddRow(int64(8), "new@x.test", "INSTRUCTOR", "New", "User", "", "", "h", "active", false))
		f.mock.ExpectExec(`INSERT INTO refresh_tokens`).WillReturnResult(sqlmock.NewResult(1, 1))
		rec := f.send(http.MethodPost, "/api/v1/auth/register",
			`{"email":"new@x.test","first_name":"New","last_name":"User","password":"Password123!","role":"instructor"}`, false)
		want(t, rec, http.StatusCreated)
		if !strings.Contains(rec.Body.String(), `"instructor_verified":false`) {
			t.Errorf("body = %s", rec.Body.String())
		}
	})
	t.Run("email taken", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
		f.mock.ExpectRollback()
		want(t, f.send(http.MethodPost, "/api/v1/auth/register",
			`{"email":"new@x.test","first_name":"New","last_name":"User","password":"Password123!"}`, false), http.StatusConflict)
	})
	t.Run("admin self-registration refused", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/register",
			`{"email":"new@x.test","first_name":"New","last_name":"User","password":"Password123!","role":"ADMIN"}`, false), http.StatusUnprocessableEntity)
	})
	t.Run("database failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectBegin().WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPost, "/api/v1/auth/register",
			`{"email":"new@x.test","first_name":"New","last_name":"User","password":"Password123!"}`, false), http.StatusInternalServerError)
	})
	t.Run("bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/register", `{`, false), http.StatusBadRequest)
	})
}

func TestRefreshAndLogoutHTTP(t *testing.T) {
	t.Run("unknown refresh token", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`SELECT id, user_id, family_id`).WillReturnError(sql.ErrNoRows)
		f.mock.ExpectRollback()
		want(t, f.send(http.MethodPost, "/api/v1/auth/refresh", `{"refresh_token":"nope"}`, false), http.StatusUnauthorized)
	})
	t.Run("refresh bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/refresh", `{`, false), http.StatusBadRequest)
	})
	t.Run("logout revokes the family", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`SELECT family_id FROM refresh_tokens`).WithArgs(hashToken("tok")).
			WillReturnRows(sqlmock.NewRows([]string{"f"}).AddRow("fam-1"))
		f.mock.ExpectExec(`UPDATE refresh_tokens SET revoked_at = NOW\(\) WHERE family_id = \?`).WithArgs("fam-1").
			WillReturnResult(sqlmock.NewResult(0, 2))
		want(t, f.send(http.MethodPost, "/api/v1/auth/logout", `{"refresh_token":"tok"}`, false), http.StatusNoContent)
	})
	t.Run("logout database failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`SELECT family_id FROM refresh_tokens`).WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPost, "/api/v1/auth/logout", `{"refresh_token":"tok"}`, false), http.StatusInternalServerError)
	})
	t.Run("logout bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/logout", `{`, false), http.StatusBadRequest)
	})
	t.Run("logout everywhere", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectExec(`WHERE user_id = \? AND revoked_at IS NULL`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 3))
		want(t, f.send(http.MethodPost, "/api/v1/auth/logout-all", ``, true), http.StatusNoContent)
	})
	t.Run("logout everywhere needs a token", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/logout-all", ``, false), http.StatusUnauthorized)
	})
	t.Run("logout everywhere failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectExec(`UPDATE refresh_tokens`).WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPost, "/api/v1/auth/logout-all", ``, true), http.StatusInternalServerError)
	})
}

func TestMeHTTP(t *testing.T) {
	t.Run("returns profile", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.id = \?`).WithArgs(int64(7)).WillReturnRows(activeUserRows("h"))
		rec := f.send(http.MethodGet, "/api/v1/me", ``, true)
		want(t, rec, http.StatusOK)
		if strings.Contains(strings.ToLower(rec.Body.String()), "password") {
			t.Errorf("password hash leaked: %s", rec.Body.String())
		}
	})
	t.Run("deleted user", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnError(sql.ErrNoRows)
		want(t, f.send(http.MethodGet, "/api/v1/me", ``, true), http.StatusNotFound)
	})
	t.Run("update profile", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectExec(`INSERT INTO profiles`).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnRows(activeUserRows("h"))
		want(t, f.send(http.MethodPut, "/api/v1/me", `{"first_name":"Anan","last_name":"S","bio":"Hi"}`, true), http.StatusOK)
	})
	t.Run("update rejects external avatar", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPut, "/api/v1/me", `{"first_name":"A","last_name":"S","avatar_url":"https://evil.test/x.png"}`, true), http.StatusUnprocessableEntity)
	})
	t.Run("update for a missing user", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectExec(`INSERT INTO profiles`).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnError(sql.ErrNoRows)
		want(t, f.send(http.MethodPut, "/api/v1/me", `{"first_name":"A","last_name":"S"}`, true), http.StatusNotFound)
	})
	t.Run("update database failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectExec(`INSERT INTO profiles`).WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPut, "/api/v1/me", `{"first_name":"A","last_name":"S"}`, true), http.StatusInternalServerError)
	})
	t.Run("update bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPut, "/api/v1/me", `{`, true), http.StatusBadRequest)
	})
}

func TestSetAvatar(t *testing.T) {
	f := newAuthFlow(t)
	if _, err := f.svc.SetAvatar(7, "https://evil.test/a.png"); !errors.Is(err, ErrValidation) {
		t.Fatalf("external avatar: %v", err)
	}
	if _, err := f.svc.SetAvatar(7, ""); !errors.Is(err, ErrValidation) {
		t.Fatalf("empty avatar: %v", err)
	}
	f.mock.ExpectExec(`INSERT INTO profiles \(user_id, avatar_url\)`).WithArgs(int64(7), "/uploads/images/abc.png").
		WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnRows(activeUserRows("h"))
	if _, err := f.svc.SetAvatar(7, "/uploads/images/abc.png"); err != nil {
		t.Fatal(err)
	}
	f.mock.ExpectExec(`INSERT INTO profiles \(user_id, avatar_url\)`).WillReturnError(errors.New("down"))
	if _, err := f.svc.SetAvatar(7, "/uploads/images/abc.png"); err == nil {
		t.Fatal("want error")
	}
	f.mock.ExpectExec(`INSERT INTO profiles \(user_id, first_name, last_name\)`).WithArgs(int64(7), "A", "B").
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := f.svc.repo.UpdateProfileName(7, "A", "B"); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordResetHTTP(t *testing.T) {
	t.Run("forgot always 202", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnError(sql.ErrNoRows)
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/forgot", `{"email":"ghost@x.test"}`, false), http.StatusAccepted)
	})
	t.Run("forgot store failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.email = \?`).WillReturnRows(activeUserRows("h"))
		f.mock.ExpectBegin().WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/forgot", `{"email":"a@x.test"}`, false), http.StatusInternalServerError)
	})
	t.Run("forgot bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/forgot", `{`, false), http.StatusBadRequest)
	})
	t.Run("reset consumes token once", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`FROM password_resets`).WithArgs(hashToken("reset-tok")).
			WillReturnRows(sqlmock.NewRows([]string{"id", "uid", "exp"}).AddRow(3, 7, time.Now().Add(time.Hour)))
		f.mock.ExpectExec(`UPDATE password_resets SET used_at = NOW\(\) WHERE id = \?`).WithArgs(int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`UPDATE users SET password_hash = \?`).WithArgs(sqlmock.AnyArg(), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectExec(`UPDATE refresh_tokens SET revoked_at`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
		f.mock.ExpectCommit()
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/reset", `{"token":"reset-tok","new_password":"NewPassword1!"}`, false), http.StatusNoContent)
	})
	t.Run("expired reset token", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`FROM password_resets`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "uid", "exp"}).AddRow(3, 7, time.Now().Add(-time.Minute)))
		f.mock.ExpectRollback()
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/reset", `{"token":"old","new_password":"NewPassword1!"}`, false), http.StatusBadRequest)
	})
	t.Run("unknown reset token", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectBegin()
		f.mock.ExpectQuery(`FROM password_resets`).WillReturnError(sql.ErrNoRows)
		f.mock.ExpectRollback()
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/reset", `{"token":"x","new_password":"NewPassword1!"}`, false), http.StatusBadRequest)
	})
	t.Run("reset short password", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/reset", `{"token":"x","new_password":"short"}`, false), http.StatusUnprocessableEntity)
	})
	t.Run("reset database failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectBegin().WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/reset", `{"token":"x","new_password":"NewPassword1!"}`, false), http.StatusInternalServerError)
	})
	t.Run("reset bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPost, "/api/v1/auth/password/reset", `{`, false), http.StatusBadRequest)
	})
}

func TestChangePasswordHTTP(t *testing.T) {
	hash := mustHash(t, "Password123!")
	t.Run("wrong current password", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnRows(activeUserRows(hash))
		want(t, f.send(http.MethodPut, "/api/v1/me/password", `{"current_password":"nope-nope","new_password":"NewPassword1!"}`, true), http.StatusBadRequest)
	})
	t.Run("short new password", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPut, "/api/v1/me/password", `{"current_password":"Password123!","new_password":"x"}`, true), http.StatusUnprocessableEntity)
	})
	t.Run("missing user", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnError(sql.ErrNoRows)
		want(t, f.send(http.MethodPut, "/api/v1/me/password", `{"current_password":"Password123!","new_password":"NewPassword1!"}`, true), http.StatusNotFound)
	})
	t.Run("database failure", func(t *testing.T) {
		f := newAuthFlow(t)
		f.mock.ExpectQuery(`WHERE u.id = \?`).WillReturnRows(activeUserRows(hash))
		f.mock.ExpectBegin().WillReturnError(errors.New("down"))
		want(t, f.send(http.MethodPut, "/api/v1/me/password", `{"current_password":"Password123!","new_password":"NewPassword1!"}`, true), http.StatusInternalServerError)
	})
	t.Run("bad json", func(t *testing.T) {
		f := newAuthFlow(t)
		want(t, f.send(http.MethodPut, "/api/v1/me/password", `{`, true), http.StatusBadRequest)
	})
}
