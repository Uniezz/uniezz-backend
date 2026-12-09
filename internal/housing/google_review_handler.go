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

type googleReviewHandler struct {
	housing Module
}

type GoogleReview struct {
	ID          uuid.UUID `json:"id" format:"uuid"`
	DormID      uuid.UUID `json:"dormId" format:"uuid"`
	Rating      int       `json:"rating" minimum:"1" maximum:"5" example:"4"`
	Content     string    `json:"content" example:"Clean rooms and a friendly reception."`
	PublishedAt time.Time `json:"publishedAt" doc:"When the review was published on Google Maps"`
}

type listDormGoogleReviewsInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
	httpapi.PageQuery
}

type listDormGoogleReviewsOutput struct {
	Body struct {
		Items      []GoogleReview `json:"items"`
		NextCursor *string        `json:"nextCursor" nullable:"true" doc:"Null on the last page"`
	}
}

var listDormGoogleReviewsOperation = auth.Optional(huma.Operation{
	OperationID: "listDormGoogleReviews",
	Method:      http.MethodGet,
	Path:        "/housing/dorms/{id}/google-reviews",
	Summary:     "List the Google Maps reviews of a dorm",
	Description: "Up to the 30 newest Google Maps reviews with text, newest first, imported from the dorm's Google Maps link without their authors. Kept apart from student reviews. Open to guests without a session.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
})

func (h *googleReviewHandler) listDormGoogleReviews(ctx context.Context, in *listDormGoogleReviewsInput) (*listDormGoogleReviewsOutput, error) {
	items, next, err := h.housing.listGoogleReviews(ctx, googleReviewQuery{DormID: in.ID, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listDormGoogleReviewsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type deleteGoogleReviewInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteGoogleReviewOperation = auth.Authorized(huma.Operation{
	OperationID:   "deleteGoogleReview",
	Method:        http.MethodDelete,
	Path:          "/housing/google-reviews/{id}",
	Summary:       "Delete an imported Google Maps review",
	Description:   "Moderators and admins only. The review stays hidden, also after later imports of the dorm. A review that is already gone is left as it is and the call still succeeds.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusNoContent,
}, auth.RoleModerator, auth.RoleAdmin)

func (h *googleReviewHandler) deleteGoogleReview(ctx context.Context, in *deleteGoogleReviewInput) (*struct{}, error) {
	if err := h.housing.deleteGoogleReview(ctx, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
