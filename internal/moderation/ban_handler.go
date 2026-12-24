package moderation

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type banHandler struct {
	moderation Module
}

type Ban struct {
	UserID   uuid.UUID  `json:"userId" format:"uuid"`
	BannedAt *time.Time `json:"bannedAt" nullable:"true" doc:"Null when the student is not banned"`
}

type banInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type banUserInput struct {
	ID     uuid.UUID `path:"id" format:"uuid"`
	Reason string    `query:"reason" required:"true" enum:"spam,harassment,hate_speech,sexual_content,csae,illegal_content,impersonation,intellectual_property,other" doc:"The ground of the ban, named in the statement of reasons the student gets"`
	Note   string    `query:"note" maxLength:"2000" doc:"Optional explanation for the student; up to 500 characters after HTML is stripped. It travels in the URL, so leave out names and other personal data" example:"Repeated insults in chats after a warning."`
}

type getBanOutput struct {
	Body Ban
}

var getBanOperation = auth.Authorized(huma.Operation{
	OperationID: "getBan",
	Method:      http.MethodGet,
	Path:        "/moderation/users/{id}/ban",
	Summary:     "Get whether a student is banned",
	Description: "Moderators and admins only.",
	Tags:        []string{"moderation"},
	Errors:      []int{http.StatusNotFound},
}, auth.PermissionBans)

func (h *banHandler) getBan(ctx context.Context, in *banInput) (*getBanOutput, error) {
	ban, err := h.moderation.ban(ctx, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getBanOutput{Body: *ban}, nil
}

var banUserOperation = auth.Authorized(huma.Operation{
	OperationID:   "banUser",
	Method:        http.MethodPut,
	Path:          "/moderation/users/{id}/ban",
	Summary:       "Ban a student",
	Description:   "Ends every session of the student at once, refuses new sign-ins with 403 banned, cancels the student's meetups that are not over, and marks pending reports about the student reviewed. Banning again changes nothing. Moderators and admins cannot be banned: an admin revokes the role first.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
}, auth.PermissionBans)

func (h *banHandler) banUser(ctx context.Context, in *banUserInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.banUser(ctx, userID, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var unbanUserOperation = auth.Authorized(huma.Operation{
	OperationID:   "unbanUser",
	Method:        http.MethodDelete,
	Path:          "/moderation/users/{id}/ban",
	Summary:       "Lift a student's ban",
	Description:   "The student can sign in again, sessions from before the ban work again until they expire, and the student is told by email. Unbanning a student who is not banned succeeds and tells nobody.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
}, auth.PermissionBans)

func (h *banHandler) unbanUser(ctx context.Context, in *banInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.unbanUser(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
