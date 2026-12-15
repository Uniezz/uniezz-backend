package moderation

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type usernameHandler struct {
	moderation Module
}

type resetUsernameInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var resetUsernameOperation = auth.Authorized(huma.Operation{
	OperationID:   "resetUsername",
	Method:        http.MethodDelete,
	Path:          "/moderation/users/{id}/username",
	Summary:       "Reset a student's username",
	Description:   "Clears the username so the student can choose another one. Staff usernames cannot be reset, as staff cannot be banned.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound, http.StatusConflict},
}, auth.PermissionBans)

func (h *usernameHandler) resetUsername(ctx context.Context, in *resetUsernameInput) (*struct{}, error) {
	actorID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}
	if err := h.moderation.resetUsername(ctx, actorID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
