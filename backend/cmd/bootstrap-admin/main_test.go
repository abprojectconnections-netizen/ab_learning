package main

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

const countSuper = `SELECT COUNT\(\*\) FROM users u JOIN roles r ON r.id = u.role_id WHERE r.code = 'SUPER_ADMIN'`

func TestBootstrapRejectsBadInput(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()
	for _, c := range []struct{ email, pw string }{
		{"", "a-long-enough-password"},
		{"Owner <owner@example.com>", "a-long-enough-password"},
		{"owner@example.com", "short"},
		{"owner@example.com", "Password123!"},
	} {
		if err := bootstrap(db, c.email, c.pw); err == nil {
			t.Errorf("bootstrap(%q, %q) must be refused", c.email, c.pw)
		}
	}
}

func TestBootstrapRefusesWhenSuperAdminExists(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery(countSuper).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	if err := bootstrap(db, "owner@example.com", "a-long-enough-password"); !errors.Is(err, errExists) {
		t.Fatalf("err = %v, want errExists", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBootstrapCreatesFirstSuperAdmin(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery(countSuper).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE email = \?`).WithArgs("owner@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO users`).WillReturnResult(sqlmock.NewResult(42, 1))
	mock.ExpectExec(`INSERT INTO profiles`).WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if err := bootstrap(db, "owner@example.com", "a-long-enough-password"); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
