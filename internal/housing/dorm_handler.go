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

type dormHandler struct {
	housing Module
}

type Dorm struct {
	ID                uuid.UUID `json:"id" format:"uuid"`
	Name              string    `json:"name" example:"DS Femina"`
	Address           *string   `json:"address" nullable:"true" doc:"Null until a moderator or the Google Maps import sets it" example:"Radziszewskiego 17, 20-031 Lublin"`
	Latitude          *float64  `json:"latitude" nullable:"true" doc:"Latitude in decimal degrees (WGS 84), null until a moderator or the Google Maps import sets it" example:"51.2441"`
	Longitude         *float64  `json:"longitude" nullable:"true" doc:"Longitude in decimal degrees (WGS 84), null exactly when latitude is" example:"22.5426"`
	Description       *string   `json:"description" nullable:"true" doc:"Null when the dorm has no description" example:"Seven floors, two-person rooms, a kitchen on every floor."`
	PriceMin          *int      `json:"priceMin" nullable:"true" doc:"Lowest monthly price of a bed in PLN, null when nobody entered prices" example:"550"`
	PriceMax          *int      `json:"priceMax" nullable:"true" doc:"Highest monthly price of a bed in PLN, null exactly when priceMin is" example:"900"`
	PricesCheckedOn   *string   `json:"pricesCheckedOn" nullable:"true" format:"date" doc:"When a moderator last checked the prices, null exactly when priceMin is" example:"2026-10-01"`
	UniversityIDs     []string  `json:"universityIds" doc:"Universities near the dorm" example:"[\"umcs\"]"`
	GoogleMapsURL     *string   `json:"googleMapsUrl" nullable:"true" doc:"Null when the dorm has no Google Maps link" example:"https://maps.app.goo.gl/abc123"`
	GoogleRating      *float64  `json:"googleRating" nullable:"true" doc:"Average Google Maps rating from 1 to 5, null until imported" example:"3.9"`
	GoogleReviewCount *int      `json:"googleReviewCount" nullable:"true" doc:"Number of Google Maps reviews, null until imported" example:"214"`
	RatingAverage     float64   `json:"ratingAverage" doc:"Average student rating from 1 to 5, 0 when nobody reviewed yet" example:"4.2"`
	RatingCount       int       `json:"ratingCount" example:"12"`
	MyRating          *int      `json:"myRating" nullable:"true" minimum:"1" maximum:"5" doc:"The rating in the signed-in student's review, null for guests and when they have not reviewed the dorm" example:"4"`
	CoverURL          *string   `json:"coverUrl" nullable:"true" format:"uri" doc:"The approved photo a moderator chose as the cover, else the newest approved photo; null when the dorm has none" example:"https://media.uniezz.pl/dorms/0b6f.jpg"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type dormRequest struct {
	Name            string   `json:"name" minLength:"1" maxLength:"600" doc:"3 to 150 characters after cleaning" example:"DS Femina"`
	Address         *string  `json:"address,omitempty" maxLength:"1200" doc:"Up to 300 characters after cleaning; omitted or empty means none" example:"Radziszewskiego 17, 20-031 Lublin"`
	Latitude        *float64 `json:"latitude,omitempty" minimum:"-90" maximum:"90" doc:"Give together with longitude; omitted means no location" example:"51.2441"`
	Longitude       *float64 `json:"longitude,omitempty" minimum:"-180" maximum:"180" doc:"Give together with latitude" example:"22.5426"`
	Description     *string  `json:"description,omitempty" maxLength:"20000" doc:"Up to 5000 characters after HTML is stripped; omitted or empty means none"`
	PriceMin        *int     `json:"priceMin,omitempty" minimum:"0" maximum:"100000" doc:"Lowest monthly price of a bed in PLN; give together with priceMax and pricesCheckedOn, or none of them" example:"550"`
	PriceMax        *int     `json:"priceMax,omitempty" minimum:"0" maximum:"100000" doc:"Highest monthly price of a bed in PLN, at least priceMin" example:"900"`
	PricesCheckedOn *string  `json:"pricesCheckedOn,omitempty" format:"date" doc:"When the prices were checked" example:"2026-10-01"`
	UniversityIDs   []string `json:"universityIds" maxItems:"10" doc:"Ids of supported universities near the dorm" example:"[\"umcs\"]"`
	GoogleMapsURL   *string  `json:"googleMapsUrl,omitempty" maxLength:"500" doc:"A https Google Maps link to the dorm; omitted or empty means none" example:"https://maps.app.goo.gl/abc123"`
}

func (r dormRequest) change() dormChange {
	return dormChange(r)
}

type listDormsInput struct {
	httpapi.PageQuery
	UniversityID string `query:"universityId" maxLength:"32" doc:"Only dorms near this university" example:"umcs"`
}

type listDormsOutput struct {
	Body struct {
		Items      []Dorm  `json:"items"`
		NextCursor *string `json:"nextCursor" nullable:"true" doc:"Null on the last page"`
	}
}

var listDormsOperation = auth.Optional(huma.Operation{
	OperationID: "listDorms",
	Method:      http.MethodGet,
	Path:        "/housing/dorms",
	Summary:     "List dorms",
	Description: "Every dorm in the catalogue, ordered by name, whatever the student's own university. Open to guests without a session.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *dormHandler) listDorms(ctx context.Context, in *listDormsInput) (*listDormsOutput, error) {
	viewerID := auth.ViewerIDFrom(ctx)

	items, next, err := h.housing.listDorms(ctx, dormQuery{
		ViewerID:     viewerID,
		UniversityID: in.UniversityID,
		Cursor:       in.Cursor,
		Limit:        in.Limit,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listDormsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type getDormInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type getDormOutput struct {
	Body Dorm
}

var getDormOperation = auth.Optional(huma.Operation{
	OperationID: "getDorm",
	Method:      http.MethodGet,
	Path:        "/housing/dorms/{id}",
	Summary:     "Get a dorm",
	Description: "Open to guests without a session.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusNotFound},
})

func (h *dormHandler) getDorm(ctx context.Context, in *getDormInput) (*getDormOutput, error) {
	viewerID := auth.ViewerIDFrom(ctx)

	dorm, err := h.housing.getDorm(ctx, viewerID, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getDormOutput{Body: *dorm}, nil
}

type createDormInput struct {
	Body dormRequest
}

type createDormOutput struct {
	Body Dorm
}

var createDormOperation = auth.Authorized(huma.Operation{
	OperationID:   "createDorm",
	Method:        http.MethodPost,
	Path:          "/housing/dorms",
	Summary:       "Add a dorm to the catalogue",
	Description:   "Moderators and admins only. With a Google Maps link, the address, location, Google rating, Google reviews and photo candidates are imported in the background within a few minutes; fields set here are never overwritten.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *dormHandler) createDorm(ctx context.Context, in *createDormInput) (*createDormOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	dorm, err := h.housing.createDorm(ctx, userID, in.Body.change())
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &createDormOutput{Body: *dorm}, nil
}

type replaceDormInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body dormRequest
}

type replaceDormOutput struct {
	Body Dorm
}

var replaceDormOperation = auth.Authorized(huma.Operation{
	OperationID: "replaceDorm",
	Method:      http.MethodPut,
	Path:        "/housing/dorms/{id}",
	Summary:     "Replace the details of a dorm",
	Description: "Moderators and admins only. Every field is replaced; an omitted optional field is cleared. A new Google Maps link drops the old Google data and imports it again in the background.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *dormHandler) replaceDorm(ctx context.Context, in *replaceDormInput) (*replaceDormOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	dorm, err := h.housing.replaceDorm(ctx, userID, in.ID, in.Body.change())
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &replaceDormOutput{Body: *dorm}, nil
}

type importDormFromGoogleInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var importDormFromGoogleOperation = auth.Authorized(huma.Operation{
	OperationID:   "importDormFromGoogle",
	Method:        http.MethodPost,
	Path:          "/housing/dorms/{id}/google-import",
	Summary:       "Import a dorm's Google Maps details again",
	Description:   "Moderators and admins only. Runs the import of the dorm's Google Maps link again in the background: it fills only empty details, refreshes the Google rating and reviews, and adds new photos as pending. A dorm without a link is 409. Each import costs Apify credit, so use it sparingly.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound, http.StatusConflict},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *dormHandler) importDormFromGoogle(ctx context.Context, in *importDormFromGoogleInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.housing.importFromGoogle(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
