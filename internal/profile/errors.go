package profile

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrGenderImmutable       = errors.New("gender cannot be changed or cleared once set")
	ErrBirthDateImmutable    = errors.New("birth date cannot be changed or cleared once set")
	ErrDatingRequiresProfile = errors.New("dating requires a birth date and gender")
	ErrDatingRequiresAdult   = errors.New("dating requires an age of at least 18")
	ErrNotFound              = errors.New("not found")
	ErrInvalidInput          = errors.New("invalid input")
	ErrProgrammeExists       = errors.New("the student already has this programme")
	ErrInvalidAvatar         = errors.New("avatar media is missing, not owned by the user or not uploaded")
	ErrInvalidBanner         = errors.New("banner media is missing, not owned by the user or not uploaded")
	ErrReauthRequired        = errors.New("sign in again to delete the account")
	ErrInvalidProfilePhoto   = errors.New("profile photo is missing, not owned by the user or not uploaded")
	ErrProfilePhotoLimit     = errors.New("profile photo limit reached")
	ErrContentNotAllowed     = errors.New("content not allowed")
	ErrUsernameRequired      = errors.New("username required")
	ErrUsernameTaken         = errors.New("username is already taken")
	ErrUsernameChangeTooSoon = errors.New("username cannot be changed yet")
	ErrGIFLocked             = errors.New("a GIF avatar must be bought in the shop first")
	ErrAccountTooNew         = errors.New("gifts can be sent from the 8th day of the account")
	ErrAlreadyOwned          = errors.New("the student already owns this item")
	ErrNotEnoughCoins        = errors.New("not enough coins")
	ErrPriceChanged          = errors.New("the price is not the one the student saw")
	ErrStaff                 = errors.New("user has a staff role")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrGenderImmutable, Status: http.StatusBadRequest, Code: "gender_immutable"},
	{Err: ErrBirthDateImmutable, Status: http.StatusBadRequest, Code: "birth_date_immutable"},
	{Err: ErrDatingRequiresProfile, Status: http.StatusBadRequest, Code: "dating_requires_profile"},
	{Err: ErrDatingRequiresAdult, Status: http.StatusBadRequest, Code: "dating_requires_adult"},
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrProgrammeExists, Status: http.StatusConflict, Code: "programme_exists"},
	{Err: ErrInvalidAvatar, Status: http.StatusBadRequest, Code: "invalid_avatar"},
	{Err: ErrInvalidBanner, Status: http.StatusBadRequest, Code: "invalid_banner"},
	{Err: ErrReauthRequired, Status: http.StatusForbidden, Code: "reauthentication_required"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
	{Err: ErrInvalidProfilePhoto, Status: http.StatusBadRequest, Code: "invalid_profile_photo"},
	{Err: ErrProfilePhotoLimit, Status: http.StatusBadRequest, Code: "profile_photo_limit"},
	{Err: ErrContentNotAllowed, Status: http.StatusBadRequest, Code: "content_not_allowed"},
	{Err: ErrUsernameRequired, Status: http.StatusBadRequest, Code: "username_required"},
	{Err: ErrUsernameTaken, Status: http.StatusConflict, Code: "username_taken"},
	{Err: ErrUsernameChangeTooSoon, Status: http.StatusConflict, Code: "username_change_too_soon"},
	{Err: ErrGIFLocked, Status: http.StatusForbidden, Code: "gif_locked"},
	{Err: ErrAccountTooNew, Status: http.StatusForbidden, Code: "account_too_new"},
	{Err: ErrAlreadyOwned, Status: http.StatusConflict, Code: "already_owned"},
	{Err: ErrNotEnoughCoins, Status: http.StatusConflict, Code: "not_enough_coins"},
	{Err: ErrPriceChanged, Status: http.StatusConflict, Code: "price_changed"},
}
