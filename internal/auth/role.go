package auth

import (
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

type Role string

const (
	RoleModerator Role = "moderator"
	RoleAdmin     Role = "admin"
)

func (Role) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{string(RoleModerator), string(RoleAdmin)}
	return schema
}

func builtInRole(key string) bool {
	return key == string(RoleModerator) || key == string(RoleAdmin)
}

type Permission string

const (
	PermissionReports       Permission = "reports"
	PermissionBans          Permission = "bans"
	PermissionVerifications Permission = "verifications"
	PermissionHousing       Permission = "housing"
	PermissionImages        Permission = "images"
	PermissionFAQ           Permission = "faq"
	PermissionCourses       Permission = "courses"
	PermissionRewards       Permission = "rewards"
	PermissionUniversities  Permission = "universities"
	PermissionAudit         Permission = "audit"
	PermissionRoles         Permission = "roles"
	PermissionCampaigns     Permission = "campaigns"
	PermissionMeetups       Permission = "meetups"
)

var allPermissions = []Permission{
	PermissionReports, PermissionBans, PermissionVerifications, PermissionHousing, PermissionImages, PermissionFAQ,
	PermissionCourses, PermissionRewards, PermissionUniversities, PermissionAudit, PermissionRoles, PermissionCampaigns,
	PermissionMeetups,
}

var permissionDescriptions = map[Permission]string{
	PermissionReports:       "Review reports and remove posts, comments, messages, course files and reviews",
	PermissionBans:          "Ban and unban students",
	PermissionVerifications: "Review student ID verifications and revoke them",
	PermissionHousing:       "Manage dorms, their photos and cover, and Google reviews",
	PermissionImages:        "Review and remove uploaded images",
	PermissionFAQ:           "Approve FAQ proposals",
	PermissionCourses:       "Remove whole courses",
	PermissionRewards:       "Manage challenges and coin rewards",
	PermissionUniversities:  "Add and edit universities",
	PermissionAudit:         "Read the log of moderation actions",
	PermissionRoles:         "Create, edit and delete roles and assign them to people",
	PermissionCampaigns:     "Send push and email campaigns to students",
	PermissionMeetups:       "Put official Uniezz meetups on the map",
}

func (Permission) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	values := make([]any, 0, len(allPermissions))
	for _, p := range allPermissions {
		values = append(values, string(p))
	}
	schema.Extensions["x-extensible-enum"] = values
	return schema
}

func (p principal) authorize(required []string) error {
	if len(required) == 0 {
		return nil
	}
	for _, permission := range p.permissions {
		if slices.Contains(required, string(permission)) {
			return nil
		}
	}
	return ErrForbidden
}

// sessionPermissions gives an admin every permission, including ones added after their role was stored.
func sessionPermissions(roles []Role, stored []Permission) []Permission {
	if slices.Contains(roles, RoleAdmin) {
		return slices.Clone(allPermissions)
	}
	return stored
}
