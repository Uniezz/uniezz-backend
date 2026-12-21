package campaigns

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrInvalidInput   = errors.New("invalid input")
	ErrInvalidImage   = errors.New("image is missing, not owned by the user or not uploaded")
	ErrEmailDisabled  = errors.New("no sender address for campaign emails is configured")
	ErrNotDraft       = errors.New("the campaign is scheduled or sent")
	ErrSent           = errors.New("the campaign was sent")
	ErrInvalidWebhook = errors.New("invalid webhook signature")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrInvalidImage, Status: http.StatusBadRequest, Code: "invalid_image"},
	{Err: ErrEmailDisabled, Status: http.StatusConflict, Code: "email_disabled"},
	{Err: ErrNotDraft, Status: http.StatusConflict, Code: "campaign_not_draft"},
	{Err: ErrSent, Status: http.StatusConflict, Code: "campaign_sent"},
	{Err: ErrInvalidWebhook, Status: http.StatusUnauthorized, Code: "invalid_webhook"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
}
