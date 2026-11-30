package payment

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	stripeKey     = "sk_test_unit_0123456789"
	stripeWhsec   = "whsec_unit_test_signing_secret"
	stripeSuccess = `{"id":"evt_1","type":"payment_intent.succeeded","livemode":false,"data":{"object":{"object":"payment_intent","id":"pi_1","amount":70000,"currency":"thb","metadata":{"reference":"abp_ref","order_code":"ORD-1"}}}}`
)

func TestNewStripeGatewayRefusesLiveAndBadConfig(t *testing.T) {
	cases := map[string][4]string{
		"live mode":           {"live", stripeKey, stripeWhsec, ""},
		"live secret key":     {"sandbox", "sk_live_abcdefghijkl", stripeWhsec, ""},
		"live restricted key": {"sandbox", "rk_live_abcdefghijkl", stripeWhsec, ""},
		"publishable key":     {"sandbox", "pk_test_abcdefghijkl", stripeWhsec, ""},
		"empty key":           {"sandbox", "", stripeWhsec, ""},
		"bare prefix":         {"sandbox", "sk_test_", stripeWhsec, ""},
		"not a whsec":         {"sandbox", stripeKey, "plain-secret-plain-secret", ""},
		"http api base":       {"sandbox", stripeKey, stripeWhsec, "http://api.stripe.com"},
	}
	for name, c := range cases {
		if _, err := NewStripeGateway(c[0], c[1], c[2], c[3]); err == nil {
			t.Errorf("%s: must be refused", name)
		}
	}
	for _, key := range []string{stripeKey, "rk_test_abcdefghijkl"} {
		if _, err := NewStripeGateway("sandbox", key, stripeWhsec, ""); err != nil {
			t.Errorf("test key %q refused: %v", key, err)
		}
	}
}

type fakeStripe struct {
	mu       sync.Mutex
	requests []*http.Request
	forms    []url.Values
	status   int
	body     string
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(raw))
	f.mu.Lock()
	f.requests = append(f.requests, r)
	f.forms = append(f.forms, form)
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.status)
	_, _ = io.WriteString(w, f.body)
}

