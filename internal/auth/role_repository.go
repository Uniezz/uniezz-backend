package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const uniqueRoleName = "uq_roles_name"

type roleRow struct {
	ID          uuid.UUID
	Key         string
	Name        string
	Permissions []Permission
	MemberCount int
	CreatedAt   time.Time
}

type roleFields struct {
	Name           string
	SetName        bool
	Permissions    []Permission
	SetPermissions bool
}

type roleCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

type roleFilter struct {
	After *roleCursor
	Limit int
}

type roleMemberRow struct {
	UserID     uuid.UUID
	FirstName  *string
	LastName   *string
	AssignedAt time.Time
}

type roleMemberCursor struct {
	AssignedAt time.Time `json:"c"`
	UserID     uuid.UUID `json:"i"`
}

type roleMemberFilter struct {
	Key   string
	After *roleMemberCursor
	Limit int
}

type roleRepository struct {
	db database.DB
}

func newRoleRepository(db database.DB) *roleRepository {
	return &roleRepository{db: db}
}

const roleColumns = `ro.id, ro.key, ro.name, ro.permissions, (SELECT COUNT(*) FROM user_roles r WHERE r.role = ro.key), ro.created_at`

func scanRole(row pgx.Row) (roleRow, error) {
	var r roleRow
	err := row.Scan(&r.ID, &r.Key, &r.Name, &r.Permissions, &r.MemberCount, &r.CreatedAt)
	return r, err
}

func roleNameError(err error, verb string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == uniqueRoleName {
		return ErrRoleNameTaken
	}
	return fmt.Errorf("%s role: %w", verb, err)
}

// grant gives a user a built-in role, and leaves an admin as admin, so granting moderator never demotes one.
// Staff cannot be blocked, so it lifts every block on the user.
func (r *roleRepository) grant(ctx context.Context, userID uuid.UUID, role Role) (bool, error) {
	const query = `
		WITH target AS (SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL AND banned_at IS NULL),
		unblocked AS (DELETE FROM blocks WHERE blocked_id IN (SELECT id FROM target)),
		granted AS (
			INSERT INTO user_roles (user_id, role) SELECT id, $2 FROM target
			ON CONFLICT (user_id) DO UPDATE SET role = EXCLUDED.role, created_at = NOW()
			WHERE user_roles.role <> EXCLUDED.role AND user_roles.role <> $3
		)
		SELECT EXISTS (SELECT 1 FROM target)`
	var found bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, role, RoleAdmin).Scan(&found); err != nil {
		return false, fmt.Errorf("grant role: %w", err)
	}
	return found, nil
}

