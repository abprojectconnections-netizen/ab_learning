// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"

	"github.com/ablearning/api/internal/clientip"
	"log"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env        string // dev | test | staging | production
	Port       string
	DBDSN      string
	JWTSecret  string
	UploadDir  string
	MaxVideoMB int64
	// MediaURLTTLMinutes is how long a signed lesson-video URL stays valid.
	MediaURLTTLMinutes int64
	// SandboxPayEnabled lets STAGING testers finish sandbox checkouts with
	// POST /api/v1/sandbox/orders/{id}/pay (always on in dev/test, never in
	// production). No real money moves: PAYMENT_MODE must be sandbox.
	SandboxPayEnabled  bool
	MigrationsDir      string
	SeedDev            bool
	CORSAllowOrigin    string
	RateLimitRequests  int
	RateLimitWindowSec int64
	// PaymentMode must be "sandbox"; live payments need explicit authorization
	// and a separate gateway implementation.
	PaymentMode          string
	PaymentWebhookSecret string
	// PaymentProvider is "sandbox" (built-in simulator) or "stripe" (test mode).
	PaymentProvider string
	StripeSecretKey string
	StripeAPIBase   string
	// CheckoutReturnOrigins are the app origins a hosted payment page may
	// return to (comma separated). Defaults to CORS_ALLOW_ORIGIN.
	CheckoutReturnOrigins []string
	// FirebaseProjectID enables POST /api/v1/auth/firebase: Firebase ID
	// tokens of this project are exchanged for API sessions. Empty disables it.
	FirebaseProjectID string
	// FirebaseAuthEmulatorHost accepts unsigned Auth Emulator tokens instead of
	// Google-signed ones. Only allowed for APP_ENV dev/test.
	FirebaseAuthEmulatorHost string
	// TrustedProxies lists reverse proxies (IPs/CIDRs, comma separated) whose
	// X-Forwarded-For header is believed when finding the client IP. Empty:
	// the socket address is used (direct exposure, local dev).
	TrustedProxies string
}

func Load() Config {
	env := get("APP_ENV", "dev")
	corsDefault := "http://localhost:3000"
	dsnDefault := "root:@tcp(127.0.0.1:3306)/ablearning?charset=utf8mb4&parseTime=true&loc=UTC"
	if env == "staging" || env == "production" {
		corsDefault = ""
		dsnDefault = ""
	}
	c := Config{
		Env:                  env,
		Port:                 get("PORT", "8080"),
		DBDSN:                get("DB_DSN", dsnDefault),
		JWTSecret:            os.Getenv("JWT_SECRET"),
		UploadDir:            get("UPLOAD_DIR", "./uploads"),
		MaxVideoMB:           getInt("MAX_VIDEO_MB", 500),
		MediaURLTTLMinutes:   getInt("MEDIA_URL_TTL_MINUTES", 120),
		MigrationsDir:        get("MIGRATIONS_DIR", "db/migrations"),
		SeedDev:              get("SEED_DEV", "false") == "true",
		CORSAllowOrigin:      get("CORS_ALLOW_ORIGIN", corsDefault),
		RateLimitRequests:    int(getInt("RATE_LIMIT_REQUESTS", 120)),
		RateLimitWindowSec:   getInt("RATE_LIMIT_WINDOW_SECONDS", 60),
		PaymentMode:          get("PAYMENT_MODE", "sandbox"),
		PaymentWebhookSecret: os.Getenv("PAYMENT_WEBHOOK_SECRET"),
		PaymentProvider:      get("PAYMENT_PROVIDER", "sandbox"),
		StripeSecretKey:      os.Getenv("STRIPE_SECRET_KEY"),
		StripeAPIBase:        os.Getenv("STRIPE_API_BASE"),
	}
	c.SandboxPayEnabled = os.Getenv("SANDBOX_PAY_ENABLED") == "true"
	c.FirebaseProjectID = strings.TrimSpace(os.Getenv("FIREBASE_PROJECT_ID"))
	c.FirebaseAuthEmulatorHost = strings.TrimSpace(os.Getenv("FIREBASE_AUTH_EMULATOR_HOST"))
	c.TrustedProxies = strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	c.CheckoutReturnOrigins = splitList(get("CHECKOUT_RETURN_ORIGINS", c.CORSAllowOrigin))
	if c.JWTSecret == "" {
		if c.Env == "production" || c.Env == "staging" {
			log.Fatal("JWT_SECRET must be set when APP_ENV is staging or production")
		}
		log.Println("WARNING: JWT_SECRET not set — using an insecure development secret")
		c.JWTSecret = "dev-only-insecure-secret-change-me"
	}
	if err := c.Validate(); err != nil {
		log.Fatal(err)
	}
	return c
}

func (c Config) Validate() error {
	if c.MaxVideoMB <= 0 {
		return fmt.Errorf("MAX_VIDEO_MB must be positive")
	}
	if c.RateLimitRequests <= 0 || c.RateLimitWindowSec <= 0 {
		return fmt.Errorf("rate limit requests and window must be positive")
	}
	if c.PaymentMode != "sandbox" {
		return fmt.Errorf("PAYMENT_MODE must be \"sandbox\": live payments are not enabled")
	}
	switch c.PaymentProvider {
	case "", "sandbox":
	case "stripe":
		if c.StripeSecretKey == "" {
			return fmt.Errorf("STRIPE_SECRET_KEY must be set when PAYMENT_PROVIDER=stripe")
		}
		if !(strings.HasPrefix(c.StripeSecretKey, "sk_test_") || strings.HasPrefix(c.StripeSecretKey, "rk_test_")) {
			return fmt.Errorf("STRIPE_SECRET_KEY must be a Stripe TEST key (sk_test_/rk_test_): live keys are not allowed")
		}
	default:
		return fmt.Errorf("PAYMENT_PROVIDER must be \"sandbox\" or \"stripe\"")
	}
	proxies, err := clientip.Parse(c.TrustedProxies)
	if err != nil {
		return fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	if c.Env != "staging" && c.Env != "production" {
		return nil
	}
	if proxies.TrustsEverything() {
		return fmt.Errorf("TRUSTED_PROXIES must not trust every address in staging and production (clients could fake their IP)")
	}
	if c.FirebaseAuthEmulatorHost != "" {
		return fmt.Errorf("FIREBASE_AUTH_EMULATOR_HOST must not be set in staging and production (unsigned tokens)")
	}
	if c.Env == "production" && c.SandboxPayEnabled {
		return fmt.Errorf("SANDBOX_PAY_ENABLED must not be set in production")
	}
	if len(c.PaymentWebhookSecret) < 32 {
		return fmt.Errorf("PAYMENT_WEBHOOK_SECRET must contain at least 32 characters in staging and production")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must contain at least 32 characters in staging and production")
	}
	if c.DBDSN == "" {
		return fmt.Errorf("DB_DSN must be set in staging and production")
	}
	if c.SeedDev {
		return fmt.Errorf("SEED_DEV must be disabled in staging and production")
	}
	origins := splitList(c.CORSAllowOrigin)
	if len(origins) == 0 {
		return fmt.Errorf("CORS_ALLOW_ORIGIN must be an explicit origin in staging and production")
	}
	for _, o := range origins {
		if o == "*" || !strings.HasPrefix(o, "https://") {
			return fmt.Errorf("CORS_ALLOW_ORIGIN must list explicit https:// origins in staging and production (got %q)", o)
		}
	}
	return nil
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getInt(k string, def int64) int64 {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return def
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
