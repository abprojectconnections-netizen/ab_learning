package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/config"
	"github.com/ablearning/api/internal/database"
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

func TestGuard(t *testing.T) {
	cases := []struct {
		name, env, dsn, allowStaging, password string
		wantErr                                bool
		wantPassword                           string
	}{
		{"production is always refused", "production", "u:p@tcp(mysql:3306)/db", "yes", "a-very-strong-password", true, ""},
		{"staging needs the opt-in", "staging", "u:p@tcp(mysql:3306)/db", "", "a-very-strong-password", true, ""},
		{"staging needs a strong password", "staging", "u:p@tcp(mysql:3306)/db", "yes", "short", true, ""},
		{"staging refuses the dev password", "staging", "u:p@tcp(mysql:3306)/db", "yes", database.DevPassword, true, ""},
		{"staging with opt-in", "staging", "u:p@tcp(db.example.test:3306)/db", "yes", "a-very-strong-password", false, "a-very-strong-password"},
		{"dev local uses the dev password", "dev", "u:p@tcp(127.0.0.1:3306)/db", "", "", false, database.DevPassword},
		{"dev remote is refused", "dev", "u:p@tcp(db.example.test:3306)/db", "", "", true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("ALLOW_STAGING_SEED", c.allowStaging)
			t.Setenv("SEED_PASSWORD", c.password)
			t.Setenv("ALLOW_REMOTE_SEED", "")
			pw, err := guard(config.Config{Env: c.env, DBDSN: c.dsn})
			if (err != nil) != c.wantErr || pw != c.wantPassword {
				t.Fatalf("guard = %q, %v", pw, err)
			}
		})
	}
}
