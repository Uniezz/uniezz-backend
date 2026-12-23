package meetups

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
)

type participationHandler struct {
	meetups Module
}

type joinMeetupOutput struct {
	Body Meetup
}

var joinMeetupOperation = auth.Authenticated(huma.Operation{
	OperationID: "joinMeetup",
	Method:      http.MethodPut,
	Path:        "/meetups/{id}/participation",
	Summary:     "Join a meetup",
	Description: "Adds the student to the meetup and, a moment later, to its group chat. Only students with a birth date of 18 or more years ago, before the start and while places are free. Joining again changes nothing.",
	Tags:        []string{"meetups"},
	Errors:      []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
})

func (h *participationHandler) joinMeetup(ctx context.Context, in *meetupIDInput) (*joinMeetupOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	meetup, err := h.meetups.joinMeetup(ctx, userID, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &joinMeetupOutput{Body: *meetup}, nil
}

var leaveMeetupOperation = auth.Authenticated(huma.Operation{
	OperationID:   "leaveMeetup",
	Method:        http.MethodDelete,
	Path:          "/meetups/{id}/participation",
	Summary:       "Leave a meetup",
	Description:   "Frees the place and takes the student out of the meetup's chat. The author cancels instead of leaving. Leaving a meetup the student is not in, or one that is gone, changes nothing.",
	Tags:          []string{"meetups"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusConflict},
})

func (h *participationHandler) leaveMeetup(ctx context.Context, in *meetupIDInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.meetups.leaveMeetup(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
