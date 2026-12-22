package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type roleEnv struct {
	pool   *pgxpool.Pool
	module Module
	api    humatest.TestAPI
}

type roleUser struct {
	id     uuid.UUID
	bearer string
}

func newRoleEnv(t *testing.T) *roleEnv {
	t.Helper()
	pool := setupTestDB(t)
	db := database.New(pool)
	m := Module{
		tx:    db,
		roles: newRoleRepository(db),
		guard: &guard{sessions: NewSessionRepository(db), sessionTTL: time.Hour, now: time.Now},
	}
	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(m.Guard(api))
	m.Register(api)
	return &roleEnv{pool: pool, module: m, api: api}
}

func (e *roleEnv) user(t *testing.T, role Role) roleUser {
	t.Helper()
	id := createTestUser(t, e.pool)
	if role != "" {
		if _, err := e.pool.Exec(context.Background(), "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", id, role); err != nil {
			t.Fatalf("grant %s: %v", role, err)
		}
	}
	token := GenerateSessionToken()
	hash := token.Hash()
	if _, err := NewSessionRepository(database.New(e.pool)).CreateSession(context.Background(), id, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return roleUser{id: id, bearer: "Authorization: Bearer " + token.String()}
}

func (e *roleEnv) createRole(t *testing.T, admin roleUser, name string, permissions ...Permission) StaffRole {
	t.Helper()
	rec := e.api.Post("/auth/roles", admin.bearer, map[string]any{"name": name, "permissions": permissions})
	role := decodeRole[StaffRole](t, rec, http.StatusCreated)
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM user_roles WHERE role = $1", role.Key)
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM roles WHERE id = $1", role.ID)
	})
	return role
}

