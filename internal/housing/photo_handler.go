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

type photoHandler struct {
	housing Module
}

type DormPhoto struct {
	ID        uuid.UUID   `json:"id" format:"uuid"`
	DormID    uuid.UUID   `json:"dormId" format:"uuid"`
	URL       string      `json:"url" format:"uri" doc:"Public URL of the image; it does not expire" example:"https://media.uniezz.pl/dorms/0b6f.jpg"`
	Source    PhotoSource `json:"source" enum:"staff,student,google" doc:"Who added the photo: a moderator, a student's proposal or the Google Maps import"`
	Status    PhotoStatus `json:"status" enum:"pending,approved" doc:"pending until a moderator approves it; only approved photos show on the dorm page"`
	IsCover   bool        `json:"isCover" doc:"A moderator chose this photo as the dorm's cover"`
	CreatedAt time.Time   `json:"createdAt"`
}

type photoRequest struct {
	MediaID uuid.UUID `json:"mediaId" format:"uuid" doc:"A dorm upload from POST /media/uploads that the caller uploaded"`
}

type listDormPhotosInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
	httpapi.PageQuery
}

type listDormPhotosOutput struct {
	Body struct {
		Items      []DormPhoto `json:"items"`
		NextCursor *string     `json:"nextCursor" nullable:"true" doc:"Null on the last page"`
	}
}

var listDormPhotosOperation = auth.Optional(huma.Operation{
	OperationID: "listDormPhotos",
	Method:      http.MethodGet,
	Path:        "/housing/dorms/{id}/photos",
	Summary:     "List the photos of a dorm",
	Description: "Approved photos only: the cover a moderator chose first, then newest first; the first one is the dorm's cover. Open to guests without a session.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
})

func (h *photoHandler) listDormPhotos(ctx context.Context, in *listDormPhotosInput) (*listDormPhotosOutput, error) {
	items, next, err := h.housing.listPhotos(ctx, photoQuery{DormID: in.ID, Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listDormPhotosOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type addDormPhotoInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body photoRequest
}

type addDormPhotoOutput struct {
	Body DormPhoto
}

var addDormPhotoOperation = auth.Authorized(huma.Operation{
	OperationID:   "addDormPhoto",
	Method:        http.MethodPost,
	Path:          "/housing/dorms/{id}/photos",
	Summary:       "Add a photo to a dorm",
	Description:   "Moderators and admins only. The photo is approved at once.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *photoHandler) addDormPhoto(ctx context.Context, in *addDormPhotoInput) (*addDormPhotoOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	photo, err := h.housing.addPhoto(ctx, userID, photoChange{DormID: in.ID, MediaID: in.Body.MediaID})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &addDormPhotoOutput{Body: *photo}, nil
}

type proposeDormPhotoInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body photoRequest
}

type proposeDormPhotoOutput struct {
	Body DormPhoto
}

var proposeDormPhotoOperation = auth.Authenticated(huma.Operation{
	OperationID:   "proposeDormPhoto",
	Method:        http.MethodPost,
	Path:          "/housing/dorms/{id}/photos/proposals",
	Summary:       "Propose a photo of a dorm",
	Description:   "The photo stays pending and shows on the dorm page only after a moderator approves it. Counts toward the limit of 20 reviews and photo proposals an hour.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusTooManyRequests},
})

func (h *photoHandler) proposeDormPhoto(ctx context.Context, in *proposeDormPhotoInput) (*proposeDormPhotoOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	photo, err := h.housing.proposePhoto(ctx, userID, photoChange{DormID: in.ID, MediaID: in.Body.MediaID})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &proposeDormPhotoOutput{Body: *photo}, nil
}

type listPendingDormPhotosInput struct {
	httpapi.PageQuery
}

type listPendingDormPhotosOutput struct {
	Body struct {
		Items      []DormPhoto `json:"items"`
		NextCursor *string     `json:"nextCursor" nullable:"true" doc:"Null on the last page"`
	}
}

var listPendingDormPhotosOperation = auth.Authorized(huma.Operation{
	OperationID: "listPendingDormPhotos",
	Method:      http.MethodGet,
	Path:        "/housing/photos/pending",
	Summary:     "List dorm photos waiting for a moderator",
	Description: "Student proposals and Google Maps imports of every dorm, newest first. Moderators and admins only.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusBadRequest},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *photoHandler) listPendingDormPhotos(ctx context.Context, in *listPendingDormPhotosInput) (*listPendingDormPhotosOutput, error) {
	items, next, err := h.housing.listPendingPhotos(ctx, in.Cursor, in.Limit)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listPendingDormPhotosOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type approveDormPhotoInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type approveDormPhotoOutput struct {
	Body DormPhoto
}

var approveDormPhotoOperation = auth.Authorized(huma.Operation{
	OperationID: "approveDormPhoto",
	Method:      http.MethodPut,
	Path:        "/housing/photos/{id}/approval",
	Summary:     "Approve a dorm photo",
	Description: "Moderators and admins only. The photo shows on the dorm page from now on; approving it again changes nothing.",
	Tags:        []string{"housing"},
	Errors:      []int{http.StatusNotFound},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *photoHandler) approveDormPhoto(ctx context.Context, in *approveDormPhotoInput) (*approveDormPhotoOutput, error) {
	photo, err := h.housing.approvePhoto(ctx, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &approveDormPhotoOutput{Body: *photo}, nil
}

type dormPhotoCoverInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var setDormPhotoCoverOperation = auth.Authorized(huma.Operation{
	OperationID:   "setDormPhotoCover",
	Method:        http.MethodPut,
	Path:          "/housing/photos/{id}/cover",
	Summary:       "Make an approved dorm photo the dorm's cover",
	Description:   "Moderators and admins only. The photo becomes coverUrl and comes first in the dorm's photos, replacing an earlier choice; setting it again changes nothing. A pending or unknown photo is 404.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *photoHandler) setDormPhotoCover(ctx context.Context, in *dormPhotoCoverInput) (*struct{}, error) {
	if err := h.housing.setCover(ctx, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var unsetDormPhotoCoverOperation = auth.Authorized(huma.Operation{
	OperationID:   "unsetDormPhotoCover",
	Method:        http.MethodDelete,
	Path:          "/housing/photos/{id}/cover",
	Summary:       "Stop using a dorm photo as the dorm's cover",
	Description:   "Moderators and admins only. The cover goes back to the newest approved photo. Unsetting a photo that is not the cover, or is gone, still succeeds.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusNoContent,
}, auth.RoleModerator, auth.RoleAdmin)

func (h *photoHandler) unsetDormPhotoCover(ctx context.Context, in *dormPhotoCoverInput) (*struct{}, error) {
	if err := h.housing.unsetCover(ctx, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type deleteDormPhotoInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteDormPhotoOperation = auth.Authorized(huma.Operation{
	OperationID:   "deleteDormPhoto",
	Method:        http.MethodDelete,
	Path:          "/housing/photos/{id}",
	Summary:       "Delete a dorm photo or reject a proposed one",
	Description:   "Moderators and admins only. Deletes the photo and its image, approved or pending. A photo that is already gone is left as it is and the call still succeeds.",
	Tags:          []string{"housing"},
	DefaultStatus: http.StatusNoContent,
}, auth.RoleModerator, auth.RoleAdmin)

func (h *photoHandler) deleteDormPhoto(ctx context.Context, in *deleteDormPhotoInput) (*struct{}, error) {
	if err := h.housing.deletePhoto(ctx, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
