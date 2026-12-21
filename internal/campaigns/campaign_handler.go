package campaigns

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type campaignHandler struct {
	campaigns Module
}

type Status string

const (
	StatusDraft     Status = "draft"
	StatusScheduled Status = "scheduled"
	StatusSent      Status = "sent"
)

type CampaignStats struct {
	PushSent       int `json:"pushSent" minimum:"0" doc:"Students with a device the push went to"`
	PushOpened     int `json:"pushOpened" minimum:"0" doc:"Students who opened it from the push or the notification list"`
	EmailSent      int `json:"emailSent" minimum:"0"`
	EmailDelivered int `json:"emailDelivered" minimum:"0"`
	EmailOpened    int `json:"emailOpened" minimum:"0"`
	EmailClicked   int `json:"emailClicked" minimum:"0"`
}

type Campaign struct {
	ID            uuid.UUID                    `json:"id" format:"uuid"`
	Push          bool                         `json:"push"`
	Email         bool                         `json:"email"`
	Texts         map[string]push.CampaignText `json:"texts" doc:"By language; pl is always present"`
	ImageMediaID  *uuid.UUID                   `json:"imageMediaId" format:"uuid" nullable:"true" doc:"Null without a picture"`
	ImageURL      *string                      `json:"imageUrl" nullable:"true" doc:"Null without a picture"`
	Link          *string                      `json:"link" nullable:"true" doc:"Null without a link"`
	UniversityIDs []string                     `json:"universityIds" doc:"Empty when it goes to students of every university"`
	Status        Status                       `json:"status" enum:"draft,scheduled,sent"`
	SendAt        *time.Time                   `json:"sendAt" nullable:"true" doc:"When it goes out or went out; null for a draft"`
	Stats         CampaignStats                `json:"stats"`
	CreatedAt     time.Time                    `json:"createdAt"`
}

type campaignRequest struct {
	Push          bool                         `json:"push" doc:"Send as a push and put it in the notification list"`
	Email         bool                         `json:"email" doc:"Send by email to students who turned emailNews on"`
	Texts         map[string]push.CampaignText `json:"texts" doc:"By language: pl is required; en, uk, ru, be, de and es are optional, and a student without a version in their language gets the Polish one"`
	ImageMediaID  *uuid.UUID                   `json:"imageMediaId,omitempty" format:"uuid" doc:"mediaId of a campaign picture uploaded through createMediaUpload"`
	Link          *string                      `json:"link,omitempty" maxLength:"2000" doc:"https address the push and the email button open; a uniezz.pl one opens in the app" example:"https://uniezz.pl/rewards"`
	UniversityIDs []string                     `json:"universityIds,omitempty" maxItems:"200" doc:"Only students of these universities; leave out for all" example:"[\"umcs\"]"`
}

func (r campaignRequest) change() campaignChange {
	return campaignChange(r)
}

type campaignInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type campaignOutput struct {
	Body Campaign
}

type listCampaignsInput struct {
	httpapi.PageQuery
}

