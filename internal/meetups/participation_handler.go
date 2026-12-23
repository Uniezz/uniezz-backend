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
	Summary:     "Ask to join a meetup",
	Description: "Sends the author a request, which takes no place until it is accepted; an official meetup is joined at once. Only students with a birth date of 18 or more years ago, before the start and while places are free; at most 30 requests a day, and none after a refusal. Asking again changes nothing.",
	Tags:        []string{"meetups"},
	Errors:      []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusTooManyRequests},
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
	Summary:       "Leave a meetup or withdraw the request to join it",
	Description:   "Frees the place and takes the student out of the meetup's chat; the student may ask to join again. The author cancels instead of leaving. Leaving a meetup the student is not in, or one that is gone, changes nothing.",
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

type acceptMeetupRequestOutput struct {
	Body Meetup
}

var acceptMeetupRequestOperation = auth.Authenticated(huma.Operation{
	OperationID: "acceptMeetupRequest",
	Method:      http.MethodPut,
	Path:        "/meetups/{id}/participants/{userId}",
	Summary:     "Accept a request to join the student's own meetup",
	Description: "The student who asked takes a place, sees the real place and, a moment later, gets the group chat. Before the start and while places are free. Accepting a student who already takes part changes nothing; without a waiting request it is 404.",
	Tags:        []string{"meetups"},
	Errors:      []int{http.StatusNotFound, http.StatusConflict},
})

func (h *participationHandler) acceptRequest(ctx context.Context, in *meetupStudentInput) (*acceptMeetupRequestOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	meetup, err := h.meetups.acceptRequest(ctx, userID, in.ID, in.UserID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &acceptMeetupRequestOutput{Body: *meetup}, nil
}

var removeMeetupParticipantOperation = auth.Authenticated(huma.Operation{
	OperationID:   "removeMeetupParticipant",
	Method:        http.MethodDelete,
	Path:          "/meetups/{id}/participants/{userId}",
	Summary:       "Remove a student from the student's own meetup",
	Description:   "Frees the place, takes the student out of the chat and notifies them; they cannot ask to join this meetup again. Removing a student who does not take part changes nothing.",
	Tags:          []string{"meetups"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound, http.StatusConflict},
})

func (h *participationHandler) removeParticipant(ctx context.Context, in *meetupStudentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.meetups.removeParticipant(ctx, userID, in.ID, in.UserID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
