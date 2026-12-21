package campaigns

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type deliveryHandler struct {
	campaigns Module
}

var markCampaignOpenedOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "markCampaignOpened",
	Method:        http.MethodPut,
	Path:          "/campaigns/{id}/opened",
	Summary:       "Record that the logged-in student opened a campaign",
	Description:   "Call it when the student taps the push or its entry in the notification list. Repeating it, or sending an unknown id, succeeds and changes nothing.",
	Tags:          []string{"campaigns"},
	DefaultStatus: http.StatusNoContent,
}))

func (h *deliveryHandler) markCampaignOpened(ctx context.Context, in *campaignInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.campaigns.markOpened(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type unsubscribeInput struct {
	ID uuid.UUID `path:"id" format:"uuid" doc:"From the link in the email"`
}

var unsubscribeOperation = huma.Operation{
	OperationID:   "unsubscribeFromEmailNews",
	Method:        http.MethodPost,
	Path:          "/campaigns/unsubscribe/{id}",
	Summary:       "Stop news by email for the student who got this email",
	Description:   "Needs no session. Repeating it, or sending an unknown id, succeeds.",
	Tags:          []string{"campaigns"},
	DefaultStatus: http.StatusNoContent,
}

func (h *deliveryHandler) unsubscribe(ctx context.Context, in *unsubscribeInput) (*struct{}, error) {
	if err := h.campaigns.unsubscribe(ctx, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type receiveResendWebhookInput struct {
	ID        string `header:"svix-id"`
	Timestamp string `header:"svix-timestamp"`
	Signature string `header:"svix-signature"`
	RawBody   []byte
}

var receiveResendWebhookOperation = huma.Operation{
	OperationID:   "receiveResendWebhook",
	Method:        http.MethodPost,
	Path:          "/campaigns/webhooks/resend",
	Summary:       "Receive delivery, open, click and complaint events of campaign emails",
	Description:   "For Resend only, signed with its webhook secret. A complaint turns news by email off for the student.",
	Tags:          []string{"campaigns"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusUnauthorized},
}

func (h *deliveryHandler) receiveResendWebhook(ctx context.Context, in *receiveResendWebhookInput) (*struct{}, error) {
	err := h.campaigns.receiveWebhook(ctx, in.RawBody, mail.WebhookSignature{ID: in.ID, Timestamp: in.Timestamp, Signature: in.Signature})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
