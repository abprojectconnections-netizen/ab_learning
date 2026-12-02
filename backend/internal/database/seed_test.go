package database

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestLikeEscapesWildcards(t *testing.T) {
	if got := Like(`50%_off\`); got != `%50\%\_off\\%` {
		t.Fatalf("Like = %q", got)
	}
}

func TestEnsureDevSuperAdmin(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const email = "superadmin@example.test"

	// Already present: nothing written.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE email = \?`).WithArgs(email).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	if created, err := EnsureDevSuperAdmin(db, email); err != nil || created {
		t.Fatalf("existing: %v %v", created, err)
	}

	// Created with a hashed password and a profile.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO users`).WithArgs(email, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(42, 1))
	mock.ExpectExec(`INSERT INTO profiles`).WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if created, err := EnsureDevSuperAdmin(db, email); err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}

	// SUPER_ADMIN role missing (old schema): skipped, not an error.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users`).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO users`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	if created, err := EnsureDevSuperAdmin(db, email); err != nil || created {
		t.Fatalf("no role: %v %v", created, err)
	}

	// Lookup failure is reported.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users`).WillReturnError(errors.New("down"))
	if _, err := EnsureDevSuperAdmin(db, email); err == nil {
		t.Fatal("want error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
