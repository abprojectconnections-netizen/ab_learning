package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/ablearning/api/internal/httpx"
)

// settingRule says how an app_settings key may be edited from the admin
// screen. Keys without a rule are shown read-only.
type settingRule struct {
	Min, Max float64
	// Locked explains why the key can never be changed from the screen.
	Locked string
}

// Only keys that the API actually reads at runtime are editable, so a change
// on the screen always has an effect.
var settingRules = map[string]settingRule{
	"platform.fee_percent": {Min: 0, Max: 90},
	"payouts.min_amount":   {Min: 0, Max: 1_000_000},
	"payments.mode":        {Locked: "live payments need explicit authorization and are configured with PAYMENT_MODE, never from the app"},
	"payments.currency":    {Locked: "changing the currency would invalidate existing orders and payments"},
}

// FixedSetting is a value the API takes from its environment or code rather
// than from app_settings; the screen shows it with its source.
type FixedSetting struct {
	Value  any
	Source string // e.g. "env:MAX_VIDEO_MB" or "code"
}

// Setting is one row of GET /admin/settings.
type Setting struct {
	Key         string          `json:"key"`
	Value       json.RawMessage `json:"value"`
	Description string          `json:"description"`
	Editable    bool            `json:"editable"`
	// ManagedBy is "" (editable here), "locked", "env:NAME" or "code".
	ManagedBy string     `json:"managed_by"`
	Note      string     `json:"note,omitempty"`
	Min       *float64   `json:"min,omitempty"`
	Max       *float64   `json:"max,omitempty"`
	UpdatedAt *time.Time `json:"updated_at"`
	UpdatedBy string     `json:"updated_by"`
}

// WithFixedSettings tells the settings screen which keys come from the
// environment or code, with their effective values.
func (s *Service) WithFixedSettings(m map[string]FixedSetting) *Service {
	s.fixed = m
	return s
}

// Settings lists app_settings with whether and how each key can be edited.
func (s *Service) Settings() ([]Setting, error) {
	rows, err := s.repo.db.Query(`SELECT s.setting_key, s.setting_value, COALESCE(s.description, ''), s.updated_at, COALESCE(u.email, '')
		FROM app_settings s LEFT JOIN users u ON u.id = s.updated_by ORDER BY s.setting_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Setting{}
	for rows.Next() {
		var st Setting
		var raw string
		var at time.Time
		if err := rows.Scan(&st.Key, &raw, &st.Description, &at, &st.UpdatedBy); err != nil {
			return nil, err
		}
		st.Value = json.RawMessage(raw)
		st.UpdatedAt = &at
		if f, ok := s.fixed[st.Key]; ok {
			b, _ := json.Marshal(f.Value)
			st.Value, st.ManagedBy = b, f.Source
		}
		if rule, ok := settingRules[st.Key]; ok {
			switch {
			case rule.Locked != "":
				st.ManagedBy, st.Note = "locked", rule.Locked
			case st.ManagedBy == "":
				st.Editable = true
				st.Min, st.Max = &rule.Min, &rule.Max
			}
		} else if st.ManagedBy == "" {
			st.ManagedBy = "code"
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// UpdateSetting validates and stores a numeric setting, auditing old and new.
func (s *Service) UpdateSetting(key string, value json.RawMessage, adminID int64) error {
	rule, ok := settingRules[key]
	if _, fixed := s.fixed[key]; !ok || fixed {
		var n int
		if err := s.repo.db.QueryRow(`SELECT COUNT(*) FROM app_settings WHERE setting_key = ?`, key).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return fmt.Errorf("%w: %s is not editable from the app", ErrState, key)
	}
	if rule.Locked != "" {
		return fmt.Errorf("%w: %s", ErrState, rule.Locked)
	}
	var v float64
	if err := json.Unmarshal(value, &v); err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%w: value must be a number", ErrValidation)
	}
	if v < rule.Min || v > rule.Max {
		return fmt.Errorf("%w: value must be between %g and %g", ErrValidation, rule.Min, rule.Max)
	}
	stored, _ := json.Marshal(v)
	return s.repo.inTx(func(tx *sql.Tx) error {
		var old string
		err := tx.QueryRow(`SELECT setting_value FROM app_settings WHERE setting_key = ? FOR UPDATE`, key).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE app_settings SET setting_value = ?, updated_by = ? WHERE setting_key = ?`, string(stored), adminID, key); err != nil {
			return err
		}
		return audit(tx, adminID, "setting.update", "setting", 0,
			map[string]any{"key": key, "old": json.RawMessage(old), "new": json.RawMessage(stored)})
	})
}

func (h *Handler) listSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Settings()
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) updateSetting(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Value json.RawMessage `json:"value"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Value) == 0 {
		httpx.Error(w, http.StatusBadRequest, "value is required")
		return
	}
	if err := h.svc.UpdateSetting(r.PathValue("key"), in.Value, adminID(r)); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
