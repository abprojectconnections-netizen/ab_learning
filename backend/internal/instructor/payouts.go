package instructor

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/ablearning/api/internal/httpx"
)

const (
	defaultFeePercent = 20.0
	defaultMinPayout  = 500.0
)

// RevenueSummary is what an instructor has earned and can withdraw.
// earned = net of platform fee over paid sales, less refunds;
// balance = earned - pending payout requests - paid payouts.
type RevenueSummary struct {
	Gross      float64 `json:"gross"`
	FeePercent float64 `json:"fee_percent"`
	Earned     float64 `json:"earned"`
	Reserved   float64 `json:"reserved"`
	PaidOut    float64 `json:"paid_out"`
	Balance    float64 `json:"balance"`
	MinPayout  float64 `json:"min_payout"`
}

// Sale is one course sold, as shown to the instructor. The buyer is shown as
// first name and last initial only.
type Sale struct {
	OrderItemID int64   `json:"order_item_id"`
	Date        string  `json:"date"`
	CourseID    int64   `json:"course_id"`
	CourseTitle string  `json:"course_title"`
	BuyerName   string  `json:"buyer_name"`
	Amount      float64 `json:"amount"`
	Status      string  `json:"status"`
}

// PayoutRequest is the POST /instructor/payouts body.
type PayoutRequest struct {
	Amount float64 `json:"amount"`
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

type querier interface {
	QueryRow(query string, args ...any) *sql.Row
}

func settingNumber(q querier, key string, def float64) float64 {
	var raw string
	if err := q.QueryRow(`SELECT setting_value FROM app_settings WHERE setting_key = ?`, key).Scan(&raw); err != nil {
		return def
	}
	v, err := strconv.ParseFloat(strings.Trim(raw, `" `), 64)
	if err != nil || v < 0 {
		return def
	}
	return v
}

// revenueSummary computes the summary with q (the DB or a locking transaction).
func revenueSummary(q querier, instrID int64) (RevenueSummary, error) {
	var s RevenueSummary
	s.FeePercent = settingNumber(q, "platform.fee_percent", defaultFeePercent)
	if s.FeePercent > 100 {
		s.FeePercent = defaultFeePercent
	}
	s.MinPayout = settingNumber(q, "payouts.min_amount", defaultMinPayout)
	// Each item keeps its share of the order after refunds on that order.
	err := q.QueryRow(`
		SELECT COALESCE(SUM(oi.price * (1 - LEAST(1, COALESCE(rf.refunded, 0) / NULLIF(o.grand_total, 0)))), 0)
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN courses c ON c.id = oi.course_id
		LEFT JOIN (
			SELECT p.order_id, SUM(r.amount) AS refunded
			FROM refunds r JOIN payments p ON p.id = r.payment_id
			WHERE r.status = 'processed'
			GROUP BY p.order_id
		) rf ON rf.order_id = o.id
		WHERE c.instructor_id = ? AND o.status IN ('paid', 'refunded')`, instrID).Scan(&s.Gross)
	if err != nil {
		return s, err
	}
	if err := q.QueryRow(`SELECT COALESCE(SUM(IF(status='pending', net_amount, 0)),0), COALESCE(SUM(IF(status='paid', net_amount, 0)),0)
		FROM creator_payouts WHERE instructor_id = ?`, instrID).Scan(&s.Reserved, &s.PaidOut); err != nil {
		return s, err
	}
	s.Gross = round2(s.Gross)
	s.Earned = round2(s.Gross * (100 - s.FeePercent) / 100)
	s.Balance = round2(math.Max(0, s.Earned-s.Reserved-s.PaidOut))
	return s, nil
}

func (r *Repository) RevenueSummary(instrID int64) (RevenueSummary, error) {
	return revenueSummary(r.db, instrID)
}

// RequestPayout records a pending payout. The instructor row is locked so two
// concurrent requests cannot both spend the same balance.
func (r *Repository) RequestPayout(instrID int64, amount float64) (RevenueSummary, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return RevenueSummary{}, err
	}
	defer tx.Rollback()
	var locked int64
	if err := tx.QueryRow(`SELECT id FROM instructors WHERE id = ? FOR UPDATE`, instrID).Scan(&locked); err != nil {
		return RevenueSummary{}, err
	}
	s, err := revenueSummary(tx, instrID)
	if err != nil {
		return s, err
	}
	if amount < s.MinPayout {
		return s, invalid(fmt.Sprintf("the minimum payout is %.2f", s.MinPayout))
	}
	if amount > s.Balance {
		return s, invalid(fmt.Sprintf("the amount exceeds the available balance (%.2f)", s.Balance))
	}
	if _, err := tx.Exec(`INSERT INTO creator_payouts (instructor_id, period_start, period_end, gross_amount, platform_fee, net_amount, status)
		VALUES (?, CURDATE(), CURDATE(), ?, 0, ?, 'pending')`, instrID, amount, amount); err != nil {
		return s, err
	}
	if err := tx.Commit(); err != nil {
		return s, err
	}
	s.Reserved = round2(s.Reserved + amount)
	s.Balance = round2(s.Balance - amount)
	return s, nil
}

