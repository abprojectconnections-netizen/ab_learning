package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSeedMainAccounts(t *testing.T) {
	ctx := context.Background()
	count := func(n int) *sqlmock.Rows { return sqlmock.NewRows([]string{"n"}).AddRow(n) }

	t.Run("skips without the SEED_DEV accounts", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE email = \?`).WithArgs(mainUser).WillReturnRows(count(0))
		seedMainAccounts(ctx, db, "hash")
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("applies only once", func(t *testing.T) {
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery(`FROM users WHERE email`).WithArgs(mainUser).WillReturnRows(count(1))
		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM courses WHERE slug = \?`).WithArgs(mainMarker).WillReturnRows(count(1))
		seedMainAccounts(ctx, db, "hash")
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("loads the file with the password hash", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "main.sql")
		if err := os.WriteFile(file, []byte("SET @pw = '{{PASSWORD_HASH}}';"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MAIN_SEED_FILE", file)
		db, mock, _ := sqlmock.New()
		defer db.Close()
		mock.ExpectQuery(`FROM users WHERE email`).WillReturnRows(count(1))
		mock.ExpectQuery(`FROM courses WHERE slug`).WillReturnRows(count(0))
		// sqlEscape turns ' into \' so the hash cannot break out of the string.
		mock.ExpectExec(regexp.QuoteMeta(`SET @pw = '$2a$10$it\'s';`)).WillReturnResult(sqlmock.NewResult(0, 0))
		seedMainAccounts(ctx, db, "$2a$10$it's")
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
