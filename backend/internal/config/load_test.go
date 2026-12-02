package config

import (
	"reflect"
	"testing"
)

func TestLoadDefaultsForDev(t *testing.T) {
	for _, k := range []string{"APP_ENV", "PORT", "DB_DSN", "MAX_VIDEO_MB", "CHECKOUT_RETURN_ORIGINS", "CORS_ALLOW_ORIGIN", "PAYMENT_PROVIDER", "PAYMENT_MODE", "STRIPE_SECRET_KEY"} {
		t.Setenv(k, "")
	}
	t.Setenv("JWT_SECRET", "")
	c := Load()
	if c.Env != "dev" || c.Port != "8080" || c.MaxVideoMB != 500 || c.PaymentMode != "sandbox" || c.PaymentProvider != "sandbox" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.JWTSecret == "" {
		t.Error("dev must fall back to a (warned) development secret")
	}
	if !reflect.DeepEqual(c.CheckoutReturnOrigins, []string{"http://localhost:3000"}) {
		t.Errorf("return origins default to CORS origin, got %v", c.CheckoutReturnOrigins)
	}
}

func TestLoadReadsEnvironment(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("JWT_SECRET", "a-test-secret-that-is-long-enough-123")
	t.Setenv("PORT", "9090")
	t.Setenv("MAX_VIDEO_MB", "not-a-number")
	t.Setenv("MEDIA_URL_TTL_MINUTES", "30")
	t.Setenv("SEED_DEV", "true")
	t.Setenv("CHECKOUT_RETURN_ORIGINS", " https://a.test , ,https://b.test ")
	c := Load()
	if c.Port != "9090" || c.MaxVideoMB != 500 || c.MediaURLTTLMinutes != 30 || !c.SeedDev {
		t.Fatalf("unexpected config: %+v", c)
	}
	if !reflect.DeepEqual(c.CheckoutReturnOrigins, []string{"https://a.test", "https://b.test"}) {
		t.Errorf("origins = %v", c.CheckoutReturnOrigins)
	}
}
