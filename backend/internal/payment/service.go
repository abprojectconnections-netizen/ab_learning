package payment

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxCoursesPerOrder = 20

var allowedMethods = map[string]bool{"card": true, "promptpay": true}

type Service struct {
	repo          *Repository
	gw            Gateway
	now           func() time.Time
	returnOrigins map[string]bool
}

// WithReturnOrigins sets the origins (scheme://host[:port]) a return_url may
// point to. Without any, return_url is refused, so the hosted payment page can
// never be used as an open redirect.
func (s *Service) WithReturnOrigins(origins []string) *Service {
	s.returnOrigins = map[string]bool{}
	for _, o := range origins {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" && o != "*" {
			s.returnOrigins[o] = true
		}
	}
	return s
}

func (s *Service) validateReturnURL(raw string) error {
	if raw == "" {
		return nil
	}
	if len(raw) > 1000 {
		return invalid("return_url is too long")
	}
	u, err := url.Parse(strings.ReplaceAll(raw, "{order_id}", "0"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return invalid("return_url must be an absolute http(s) URL")
	}
	if !s.returnOrigins[u.Scheme+"://"+u.Host] {
		return invalid("return_url origin is not allowed")
	}
	return nil
}

func NewService(repo *Repository, gw Gateway) *Service {
	return &Service{repo: repo, gw: gw, now: func() time.Time { return time.Now().UTC() }}
}

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrValidation, msg) }

// ValidateCheckout normalises and checks a purchase request.
func ValidateCheckout(key string, in *CheckoutInput) error {
	key = strings.TrimSpace(key)
	if len(key) < 8 || len(key) > 128 {
		return invalid("Idempotency-Key header (8-128 characters) is required")
	}
	if len(in.CourseIDs) == 0 || len(in.CourseIDs) > maxCoursesPerOrder {
		return invalid(fmt.Sprintf("course_ids must contain 1-%d courses", maxCoursesPerOrder))
	}
	seen := map[int64]bool{}
	for _, id := range in.CourseIDs {
		if id <= 0 {
			return invalid("course_ids must be positive")
		}
		if seen[id] {
			return invalid("course_ids must not contain duplicates")
		}
		seen[id] = true
	}
	if in.Method == "" {
		in.Method = "card"
	}
	if !allowedMethods[in.Method] {
		return invalid("method must be card or promptpay")
	}
	return nil
}

func (s *Service) Checkout(ctx context.Context, userID int64, key string, in CheckoutInput) (CheckoutResult, bool, error) {
	if err := ValidateCheckout(key, &in); err != nil {
		return CheckoutResult{}, false, err
	}
	if err := s.validateReturnURL(in.ReturnURL); err != nil {
		return CheckoutResult{}, false, err
	}
	ref, err := s.gw.NewReference()
	if err != nil {
		return CheckoutResult{}, false, err
	}
	out, replayed, err := s.repo.Checkout(ctx, userID, strings.TrimSpace(key), in, ref)
	if err != nil {
		return out, replayed, err
	}
	prep, err := s.gw.Prepare(ctx, PrepareInput{
		Reference: out.ProviderRef, OrderCode: out.OrderCode,
		AmountMinor: cents(out.Amount), Currency: out.Currency, Method: in.Method,
		ReturnURL: strings.ReplaceAll(in.ReturnURL, "{order_id}", strconv.FormatInt(out.OrderID, 10)),
	})
	if err != nil {
		return CheckoutResult{}, false, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	out.Provider = s.gw.Name()
	out.ClientSecret = prep.ClientSecret
	out.CheckoutURL = prep.CheckoutURL
	return out, replayed, nil
}

// SignatureHeader is the header the configured gateway signs webhooks with.
func (s *Service) SignatureHeader() string { return s.gw.SignatureHeaderName() }

// HandleWebhook authenticates the delivery, then applies it exactly once.
func (s *Service) HandleWebhook(ctx context.Context, body []byte, signature string) (Outcome, error) {
	ev, err := s.gw.ParseWebhook(body, signature, s.now())
	if err != nil {
		return "", err
	}
	return s.repo.ApplyEvent(ctx, s.gw.Name(), ev, body)
}