func (r *roleRepository) revoke(ctx context.Context, userID uuid.UUID, role Role) error {
	const query = `DELETE FROM user_roles WHERE user_id = $1 AND role = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID, role); err != nil {
		return fmt.Errorf("revoke role: %w", err)
	}
	return nil
}

func (r *roleRepository) list(ctx context.Context, f roleFilter) ([]roleRow, error) {
	var args database.Args
	arg := args.Add

	var where []string
	if f.After != nil {
		where = append(where, "(ro.created_at, ro.id) < ("+arg(f.After.CreatedAt)+", "+arg(f.After.ID)+")")
	}
	query := `SELECT ` + roleColumns + ` FROM roles ro`
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` ORDER BY ro.created_at DESC, ro.id DESC LIMIT ` + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()

	var roles []roleRow
	for rows.Next() {
		role, err := scanRole(rows)
		if err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	return roles, nil
}

func (r *roleRepository) get(ctx context.Context, id uuid.UUID) (roleRow, error) {
	const query = `SELECT ` + roleColumns + ` FROM roles ro WHERE ro.id = $1`
	role, err := scanRole(r.db.Conn(ctx).QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return roleRow{}, ErrRoleNotFound
	}
	if err != nil {
		return roleRow{}, fmt.Errorf("get role: %w", err)
	}
	return role, nil
}

// lockKey locks a role row; changes to the admin role's members take it first, so two admins cannot remove each other at once.
func (r *roleRepository) lockKey(ctx context.Context, id uuid.UUID) (string, error) {
	const query = `SELECT key FROM roles WHERE id = $1 FOR UPDATE`
	var key string
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrRoleNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock role: %w", err)
	}
	return key, nil
}

func (r *roleRepository) lockAdmins(ctx context.Context) error {
	const query = `SELECT 1 FROM roles WHERE key = $1 FOR UPDATE`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, RoleAdmin); err != nil {
		return fmt.Errorf("lock admin role: %w", err)
	}
	return nil
}

func (r *roleRepository) create(ctx context.Context, f roleFields) (uuid.UUID, error) {
	const query = `
		INSERT INTO roles (id, key, name, permissions)
		SELECT g.id, g.id::text, $1, $2 FROM (SELECT gen_random_uuid() AS id) g
		RETURNING id`
	var id uuid.UUID
	if err := r.db.Conn(ctx).QueryRow(ctx, query, f.Name, f.Permissions).Scan(&id); err != nil {
		return uuid.Nil, roleNameError(err, "create")
	}
	return id, nil
}

func (r *roleRepository) update(ctx context.Context, id uuid.UUID, f roleFields) error {
	const query = `
		UPDATE roles SET
			name = CASE WHEN $2 THEN $3 ELSE name END,
			permissions = CASE WHEN $4 THEN $5::TEXT[] ELSE permissions END
		WHERE id = $1`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, id, f.SetName, f.Name, f.SetPermissions, f.Permissions)
	if err != nil {
		return roleNameError(err, "update")
	}
	if tag.RowsAffected() == 0 {
		return ErrRoleNotFound
	}
	return nil
}

func (r *roleRepository) delete(ctx context.Context, id uuid.UUID) error {
	const query = `DELETE FROM roles WHERE id = $1`
	_, err := r.db.Conn(ctx).Exec(ctx, query, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return ErrRoleInUse
	}
	if err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	return nil
}

func (r *roleRepository) roleOf(ctx context.Context, userID uuid.UUID) (string, error) {
	const query = `SELECT role FROM user_roles WHERE user_id = $1`
	var key string
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get role of user: %w", err)
	}
	return key, nil
}

func (r *roleRepository) countMembers(ctx context.Context, key string) (int, error) {
	const query = `SELECT COUNT(*) FROM user_roles WHERE role = $1`
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, key).Scan(&n); err != nil {
		return 0, fmt.Errorf("count role members: %w", err)
	}
	return n, nil
}

// assign replaces the user's role and lifts every block on the user, as staff cannot be blocked; it returns
// false when the user does not exist, is deleted or banned.
func (r *roleRepository) assign(ctx context.Context, userID uuid.UUID, key string) (bool, error) {
	const query = `
		WITH target AS (SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL AND banned_at IS NULL),
		unblocked AS (DELETE FROM blocks WHERE blocked_id IN (SELECT id FROM target)),
		assigned AS (
			INSERT INTO user_roles (user_id, role) SELECT id, $2 FROM target
			ON CONFLICT (user_id) DO UPDATE SET role = EXCLUDED.role, created_at = NOW()
			WHERE user_roles.role <> EXCLUDED.role
		)
		SELECT EXISTS (SELECT 1 FROM target)`
	var found bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, key).Scan(&found); err != nil {
		return false, fmt.Errorf("assign role: %w", err)
	}
	return found, nil
}

func (r *roleRepository) unassign(ctx context.Context, userID uuid.UUID, key string) error {
	const query = `DELETE FROM user_roles WHERE user_id = $1 AND role = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID, key); err != nil {
		return fmt.Errorf("unassign role: %w", err)
	}
	return nil
}

func (r *roleRepository) listMembers(ctx context.Context, f roleMemberFilter) ([]roleMemberRow, error) {
	var args database.Args
	arg := args.Add

	where := []string{"r.role = " + arg(f.Key)}
	if f.After != nil {
		where = append(where, "(r.created_at, r.user_id) < ("+arg(f.After.AssignedAt)+", "+arg(f.After.UserID)+")")
	}
	query := `
		SELECT r.user_id, u.first_name, u.last_name, r.created_at
		FROM user_roles r
		JOIN users u ON u.id = r.user_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY r.created_at DESC, r.user_id DESC
		LIMIT ` + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list role members: %w", err)
	}
	defer rows.Close()

	var members []roleMemberRow
	for rows.Next() {
		var m roleMemberRow
		if err := rows.Scan(&m.UserID, &m.FirstName, &m.LastName, &m.AssignedAt); err != nil {
			return nil, fmt.Errorf("scan role member: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list role members: %w", err)
	}
	return members, nil
}
