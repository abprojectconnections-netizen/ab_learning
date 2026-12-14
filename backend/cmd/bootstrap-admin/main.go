// Command bootstrap-admin creates the first SUPER_ADMIN account of a fresh
// database (production included, where cmd/seed refuses to run). It does
// nothing else, and refuses if any SUPER_ADMIN already exists, so it cannot
// be used to add or take over administrators later.
//
//	ADMIN_EMAIL=owner@example.com ADMIN_PASSWORD=... DB_DSN=... ab-bootstrap-admin
//
// deploy/staging/bootstrap-admin.sh prompts for the password so it never
// lands in shell history or .env.
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"

	"github.com/ablearning/api/internal/config"
	"github.com/ablearning/api/internal/database"
)

const minPassword = 12

var errExists = errors.New("a SUPER_ADMIN account already exists; manage administrators from the app")

func main() {
	cfg := config.Load()
	if err := database.Migrate(cfg.DBDSN, cfg.MigrationsDir); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	db, err := sql.Open("mysql", cfg.DBDSN)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	email := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if err := bootstrap(db, email, os.Getenv("ADMIN_PASSWORD")); err != nil {
		log.Fatalf("bootstrap refused: %v", err)
	}
	fmt.Printf("super admin %s created; sign in and change the password if it was shared\n", email)
}

// bootstrap validates the input and creates the first SUPER_ADMIN.
func bootstrap(db *sql.DB, email, password string) error {
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		return fmt.Errorf("ADMIN_EMAIL must be a plain e-mail address")
	}
	if len(password) < minPassword || password == database.DevPassword {
		return fmt.Errorf("ADMIN_PASSWORD must have at least %d characters and not be the dev password", minPassword)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users u JOIN roles r ON r.id = u.role_id WHERE r.code = 'SUPER_ADMIN'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return errExists
	}
	created, err := database.EnsureSuperAdmin(db, email, password)
	if err != nil {
		return err
	}
	if !created {
		return fmt.Errorf("not created: %s is already registered, or the SUPER_ADMIN role is missing", email)
	}
	return nil
}
