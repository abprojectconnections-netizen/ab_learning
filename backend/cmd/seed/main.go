// Command seed loads demo/test data (db/seed/demo_data.sql, then
// db/seed/main_accounts_data.sql for the *@ablearning.co accounts created by
// SEED_DEV) into a LOCAL or TEST database. Each file is applied once. It
// refuses database hosts that are not local unless ALLOW_REMOTE_SEED=yes.
//
// STAGING (acceptance testing only): with ALLOW_STAGING_SEED=yes and a strong
// SEED_PASSWORD it also creates the *@ablearning.co accounts, all with that
// password instead of the well-known dev one. PRODUCTION is always refused.
//
//	APP_ENV=dev DB_DSN=... go run ./cmd/seed
//	APP_ENV=staging ALLOW_STAGING_SEED=yes SEED_PASSWORD=... ab-seed
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/ablearning/api/internal/config"
	"github.com/ablearning/api/internal/database"
	"github.com/ablearning/api/internal/security"
)

const (
	marker     = "demo.learner01@example.test"
	mainMarker = "main-course-01"        // course slug created by main_accounts_data.sql
	mainUser   = "learner@ablearning.co" // created by the API when SEED_DEV=true
)

func main() {
	cfg := config.Load()
	password, err := guard(cfg)
	if err != nil {
		log.Fatalf("seed refused: %v", err)
	}

	if err := database.Migrate(cfg.DBDSN, cfg.MigrationsDir); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	file := os.Getenv("DEMO_SEED_FILE")
	if file == "" {
		file = "db/seed/demo_data.sql"
	}
	body, err := os.ReadFile(file)
	if err != nil {
		log.Fatalf("read %s: %v", file, err)
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}
	script := strings.ReplaceAll(string(body), "{{PASSWORD_HASH}}", sqlEscape(hash))

	dsn, err := mysql.ParseDSN(cfg.DBDSN)
	if err != nil {
		log.Fatalf("parse DB_DSN: %v", err)
	}
	dsn.MultiStatements = true
	dsn.ParseTime = true
	connector, err := mysql.NewConnector(dsn)
	if err != nil {
		log.Fatalf("connector: %v", err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	// Temp tables and @pw live on one connection.
	db.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if cfg.Env == "staging" {
		// SEED_DEV is forbidden in staging, so create the main accounts here,
		// before the demo data (SeedAccounts only runs on an empty users table).
		if err := database.SeedAccounts(db, password); err != nil {
			log.Fatalf("seed staging accounts: %v", err)
		}
		if _, err := database.EnsureSuperAdmin(db, "superadmin@ablearning.co", password); err != nil {
			log.Fatalf("seed staging super admin: %v", err)
		}
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE email = ?`, marker).Scan(&n); err != nil {
		log.Fatalf("check existing demo data: %v", err)
	}
	if n > 0 {
		fmt.Println("demo data already present")
	} else {
		if _, err := db.ExecContext(ctx, script); err != nil {
			// An open transaction on the connection is discarded when it closes.
			log.Fatalf("seed failed (nothing was committed): %v", err)
		}
		fmt.Println("demo data loaded")
	}
	if _, err := database.EnsureSuperAdmin(db, "demo.superadmin@example.test", password); err != nil {
		log.Fatalf("seed super admin: %v", err)
	}
	seedMainAccounts(ctx, db, hash)
}

// seedMainAccounts fills every menu of the *@ablearning.co accounts. It needs
// those accounts (SEED_DEV=true) and the demo data above, and runs once.
func seedMainAccounts(ctx context.Context, db *sql.DB, hash string) {
	var users, done int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE email = ?`, mainUser).Scan(&users); err != nil {
		log.Fatalf("check main accounts: %v", err)
	}
	if users == 0 {
		fmt.Println("main accounts not found (start the API once with SEED_DEV=true); skipping their data")
		return
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM courses WHERE slug = ?`, mainMarker).Scan(&done); err != nil {
		log.Fatalf("check main account data: %v", err)
	}
	if done > 0 {
		fmt.Println("main account data already present; nothing to do")
		return
	}
	file := os.Getenv("MAIN_SEED_FILE")
	if file == "" {
		file = "db/seed/main_accounts_data.sql"
	}
	body, err := os.ReadFile(file)
	if err != nil {
		log.Fatalf("read %s: %v", file, err)
	}
	script := strings.ReplaceAll(string(body), "{{PASSWORD_HASH}}", sqlEscape(hash))
	if _, err := db.ExecContext(ctx, script); err != nil {
		log.Fatalf("main account seed failed (nothing was committed): %v", err)
	}
	fmt.Println("main account data loaded")
}

// minSeedPassword is the shortest SEED_PASSWORD accepted for staging.
const minSeedPassword = 12

// guard decides whether seeding may run and returns the demo password.
func guard(cfg config.Config) (string, error) {
	switch cfg.Env {
	case "production":
		return "", fmt.Errorf("APP_ENV=production: demo data is never loaded into production")
	case "staging":
		if os.Getenv("ALLOW_STAGING_SEED") != "yes" {
			return "", fmt.Errorf("APP_ENV=staging: set ALLOW_STAGING_SEED=yes to load acceptance-test data")
		}
		pw := os.Getenv("SEED_PASSWORD")
		if len(pw) < minSeedPassword || pw == database.DevPassword {
			return "", fmt.Errorf("staging needs SEED_PASSWORD of at least %d characters (not the dev password)", minSeedPassword)
		}
		return pw, nil // staging has its own database server (compose service "mysql")
	}
	dsn, err := mysql.ParseDSN(cfg.DBDSN)
	if err != nil {
		return "", fmt.Errorf("parse DB_DSN: %w", err)
	}
	host := dsn.Addr
	local := strings.HasPrefix(host, "127.0.0.1") || strings.HasPrefix(host, "localhost") ||
		strings.HasPrefix(host, "[::1]") || strings.HasPrefix(host, "mysql:")
	if !local && os.Getenv("ALLOW_REMOTE_SEED") != "yes" {
		return "", fmt.Errorf("database host %q is not local (set ALLOW_REMOTE_SEED=yes only for a disposable test database)", host)
	}
	return database.DevPassword, nil
}

func sqlEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `'`, `\'`)
}
