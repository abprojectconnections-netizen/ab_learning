package admin

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"github.com/ablearning/api/internal/httpx"
)

// ErrInUse: the category still has courses, or the slug is taken.
var ErrInUse = errors.New("conflict")

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// CategoryInput creates or replaces a course category.
type CategoryInput struct {
	NameTH string `json:"name_th"`
	NameEN string `json:"name_en"`
	Slug   string `json:"slug"`
}

// Category is a course category with its course count.
type Category struct {
	ID          int64  `json:"id"`
	NameTH      string `json:"name_th"`
	NameEN      string `json:"name_en"`
	Slug        string `json:"slug"`
	CourseCount int    `json:"course_count"`
}

// Validate trims the names and derives the slug from the English name when
// it is left empty.
func (in *CategoryInput) Validate() error {
	in.NameTH = strings.TrimSpace(in.NameTH)
	in.NameEN = strings.TrimSpace(in.NameEN)
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if in.Slug == "" {
		in.Slug = strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(in.NameEN), "-"), "-")
	}
	switch {
	case in.NameTH == "" || utf8.RuneCountInString(in.NameTH) > 100:
		return fmt.Errorf("%w: name_th must be 1-100 characters", ErrValidation)
	case in.NameEN == "" || utf8.RuneCountInString(in.NameEN) > 100:
		return fmt.Errorf("%w: name_en must be 1-100 characters", ErrValidation)
	case len(in.Slug) > 120 || !slugPattern.MatchString(in.Slug):
		return fmt.Errorf("%w: slug may only contain a-z, 0-9 and single hyphens", ErrValidation)
	}
	return nil
}

func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

func (r *Repository) Categories() ([]Category, error) {
	rows, err := r.db.Query(`SELECT c.id, c.name_th, c.name_en, c.slug,
		(SELECT COUNT(*) FROM courses co WHERE co.category_id = c.id)
		FROM categories c ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.NameTH, &c.NameEN, &c.Slug, &c.CourseCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) inTx(fn func(*sql.Tx) error) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) CreateCategory(adminID int64, in CategoryInput) (int64, error) {
	var id int64
	err := r.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO categories (name_th, name_en, slug) VALUES (?, ?, ?)`, in.NameTH, in.NameEN, in.Slug)
		if isDuplicate(err) {
			return fmt.Errorf("%w: slug %q is already used", ErrInUse, in.Slug)
		}
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return audit(tx, adminID, "category.create", "category", id, map[string]any{"slug": in.Slug})
	})
	return id, err
}

func (r *Repository) UpdateCategory(id, adminID int64, in CategoryInput) error {
	return r.inTx(func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM categories WHERE id = ?`, id).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return ErrNotFound
		}
		_, err := tx.Exec(`UPDATE categories SET name_th = ?, name_en = ?, slug = ? WHERE id = ?`, in.NameTH, in.NameEN, in.Slug, id)
		if isDuplicate(err) {
			return fmt.Errorf("%w: slug %q is already used", ErrInUse, in.Slug)
		}
		if err != nil {
			return err
		}
		return audit(tx, adminID, "category.update", "category", id, map[string]any{"slug": in.Slug})
	})
}

// DeleteCategory removes an unused category; courses keep their category.
func (r *Repository) DeleteCategory(id, adminID int64) error {
	return r.inTx(func(tx *sql.Tx) error {
		var slug string
		err := tx.QueryRow(`SELECT slug FROM categories WHERE id = ? FOR UPDATE`, id).Scan(&slug)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var used int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM courses WHERE category_id = ?`, id).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return fmt.Errorf("%w: %d course(s) still use this category", ErrInUse, used)
		}
		if _, err := tx.Exec(`DELETE FROM categories WHERE id = ?`, id); err != nil {
			return err
		}
		return audit(tx, adminID, "category.delete", "category", id, map[string]any{"slug": slug})
	})
}

func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.repo.Categories()
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var in CategoryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.Validate(); err != nil {
		fail(w, err)
		return
	}
	id, err := h.svc.repo.CreateCategory(adminID(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, Category{ID: id, NameTH: in.NameTH, NameEN: in.NameEN, Slug: in.Slug})
}

func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in CategoryInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.Validate(); err != nil {
		fail(w, err)
		return
	}
	if err := h.svc.repo.UpdateCategory(id, adminID(r), in); err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, Category{ID: id, NameTH: in.NameTH, NameEN: in.NameEN, Slug: in.Slug})
}

func (h *Handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if err := h.svc.repo.DeleteCategory(id, adminID(r)); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
