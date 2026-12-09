package housing

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidInput      = errors.New("invalid input")
	ErrContentNotAllowed = errors.New("content not allowed")
	ErrUnknownUniversity = errors.New("unknown university")
	ErrInvalidMapsURL    = errors.New("not a google maps link")
	ErrRateLimited       = errors.New("too many reviews or photo proposals")
	ErrNoMapsURL         = errors.New("the dorm has no google maps link")
	ErrInvalidMedia      = errors.New("media is missing, not owned by the user or not uploaded")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrContentNotAllowed, Status: http.StatusBadRequest, Code: "content_not_allowed"},
	{Err: ErrUnknownUniversity, Status: http.StatusBadRequest, Code: "unknown_university"},
	{Err: ErrInvalidMapsURL, Status: http.StatusBadRequest, Code: "invalid_maps_url"},
	{Err: ErrNoMapsURL, Status: http.StatusConflict, Code: "no_maps_url"},
	{Err: ErrInvalidMedia, Status: http.StatusBadRequest, Code: "invalid_media"},
	{Err: ErrRateLimited, Status: http.StatusTooManyRequests, Code: "rate_limited"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
}
