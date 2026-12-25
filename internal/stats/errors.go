package stats

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var ErrActivityUnavailable = errors.New("activity unavailable")

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrActivityUnavailable, Status: http.StatusBadGateway, Code: "activity_unavailable"},
}
