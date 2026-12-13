package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type roleHandler struct {
	auth Module
}

type StaffRole struct {
	ID          uuid.UUID    `json:"id" format:"uuid"`
	Key         string       `json:"key" doc:"moderator or admin for the built-in roles, the id for roles an admin created; profiles show only built-in keys in roles" example:"moderator"`
	Name        string       `json:"name" example:"Housing team"`
	Permissions []Permission `json:"permissions" doc:"What holders may do; the admin role always has every permission"`
	BuiltIn     bool         `json:"builtIn" doc:"Admin and moderator cannot be deleted, and admin cannot be changed"`
	MemberCount int          `json:"memberCount" minimum:"0" doc:"Students who hold this role"`
	CreatedAt   time.Time    `json:"createdAt"`
}

type PermissionInfo struct {
	Permission  Permission `json:"permission" example:"housing"`
	Description string     `json:"description" example:"Manage dorms, their photos and cover, and Google reviews"`
}

type RoleMember struct {
	UserID     uuid.UUID `json:"userId" format:"uuid"`
	FirstName  *string   `json:"firstName" nullable:"true" doc:"Null until the student fills it in" example:"Anna"`
	LastName   *string   `json:"lastName" nullable:"true" doc:"Null until the student fills it in" example:"Kowalska"`
	AssignedAt time.Time `json:"assignedAt"`
}

type roleRequest struct {
	Name        *string       `json:"name,omitempty" minLength:"1" maxLength:"200" doc:"At most 40 characters after trimming; unique, case ignored" example:"Housing team"`
	Permissions *[]Permission `json:"permissions,omitempty" maxItems:"50" doc:"Values from GET /auth/permissions; duplicates are ignored" example:"[\"housing\"]"`
}

type listPermissionsOutput struct {
	Body struct {
		Items []PermissionInfo `json:"items"`
	}
}

var listPermissionsOperation = Authorized(huma.Operation{
	OperationID: "listPermissions",
	Method:      http.MethodGet,
	Path:        "/auth/permissions",
	Summary:     "List the permissions a role can carry",
	Description: "Every permission with a description, in a fixed order. The list is fixed-size by design: permissions come with the code, not from admins.",
	Tags:        []string{"auth"},
}, PermissionRoles)

func (h *roleHandler) listPermissions(_ context.Context, _ *struct{}) (*listPermissionsOutput, error) {
	out := &listPermissionsOutput{}
	out.Body.Items = h.auth.listPermissions()
	return out, nil
}

type listRolesInput struct {
	httpapi.PageQuery
}

type listRolesOutput struct {
	Body struct {
		Items      []StaffRole `json:"items"`
		NextCursor *string     `json:"nextCursor" nullable:"true" doc:"Null on the last page"`
	}
}

var listRolesOperation = Authorized(huma.Operation{
	OperationID: "listRoles",
	Method:      http.MethodGet,
	Path:        "/auth/roles",
	Summary:     "List staff roles",
	Description: "Newest first, the built-in admin and moderator roles last.",
	Tags:        []string{"auth"},
	Errors:      []int{http.StatusBadRequest},
}, PermissionRoles)

