package meetups

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type requestHandler struct {
	meetups Module
}

type MeetupJoinRequest struct {
	Student   profile.ProfileSummary `json:"student"`
	CreatedAt time.Time              `json:"createdAt"`
}

type listMeetupRequestsInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
	httpapi.PageQuery
}

type listMeetupRequestsOutput struct {
	Body struct {
		Items      []MeetupJoinRequest `json:"items"`
		NextCursor *string             `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get later requests; null on the last page"`
	}
}

var listMeetupRequestsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listMeetupRequests",
	Method:      http.MethodGet,
	Path:        "/meetups/{id}/requests",
	Summary:     "List who asks to join the student's own meetup",
	Description: "Requests that wait for an answer, earliest first, without blocked students. Empty once the meetup has started or was canceled; another student's meetup is not found.",
	Tags:        []string{"meetups"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
})

func (h *requestHandler) listRequests(ctx context.Context, in *listMeetupRequestsInput) (*listMeetupRequestsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.meetups.listRequests(ctx, requestQuery{AuthorID: userID, MeetupID: in.ID, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listMeetupRequestsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type meetupStudentInput struct {
	ID     uuid.UUID `path:"id" format:"uuid"`
	UserID uuid.UUID `path:"userId" format:"uuid" doc:"The student who asks or takes part"`
}

var declineMeetupRequestOperation = auth.Authenticated(huma.Operation{
	OperationID:   "declineMeetupRequest",
	Method:        http.MethodDelete,
	Path:          "/meetups/{id}/requests/{userId}",
	Summary:       "Decline a request to join the student's own meetup",
	Description:   "Final: the student cannot ask to join this meetup again, and gets no notification. A request that is gone or already declined changes nothing.",
	Tags:          []string{"meetups"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
})

func (h *requestHandler) declineRequest(ctx context.Context, in *meetupStudentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.meetups.declineRequest(ctx, userID, in.ID, in.UserID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