func decodeRole[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var out T
	if rec.Code != status {
		t.Fatalf("expected %d, got %d: %s", status, rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func (e *roleEnv) me(t *testing.T, u roleUser) principal {
	t.Helper()
	p, err := e.module.guard.authenticate(context.Background(), u.bearer[len("Authorization: "):])
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	return p
}

func roleName() string {
	return "Team " + uuid.NewString()[:8]
}

func TestRoles(t *testing.T) {
	e := newRoleEnv(t)

	t.Run("an admin creates a role, assigns it and the holder gets exactly its permissions", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		role := e.createRole(t, admin, roleName(), PermissionHousing, PermissionHousing, PermissionImages)
		if !slices.Equal(role.Permissions, []Permission{PermissionHousing, PermissionImages}) || role.BuiltIn || role.MemberCount != 0 {
			t.Errorf("role = %+v", role)
		}

		member := e.user(t, "")
		for range 2 {
			if rec := e.api.Put("/auth/roles/"+role.ID.String()+"/members/"+member.id.String(), admin.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("assign: expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
		p := e.me(t, member)
		if !slices.Equal(p.permissions, []Permission{PermissionHousing, PermissionImages}) || len(p.roles) != 0 {
			t.Errorf("member permissions = %v roles = %v", p.permissions, p.roles)
		}

		members := decodeRole[struct{ Items []RoleMember }](t, e.api.Get("/auth/roles/"+role.ID.String()+"/members", admin.bearer), http.StatusOK)
		if len(members.Items) != 1 || members.Items[0].UserID != member.id {
			t.Errorf("members = %+v", members.Items)
		}
		if got := decodeRole[StaffRole](t, e.api.Get("/auth/roles/"+role.ID.String(), admin.bearer), http.StatusOK); got.MemberCount != 1 {
			t.Errorf("memberCount = %d, want 1", got.MemberCount)
		}
	})

	t.Run("changing a role's permissions applies to its holders at once", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		role := e.createRole(t, admin, roleName(), PermissionHousing)
		member := e.user(t, "")
		if rec := e.api.Put("/auth/roles/"+role.ID.String()+"/members/"+member.id.String(), admin.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("assign: %d", rec.Code)
		}

		name := roleName()
		got := decodeRole[StaffRole](t, e.api.Patch("/auth/roles/"+role.ID.String(), admin.bearer, map[string]any{"name": "  " + name + " ", "permissions": []string{"bans"}}), http.StatusOK)
		if got.Name != name || !slices.Equal(got.Permissions, []Permission{PermissionBans}) {
			t.Errorf("updated role = %+v", got)
		}
		if p := e.me(t, member); !slices.Equal(p.permissions, []Permission{PermissionBans}) {
			t.Errorf("member permissions = %v, want [bans]", p.permissions)
		}
	})

	t.Run("assigning another role replaces the one the student had", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		member := e.user(t, RoleModerator)
		role := e.createRole(t, admin, roleName(), PermissionFAQ)

		if rec := e.api.Put("/auth/roles/"+role.ID.String()+"/members/"+member.id.String(), admin.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("assign: %d", rec.Code)
		}
		if p := e.me(t, member); len(p.roles) != 0 || !slices.Equal(p.permissions, []Permission{PermissionFAQ}) {
			t.Errorf("roles = %v permissions = %v, want only the new role", p.roles, p.permissions)
		}

		for range 2 {
			if rec := e.api.Delete("/auth/roles/"+role.ID.String()+"/members/"+member.id.String(), admin.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("unassign: %d", rec.Code)
			}
		}
		if p := e.me(t, member); len(p.permissions) != 0 {
			t.Errorf("permissions after unassign = %v", p.permissions)
		}
	})

	t.Run("a role still held cannot be deleted, an empty one can, twice", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		role := e.createRole(t, admin, roleName())
		member := e.user(t, "")
		if rec := e.api.Put("/auth/roles/"+role.ID.String()+"/members/"+member.id.String(), admin.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("assign: %d", rec.Code)
		}

		expectJSONError(t, e.api.Delete("/auth/roles/"+role.ID.String(), admin.bearer), http.StatusConflict, "role_in_use")
		if rec := e.api.Delete("/auth/roles/"+role.ID.String()+"/members/"+member.id.String(), admin.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("unassign: %d", rec.Code)
		}
		for range 2 {
			if rec := e.api.Delete("/auth/roles/"+role.ID.String(), admin.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("delete: expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("built-in roles cannot be deleted and admin cannot be changed, moderator can", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		var adminID, moderatorID uuid.UUID
		if err := e.pool.QueryRow(context.Background(), "SELECT (SELECT id FROM roles WHERE key = 'admin'), (SELECT id FROM roles WHERE key = 'moderator')").Scan(&adminID, &moderatorID); err != nil {
			t.Fatal(err)
		}

		expectJSONError(t, e.api.Delete("/auth/roles/"+adminID.String(), admin.bearer), http.StatusConflict, "role_built_in")
		expectJSONError(t, e.api.Delete("/auth/roles/"+moderatorID.String(), admin.bearer), http.StatusConflict, "role_built_in")
		expectJSONError(t, e.api.Patch("/auth/roles/"+adminID.String(), admin.bearer, map[string]any{"permissions": []string{}}), http.StatusConflict, "role_built_in")

		got := decodeRole[StaffRole](t, e.api.Patch("/auth/roles/"+moderatorID.String(), admin.bearer, map[string]any{"name": "Moderator"}), http.StatusOK)
		if !got.BuiltIn || got.Key != string(RoleModerator) {
			t.Errorf("moderator role = %+v", got)
		}
	})

	t.Run("bad input is rejected", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		name := roleName()
		e.createRole(t, admin, name)

		expectJSONError(t, e.api.Post("/auth/roles", admin.bearer, map[string]any{"name": "Name", "permissions": []string{"everything"}}), http.StatusBadRequest, "invalid_input")
		expectJSONError(t, e.api.Post("/auth/roles", admin.bearer, map[string]any{"name": "   "}), http.StatusBadRequest, "invalid_input")
		expectJSONError(t, e.api.Post("/auth/roles", admin.bearer, map[string]any{"name": " " + name}), http.StatusConflict, "role_name_taken")
		expectJSONError(t, e.api.Get("/auth/roles/"+uuid.NewString(), admin.bearer), http.StatusNotFound, "not_found")
		expectJSONError(t, e.api.Put("/auth/roles/"+uuid.NewString()+"/members/"+admin.id.String(), admin.bearer), http.StatusNotFound, "not_found")
	})

	t.Run("roles list pages through every role once", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		created := []StaffRole{e.createRole(t, admin, roleName()), e.createRole(t, admin, roleName())}

		seen := map[uuid.UUID]int{}
		cursor := ""
		for range 100 {
			url := "/auth/roles?limit=1"
			if cursor != "" {
				url += "&cursor=" + cursor
			}
			page := decodeRole[struct {
				Items      []StaffRole
				NextCursor *string
			}](t, e.api.Get(url, admin.bearer), http.StatusOK)
			for _, r := range page.Items {
				seen[r.ID]++
			}
			if page.NextCursor == nil {
				break
			}
			cursor = *page.NextCursor
		}
		for _, r := range created {
			if seen[r.ID] != 1 {
				t.Errorf("role %s seen %d times", r.ID, seen[r.ID])
			}
		}
	})

	t.Run("only holders of the roles permission manage roles", func(t *testing.T) {
		moderator := e.user(t, RoleModerator)
		expectJSONError(t, e.api.Get("/auth/roles", moderator.bearer), http.StatusForbidden, "forbidden")
		expectJSONError(t, e.api.Post("/auth/roles", moderator.bearer, map[string]any{"name": "x"}), http.StatusForbidden, "forbidden")
		expectJSONError(t, e.api.Get("/auth/permissions"), http.StatusUnauthorized, "unauthorized")
		expectJSONError(t, e.api.Put("/auth/roles/"+uuid.NewString()+"/members/"+uuid.NewString()), http.StatusUnauthorized, "unauthorized")

		admin := e.user(t, RoleAdmin)
		perms := decodeRole[struct{ Items []PermissionInfo }](t, e.api.Get("/auth/permissions", admin.bearer), http.StatusOK)
		if len(perms.Items) != len(allPermissions) || perms.Items[0].Description == "" {
			t.Errorf("permissions = %+v", perms.Items)
		}
	})
}

var errRollback = errors.New("rollback")

func TestRoles_LastAdmin(t *testing.T) {
	e := newRoleEnv(t)
	ctx := context.Background()

	t.Run("the last admin cannot lose admin, by replacement or removal", func(t *testing.T) {
		last := e.user(t, RoleAdmin)
		var adminID, moderatorID uuid.UUID
		if err := e.pool.QueryRow(ctx, "SELECT (SELECT id FROM roles WHERE key = 'admin'), (SELECT id FROM roles WHERE key = 'moderator')").Scan(&adminID, &moderatorID); err != nil {
			t.Fatal(err)
		}

		// Other admins in the shared database are removed only inside this transaction, which is rolled back.
		err := e.module.tx.WithTx(ctx, func(ctx context.Context) error {
			if _, err := database.New(e.pool).Conn(ctx).Exec(ctx, "DELETE FROM user_roles WHERE role = 'admin' AND user_id <> $1", last.id); err != nil {
				return err
			}
			if err := e.module.assignRole(ctx, moderatorID, last.id); !errors.Is(err, ErrLastAdmin) {
				t.Errorf("replacing the last admin: got %v, want ErrLastAdmin", err)
			}
			if err := e.module.unassignRole(ctx, adminID, last.id); !errors.Is(err, ErrLastAdmin) {
				t.Errorf("removing the last admin: got %v, want ErrLastAdmin", err)
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatalf("transaction: %v", err)
		}
	})

	t.Run("an admin can step down while another admin remains", func(t *testing.T) {
		first, second := e.user(t, RoleAdmin), e.user(t, RoleAdmin)
		var adminID uuid.UUID
		if err := e.pool.QueryRow(ctx, "SELECT id FROM roles WHERE key = 'admin'").Scan(&adminID); err != nil {
			t.Fatal(err)
		}
		if rec := e.api.Delete("/auth/roles/"+adminID.String()+"/members/"+first.id.String(), second.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("unassign: expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestGrantRole_KeepsAdmin(t *testing.T) {
	e := newRoleEnv(t)
	ctx := context.Background()

	t.Run("granting moderator to an admin leaves them admin", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		if err := e.module.GrantRole(ctx, admin.id, RoleModerator); err != nil {
			t.Fatalf("GrantRole: %v", err)
		}
		if p := e.me(t, admin); !slices.Equal(p.roles, []Role{RoleAdmin}) {
			t.Errorf("roles = %v, want [admin]", p.roles)
		}
	})

	t.Run("a role, assigned or granted, lifts the blocks students put on its holder", func(t *testing.T) {
		admin := e.user(t, RoleAdmin)
		role := e.createRole(t, admin, roleName(), PermissionFAQ)
		assigned, granted, blocker := e.user(t, ""), e.user(t, ""), e.user(t, "")
		for _, blocked := range []roleUser{assigned, granted} {
			if _, err := e.pool.Exec(ctx, "INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2), ($2, $1)", blocker.id, blocked.id); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() {
			_, _ = e.pool.Exec(context.Background(), "DELETE FROM blocks WHERE blocker_id = ANY($1)", []uuid.UUID{blocker.id, assigned.id, granted.id})
		})

		if rec := e.api.Put("/auth/roles/"+role.ID.String()+"/members/"+assigned.id.String(), admin.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("assign: %d", rec.Code)
		}
		if err := e.module.GrantRole(ctx, granted.id, RoleModerator); err != nil {
			t.Fatalf("GrantRole: %v", err)
		}
		var onStaff, byStaff int
		if err := e.pool.QueryRow(ctx, `SELECT
			(SELECT COUNT(*) FROM blocks WHERE blocker_id = $1)::int,
			(SELECT COUNT(*) FROM blocks WHERE blocked_id = $1)::int`, blocker.id).Scan(&onStaff, &byStaff); err != nil {
			t.Fatal(err)
		}
		if onStaff != 0 || byStaff != 2 {
			t.Errorf("blocks on staff = %d, by staff = %d, want 0 and 2: staff may still block", onStaff, byStaff)
		}
	})

	t.Run("granting moderator to a student gives the moderator permissions", func(t *testing.T) {
		u := e.user(t, "")
		if err := e.module.GrantRole(ctx, u.id, RoleModerator); err != nil {
			t.Fatalf("GrantRole: %v", err)
		}
		p := e.me(t, u)
		if !slices.Equal(p.roles, []Role{RoleModerator}) || !slices.Contains(p.permissions, PermissionReports) || slices.Contains(p.permissions, PermissionRoles) {
			t.Errorf("roles = %v permissions = %v", p.roles, p.permissions)
		}
	})
}
