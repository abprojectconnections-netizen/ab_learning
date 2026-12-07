package admin

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestUnlinkFirebaseClearsLinkAndAudits(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT firebase_uid FROM users WHERE id = \\? FOR UPDATE").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"firebase_uid"}).AddRow("old-fb-uid"))
	mock.ExpectExec("UPDATE users SET firebase_uid = NULL WHERE id = \\?").WithArgs(int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_logs").WithArgs(int64(1), "user.firebase_unlink", "user", int64(7), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := NewRepository(db).UnlinkFirebase(7, 1, "re-created Firebase account"); err != nil {
		t.Fatalf("UnlinkFirebase: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUnlinkFirebaseRejectsUnlinkedAndMissingAccounts(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT firebase_uid FROM users").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"firebase_uid"}).AddRow(nil))
	mock.ExpectRollback()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT firebase_uid FROM users").WithArgs(int64(8)).
		WillReturnRows(sqlmock.NewRows([]string{"firebase_uid"}))
	mock.ExpectRollback()

	repo := NewRepository(db)
	if err := repo.UnlinkFirebase(7, 1, "reason"); !errors.Is(err, ErrState) {
		t.Fatalf("not linked = %v, want ErrState", err)
	}
	if err := repo.UnlinkFirebase(8, 1, "reason"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing = %v, want ErrNotFound", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// Rejected before any database access (repo is nil).
func TestUnlinkFirebaseServiceGuards(t *testing.T) {
	s := &Service{}
	if _, err := s.UnlinkFirebase(5, 5, "my own account"); !errors.Is(err, ErrSelf) {
		t.Fatalf("self = %v, want ErrSelf", err)
	}
	for _, reason := range []string{"", "  ", "ab"} {
		if _, err := s.UnlinkFirebase(7, 5, reason); !errors.Is(err, ErrValidation) {
			t.Fatalf("reason %q = %v, want ErrValidation", reason, err)
		}
	}
}