func stripeGW(t *testing.T, f *fakeStripe) *StripeGateway {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	g, err := NewStripeGateway("sandbox", stripeKey, stripeWhsec, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestStripePrepareCreatesPaymentIntent(t *testing.T) {
	f := &fakeStripe{status: 200, body: `{"id":"pi_1","client_secret":"pi_1_secret_x","livemode":false,"status":"requires_payment_method"}`}
	g := stripeGW(t, f)

	p, err := g.Prepare(context.Background(), PrepareInput{Reference: "abp_ref", OrderCode: "ORD-1", AmountMinor: 70000, Currency: "THB", Method: "promptpay"})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if p.ProviderPaymentID != "pi_1" || p.ClientSecret != "pi_1_secret_x" {
		t.Fatalf("prepared: %+v", p)
	}
	r, form := f.requests[0], f.forms[0]
	if r.Method != "POST" || r.URL.Path != "/v1/payment_intents" {
		t.Fatalf("request %s %s", r.Method, r.URL.Path)
	}
	if r.Header.Get("Authorization") != "Bearer "+stripeKey || r.Header.Get("Idempotency-Key") != "checkout-abp_ref" {
		t.Fatalf("headers: %v", r.Header)
	}
	want := map[string]string{"amount": "70000", "currency": "thb", "payment_method_types[]": "promptpay", "metadata[reference]": "abp_ref", "metadata[order_code]": "ORD-1"}
	for k, v := range want {
		if form.Get(k) != v {
			t.Errorf("form %s = %q, want %q", k, form.Get(k), v)
		}
	}
}

func TestStripePrepareErrors(t *testing.T) {
	cases := map[string]*fakeStripe{
		"stripe error":       {status: 402, body: `{"error":{"type":"card_error","message":"declined"}}`},
		"not json":           {status: 500, body: `<html>`},
		"missing secret":     {status: 200, body: `{"id":"pi_1"}`},
		"live-mode response": {status: 200, body: `{"id":"pi_1","client_secret":"s","livemode":true}`},
	}
	for name, c := range cases {
		g := stripeGW(t, c)
		if _, err := g.Prepare(context.Background(), PrepareInput{Reference: "r", AmountMinor: 1000, Currency: "THB", Method: "card"}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestStripeParseWebhookMapsPaymentIntentEvents(t *testing.T) {
	g, _ := NewStripeGateway("sandbox", stripeKey, stripeWhsec, "")
	ev, err := g.ParseWebhook([]byte(stripeSuccess), Sign([]byte(stripeWhsec), t0, []byte(stripeSuccess)), t0)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if ev.ID != "evt_1" || ev.Type != "payment.succeeded" || ev.Data.Reference != "abp_ref" || ev.Data.Amount != 70000 || ev.Data.Currency != "THB" {
		t.Fatalf("event: %+v", ev)
	}
	for in, want := range map[string]string{
		"payment_intent.payment_failed": "payment.failed",
		"payment_intent.canceled":       "payment.failed",
		"charge.refunded":               "charge.refunded",
	} {
		body := strings.Replace(stripeSuccess, "payment_intent.succeeded", in, 1)
		ev, err := g.ParseWebhook([]byte(body), Sign([]byte(stripeWhsec), t0, []byte(body)), t0)
		if err != nil || ev.Type != want {
			t.Errorf("%s -> %q, %v; want %q", in, ev.Type, err, want)
		}
	}
}

func TestStripeParseWebhookRejectsForgedStaleAndLive(t *testing.T) {
	g, _ := NewStripeGateway("sandbox", stripeKey, stripeWhsec, "")
	body := []byte(stripeSuccess)
	if _, err := g.ParseWebhook(body, Sign([]byte("whsec_other_secret_value"), t0, body), t0); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("wrong secret: %v", err)
	}
	if _, err := g.ParseWebhook(body, Sign([]byte(stripeWhsec), t0.Add(-time.Hour), body), t0); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("stale: %v", err)
	}
	tampered := []byte(strings.Replace(stripeSuccess, "70000", "1", 1))
	if _, err := g.ParseWebhook(tampered, Sign([]byte(stripeWhsec), t0, body), t0); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("tampered: %v", err)
	}
	live := []byte(strings.Replace(stripeSuccess, `"livemode":false`, `"livemode":true`, 1))
	if _, err := g.ParseWebhook(live, Sign([]byte(stripeWhsec), t0, live), t0); !errors.Is(err, ErrLiveMode) {
		t.Errorf("live: %v", err)
	}
	if g.SignatureHeaderName() != "Stripe-Signature" || g.Name() != "stripe" {
		t.Error("stripe header/name")
	}
	if ref, _ := g.NewReference(); !strings.HasPrefix(ref, "abp_") {
		t.Errorf("reference %q", ref)
	}
}

type failingGateway struct{ SandboxGateway }

func (*failingGateway) Prepare(context.Context, PrepareInput) (Prepared, error) {
	return Prepared{}, errors.New("connection refused")
}

func TestSandboxPrepareIsNoop(t *testing.T) {
	p, err := newGW(t).Prepare(context.Background(), PrepareInput{})
	if err != nil || p != (Prepared{}) {
		t.Fatalf("sandbox Prepare = %+v, %v", p, err)
	}
	if newGW(t).SignatureHeaderName() != SignatureHeader {
		t.Fatal("sandbox header")
	}
}

func TestStripeRefundPayment(t *testing.T) {
	f := &fakeStripe{status: 200, body: `{"id":"re_1","status":"succeeded","livemode":false}`}
	g := stripeGW(t, f)
	id, err := g.RefundPayment(context.Background(), "pi_1", 25000, "refund-60-0-25000")
	if err != nil || id != "re_1" {
		t.Fatalf("RefundPayment = %q, %v", id, err)
	}
	r, form := f.requests[0], f.forms[0]
	if r.URL.Path != "/v1/refunds" || r.Header.Get("Idempotency-Key") != "refund-60-0-25000" || r.Header.Get("Authorization") != "Bearer "+stripeKey {
		t.Fatalf("request: %s %v", r.URL.Path, r.Header)
	}
	if form.Get("payment_intent") != "pi_1" || form.Get("amount") != "25000" {
		t.Fatalf("form: %v", form)
	}
	if g.RefundProvider() != "stripe" {
		t.Fatal("refund provider")
	}
}

func TestStripeRefundPaymentErrors(t *testing.T) {
	for name, f := range map[string]*fakeStripe{
		"stripe error": {status: 400, body: `{"error":{"type":"invalid_request_error","message":"already refunded"}}`},
		"failed":       {status: 200, body: `{"id":"re_1","status":"failed"}`},
		"live":         {status: 200, body: `{"id":"re_1","status":"succeeded","livemode":true}`},
		"no id":        {status: 200, body: `{}`},
	} {
		if _, err := stripeGW(t, f).RefundPayment(context.Background(), "pi_1", 100, "k"); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	g := stripeGW(t, &fakeStripe{status: 200, body: `{}`})
	if _, err := g.RefundPayment(context.Background(), "abp_ref", 100, "k"); err == nil {
		t.Error("non-PaymentIntent id must be refused before calling Stripe")
	}
	if _, err := g.RefundPayment(context.Background(), "pi_1", 0, "k"); err == nil {
		t.Error("zero amount must be refused")
	}
}

func TestStripePrepareCheckoutSession(t *testing.T) {
	f := &fakeStripe{status: 200, body: `{"id":"cs_test_1","url":"https://checkout.stripe.com/c/pay/cs_test_1","livemode":false}`}
	g := stripeGW(t, f)
	p, err := g.Prepare(context.Background(), PrepareInput{Reference: "abp_ref", OrderCode: "ORD-1", AmountMinor: 70000,
		Currency: "THB", Method: "card", ReturnURL: "https://app.example.test/#/orders/50"})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if p.CheckoutURL != "https://checkout.stripe.com/c/pay/cs_test_1" || p.ClientSecret != "" {
		t.Fatalf("prepared: %+v", p)
	}
	r, form := f.requests[0], f.forms[0]
	if r.URL.Path != "/v1/checkout/sessions" || r.Header.Get("Idempotency-Key") != "checkout-session-abp_ref" {
		t.Fatalf("request: %s %v", r.URL.Path, r.Header)
	}
	for k, v := range map[string]string{
		"mode": "payment", "success_url": "https://app.example.test/#/orders/50", "cancel_url": "https://app.example.test/#/orders/50",
		"payment_intent_data[metadata][reference]": "abp_ref", "line_items[0][price_data][unit_amount]": "70000",
		"line_items[0][price_data][currency]": "thb", "payment_method_types[0]": "card", "client_reference_id": "abp_ref",
	} {
		if form.Get(k) != v {
			t.Errorf("form %s = %q, want %q", k, form.Get(k), v)
		}
	}
	for name, body := range map[string]string{
		"live":   `{"id":"cs_1","url":"https://checkout.stripe.com/x","livemode":true}`,
		"no url": `{"id":"cs_1"}`,
		"http":   `{"id":"cs_1","url":"http://evil.test/x"}`,
	} {
		g := stripeGW(t, &fakeStripe{status: 200, body: body})
		if _, err := g.Prepare(context.Background(), PrepareInput{Reference: "r", AmountMinor: 1, Currency: "THB", Method: "card", ReturnURL: "https://a.test/"}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestValidateReturnURL(t *testing.T) {
	s := NewService(nil, nil).WithReturnOrigins([]string{"https://app.example.test", " http://localhost:56901/ ", "*"})
	for _, ok := range []string{"", "https://app.example.test/#/orders/{order_id}", "http://localhost:56901/#/orders/{order_id}"} {
		if err := s.validateReturnURL(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"https://evil.test/#/orders/1", "javascript:alert(1)", "/relative", "https://app.example.test.evil.test/",
		"https://user@app.example.test/", "ftp://app.example.test/", "http://app.example.test/", "https://" + strings.Repeat("a", 1000),
	} {
		if err := s.validateReturnURL(bad); !errors.Is(err, ErrValidation) {
			t.Errorf("%q: got %v, want ErrValidation", bad, err)
		}
	}
	if err := NewService(nil, nil).validateReturnURL("https://app.example.test/"); !errors.Is(err, ErrValidation) {
		t.Error("with no allowed origins every return_url is refused")
	}
}