type listCampaignsOutput struct {
	Body struct {
		Items      []Campaign `json:"items"`
		NextCursor *string    `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

var listCampaignsOperation = auth.Authorized(huma.Operation{
	OperationID: "listCampaigns",
	Method:      http.MethodGet,
	Path:        "/campaigns",
	Summary:     "List campaigns with their statistics",
	Description: "Newest first, paginated by cursor.",
	Tags:        []string{"campaigns"},
	Errors:      []int{http.StatusBadRequest},
}, auth.PermissionCampaigns)

func (h *campaignHandler) listCampaigns(ctx context.Context, in *listCampaignsInput) (*listCampaignsOutput, error) {
	items, next, err := h.campaigns.listCampaigns(ctx, in.Cursor, in.Limit)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listCampaignsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type createCampaignInput struct {
	Body campaignRequest
}

var createCampaignOperation = auth.Authorized(huma.Operation{
	OperationID:   "createCampaign",
	Method:        http.MethodPost,
	Path:          "/campaigns",
	Summary:       "Create a campaign draft",
	Description:   "Nothing is sent until scheduleCampaign.",
	Tags:          []string{"campaigns"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionCampaigns)

func (h *campaignHandler) createCampaign(ctx context.Context, in *createCampaignInput) (*campaignOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	campaign, err := h.campaigns.createCampaign(ctx, userID, in.Body.change())
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &campaignOutput{Body: *campaign}, nil
}

var getCampaignOperation = auth.Authorized(huma.Operation{
	OperationID: "getCampaign",
	Method:      http.MethodGet,
	Path:        "/campaigns/{id}",
	Summary:     "Get a campaign with its statistics",
	Tags:        []string{"campaigns"},
	Errors:      []int{http.StatusNotFound},
}, auth.PermissionCampaigns)

func (h *campaignHandler) getCampaign(ctx context.Context, in *campaignInput) (*campaignOutput, error) {
	campaign, err := h.campaigns.campaign(ctx, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &campaignOutput{Body: *campaign}, nil
}

type replaceCampaignInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body campaignRequest
}

var replaceCampaignOperation = auth.Authorized(huma.Operation{
	OperationID: "replaceCampaign",
	Method:      http.MethodPut,
	Path:        "/campaigns/{id}",
	Summary:     "Replace the content and audience of a campaign draft",
	Description: "A field left out is removed. A scheduled or sent campaign is 409 campaign_not_draft: cancel its schedule first.",
	Tags:        []string{"campaigns"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
}, auth.PermissionCampaigns)

func (h *campaignHandler) replaceCampaign(ctx context.Context, in *replaceCampaignInput) (*campaignOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	campaign, err := h.campaigns.replaceCampaign(ctx, userID, in.ID, in.Body.change())
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &campaignOutput{Body: *campaign}, nil
}

var deleteCampaignOperation = auth.Authorized(huma.Operation{
	OperationID:   "deleteCampaign",
	Method:        http.MethodDelete,
	Path:          "/campaigns/{id}",
	Summary:       "Delete a campaign draft",
	Description:   "A scheduled or sent campaign is 409 campaign_not_draft. Deleting it again succeeds.",
	Tags:          []string{"campaigns"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusConflict},
}, auth.PermissionCampaigns)

func (h *campaignHandler) deleteCampaign(ctx context.Context, in *campaignInput) (*struct{}, error) {
	if err := h.campaigns.deleteCampaign(ctx, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type scheduleCampaignInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		SendAt *time.Time `json:"sendAt,omitempty" doc:"Leave out to send within a minute"`
	}
}

var scheduleCampaignOperation = auth.Authorized(huma.Operation{
	OperationID: "scheduleCampaign",
	Method:      http.MethodPut,
	Path:        "/campaigns/{id}/schedule",
	Summary:     "Send a campaign now or at a set time",
	Description: "Scheduling again moves the time. A time in the past is 400, a sent campaign 409 campaign_sent, and an email campaign on a server without a campaign sender address 409 email_disabled.",
	Tags:        []string{"campaigns"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
}, auth.PermissionCampaigns)

func (h *campaignHandler) scheduleCampaign(ctx context.Context, in *scheduleCampaignInput) (*campaignOutput, error) {
	campaign, err := h.campaigns.scheduleCampaign(ctx, in.ID, in.Body.SendAt)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &campaignOutput{Body: *campaign}, nil
}

var unscheduleCampaignOperation = auth.Authorized(huma.Operation{
	OperationID:   "unscheduleCampaign",
	Method:        http.MethodDelete,
	Path:          "/campaigns/{id}/schedule",
	Summary:       "Cancel a scheduled campaign and make it a draft again",
	Description:   "Succeeds for a draft. A sent campaign is 409 campaign_sent.",
	Tags:          []string{"campaigns"},
	DefaultStatus: http.StatusOK,
	Errors:        []int{http.StatusNotFound, http.StatusConflict},
}, auth.PermissionCampaigns)

func (h *campaignHandler) unscheduleCampaign(ctx context.Context, in *campaignInput) (*campaignOutput, error) {
	campaign, err := h.campaigns.unscheduleCampaign(ctx, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &campaignOutput{Body: *campaign}, nil
}

var testCampaignOperation = auth.Authorized(huma.Operation{
	OperationID:   "testCampaign",
	Method:        http.MethodPost,
	Path:          "/campaigns/{id}/test",
	Summary:       "Send a campaign to the logged-in admin only",
	Description:   "On the campaign's channels and in the admin's language, whether or not the admin turned emailNews on. The statistics do not count it.",
	Tags:          []string{"campaigns"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound, http.StatusConflict},
}, auth.PermissionCampaigns)

func (h *campaignHandler) testCampaign(ctx context.Context, in *campaignInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.campaigns.testCampaign(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
