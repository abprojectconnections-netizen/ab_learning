package main

import (
	"context"
	"errors"
	"github.com/ablearning/api/internal/mailer"
	"github.com/ablearning/api/internal/media"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ablearning/api/internal/admin"
	"github.com/ablearning/api/internal/auth"
	"github.com/ablearning/api/internal/certificate"
	"github.com/ablearning/api/internal/clientip"
	"github.com/ablearning/api/internal/config"
	"github.com/ablearning/api/internal/corporate"
	"github.com/ablearning/api/internal/courses"
	"github.com/ablearning/api/internal/database"
	"github.com/ablearning/api/internal/discussion"
	"github.com/ablearning/api/internal/employer"
	"github.com/ablearning/api/internal/firebaseauth"
	"github.com/ablearning/api/internal/home"
	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/instructor"
	"github.com/ablearning/api/internal/learning"
	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/notification"
	"github.com/ablearning/api/internal/order"
	"github.com/ablearning/api/internal/payment"
	"github.com/ablearning/api/internal/platform"
	"github.com/ablearning/api/internal/quiz"
	"github.com/ablearning/api/internal/report"
	"github.com/ablearning/api/internal/review"
	"github.com/ablearning/api/internal/security"
)

type accessTokenVerifier struct {
	secret string
}

func (v accessTokenVerifier) Verify(token string) (int64, string, error) {
	claims, err := security.ParseToken(v.secret, token, "access")
	return claims.Sub, claims.Role, err
}

// maxImageMB caps image uploads (course covers, avatars).
const maxImageMB = 5

