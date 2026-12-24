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

type meetupHandler struct {
	meetups Module
}

type Meetup struct {
	ID               uuid.UUID                `json:"id" format:"uuid"`
	Goal             string                   `json:"goal" example:"Kawa po zajęciach"`
	Latitude         float64                  `json:"latitude" doc:"The public point shown on the map, 150–300 m from the real place, or the real place of an official meetup" example:"51.2465"`
	Longitude        float64                  `json:"longitude" doc:"The public point shown on the map, 150–300 m from the real place, or the real place of an official meetup" example:"22.5684"`
	Place            *string                  `json:"place" nullable:"true" doc:"Where exactly the students meet; null unless the viewer takes part or the meetup is official" example:"Costa Coffee, Krakowskie Przedmieście 5"`
	ExactLatitude    *float64                 `json:"exactLatitude" nullable:"true" doc:"The real place; null unless the viewer takes part or the meetup is official"`
	ExactLongitude   *float64                 `json:"exactLongitude" nullable:"true" doc:"The real place; null unless the viewer takes part or the meetup is official"`
	StartsAt         time.Time                `json:"startsAt"`
	EndsAt           time.Time                `json:"endsAt"`
	Capacity         int                      `json:"capacity" doc:"Places in total, the author's included" example:"6"`
	ParticipantCount int                      `json:"participantCount" doc:"Students who take part, the author included" example:"3"`
	Official         bool                     `json:"official" doc:"Put on the map by Uniezz"`
	Joined           bool                     `json:"joined" doc:"The viewer takes part; always true for the author"`
	RequestStatus    *RequestStatus           `json:"requestStatus" nullable:"true" enum:"pending,refused" doc:"The viewer's request to join: pending while the author has not answered; refused after a decline, a removal by the author or a start without an answer, and then the viewer cannot ask again; null without a request"`
	RequestCount     int                      `json:"requestCount" doc:"Requests that wait for an answer, for the author; 0 for others" example:"2"`
	CanceledAt       *time.Time               `json:"canceledAt" nullable:"true" doc:"When the author canceled the meetup; null while it is on"`
	Author           profile.ProfileSummary   `json:"author"`
	Participants     []profile.ProfileSummary `json:"participants" doc:"Students who take part, the author included, without blocked ones; empty unless the viewer takes part"`
	ConversationID   *uuid.UUID               `json:"conversationId" nullable:"true" format:"uuid" doc:"The meetup's group chat; null unless the viewer takes part, for a moment after joining while the chat is made, and once the chat is archived 48 hours after the end or the cancellation"`
}

type MeetupPin struct {
	ID               uuid.UUID `json:"id" format:"uuid"`
	Goal             string    `json:"goal" example:"Kawa po zajęciach"`
	Latitude         float64   `json:"latitude" doc:"The real place for those who take part and of an official meetup; for others the public point, 150–300 m from it" example:"51.2465"`
	Longitude        float64   `json:"longitude" doc:"The real place for those who take part and of an official meetup; for others the public point, 150–300 m from it" example:"22.5684"`
	StartsAt         time.Time `json:"startsAt"`
	EndsAt           time.Time `json:"endsAt"`
	Capacity         int       `json:"capacity" example:"6"`
	ParticipantCount int       `json:"participantCount" example:"3"`
	Official         bool      `json:"official"`
	Joined           bool      `json:"joined"`
	Mine             bool      `json:"mine" doc:"The viewer is the author"`
	Requested        bool      `json:"requested" doc:"The viewer's request to join waits for an answer"`
	RequestCount     int       `json:"requestCount" doc:"Requests that wait for an answer, for the author; 0 for others" example:"2"`
}

type MeetupCell struct {
	Latitude  float64 `json:"latitude" doc:"The average public point of the meetups in the cell" example:"51.2465"`
	Longitude float64 `json:"longitude" doc:"The average public point of the meetups in the cell" example:"22.5684"`
	Count     int     `json:"count" example:"42"`
}

type meetupRequest struct {
	Goal            string    `json:"goal" maxLength:"400" doc:"1–100 characters after HTML is stripped" example:"Kawa po zajęciach"`
	Place           string    `json:"place" maxLength:"400" doc:"1–100 characters after HTML is stripped; shown only to students who take part" example:"Costa Coffee, Krakowskie Przedmieście 5"`
	Latitude        float64   `json:"latitude" minimum:"-90" maximum:"90" doc:"The real place" example:"51.2465"`
	Longitude       float64   `json:"longitude" minimum:"-180" maximum:"180" doc:"The real place" example:"22.5684"`
	StartsAt        time.Time `json:"startsAt" doc:"In the future and at most 92 days ahead"`
	DurationMinutes int       `json:"durationMinutes" minimum:"15" maximum:"720" example:"90"`
	Capacity        int       `json:"capacity" minimum:"2" maximum:"500" doc:"Places in total, the author's included; at most 20 unless the meetup is official" example:"6"`
}

type createMeetupInput struct {
	IdempotencyKey string `header:"Idempotency-Key" minLength:"36" maxLength:"36" doc:"A UUID. Repeating the request with the same key returns the meetup the first one created instead of creating another"`
	Body           meetupRequest
}

type createMeetupOutput struct {
	Replayed string `header:"Idempotent-Replayed" doc:"true when the meetup was created by an earlier request with the same key"`
	Body     Meetup
}

