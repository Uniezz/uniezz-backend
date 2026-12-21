package push

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
)

type settingsHandler struct {
	push Module
}

type NotificationSettings struct {
	Enabled  bool `json:"enabled" doc:"false stops every push notification to the student's devices"`
	Messages bool `json:"messages" doc:"Messages, chat requests, reactions to the student's messages and being added to a group"`
	Matches  bool `json:"matches" doc:"New matches"`
	Social   bool `json:"social" doc:"Comments, replies, likes, new followers and comments on the student's courses"`
	Rewards  bool `json:"rewards" doc:"Friends who joined with the student's invite, and gifts"`

	Campaigns bool `json:"campaigns" doc:"News from uniezz"`
	EmailNews bool `json:"emailNews" doc:"News from uniezz by email; false until the student turns it on"`
}

type getMyPushSettingsOutput struct {
	Body NotificationSettings
}

var getMyPushSettingsOperation = auth.Authenticated(huma.Operation{
	OperationID: "getMyPushSettings",
	Method:      http.MethodGet,
	Path:        "/push/settings/me",
	Summary:     "Get the logged-in student's push notification settings",
	Tags:        []string{"push"},
})

func (h *settingsHandler) getSettings(ctx context.Context, _ *struct{}) (*getMyPushSettingsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	settings, err := h.push.getSettings(ctx, userID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getMyPushSettingsOutput{Body: *settings}, nil
}

type updateMyPushSettingsInput struct {
	Body struct {
		Enabled  *bool `json:"enabled,omitempty" doc:"false stops every push notification to the student's devices"`
		Messages *bool `json:"messages,omitempty" doc:"Messages, chat requests, reactions and group invites"`
		Matches  *bool `json:"matches,omitempty" doc:"New matches"`
		Social   *bool `json:"social,omitempty" doc:"Comments, replies, likes, followers and course comments"`
		Rewards  *bool `json:"rewards,omitempty" doc:"Friends who joined with the student's invite, and gifts"`

		Campaigns *bool `json:"campaigns,omitempty" doc:"News from uniezz"`
		EmailNews *bool `json:"emailNews,omitempty" doc:"The student's consent to news by email; works whatever enabled is"`
	}
}

type updateMyPushSettingsOutput struct {
	Body NotificationSettings
}

var updateMyPushSettingsOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID: "updateMyPushSettings",
	Method:      http.MethodPatch,
	Path:        "/push/settings/me",
	Summary:     "Update the logged-in student's push notification settings",
	Description: "Fields left out keep their value. A category only matters while enabled is true; the in-app notification list is kept either way.",
	Tags:        []string{"push"},
}))

func (h *settingsHandler) updateSettings(ctx context.Context, in *updateMyPushSettingsInput) (*updateMyPushSettingsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	settings, err := h.push.updateSettings(ctx, userID, settingsChange{
		Enabled:  in.Body.Enabled,
		Messages: in.Body.Messages,
		Matches:  in.Body.Matches,
		Social:   in.Body.Social,
		Rewards:  in.Body.Rewards,

		Campaigns: in.Body.Campaigns,
		EmailNews: in.Body.EmailNews,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &updateMyPushSettingsOutput{Body: *settings}, nil
}
