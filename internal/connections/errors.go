package connections

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrNotFound              = errors.New("not found")
	ErrInvalidInput          = errors.New("invalid input")
	ErrContentNotAllowed     = errors.New("content not allowed")
	ErrDatingRequiresAdult   = errors.New("dating requires a birth date at least 18 years ago")
	ErrRateLimited           = errors.New("too many likes")
	ErrSuperLikeLimit        = errors.New("too many super likes")
	ErrNotEnoughCoins        = errors.New("not enough coins")
	ErrPriceChanged          = errors.New("the price is not the one the student saw")
	ErrBirthDateImmutable    = errors.New("birth date cannot be changed once set")
	ErrDatingRequiresProfile = errors.New("dating requires a birth date and gender")
	ErrTargetIsStaff         = errors.New("target has a staff role")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrContentNotAllowed, Status: http.StatusBadRequest, Code: "content_not_allowed"},
	{Err: ErrDatingRequiresAdult, Status: http.StatusBadRequest, Code: "dating_requires_adult"},
	{Err: ErrBirthDateImmutable, Status: http.StatusBadRequest, Code: "birth_date_immutable"},
	{Err: ErrRateLimited, Status: http.StatusTooManyRequests, Code: "rate_limited"},
	{Err: ErrSuperLikeLimit, Status: http.StatusTooManyRequests, Code: "super_like_limit"},
	{Err: ErrNotEnoughCoins, Status: http.StatusConflict, Code: "not_enough_coins"},
	{Err: ErrPriceChanged, Status: http.StatusConflict, Code: "price_changed"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
	{Err: ErrDatingRequiresProfile, Status: http.StatusBadRequest, Code: "dating_requires_profile"},
	{Err: ErrTargetIsStaff, Status: http.StatusConflict, Code: "target_is_staff"},
}