func (h *roleHandler) listRoles(ctx context.Context, in *listRolesInput) (*listRolesOutput, error) {
	items, next, err := h.auth.listRoles(ctx, in.Cursor, in.Limit)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listRolesOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type roleInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type roleOutput struct {
	Body StaffRole
}

var getRoleOperation = Authorized(huma.Operation{
	OperationID: "getRole",
	Method:      http.MethodGet,
	Path:        "/auth/roles/{id}",
	Summary:     "Get a staff role",
	Tags:        []string{"auth"},
	Errors:      []int{http.StatusNotFound},
}, PermissionRoles)

func (h *roleHandler) getRole(ctx context.Context, in *roleInput) (*roleOutput, error) {
	role, err := h.auth.getRole(ctx, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &roleOutput{Body: *role}, nil
}

type createRoleInput struct {
	Body struct {
		Name        string       `json:"name" minLength:"1" maxLength:"200" doc:"At most 40 characters after trimming; unique, case ignored" example:"Housing team"`
		Permissions []Permission `json:"permissions,omitempty" maxItems:"50" doc:"Values from GET /auth/permissions; empty or omitted gives none" example:"[\"housing\"]"`
	}
}

var createRoleOperation = Authorized(huma.Operation{
	OperationID:   "createRole",
	Method:        http.MethodPost,
	Path:          "/auth/roles",
	Summary:       "Create a staff role",
	Description:   "The role starts with no members. An unknown permission is 400 invalid_input; a name already used is 409 role_name_taken.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusConflict},
}, PermissionRoles)

func (h *roleHandler) createRole(ctx context.Context, in *createRoleInput) (*roleOutput, error) {
	role, err := h.auth.createRole(ctx, roleChange{Name: &in.Body.Name, Permissions: &in.Body.Permissions})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &roleOutput{Body: *role}, nil
}

type updateRoleInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body roleRequest
}

var updateRoleOperation = Authorized(huma.Operation{
	OperationID: "updateRole",
	Method:      http.MethodPatch,
	Path:        "/auth/roles/{id}",
	Summary:     "Rename a staff role or change its permissions",
	Description: "Changes only the fields present and returns the role; holders get the new permissions on their next request. The admin role cannot be changed: 409 role_built_in.",
	Tags:        []string{"auth"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
}, PermissionRoles)

func (h *roleHandler) updateRole(ctx context.Context, in *updateRoleInput) (*roleOutput, error) {
	role, err := h.auth.updateRole(ctx, in.ID, roleChange{Name: in.Body.Name, Permissions: in.Body.Permissions})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &roleOutput{Body: *role}, nil
}

var deleteRoleOperation = Authorized(huma.Operation{
	OperationID:   "deleteRole",
	Method:        http.MethodDelete,
	Path:          "/auth/roles/{id}",
	Summary:       "Delete a staff role",
	Description:   "A role someone still holds is 409 role_in_use, and the built-in roles are 409 role_built_in. Deleting a role that is already gone succeeds.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusConflict},
}, PermissionRoles)

func (h *roleHandler) deleteRole(ctx context.Context, in *roleInput) (*struct{}, error) {
	if err := h.auth.deleteRole(ctx, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type listRoleMembersInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
	httpapi.PageQuery
}

type listRoleMembersOutput struct {
	Body struct {
		Items      []RoleMember `json:"items"`
		NextCursor *string      `json:"nextCursor" nullable:"true" doc:"Null on the last page"`
	}
}

var listRoleMembersOperation = Authorized(huma.Operation{
	OperationID: "listRoleMembers",
	Method:      http.MethodGet,
	Path:        "/auth/roles/{id}/members",
	Summary:     "List the students who hold a staff role",
	Description: "Most recently assigned first.",
	Tags:        []string{"auth"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
}, PermissionRoles)

func (h *roleHandler) listRoleMembers(ctx context.Context, in *listRoleMembersInput) (*listRoleMembersOutput, error) {
	items, next, err := h.auth.listRoleMembers(ctx, roleMemberQuery{RoleID: in.ID, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listRoleMembersOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type roleMemberInput struct {
	ID     uuid.UUID `path:"id" format:"uuid"`
	UserID uuid.UUID `path:"userId" format:"uuid"`
}

var assignRoleOperation = Authorized(huma.Operation{
	OperationID:   "assignRole",
	Method:        http.MethodPut,
	Path:          "/auth/roles/{id}/members/{userId}",
	Summary:       "Give a student a staff role",
	Description:   "A student holds one role, so this replaces the one they had; assigning it again changes nothing. An unknown, deleted or banned student is 404; taking admin from the last admin is 409 last_admin.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound, http.StatusConflict},
}, PermissionRoles)

func (h *roleHandler) assignRole(ctx context.Context, in *roleMemberInput) (*struct{}, error) {
	if err := h.auth.assignRole(ctx, in.ID, in.UserID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var unassignRoleOperation = Authorized(huma.Operation{
	OperationID:   "unassignRole",
	Method:        http.MethodDelete,
	Path:          "/auth/roles/{id}/members/{userId}",
	Summary:       "Take a staff role away from a student",
	Description:   "The student becomes a regular student. Taking a role they do not hold succeeds; taking admin from the last admin is 409 last_admin.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusConflict},
}, PermissionRoles)

func (h *roleHandler) unassignRole(ctx context.Context, in *roleMemberInput) (*struct{}, error) {
	if err := h.auth.unassignRole(ctx, in.ID, in.UserID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
