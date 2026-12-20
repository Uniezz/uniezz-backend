package housing

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type reviewHandler struct {
	housing Module
}

type DormReview struct {
	ID        uuid.UUID `json:"id" format:"uuid"`
	DormID    uuid.UUID `json:"dormId" format:"uuid"`
	Rating    int       `json:"rating" minimum:"1" maximum:"5" example:"4"`
	Content   string    `json:"content" example:"Quiet floors, but the kitchen is shared by 30 people."`
	IsMine    bool      `json:"isMine" doc:"True when the signed-in student wrote the review and may change or delete it; false for guests"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type reviewDormInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Rating  int    `json:"rating" minimum:"1" maximum:"5" example:"4"`
		Content string `json:"content" minLength:"1" maxLength:"4000" doc:"Up to 1000 characters after HTML is stripped" example:"Quiet floors, but the kitchen is shared by 30 people."`
	}
}

type reviewDormOutput struct {
	Body DormReview
}

var reviewDormOperation = auth.Authenticated(huma.Operation{
	OperationID: "reviewDorm",
	Method:      http.MethodPut,
	Path:        "/housing/dorms/{id}/review",
	Summary:     "Review a dorm",
	Description: "One review per student and dorm; reviewing again replaces the rating and text. Reviews are shown without their author. Counts toward the limit of 20 reviews and photo proposals an hour.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusTooManyRequests},
})

func (h *reviewHandler) reviewDorm(ctx context.Context, in *reviewDormInput) (*reviewDormOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	review, err := h.housing.reviewDorm(ctx, userID, reviewChange{DormID: in.ID, Rating: in.Body.Rating, Content: in.Body.Content})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &reviewDormOutput{Body: *review}, nil
}

type listDormReviewsInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
	httpapi.PageQuery
}

type listDormReviewsOutput struct {
	Body struct {
		Items      []DormReview `json:"items"`
		NextCursor *string      `json:"nextCursor" nullable:"true" doc:"Null on the last page"`
	}
}

var listDormReviewsOperation = auth.Optional(huma.Operation{
	OperationID: "listDormReviews",
	Method:      http.MethodGet,
	Path:        "/housing/dorms/{id}/reviews",
	Summary:     "List the student reviews of a dorm",
	Description: "Newest first, without reviews of blocked students. Open to guests without a session, who read pl. Text comes in the reader's profile language (pl, en, uk or ru; be reads ru, others en) once a translation is ready and translateContent is on, otherwise as written; authors always get their own original.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
})

func (h *reviewHandler) listDormReviews(ctx context.Context, in *listDormReviewsInput) (*listDormReviewsOutput, error) {
	viewerID := auth.ViewerIDFrom(ctx)

	items, next, err := h.housing.listReviews(ctx, reviewQuery{
		ViewerID: viewerID,
		DormID:   in.ID,
		Cursor:   in.Cursor,
		Limit:    in.Limit,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listDormReviewsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type deleteMyDormReviewInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteMyDormReviewOperation = auth.Authenticated(huma.Operation{
	OperationID:   "deleteMyDormReview",
	Method:        http.MethodDelete,
	Path:          "/housing/dorms/{id}/review",
	Summary:       "Delete the student's own review of a dorm",
	Description:   "Removes the rating from the dorm's average. A review or dorm that is already gone is left as it is and the call still succeeds.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusNoContent,
})

func (h *reviewHandler) deleteMyDormReview(ctx context.Context, in *deleteMyDormReviewInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.housing.deleteReview(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
