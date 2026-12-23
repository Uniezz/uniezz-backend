package meetups

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidInput      = errors.New("invalid input")
	ErrContentNotAllowed = errors.New("content not allowed")
	ErrAdultsOnly        = errors.New("meetups are for adults with a birth date set")
	ErrTooManyMeetups    = errors.New("too many active meetups")
	ErrMeetupFull        = errors.New("the meetup is full")
	ErrMeetupClosed      = errors.New("the meetup was canceled or has started")
	ErrRequestRefused    = errors.New("the student was refused at this meetup")
	ErrAuthorCannotLeave = errors.New("the author cannot leave their own meetup")
	ErrRateLimited       = errors.New("too many new meetups or requests")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
	{Err: ErrContentNotAllowed, Status: http.StatusBadRequest, Code: "content_not_allowed"},
	{Err: ErrAdultsOnly, Status: http.StatusForbidden, Code: "adults_only"},
	{Err: ErrTooManyMeetups, Status: http.StatusConflict, Code: "too_many_meetups"},
	{Err: ErrMeetupFull, Status: http.StatusConflict, Code: "meetup_full"},
	{Err: ErrMeetupClosed, Status: http.StatusConflict, Code: "meetup_closed"},
	{Err: ErrRequestRefused, Status: http.StatusConflict, Code: "request_refused"},
	{Err: ErrAuthorCannotLeave, Status: http.StatusConflict, Code: "author_cannot_leave"},
	{Err: ErrRateLimited, Status: http.StatusTooManyRequests, Code: "rate_limited"},
}