func main() {
	cfg := config.Load()

	if err := database.Migrate(cfg.DBDSN, cfg.MigrationsDir); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	db, err := database.Open(cfg.DBDSN)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()

	if cfg.SeedDev {
		if cfg.Env == "production" {
			log.Fatal("SEED_DEV must not be enabled in production")
		}
		if err := database.SeedDev(db); err != nil {
			log.Fatalf("seed: %v", err)
		}
		if created, err := database.EnsureDevSuperAdmin(db, "superadmin@ablearning.co"); err != nil {
			log.Fatalf("seed super admin: %v", err)
		} else if created {
			log.Printf("dev seed: created superadmin@ablearning.co")
		}
	}

	mux := http.NewServeMux()
	// Routes registered with RequirePermission check role_permissions.
	guard := middleware.Guard{Secret: cfg.JWTSecret, Perms: admin.NewPermissionChecker(db)}
	protected := platform.RequireAuth(accessTokenVerifier{secret: cfg.JWTSecret})
	learningRepo := learning.NewRepository(db)
	certificateRepo := certificate.NewSQLRepository(db)

	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	ttl := time.Duration(cfg.MediaURLTTLMinutes) * time.Minute
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	mediaSigner := media.NewSigner(cfg.JWTSecret, ttl)
	media.Configure(mediaSigner)

	authSvc := auth.NewService(auth.NewRepository(db), cfg.JWTSecret)
	switch {
	case cfg.SMTPHost != "":
		sender, err := mailer.NewSMTP(mailer.Config{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort,
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
			From: cfg.SMTPFrom, TLS: cfg.SMTPTLS,
		})
		if err != nil {
			log.Fatal(err)
		}
		authSvc.WithResetNotifier(mailer.ResetNotifier(sender, cfg.AppPublicURL))
		log.Printf("auth: password reset emails via SMTP %s:%s (tls=%s)", cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPTLS)
	case cfg.Env == "dev" || cfg.Env == "test":
		// Local/test without a mail server: the token is logged.
		authSvc.WithResetNotifier(func(email, token string) {
			log.Printf("DEV password reset token for %s: %s", email, token)
		})
	default:
		log.Printf("auth: SMTP_HOST not set; password reset emails are not delivered")
	}
	switch {
	case cfg.FirebaseProjectID == "":
		log.Printf("auth: FIREBASE_PROJECT_ID not set; Firebase sign-in is disabled")
	case cfg.FirebaseAuthEmulatorHost != "":
		authSvc.WithFirebase(firebaseauth.EmulatorVerifier{ProjectID: cfg.FirebaseProjectID})
		log.Printf("auth: Firebase sign-in via the AUTH EMULATOR (%s) for project %s; unsigned tokens accepted (dev/test only)",
			cfg.FirebaseAuthEmulatorHost, cfg.FirebaseProjectID)
	default:
		authSvc.WithFirebase(firebaseauth.NewGoogleVerifier(cfg.FirebaseProjectID, nil))
		log.Printf("auth: Firebase sign-in enabled for project %s", cfg.FirebaseProjectID)
	}
	auth.Register(mux, guard, authSvc, auth.NewThrottle())
	notification.Register(mux, guard, notification.NewRepository(db))
	review.Register(mux, guard, review.NewRepository(db))
	discussion.Register(mux, guard, discussion.NewRepository(db))
	report.Register(mux, guard, report.NewRepository(db))
	order.Register(mux, guard, order.NewRepository(db))
	var paymentGateway payment.Gateway
	if cfg.PaymentWebhookSecret == "" {
		log.Printf("payments: PAYMENT_WEBHOOK_SECRET not set; checkout and payment webhooks are disabled")
	} else {
		var gw payment.Gateway
		var err error
		switch cfg.PaymentProvider {
		case "stripe":
			gw, err = payment.NewStripeGateway(cfg.PaymentMode, cfg.StripeSecretKey, cfg.PaymentWebhookSecret, cfg.StripeAPIBase)
		default:
			gw, err = payment.NewSandboxGateway(cfg.PaymentMode, cfg.PaymentWebhookSecret)
		}
		if err != nil {
			log.Fatalf("payments: %v", err)
		}
		paymentGateway = gw
		paymentSvc := payment.NewService(payment.NewRepository(db), gw).WithReturnOrigins(cfg.CheckoutReturnOrigins)
		payment.Register(mux, guard, paymentSvc)
		localEnv := cfg.Env == "dev" || cfg.Env == "test"
		if gw.Name() == payment.SandboxProvider && (localEnv || (cfg.Env == "staging" && cfg.SandboxPayEnabled)) {
			// Lets the app finish a sandbox checkout without a payment provider.
			payment.RegisterSandboxPay(mux, guard, paymentSvc)
			log.Printf("payments: POST /api/v1/sandbox/orders/{id}/pay enabled (%s only)", cfg.Env)
		}
		if gw.Name() == payment.StripeProvider {
			log.Printf("payments: STRIPE TEST MODE (test keys only, no real money moves)")
		} else {
			log.Printf("payments: SANDBOX mode (no real money moves)")
		}
	}
	courses.Register(mux, courses.NewService(courses.NewRepository(db)))
	home.NewHandler(home.NewService(home.NewRepository(db))).RegisterRoutes(mux, protected)
	learning.NewHandler(learning.NewService(learningRepo, learningRepo, certificateRepo)).RegisterRoutes(mux, protected)
	quiz.NewHandler(quiz.NewService(quiz.NewRepository(db), learningRepo)).RegisterRoutes(mux, protected)
	certificate.NewHTTPHandler(certificateRepo).RegisterRoutes(mux, protected)
	instructor.Register(mux, guard, instructor.NewService(instructor.NewRepository(db)), instructor.Uploader{
		Dir: cfg.UploadDir, MaxVideo: cfg.MaxVideoMB << 20, MaxImage: maxImageMB << 20,
	})

	// Any signed-in user can upload their own avatar (images only, 5 MB).
	avatarUploader := instructor.Uploader{Dir: cfg.UploadDir, MaxImage: maxImageMB << 20}
	mux.Handle("POST /api/v1/me/avatar", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		res, status, err := avatarUploader.Save(w, r, "image")
		if err != nil {
			httpx.Error(w, status, err.Error())
			return
		}
		u, err := authSvc.SetAvatar(p.UserID, res.URL)
		if err != nil {
			log.Printf("avatar: %v", err)
			httpx.Error(w, http.StatusInternalServerError, "internal error")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"avatar_url": u.AvatarURL})
	}))
	adminSvc := admin.NewService(admin.NewRepository(db))
	if refunder, ok := paymentGateway.(admin.ProviderRefunder); ok {
		adminSvc.WithRefunder(refunder)
		log.Printf("payments: admin refunds go through %s (test mode)", refunder.RefundProvider())
	}
	accessTTL, refreshTTL := auth.TokenLifetimes()
	adminSvc.WithFixedSettings(map[string]admin.FixedSetting{
		"payments.mode":             {Value: cfg.PaymentMode, Source: "env:PAYMENT_MODE"},
		"uploads.max_video_mb":      {Value: cfg.MaxVideoMB, Source: "env:MAX_VIDEO_MB"},
		"uploads.max_image_mb":      {Value: maxImageMB, Source: "code"},
		"auth.access_token_minutes": {Value: int(accessTTL.Minutes()), Source: "code"},
		"auth.refresh_token_days":   {Value: int(refreshTTL.Hours() / 24), Source: "code"},
	})
	admin.Register(mux, guard, adminSvc)
	corporate.Register(mux, guard, corporate.NewService(corporate.NewRepository(db)))
	employer.Register(mux, guard, db)

	// Uploaded media (Phase 3 local storage; Phase 4 moves to a video CDN).
	_ = os.MkdirAll(cfg.UploadDir, 0o755)
	// Lesson videos need a signed, expiring URL from the API; images are public.
	mux.Handle("GET /uploads/", mediaSigner.Protect(http.StripPrefix("/uploads/",
		http.FileServer(instructor.NoListFS{FS: http.Dir(cfg.UploadDir)}))))

	// Validated in config.Load.
	proxies, _ := clientip.Parse(cfg.TrustedProxies)
	if cfg.TrustedProxies != "" {
		log.Printf("client IP: trusting X-Forwarded-For from %s", cfg.TrustedProxies)
	}
	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: proxies.Middleware(middleware.Common(cfg.CORSAllowOrigin,
			platform.RateLimit(cfg.RateLimitRequests, time.Duration(cfg.RateLimitWindowSec)*time.Second)(mux))),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       0, // large video uploads
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("AB LEARNING API listening on :%s (env=%s)", cfg.Port, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
