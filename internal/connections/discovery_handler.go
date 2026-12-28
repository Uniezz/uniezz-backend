package connections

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

type discoveryHandler struct {
	connections Module
}

type Card struct {
	CandidateID     uuid.UUID              `json:"candidateId" format:"uuid" doc:"Opaque token, valid only for this viewer, for 30 days after it was first issued"`
	Student         profile.ProfileSummary `json:"student"`
	Photos          []string               `json:"photos" doc:"Avatar first, followed by additional photos"`
	Intent          *string                `json:"intent" nullable:"true" doc:"Null when the student has none"`
	Bio             *string                `json:"bio" nullable:"true" doc:"Null when the student has none"`
	Interests       []string               `json:"interests"`
	SharedInterests []string               `json:"sharedInterests" doc:"The interests the viewer also has"`
	UniversityID    string                 `json:"universityId" example:"umcs"`
	Level           *string                `json:"level" nullable:"true" enum:"first_cycle,second_cycle,long_cycle,third_cycle,phd_school" doc:"Of the primary programme; null when unknown"`
	Age             *int                   `json:"age" nullable:"true" doc:"Null when the student has not set a birth date"`
	SuperLiked      bool                   `json:"superLiked" doc:"True when the student super liked the viewer in this mode; such cards come first"`
}

type ActionResult struct {
	Matched    bool        `json:"matched"`
	Connection *Connection `json:"connection,omitempty" doc:"Present when this like created the match"`
}

type discoverInput struct {
	Mode            Mode     `query:"mode" required:"true" enum:"friends,studyBuddy,dating"`
	University      []string `query:"university" maxItems:"10" doc:"Only students of these universities; repeat the parameter for several" example:"umcs"`
	Faculty         string   `query:"faculty" maxLength:"255" doc:"studyBuddy only. Students who hide their faculty never match."`
	Level           []string `query:"level" enum:"first_cycle,second_cycle,long_cycle,third_cycle,phd_school" maxItems:"5" doc:"studyBuddy only"`
	Gender          string   `query:"gender" enum:"male,female"`
	SharedInterests bool     `query:"sharedInterests" doc:"Only students with at least one interest in common"`
	Limit           int      `query:"limit" minimum:"1" maximum:"20" default:"1"`
}

type discoverOutput struct {
	Body struct {
		Items          []Card    `json:"items"`
		LikesRemaining int       `json:"likesRemaining" minimum:"0" doc:"Likes the viewer has left until likesResetAt; at 0 a like answers 429"`
		LikesResetAt   time.Time `json:"likesResetAt" doc:"When the like count starts over, at most 24 hours from now"`

		SuperLikesRemaining int `json:"superLikesRemaining" minimum:"0" doc:"Super likes the viewer has left until likesResetAt; each also takes a like"`
	}
}

var discoverOperation = auth.Authenticated(huma.Operation{
	OperationID: "discoverConnections",
	Method:      http.MethodGet,
	Path:        "/connections/discover",
	Summary:     "Discover anonymous students",
	Description: "A deck of up to limit cards, best match first, with no cursor: hidden, blocked and connected students and those liked or passed in the last 3 days are left out, as is a removed match, so the next call shows the next cards. Both students must be open to the mode, and dating shows only adults. Students who super liked the viewer in the mode come before all others. Issuing its candidateId is the only write. likesRemaining and likesResetAt let a client stop a like the limit would refuse. The bio comes in the reader's profile language (pl, en, uk or ru; be reads ru, others en) once a translation is ready and translateContent is on, otherwise as written.",
	Tags:        []string{"connections"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *discoveryHandler) discover(ctx context.Context, in *discoverInput) (*discoverOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	d, err := h.connections.discover(ctx, discoveryQuery{
		ViewerID:        userID,
		Mode:            in.Mode,
		Universities:    in.University,
		Faculty:         in.Faculty,
		Levels:          in.Level,
		Gender:          in.Gender,
		SharedInterests: in.SharedInterests,
		Limit:           in.Limit,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &discoverOutput{}
	out.Body.Items = d.cards
	out.Body.LikesRemaining = d.likesRemaining
	out.Body.LikesResetAt = d.likesResetAt
	out.Body.SuperLikesRemaining = d.superLikesRemaining
	return out, nil
}

type actOnCandidateInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Mode   Mode   `json:"mode" enum:"friends,studyBuddy,dating"`
		Action action `json:"action" enum:"like,pass,superLike"`
		Price  int    `json:"price,omitempty" minimum:"0" doc:"For superLike only: the price the student saw"`
	}
}

type actOnCandidateOutput struct {
	Body ActionResult
}

var actOnCandidateOperation = auth.Authenticated(huma.Operation{
	OperationID: "actOnCandidate",
	Method:      http.MethodPut,
	Path:        "/connections/candidates/{id}",
	Summary:     "Like or pass a discovery card",
	Description: "At most 50 likes per 24 hours. A like or a pass hides the student for 3 days from the latest one; an unanswered like still counts after that, until the student is passed. A superLike is a like that costs the super_like rate, at most 3 per 24 hours: the student gets a notification and sees the card first. A balance below the price is 409 not_enough_coins, a price other than the current one 409 price_changed and the fourth super like 429 super_like_limit; none of them takes coins or likes. Mutual likes in the same mode create one connection. Returns 404 when the candidate id belongs to another viewer or has expired, or when the two students can no longer meet in this mode.",
	Tags:        []string{"connections"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusTooManyRequests},
})

func (h *discoveryHandler) actOnCandidate(ctx context.Context, in *actOnCandidateInput) (*actOnCandidateOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	result, err := h.connections.act(ctx, userID, in.ID, in.Body.Mode, in.Body.Action, in.Body.Price)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &actOnCandidateOutput{Body: *result}, nil
}