// Sales lists the most recent sales of the instructor's courses.
func (r *Repository) Sales(instrID int64, limit int) ([]Sale, error) {
	rows, err := r.db.Query(`
		SELECT oi.id, DATE_FORMAT(o.created_at, '%Y-%m-%dT%H:%i:%sZ'), c.id, c.title,
		       COALESCE(p.first_name, ''), COALESCE(p.last_name, ''), oi.price, o.status
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN courses c ON c.id = oi.course_id
		LEFT JOIN profiles p ON p.user_id = o.user_id
		WHERE c.instructor_id = ? AND o.status IN ('pending', 'paid', 'refunded')
		ORDER BY o.created_at DESC, oi.id DESC
		LIMIT ?`, instrID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sale{}
	for rows.Next() {
		var s Sale
		var first, last string
		if err := rows.Scan(&s.OrderItemID, &s.Date, &s.CourseID, &s.CourseTitle, &first, &last, &s.Amount, &s.Status); err != nil {
			return nil, err
		}
		s.BuyerName = buyerName(first, last)
		out = append(out, s)
	}
	return out, rows.Err()
}

// buyerName shows only the first name and the last name's initial.
func buyerName(first, last string) string {
	first = strings.TrimSpace(first)
	if r := []rune(strings.TrimSpace(last)); len(r) > 0 {
		return strings.TrimSpace(first + " " + string(r[0]) + ".")
	}
	return first
}

func (s *Service) RevenueSummary(userID int64) (RevenueSummary, error) {
	id, err := s.instructorID(userID)
	if err != nil {
		return RevenueSummary{}, err
	}
	return s.repo.RevenueSummary(id)
}

func (s *Service) RequestPayout(userID int64, in PayoutRequest) (RevenueSummary, error) {
	if math.IsNaN(in.Amount) || in.Amount <= 0 || in.Amount > 10_000_000 {
		return RevenueSummary{}, invalid("amount must be a positive number")
	}
	if round2(in.Amount) != in.Amount {
		return RevenueSummary{}, invalid("amount can have at most 2 decimal places")
	}
	id, err := s.instructorID(userID)
	if err != nil {
		return RevenueSummary{}, err
	}
	return s.repo.RequestPayout(id, in.Amount)
}

func (s *Service) Sales(userID int64, limit int) ([]Sale, error) {
	id, err := s.instructorID(userID)
	if err != nil {
		return nil, err
	}
	return s.repo.Sales(id, limit)
}

func (h *Handler) revenueSummary(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.RevenueSummary(uid(r))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) requestPayout(w http.ResponseWriter, r *http.Request) {
	var in PayoutRequest
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := h.svc.RequestPayout(uid(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *Handler) sales(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Sales(uid(r), httpx.QueryInt(r, "limit", 100, 1, 500))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