var createMeetupOperation = auth.Authenticated(huma.Operation{
	OperationID:   "createMeetup",
	Method:        http.MethodPost,
	Path:          "/meetups",
	Summary:       "Put a meetup on the map",
	Description:   "The author takes part and gets the meetup's group chat. Only students with a birth date of 18 or more years ago; at most 5 meetups that have not ended and 10 new ones a day. The map shows a point 150–300 m from the real place.",
	Tags:          []string{"meetups"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusForbidden, http.StatusConflict, http.StatusTooManyRequests},
})

func (h *meetupHandler) createMeetup(ctx context.Context, in *createMeetupInput) (*createMeetupOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	return h.create(ctx, userID, in, false)
}

var createOfficialMeetupOperation = auth.Authorized(huma.Operation{
	OperationID:   "createOfficialMeetup",
	Method:        http.MethodPost,
	Path:          "/meetups/official",
	Summary:       "Put an official Uniezz meetup on the map",
	Description:   "Like createMeetup, marked as official: everyone sees the real place and joins without asking, and the limits of active and new meetups do not apply.",
	Tags:          []string{"meetups"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionMeetups)

func (h *meetupHandler) createOfficialMeetup(ctx context.Context, in *createMeetupInput) (*createMeetupOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	return h.create(ctx, userID, in, true)
}

func (h *meetupHandler) create(ctx context.Context, userID uuid.UUID, in *createMeetupInput, official bool) (*createMeetupOutput, error) {
	meetup, replayed, err := h.meetups.createMeetup(ctx, userID, meetupChange{
		Goal:            in.Body.Goal,
		Place:           in.Body.Place,
		Latitude:        in.Body.Latitude,
		Longitude:       in.Body.Longitude,
		StartsAt:        in.Body.StartsAt,
		DurationMinutes: in.Body.DurationMinutes,
		Capacity:        in.Body.Capacity,
		Key:             in.IdempotencyKey,
		Official:        official,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &createMeetupOutput{Body: *meetup}
	if replayed {
		out.Replayed = "true"
	}
	return out, nil
}

type listMeetupsInput struct {
	MinLatitude  float64   `query:"minLatitude" minimum:"-90" maximum:"90" required:"true" doc:"South edge of the visible map"`
	MaxLatitude  float64   `query:"maxLatitude" minimum:"-90" maximum:"90" required:"true" doc:"North edge of the visible map"`
	MinLongitude float64   `query:"minLongitude" minimum:"-180" maximum:"180" required:"true" doc:"West edge of the visible map"`
	MaxLongitude float64   `query:"maxLongitude" minimum:"-180" maximum:"180" required:"true" doc:"East edge of the visible map"`
	From         time.Time `query:"from" doc:"Only meetups that have not ended by then; omitted for now"`
	To           time.Time `query:"to" doc:"Only meetups that start before then; omitted for 92 days ahead"`
}

type listMeetupsOutput struct {
	Body struct {
		Items []MeetupPin  `json:"items" doc:"Meetups in the box by start time; empty when cells are returned"`
		Cells []MeetupCell `json:"cells" doc:"Counts on an 8×8 grid over the box, returned instead of items when the box holds more than 500 meetups"`
	}
}

var listMeetupsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listMeetups",
	Method:      http.MethodGet,
	Path:        "/meetups",
	Summary:     "List the meetups on the visible part of the map",
	Description: "A fixed-size answer without a cursor: every meetup in the box that is on and has not ended, by start time, without meetups of blocked students. With more than 500 it returns counts per grid cell instead, to draw as clusters until the map is zoomed in.",
	Tags:        []string{"meetups"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *meetupHandler) listMeetups(ctx context.Context, in *listMeetupsInput) (*listMeetupsOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	pins, cells, err := h.meetups.listMeetups(ctx, meetupQuery{
		ViewerID: viewerID,
		MinLat:   in.MinLatitude,
		MaxLat:   in.MaxLatitude,
		MinLng:   in.MinLongitude,
		MaxLng:   in.MaxLongitude,
		From:     in.From,
		To:       in.To,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listMeetupsOutput{}
	out.Body.Items = pins
	out.Body.Cells = cells
	return out, nil
}

type meetupIDInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type getMeetupOutput struct {
	Body Meetup
}

var getMeetupOperation = auth.Authenticated(huma.Operation{
	OperationID: "getMeetup",
	Method:      http.MethodGet,
	Path:        "/meetups/{id}",
	Summary:     "Get a meetup",
	Description: "The participants and the chat are shown only to students who take part, and so is the real place unless the meetup is official. Canceled and ended meetups are still returned; a meetup of a blocked student is not found.",
	Tags:        []string{"meetups"},
	Errors:      []int{http.StatusNotFound},
})

func (h *meetupHandler) getMeetup(ctx context.Context, in *meetupIDInput) (*getMeetupOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	meetup, err := h.meetups.getMeetup(ctx, viewerID, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getMeetupOutput{Body: *meetup}, nil
}

var cancelMyMeetupOperation = auth.Authenticated(huma.Operation{
	OperationID:   "cancelMyMeetup",
	Method:        http.MethodDelete,
	Path:          "/meetups/{id}",
	Summary:       "Cancel the student's own meetup",
	Description:   "Takes the meetup off the map and notifies the students who take part or ask to. The chat is archived 48 hours later, or at once when only the author is in it. Canceling it again changes nothing.",
	Tags:          []string{"meetups"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
})

func (h *meetupHandler) cancelMyMeetup(ctx context.Context, in *meetupIDInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.meetups.cancelMeetup(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
