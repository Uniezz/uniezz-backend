package auth

import (
	"context"
	"errors"
	"slices"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
)

type roleChange struct {
	Name        *string
	Permissions *[]Permission
}

type roleMemberQuery struct {
	RoleID uuid.UUID
	Cursor string
	Limit  int
}

func (c roleChange) fields() (roleFields, error) {
	var f roleFields
	if c.Name != nil {
		name, err := cleanRoleName(*c.Name)
		if err != nil {
			return roleFields{}, err
		}
		f.Name, f.SetName = name, true
	}
	if c.Permissions != nil {
		permissions, err := cleanPermissions(*c.Permissions)
		if err != nil {
			return roleFields{}, err
		}
		f.Permissions, f.SetPermissions = permissions, true
	}
	return f, nil
}

func cleanPermissions(in []Permission) ([]Permission, error) {
	for _, p := range in {
		if !slices.Contains(allPermissions, p) {
			return nil, ErrInvalidInput
		}
	}
	out := make([]Permission, 0, len(in))
	for _, p := range allPermissions {
		if slices.Contains(in, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m Module) listPermissions() []PermissionInfo {
	out := make([]PermissionInfo, 0, len(allPermissions))
	for _, p := range allPermissions {
		out = append(out, PermissionInfo{Permission: p, Description: permissionDescriptions[p]})
	}
	return out
}

func (m Module) listRoles(ctx context.Context, cursor string, limit int) ([]StaffRole, *string, error) {
	filter := roleFilter{Limit: limit + 1}
	if cursor != "" {
		var after roleCursor
		if err := httpapi.DecodeCursor(cursor, &after); err != nil {
			return nil, nil, err
		}
		filter.After = &after
	}
	rows, err := m.roles.list(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, limit, func(last roleRow) any {
		return roleCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	items := make([]StaffRole, 0, len(rows))
	for _, row := range rows {
		items = append(items, toStaffRole(row))
	}
	return items, next, nil
}

func (m Module) getRole(ctx context.Context, id uuid.UUID) (*StaffRole, error) {
	row, err := m.roles.get(ctx, id)
	if err != nil {
		return nil, err
	}
	role := toStaffRole(row)
	return &role, nil
}

func (m Module) createRole(ctx context.Context, change roleChange) (*StaffRole, error) {
	if change.Name == nil {
		return nil, ErrInvalidInput
	}
	if change.Permissions == nil {
		change.Permissions = &[]Permission{}
	}
	fields, err := change.fields()
	if err != nil {
		return nil, err
	}
	id, err := m.roles.create(ctx, fields)
	if err != nil {
		return nil, err
	}
	return m.getRole(ctx, id)
}

func (m Module) updateRole(ctx context.Context, id uuid.UUID, change roleChange) (*StaffRole, error) {
	fields, err := change.fields()
	if err != nil {
		return nil, err
	}
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		key, err := m.roles.lockKey(ctx, id)
		if err != nil {
			return err
		}
		if key == string(RoleAdmin) {
			return ErrRoleBuiltIn
		}
		return m.roles.update(ctx, id, fields)
	})
	if err != nil {
		return nil, err
	}
	return m.getRole(ctx, id)
}

func (m Module) deleteRole(ctx context.Context, id uuid.UUID) error {
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		key, err := m.roles.lockKey(ctx, id)
		if err != nil {
			return err
		}
		if builtInRole(key) {
			return ErrRoleBuiltIn
		}
		return m.roles.delete(ctx, id)
	})
	if errors.Is(err, ErrRoleNotFound) {
		return nil
	}
	return err
}

func (m Module) listRoleMembers(ctx context.Context, q roleMemberQuery) ([]RoleMember, *string, error) {
	filter := roleMemberFilter{Limit: q.Limit + 1}
	if q.Cursor != "" {
		var after roleMemberCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return nil, nil, err
		}
		filter.After = &after
	}
	role, err := m.roles.get(ctx, q.RoleID)
	if err != nil {
		return nil, nil, err
	}
	filter.Key = role.Key
	rows, err := m.roles.listMembers(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last roleMemberRow) any {
		return roleMemberCursor{AssignedAt: last.AssignedAt, UserID: last.UserID}
	})
	if err != nil {
		return nil, nil, err
	}
	items := make([]RoleMember, 0, len(rows))
	for _, row := range rows {
		items = append(items, RoleMember(row))
	}
	return items, next, nil
}

func (m Module) assignRole(ctx context.Context, roleID, userID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.roles.lockAdmins(ctx); err != nil {
			return err
		}
		key, err := m.roles.lockKey(ctx, roleID)
		if err != nil {
			return err
		}
		if key != string(RoleAdmin) {
			if err := m.keepAnAdmin(ctx, userID); err != nil {
				return err
			}
		}
		found, err := m.roles.assign(ctx, userID, key)
		if err != nil {
			return err
		}
		if !found {
			return ErrUserNotFound
		}
		return nil
	})
}

func (m Module) unassignRole(ctx context.Context, roleID, userID uuid.UUID) error {
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.roles.lockAdmins(ctx); err != nil {
			return err
		}
		key, err := m.roles.lockKey(ctx, roleID)
		if err != nil {
			return err
		}
		if key == string(RoleAdmin) {
			if err := m.keepAnAdmin(ctx, userID); err != nil {
				return err
			}
		}
		return m.roles.unassign(ctx, userID, key)
	})
	if errors.Is(err, ErrRoleNotFound) {
		return nil
	}
	return err
}

// keepAnAdmin refuses to take admin away from the last admin, so nobody can lock everyone out of the roles.
func (m Module) keepAnAdmin(ctx context.Context, userID uuid.UUID) error {
	current, err := m.roles.roleOf(ctx, userID)
	if err != nil || current != string(RoleAdmin) {
		return err
	}
	admins, err := m.roles.countMembers(ctx, string(RoleAdmin))
	if err != nil {
		return err
	}
	if admins <= 1 {
		return ErrLastAdmin
	}
	return nil
}

func toStaffRole(row roleRow) StaffRole {
	return StaffRole{
		ID:          row.ID,
		Key:         row.Key,
		Name:        row.Name,
		Permissions: row.Permissions,
		BuiltIn:     builtInRole(row.Key),
		MemberCount: row.MemberCount,
		CreatedAt:   row.CreatedAt,
	}
}
