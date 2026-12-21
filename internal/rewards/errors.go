package rewards

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrInvalidInput   = errors.New("invalid input")
	ErrNotEnoughCoins = errors.New("not enough coins")
	ErrPriceChanged   = errors.New("the price is not the one the student saw")
	ErrAlreadyOwned   = errors.New("the student already owns this item")
	ErrItemExists     = errors.New("the shop already has this item")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrNotEnoughCoins, Status: http.StatusConflict, Code: "not_enough_coins"},
	{Err: ErrPriceChanged, Status: http.StatusConflict, Code: "price_changed"},
	{Err: ErrItemExists, Status: http.StatusConflict, Code: "item_exists"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
}
