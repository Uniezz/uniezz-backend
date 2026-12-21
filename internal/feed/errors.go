package feed

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidInput      = errors.New("invalid input")
	ErrInvalidUniversity = errors.New("posts may target only the author's university or all")
	ErrInvalidMedia      = errors.New("media is missing, not owned by the user or not uploaded")
	ErrKeyReused         = errors.New("idempotency key was used with a different request")
	ErrResourceDeleted   = errors.New("the resource created with this idempotency key was deleted")
	ErrRateLimited       = errors.New("too many requests")
	ErrContentNotAllowed = errors.New("content not allowed")
	ErrNotEnoughCoins    = errors.New("not enough coins")
	ErrPriceChanged      = errors.New("the price is not the one the student saw")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrContentNotAllowed, Status: http.StatusBadRequest, Code: "content_not_allowed"},
	{Err: ErrInvalidUniversity, Status: http.StatusBadRequest, Code: "invalid_university"},
	{Err: ErrInvalidMedia, Status: http.StatusBadRequest, Code: "invalid_media"},
	{Err: ErrNotEnoughCoins, Status: http.StatusConflict, Code: "not_enough_coins"},
	{Err: ErrPriceChanged, Status: http.StatusConflict, Code: "price_changed"},
	{Err: ErrKeyReused, Status: http.StatusUnprocessableEntity, Code: "idempotency_key_reused"},
	{Err: ErrResourceDeleted, Status: http.StatusGone, Code: "resource_deleted"},
	{Err: ErrRateLimited, Status: http.StatusTooManyRequests, Code: "rate_limited"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
}
