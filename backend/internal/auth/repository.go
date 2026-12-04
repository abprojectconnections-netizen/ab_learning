package auth

import (
	"database/sql"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email or phone already registered")
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

type userRow struct {
	User
	PasswordHash string
	Status       string
}

const userSelect = `
    SELECT u.id, u.email, r.code, COALESCE(p.first_name,''), COALESCE(p.last_name,''),
           COALESCE(p.avatar_url,''), COALESCE(p.bio,''), u.password_hash, u.status,
           CASE WHEN i.verified_at IS NOT NULL THEN 1 ELSE 0 END
    FROM users u
    JOIN roles r ON r.id = u.role_id
    LEFT JOIN profiles p ON p.user_id = u.id
    LEFT JOIN instructors i ON i.user_id = u.id`

func (r *Repository) scan(row *sql.Row) (userRow, error) {
	var u userRow
	var verified bool
	err := row.Scan(&u.ID, &u.Email, &u.Role, &u.FirstName, &u.LastName,
		&u.AvatarURL, &u.Bio, &u.PasswordHash, &u.Status, &verified)
	if errors.Is(err, sql.ErrNoRows) {
		return userRow{}, ErrNotFound
	}
	u.InstructorVerified = verified
	return u, err
}

func (r *Repository) ByEmail(email string) (userRow, error) {
	return r.scan(r.db.QueryRow(userSelect+` WHERE u.email = ?`, email))
}

func (r *Repository) ByID(id int64) (userRow, error) {
	return r.scan(r.db.QueryRow(userSelect+` WHERE u.id = ?`, id))
}

func (r *Repository) TouchLogin(id int64) {
	_, _ = r.db.Exec(`UPDATE users SET last_login_at = NOW() WHERE id = ?`, id)
}

// CreateUser creates the account, profile and (for instructors) an unverified
// instructor record atomically. Role is constrained by the service whitelist.
func (r *Repository) CreateUser(req RegisterRequest, hash, role string) (int64, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var taken int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE email = ? OR (? <> '' AND phone = ?)`,
		req.Email, req.Phone, req.Phone).Scan(&taken); err != nil {
		return 0, err
	}
	if taken > 0 {
		return 0, ErrEmailTaken
	}

	var phone any
	if req.Phone != "" {
		phone = req.Phone
	}
	res, err := tx.Exec(`INSERT INTO users (role_id, email, phone, password_hash)
        SELECT id, ?, ?, ? FROM roles WHERE code = ?`, req.Email, phone, hash, role)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO profiles (user_id, first_name, last_name) VALUES (?, ?, ?)`,
		id, req.FirstName, req.LastName); err != nil {
		return 0, err
	}
	if role == "INSTRUCTOR" {
		if _, err := tx.Exec(`INSERT INTO instructors (user_id, verified_at) VALUES (?, NULL)`, id); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// UpdateProfile sets name and, when given, bio and avatar URL.
func (r *Repository) UpdateProfile(id int64, first, last string, bio, avatarURL *string) error {
	_, err := r.db.Exec(`INSERT INTO profiles (user_id, first_name, last_name, bio, avatar_url) VALUES (?, ?, ?, ?, ?)
        ON DUPLICATE KEY UPDATE first_name = VALUES(first_name), last_name = VALUES(last_name),
            bio = COALESCE(?, bio), avatar_url = COALESCE(?, avatar_url)`,
		id, first, last, bio, avatarURL, bio, avatarURL)
	return err
}

// SetAvatar records an uploaded avatar, keeping the rest of the profile.
func (r *Repository) SetAvatar(id int64, url string) error {
	_, err := r.db.Exec(`INSERT INTO profiles (user_id, avatar_url) VALUES (?, ?)
        ON DUPLICATE KEY UPDATE avatar_url = VALUES(avatar_url)`, id, url)
	return err
}

func (r *Repository) UpdateProfileName(id int64, first, last string) error {
	_, err := r.db.Exec(`INSERT INTO profiles (user_id, first_name, last_name) VALUES (?, ?, ?)
        ON DUPLICATE KEY UPDATE first_name = VALUES(first_name), last_name = VALUES(last_name)`,
		id, first, last)
	return err
}

func (r *Repository) ByFirebaseUID(uid string) (userRow, error) {
	return r.scan(r.db.QueryRow(userSelect+` WHERE u.firebase_uid = ?`, uid))
}

// LinkFirebaseUID links an account that is not yet linked to any Firebase
// user. It reports false when the account is already linked elsewhere.
func (r *Repository) LinkFirebaseUID(id int64, uid string) (bool, error) {
	res, err := r.db.Exec(`UPDATE users SET firebase_uid = ?,
            email_verified_at = COALESCE(email_verified_at, NOW())
        WHERE id = ? AND firebase_uid IS NULL`, uid, id)
	if err != nil {
		if isDuplicate(err) {
			return false, nil
		}
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// CreateFirebaseUser creates a LEARNER account linked to a Firebase user.
// It returns ErrEmailTaken when the email or Firebase UID already exists.
func (r *Repository) CreateFirebaseUser(uid, email string, verified bool, first, last, hash string) (int64, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var verifiedAt any
	if verified {
		verifiedAt = time.Now().UTC()
	}
	res, err := tx.Exec(`INSERT INTO users (role_id, email, firebase_uid, password_hash, email_verified_at)
        SELECT id, ?, ?, ?, ? FROM roles WHERE code = 'LEARNER'`, email, uid, hash, verifiedAt)
	if err != nil {
		if isDuplicate(err) {
			return 0, ErrEmailTaken
		}
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if id == 0 {
		return 0, errors.New("LEARNER role is missing")
	}
	if _, err := tx.Exec(`INSERT INTO profiles (user_id, first_name, last_name) VALUES (?, ?, ?)`,
		id, first, last); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// isDuplicate reports a MySQL unique-key violation (error 1062).
func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
