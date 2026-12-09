package admin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/ablearning/api/internal/httpx"
	"github.com/ablearning/api/internal/middleware"
)

// Permissions that the roles screen can never grant: role.manage would let
// another role rewrite its own permissions (privilege escalation).
var nonGrantable = map[string]bool{"role.manage": true}

// Permission is one row of the permissions table.
type Permission struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

// RoleInfo is a role with the permissions it holds.
type RoleInfo struct {
	Code        string   `json:"code"`
	NameTH      string   `json:"name_th"`
	NameEN      string   `json:"name_en"`
	UserCount   int      `json:"user_count"`
	Permissions []string `json:"permissions"`
	// Locked roles cannot be edited (SUPER_ADMIN always holds everything).
	Locked bool `json:"locked"`
}

// RolesView is the GET /admin/roles response.
type RolesView struct {
	Roles       []RoleInfo   `json:"roles"`
	Permissions []Permission `json:"permissions"`
	// NonGrantable lists permissions only the super admin keeps.
	NonGrantable []string `json:"non_grantable"`
}

// PermissionChecker implements middleware.PermissionChecker on role_permissions.
type PermissionChecker struct{ db *sql.DB }

func NewPermissionChecker(db *sql.DB) PermissionChecker { return PermissionChecker{db: db} }

func (c PermissionChecker) RoleHasPermission(ctx context.Context, role, permission string) (bool, error) {
	var n int
	err := c.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM role_permissions rp
		JOIN roles r ON r.id = rp.role_id JOIN permissions p ON p.id = rp.permission_id
		WHERE r.code = ? AND p.code = ?`, role, permission).Scan(&n)
	return n > 0, err
}

func (r *Repository) allPermissions() ([]Permission, error) {
	rows, err := r.db.Query(`SELECT code, description FROM permissions ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Permission{}
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.Code, &p.Description); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Roles returns every role with its permissions and user count.
func (r *Repository) Roles() (RolesView, error) {
	perms, err := r.allPermissions()
	if err != nil {
		return RolesView{}, err
	}
	rows, err := r.db.Query(`SELECT r.code, r.name_th, r.name_en,
		(SELECT COUNT(*) FROM users u WHERE u.role_id = r.id),
		COALESCE((SELECT GROUP_CONCAT(p.code ORDER BY p.code SEPARATOR ',') FROM role_permissions rp
			JOIN permissions p ON p.id = rp.permission_id WHERE rp.role_id = r.id), '')
		FROM roles r ORDER BY r.id`)
	if err != nil {
		return RolesView{}, err
	}
	defer rows.Close()
	view := RolesView{Roles: []RoleInfo{}, Permissions: perms, NonGrantable: []string{}}
	for code := range nonGrantable {
		view.NonGrantable = append(view.NonGrantable, code)
	}
	sort.Strings(view.NonGrantable)
	for rows.Next() {
		var ri RoleInfo
		var codes string
		if err := rows.Scan(&ri.Code, &ri.NameTH, &ri.NameEN, &ri.UserCount, &codes); err != nil {
			return RolesView{}, err
		}
		ri.Permissions = []string{}
		if ri.Code == middleware.RoleSuperAdmin {
			ri.Locked = true
			for _, p := range perms {
				ri.Permissions = append(ri.Permissions, p.Code)
			}
		} else if codes != "" {
			ri.Permissions = strings.Split(codes, ",")
		}
		view.Roles = append(view.Roles, ri)
	}
	return view, rows.Err()
}

// SetRolePermissions replaces a role's permissions and audits what changed.
func (r *Repository) SetRolePermissions(role string, codes []string, adminID int64) error {
	if role == middleware.RoleSuperAdmin {
		return fmt.Errorf("%w: the super admin role always holds every permission", ErrState)
	}
	want := map[string]bool{}
	for _, c := range codes {
		c = strings.TrimSpace(c)
		if nonGrantable[c] {
			return fmt.Errorf("%w: %s can only be held by the super admin", ErrValidation, c)
		}
		want[c] = true
	}
	return r.inTx(func(tx *sql.Tx) error {
		var roleID int64
		err := tx.QueryRow(`SELECT id FROM roles WHERE code = ? FOR UPDATE`, role).Scan(&roleID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		ids := map[string]int64{}
		rows, err := tx.Query(`SELECT id, code FROM permissions`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var code string
			if err := rows.Scan(&id, &code); err != nil {
				rows.Close()
				return err
			}
			ids[code] = id
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for c := range want {
			if _, ok := ids[c]; !ok {
				return fmt.Errorf("%w: unknown permission %q", ErrValidation, c)
			}
		}
		have := map[string]bool{}
		cur, err := tx.Query(`SELECT p.code FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id WHERE rp.role_id = ?`, roleID)
		if err != nil {
			return err
		}
		for cur.Next() {
			var c string
			if err := cur.Scan(&c); err != nil {
				cur.Close()
				return err
			}
			have[c] = true
		}
		cur.Close()
		if err := cur.Err(); err != nil {
			return err
		}
		added, removed := []string{}, []string{}
		for c := range want {
			if !have[c] {
				added = append(added, c)
			}
		}
		for c := range have {
			if !want[c] {
				removed = append(removed, c)
			}
		}
		sort.Strings(added)
		sort.Strings(removed)
		for _, c := range added {
			if _, err := tx.Exec(`INSERT INTO role_permissions (role_id, permission_id) VALUES (?, ?)`, roleID, ids[c]); err != nil {
				return err
			}
		}
		for _, c := range removed {
			if _, err := tx.Exec(`DELETE FROM role_permissions WHERE role_id = ? AND permission_id = ?`, roleID, ids[c]); err != nil {
				return err
			}
		}
		if len(added)+len(removed) == 0 {
			return nil
		}
		return audit(tx, adminID, "role.permissions.update", "role", roleID,
			map[string]any{"role": role, "added": added, "removed": removed})
	})
}

// MyPermissions lists the permission codes of role (every code for SUPER_ADMIN).
func (r *Repository) MyPermissions(role string) ([]string, error) {
	q := `SELECT p.code FROM role_permissions rp JOIN roles r ON r.id = rp.role_id
		JOIN permissions p ON p.id = rp.permission_id WHERE r.code = ? ORDER BY p.code`
	args := []any{role}
	if role == middleware.RoleSuperAdmin {
		q, args = `SELECT code FROM permissions ORDER BY code`, nil
	}
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.repo.Roles()
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) setRolePermissions(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Permissions []string `json:"permissions"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Permissions == nil {
		httpx.Error(w, http.StatusBadRequest, "permissions is required (send [] to remove all)")
		return
	}
	role := strings.ToUpper(r.PathValue("code"))
	if err := h.svc.repo.SetRolePermissions(role, in.Permissions, adminID(r)); err != nil {
		fail(w, err)
		return
	}
	out, err := h.svc.repo.MyPermissions(role)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"role": role, "permissions": out})
}

func (h *Handler) myPermissions(w http.ResponseWriter, r *http.Request) {
	role := actorRole(r)
	out, err := h.svc.repo.MyPermissions(role)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"role": role, "permissions": out})
}
