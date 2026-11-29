package payment

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// StripeProvider is stored in payment_events.provider.
	StripeProvider = "stripe"
	// StripeSignatureHeader carries Stripe's webhook signature.
	StripeSignatureHeader = "Stripe-Signature"
	defaultStripeAPIBase  = "https://api.stripe.com"
)

// StripeGateway talks to Stripe in TEST MODE ONLY. It uses the REST API
// directly (no SDK dependency) and verifies webhooks with Stripe's scheme:
// HMAC-SHA256 over "<t>.<raw body>" with the endpoint's whsec_ secret.
type StripeGateway struct {
	secretKey     string
	webhookSecret []byte
	apiBase       string
	client        *http.Client
}

// NewStripeGateway refuses anything that is not a Stripe test-mode key.
func NewStripeGateway(mode, secretKey, webhookSecret, apiBase string) (*StripeGateway, error) {
	if mode != "sandbox" {
		return nil, fmt.Errorf("PAYMENT_MODE=%q is not supported: only \"sandbox\" (Stripe test mode) is allowed until live payments are explicitly authorized", mode)
	}
	if !IsStripeTestKey(secretKey) {
		return nil, fmt.Errorf("STRIPE_SECRET_KEY must be a Stripe TEST key (sk_test_... or rk_test_...); live keys are refused")
	}
	if !strings.HasPrefix(webhookSecret, "whsec_") || len(webhookSecret) < 16 {
		return nil, fmt.Errorf("PAYMENT_WEBHOOK_SECRET must be the Stripe endpoint signing secret (whsec_...)")
	}
	if apiBase == "" {
		apiBase = defaultStripeAPIBase
	}
	u, err := url.Parse(apiBase)
	if err != nil || (u.Scheme != "https" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		return nil, fmt.Errorf("STRIPE_API_BASE must be an https URL (or localhost for stripe-mock)")
	}
	return &StripeGateway{
		secretKey:     secretKey,
		webhookSecret: []byte(webhookSecret),
		apiBase:       strings.TrimRight(apiBase, "/"),
		client:        &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// IsStripeTestKey reports whether key is a Stripe test-mode secret or restricted key.
func IsStripeTestKey(key string) bool {
	return (strings.HasPrefix(key, "sk_test_") || strings.HasPrefix(key, "rk_test_")) && len(key) > len("sk_test_")
}

func (g *StripeGateway) Name() string                { return StripeProvider }
func (g *StripeGateway) SignatureHeaderName() string { return StripeSignatureHeader }

func (g *StripeGateway) NewReference() (string, error) {
	ref, err := (&SandboxGateway{}).NewReference()
	if err != nil {
		return "", err
	}
	return "abp_" + strings.TrimPrefix(ref, "sbx_"), nil
}

// Prepare creates (or, for the same reference, returns again) a PaymentIntent.
// Stripe's Idempotency-Key makes the retry return the same intent.
func (g *StripeGateway) Prepare(ctx context.Context, in PrepareInput) (Prepared, error) {
	if in.ReturnURL != "" {
		return g.prepareCheckoutSession(ctx, in)
	}
	form := url.Values{}
	form.Set("amount", strconv.FormatInt(in.AmountMinor, 10))
	form.Set("currency", strings.ToLower(in.Currency))
	form.Set("payment_method_types[]", in.Method)
	form.Set("metadata[reference]", in.Reference)
	form.Set("metadata[order_code]", in.OrderCode)
	form.Set("description", "AB Learning order "+in.OrderCode)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.apiBase+"/v1/payment_intents", strings.NewReader(form.Encode()))
	if err != nil {
		return Prepared{}, err
	}
	req.Header.Set("Authorization", "Bearer "+g.secretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", "checkout-"+in.Reference)

	res, err := g.client.Do(req)
	if err != nil {
		return Prepared{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Prepared{}, err
	}
	var pi struct {
		ID           string `json:"id"`
		ClientSecret string `json:"client_secret"`
		Livemode     bool   `json:"livemode"`
		Error        *struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &pi); err != nil {
		return Prepared{}, fmt.Errorf("stripe: unexpected response (HTTP %d)", res.StatusCode)
	}
	if res.StatusCode >= 300 || pi.Error != nil {
		msg := "unknown error"
		if pi.Error != nil {
			msg = pi.Error.Type + ": " + pi.Error.Message
		}
		return Prepared{}, fmt.Errorf("stripe: HTTP %d: %s", res.StatusCode, msg)
	}
	if pi.Livemode {
		return Prepared{}, ErrLiveMode
	}
	if pi.ID == "" || pi.ClientSecret == "" {
		return Prepared{}, fmt.Errorf("stripe: payment intent response is missing id or client_secret")
	}
	return Prepared{ProviderPaymentID: pi.ID, ClientSecret: pi.ClientSecret}, nil
}

// ParseWebhook verifies the Stripe signature before decoding, refuses
// live-mode events, and maps PaymentIntent events to provider-neutral ones.
func (g *StripeGateway) ParseWebhook(body []byte, header string, now time.Time) (Event, error) {
	if err := verify(g.webhookSecret, header, body, now); err != nil {
		return Event{}, err
	}
	var se struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Livemode bool   `json:"livemode"`
		Data     struct {
			Object struct {
				Object   string            `json:"object"`
				Amount   int64             `json:"amount"`
				Currency string            `json:"currency"`
				Metadata map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &se); err != nil {
		return Event{}, fmt.Errorf("%w: %v", ErrInvalidEvent, err)
	}
	if se.Livemode {
		return Event{}, ErrLiveMode
	}
	if se.ID == "" || len(se.ID) > 150 || se.Type == "" || len(se.Type) > 100 {
		return Event{}, fmt.Errorf("%w: id and type are required", ErrInvalidEvent)
	}
	typ := se.Type
	switch se.Type {
	case "payment_intent.succeeded":
		typ = "payment.succeeded"
	case "payment_intent.payment_failed", "payment_intent.canceled":
		typ = "payment.failed"
	}
	obj := se.Data.Object
	return Event{
		ID: se.ID, Type: typ,
		Data: EventData{Reference: obj.Metadata["reference"], Amount: obj.Amount, Currency: strings.ToUpper(obj.Currency)},
	}, nil
}

// RefundProvider names the provider whose payment events hold the PaymentIntent id.
func (g *StripeGateway) RefundProvider() string { return StripeProvider }

// RefundPayment refunds amountMinor of a PaymentIntent (test mode only).
func (g *StripeGateway) RefundPayment(ctx context.Context, paymentIntentID string, amountMinor int64, idempotencyKey string) (string, error) {
	if !strings.HasPrefix(paymentIntentID, "pi_") {
		return "", fmt.Errorf("stripe: %q is not a PaymentIntent id", paymentIntentID)
	}
	if amountMinor <= 0 {
		return "", fmt.Errorf("stripe: refund amount must be positive")
	}
	form := url.Values{}
	form.Set("payment_intent", paymentIntentID)
	form.Set("amount", strconv.FormatInt(amountMinor, 10))
	var out struct {
		ID       string `json:"id"`
		Status   string `json:"status"`
		Livemode bool   `json:"livemode"`
	}
	if err := g.post(ctx, "/v1/refunds", form, idempotencyKey, &out); err != nil {
		return "", err
	}
	if out.Livemode {
		return "", ErrLiveMode
	}
	if out.ID == "" || out.Status == "failed" || out.Status == "canceled" {
		return "", fmt.Errorf("stripe: refund was not accepted (status %q)", out.Status)
	}
	return out.ID, nil
}

// post sends a form-encoded request and decodes a successful JSON response.
func (g *StripeGateway) post(ctx context.Context, path string, form url.Values, idempotencyKey string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.apiBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.secretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", idempotencyKey)
	res, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	var e struct {
		Error *struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	if res.StatusCode >= 300 || e.Error != nil {
		msg := "unknown error"
		if e.Error != nil {
			msg = e.Error.Type + ": " + e.Error.Message
		}
		return fmt.Errorf("stripe: HTTP %d: %s", res.StatusCode, msg)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("stripe: unexpected response (HTTP %d)", res.StatusCode)
	}
	return nil
}

// prepareCheckoutSession creates a hosted Stripe Checkout page. The reference is
// copied onto the PaymentIntent, so payment_intent.* webhooks and refunds work
// exactly as for the direct PaymentIntent flow.
func (g *StripeGateway) prepareCheckoutSession(ctx context.Context, in PrepareInput) (Prepared, error) {
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", in.ReturnURL)
	form.Set("cancel_url", in.ReturnURL)
	form.Set("client_reference_id", in.Reference)
	form.Set("metadata[reference]", in.Reference)
	form.Set("payment_intent_data[metadata][reference]", in.Reference)
	form.Set("payment_intent_data[metadata][order_code]", in.OrderCode)
	form.Set("payment_method_types[0]", in.Method)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(in.Currency))
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(in.AmountMinor, 10))
	form.Set("line_items[0][price_data][product_data][name]", "AB Learning order "+in.OrderCode)
	var out struct {
		ID       string `json:"id"`
		URL      string `json:"url"`
		Livemode bool   `json:"livemode"`
	}
	if err := g.post(ctx, "/v1/checkout/sessions", form, "checkout-session-"+in.Reference, &out); err != nil {
		return Prepared{}, err
	}
	if out.Livemode {
		return Prepared{}, ErrLiveMode
	}
	if out.ID == "" || !strings.HasPrefix(out.URL, "https://") {
		return Prepared{}, fmt.Errorf("stripe: checkout session response is missing id or url")
	}
	return Prepared{ProviderPaymentID: out.ID, CheckoutURL: out.URL}, nil
}
