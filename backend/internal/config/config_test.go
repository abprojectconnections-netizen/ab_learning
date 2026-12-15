package config

import "testing"

func TestValidateRequiresProductionSecretsAndOrigins(t *testing.T) {
	valid := Config{
		Env:                  "production",
		DBDSN:                "app:secret@tcp(db:3306)/ablearning?parseTime=true",
		JWTSecret:            "01234567890123456789012345678901",
		CORSAllowOrigin:      "https://app.example.com",
		MaxVideoMB:           500,
		RateLimitRequests:    120,
		RateLimitWindowSec:   60,
		PaymentMode:          "sandbox",
		PaymentWebhookSecret: "01234567890123456789012345678901",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid production config rejected: %v", err)
	}
	two := valid
	two.CORSAllowOrigin = "https://app.example.com, https://admin.example.com"
	if err := two.Validate(); err != nil {
		t.Fatalf("a list of https origins must be accepted: %v", err)
	}

	tests := []struct {
		name   string
		update func(*Config)
	}{
		{"short JWT secret", func(c *Config) { c.JWTSecret = "short" }},
		{"missing database DSN", func(c *Config) { c.DBDSN = "" }},
		{"seed data enabled", func(c *Config) { c.SeedDev = true }},
		{"wildcard CORS", func(c *Config) { c.CORSAllowOrigin = "*" }},
		{"missing CORS origin", func(c *Config) { c.CORSAllowOrigin = "" }},
		{"plain http CORS origin", func(c *Config) { c.CORSAllowOrigin = "http://app.example.com" }},
		{"wildcard in a CORS list", func(c *Config) { c.CORSAllowOrigin = "https://app.example.com, *" }},
		{"live payment mode", func(c *Config) { c.PaymentMode = "live" }},
		{"short payment webhook secret", func(c *Config) { c.PaymentWebhookSecret = "short" }},
		{"firebase auth emulator", func(c *Config) { c.FirebaseAuthEmulatorHost = "127.0.0.1:9099" }},
		{"sandbox pay endpoint", func(c *Config) { c.SandboxPayEnabled = true }},
		{"trust every proxy", func(c *Config) { c.TrustedProxies = "0.0.0.0/0" }},
		{"invalid trusted proxy", func(c *Config) { c.TrustedProxies = "caddy" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := valid
			test.update(&config)
			if err := config.Validate(); err == nil {
				t.Fatal("expected invalid production config to be rejected")
			}
		})
	}
}

func TestValidateRejectsLivePaymentsInEveryEnvironment(t *testing.T) {
	for _, env := range []string{"dev", "test", "staging", "production"} {
		c := Config{Env: env, MaxVideoMB: 1, RateLimitRequests: 1, RateLimitWindowSec: 1, PaymentMode: "live"}
		if err := c.Validate(); err == nil {
			t.Errorf("%s: PAYMENT_MODE=live must be rejected", env)
		}
	}
}

func TestValidatePaymentProvider(t *testing.T) {
	base := Config{Env: "dev", MaxVideoMB: 1, RateLimitRequests: 1, RateLimitWindowSec: 1, PaymentMode: "sandbox"}
	ok := []Config{base}
	for _, key := range []string{"sk_test_abc", "rk_test_abc"} {
		c := base
		c.PaymentProvider, c.StripeSecretKey = "stripe", key
		ok = append(ok, c)
	}
	for _, c := range ok {
		if err := c.Validate(); err != nil {
			t.Errorf("%+v: %v", c.PaymentProvider, err)
		}
	}
	for name, mut := range map[string]func(*Config){
		"unknown provider":   func(c *Config) { c.PaymentProvider = "paypal" },
		"stripe without key": func(c *Config) { c.PaymentProvider = "stripe" },
		"stripe live key":    func(c *Config) { c.PaymentProvider, c.StripeSecretKey = "stripe", "sk_live_abc" },
		"stripe publishable": func(c *Config) { c.PaymentProvider, c.StripeSecretKey = "stripe", "pk_test_abc" },
	} {
		c := base
		mut(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: must be rejected", name)
		}
	}
}

func TestFirebaseAuthEmulatorAllowedOnlyInDevAndTest(t *testing.T) {
	for _, env := range []string{"dev", "test"} {
		c := Config{Env: env, MaxVideoMB: 1, RateLimitRequests: 1, RateLimitWindowSec: 1,
			PaymentMode: "sandbox", FirebaseProjectID: "p", FirebaseAuthEmulatorHost: "127.0.0.1:9099"}
		if err := c.Validate(); err != nil {
			t.Fatalf("%s: emulator rejected: %v", env, err)
		}
	}
}

func TestSandboxPayAllowedInStaging(t *testing.T) {
	c := Config{
		Env: "staging", DBDSN: "app:secret@tcp(mysql:3306)/ab", JWTSecret: "01234567890123456789012345678901",
		CORSAllowOrigin: "https://app.staging.example.com", MaxVideoMB: 500, RateLimitRequests: 120,
		RateLimitWindowSec: 60, PaymentMode: "sandbox", PaymentWebhookSecret: "01234567890123456789012345678901",
		SandboxPayEnabled: true,
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("staging with SANDBOX_PAY_ENABLED rejected: %v", err)
	}
}

func TestTrustedProxies(t *testing.T) {
	dev := Config{Env: "dev", MaxVideoMB: 1, RateLimitRequests: 1, RateLimitWindowSec: 1, PaymentMode: "sandbox", TrustedProxies: "0.0.0.0/0"}
	if err := dev.Validate(); err != nil {
		t.Fatalf("dev may trust everything: %v", err)
	}
	dev.TrustedProxies = "not-an-ip"
	if err := dev.Validate(); err == nil {
		t.Fatal("an invalid proxy must be rejected in every environment")
	}
}
