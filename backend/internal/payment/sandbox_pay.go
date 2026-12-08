package payment

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/middleware"
)

var (
	// ErrSandboxOnly: the simulated payment exists only with the sandbox gateway.
	ErrSandboxOnly = errors.New("simulated payments are only available with PAYMENT_PROVIDER=sandbox")
	// ErrNoPendingPayment: not the caller's order, or nothing left to pay.
	ErrNoPendingPayment = errors.New("no pending payment for this order")
)

// PendingPayment returns the reference and amount of the caller's pending
// payment for orderID.
func (r *Repository) PendingPayment(ctx context.Context, userID, orderID int64) (string, float64, error) {
	var ref string
	var amount float64
	err := r.db.QueryRowContext(ctx, `SELECT p.provider_ref, p.amount FROM payments p
		JOIN orders o ON o.id = p.order_id
		WHERE o.id = ? AND o.user_id = ? AND p.status = 'pending'
		ORDER BY p.id DESC LIMIT 1`, orderID, userID).Scan(&ref, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, ErrNoPendingPayment
	}
	return ref, amount, err
}

// SandboxPay completes (or fails) the caller's pending sandbox payment the
// way the payment provider would: it builds the same event a signed webhook
// carries and applies it through ApplyEvent, so the order, payment and
// enrollment change exactly as with a real delivery (and only once).
func (s *Service) SandboxPay(ctx context.Context, userID, orderID int64, succeed bool) (Outcome, error) {
	if s.gw.Name() != SandboxProvider {
		return "", ErrSandboxOnly
	}
	ref, amount, err := s.repo.PendingPayment(ctx, userID, orderID)
	if err != nil {
		return "", err
	}
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	typ := "payment.succeeded"
	if !succeed {
		typ = "payment.failed"
	}
	ev := Event{
		ID:   "evt_local_" + hex.EncodeToString(id),
		Type: typ,
		Data: EventData{Reference: ref, Amount: cents(amount), Currency: Currency},
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return "", err
	}
	return s.repo.ApplyEvent(ctx, s.gw.Name(), ev, raw)
}

// RegisterSandboxPay adds POST /api/v1/sandbox/orders/{id}/pay for local and
// test environments with the sandbox gateway only (main.go decides), so a
// learner can finish a checkout without a payment provider.
// Body: {"result": "success"} (default) or {"result": "failed"}.
func RegisterSandboxPay(mux *http.ServeMux, guard middleware.Guard, svc *Service) {
	mux.Handle("POST /api/v1/sandbox/orders/{id}/pay", guard.Require(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || orderID <= 0 {
			httpx.Error(w, http.StatusBadRequest, "invalid order id")
			return
		}
		var in struct {
			Result string `json:"result"`
		}
		if r.ContentLength > 0 {
			if err := httpx.Decode(w, r, &in); err != nil {
				httpx.Error(w, http.StatusBadRequest, "invalid JSON body")
				return
			}
		}
		if in.Result != "" && in.Result != "success" && in.Result != "failed" {
			httpx.Error(w, http.StatusUnprocessableEntity, `result must be "success" or "failed"`)
			return
		}
		outcome, err := svc.SandboxPay(r.Context(), p.UserID, orderID, in.Result != "failed")
		switch {
		case errors.Is(err, ErrNoPendingPayment):
			httpx.Error(w, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrSandboxOnly):
			httpx.Error(w, http.StatusConflict, err.Error())
		case err != nil:
			log.Printf("sandbox pay: %v", err)
			httpx.Error(w, http.StatusInternalServerError, "internal error")
		default:
			httpx.JSON(w, http.StatusOK, map[string]any{"order_id": orderID, "outcome": outcome})
		}
	}))
}
