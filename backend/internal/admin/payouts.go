package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"context"
	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/notification"
)

// PayoutRow is an instructor payout as the admin console lists it.
type PayoutRow struct {
	ID             int64      `json:"id"`
	InstructorID   int64      `json:"instructor_id"`
	InstructorName string     `json:"instructor_name"`
	Email          string     `json:"email"`
	Amount         float64    `json:"amount"`
	Status         string     `json:"status"`
	RequestedOn    string     `json:"requested_on"`
	PaidAt         *time.Time `json:"paid_at"`
}

// MarkPaidRequest records how the money was sent (bank transfer reference).
type MarkPaidRequest struct {
	Reference string `json:"reference"`
}

func (r *Repository) ListPayouts(status string, limit int) ([]PayoutRow, error) {
	q := `SELECT cp.id, cp.instructor_id,
		COALESCE(NULLIF(TRIM(CONCAT(COALESCE(p.first_name,''),' ',COALESCE(p.last_name,''))),''), u.email),
		u.email, cp.net_amount, cp.status, DATE_FORMAT(cp.period_end, '%Y-%m-%d'), cp.paid_at
		FROM creator_payouts cp
		JOIN instructors i ON i.id = cp.instructor_id
		JOIN users u ON u.id = i.user_id
		LEFT JOIN profiles p ON p.user_id = u.id`
	args := []any{}
	if status != "" {
		q += ` WHERE cp.status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY cp.status = 'pending' DESC, cp.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PayoutRow{}
	for rows.Next() {
		var p PayoutRow
		var paid sql.NullTime
		if err := rows.Scan(&p.ID, &p.InstructorID, &p.InstructorName, &p.Email, &p.Amount, &p.Status, &p.RequestedOn, &paid); err != nil {
			return nil, err
		}
		if paid.Valid {
			t := paid.Time
			p.PaidAt = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// MarkPayoutPaid records that a pending payout was paid outside the platform
// (e.g. bank transfer). It never moves money itself.
func (r *Repository) MarkPayoutPaid(id, adminID int64, reference string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	var amount float64
	err = tx.QueryRow(`SELECT status, net_amount FROM creator_payouts WHERE id = ? FOR UPDATE`, id).Scan(&status, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "pending" {
		return ErrState
	}
	if _, err := tx.Exec(`UPDATE creator_payouts SET status = 'paid', paid_at = NOW() WHERE id = ?`, id); err != nil {
		return err
	}
	if err := audit(tx, adminID, "payout.mark_paid", "creator_payout", id,
		map[string]any{"amount": amount, "reference": reference}); err != nil {
		return err
	}
	if err := notification.PayoutPaid(context.Background(), tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListPayouts(status string, limit int) ([]PayoutRow, error) {
	if status != "" && status != "pending" && status != "paid" {
		return nil, invalid("status must be pending or paid")
	}
	return s.repo.ListPayouts(status, limit)
}

func (s *Service) MarkPayoutPaid(id, adminID int64, in MarkPaidRequest) error {
	ref := strings.TrimSpace(in.Reference)
	if len(ref) < 3 || len(ref) > 150 {
		return invalid("reference (3-150 characters) is required, e.g. the bank transfer number")
	}
	return s.repo.MarkPayoutPaid(id, adminID, ref)
}

func (h *Handler) listPayouts(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListPayouts(r.URL.Query().Get("status"), httpx.QueryInt(r, "limit", 100, 1, 500))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) markPayoutPaid(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in MarkPaidRequest
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.MarkPayoutPaid(id, adminID(r), in); err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "paid"})
}
