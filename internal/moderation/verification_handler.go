package moderation

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type verificationHandler struct {
	moderation Module
}

type VerificationRequest struct {
	ID        uuid.UUID                  `json:"id" format:"uuid"`
	UserID    uuid.UUID                  `json:"-"`
	Status    VerificationStatus         `json:"status" enum:"pending,approved,declined"`
	Reason    *VerificationDeclineReason `json:"reason" nullable:"true" enum:"unreadable,not_student_id,expired_document,name_mismatch,not_reviewed,other" doc:"Why the request was declined; null unless declined. not_reviewed means no moderator decided within 14 days."`
	Note      *string                    `json:"note" nullable:"true" doc:"The moderator's explanation; null when they gave none" example:"The photo is blurry, please retake it in daylight."`
	CreatedAt time.Time                  `json:"createdAt"`
	DecidedAt *time.Time                 `json:"decidedAt" nullable:"true" doc:"When the request was decided; null while pending"`
}

type QueuedVerification struct {
	ID           uuid.UUID `json:"id" format:"uuid"`
	UserID       uuid.UUID `json:"userId" format:"uuid"`
	FirstName    *string   `json:"firstName" nullable:"true" doc:"Null when the student has not entered it" example:"Jan"`
	LastName     *string   `json:"lastName" nullable:"true" doc:"Null when the student has not entered it" example:"Kowalski"`
	UniversityID string    `json:"universityId" example:"kul"`
	PhotoURL     *string   `json:"photoUrl" nullable:"true" doc:"Link to the student ID photo, valid for 10 minutes; null when the photo is gone"`
	BackPhotoURL *string   `json:"backPhotoUrl" nullable:"true" doc:"Link to the photo of the student ID's back, valid for 10 minutes; null when none was sent or it is gone"`
	CreatedAt    time.Time `json:"createdAt"`
}

type requestMyVerificationInput struct {
	Body struct {
		MediaID     uuid.UUID  `json:"mediaId" format:"uuid" doc:"Uploaded media of kind student_id: the front of the student ID"`
		BackMediaID *uuid.UUID `json:"backMediaId,omitempty" format:"uuid" doc:"Uploaded media of kind student_id: the back of the student ID, which moderators see beside the front"`
	}
}

type verificationOutput struct {
	Body VerificationRequest
}

var requestMyVerificationOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "requestMyVerification",
	Method:        http.MethodPost,
	Path:          "/moderation/verifications",
	Summary:       "Ask moderators to verify the logged-in student from photos of their student ID",
	Description:   "The front and optionally the back of the student ID, in one request. The photos are seen only by moderators and deleted once they decide; a request nobody decides within 14 days is declined as not_reviewed. One request can be pending at a time, and at most 3 can be sent a day.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusTooManyRequests},
}))

func (h *verificationHandler) requestMyVerification(ctx context.Context, in *requestMyVerificationInput) (*verificationOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	v, err := h.moderation.requestVerification(ctx, userID, verificationPhotos{Front: in.Body.MediaID, Back: in.Body.BackMediaID})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &verificationOutput{Body: *v}, nil
}

var getMyVerificationOperation = auth.Authenticated(huma.Operation{
	OperationID: "getMyVerification",
	Method:      http.MethodGet,
	Path:        "/moderation/verifications/me",
	Summary:     "Get the logged-in student's latest verification request",
	Description: "404 not_found when the student has never sent one.",
	Tags:        []string{"moderation"},
	Errors:      []int{http.StatusNotFound},
})

func (h *verificationHandler) getMyVerification(ctx context.Context, _ *struct{}) (*verificationOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	v, err := h.moderation.myVerification(ctx, userID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &verificationOutput{Body: *v}, nil
}

type listVerificationsInput struct {
	httpapi.PageQuery
}

type listVerificationsOutput struct {
	Body struct {
		Items      []QueuedVerification `json:"items"`
		NextCursor *string              `json:"nextCursor" nullable:"true" doc:"Cursor of the next page; null on the last page"`
	}
}

var listVerificationsOperation = auth.Authorized(huma.Operation{
	OperationID: "listVerifications",
	Method:      http.MethodGet,
	Path:        "/moderation/verifications",
	Summary:     "List pending student verification requests",
	Description: "Oldest first. Moderators and admins only.",
	Tags:        []string{"moderation"},
	Errors:      []int{http.StatusBadRequest},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *verificationHandler) listVerifications(ctx context.Context, in *listVerificationsInput) (*listVerificationsOutput, error) {
	items, next, err := h.moderation.listVerifications(ctx, verificationQuery{Cursor: in.Cursor, Limit: in.Limit})
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &listVerificationsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type decideVerificationInput struct {
	ID   uuid.UUID `path:"id" format:"uuid"`
	Body struct {
		Status VerificationStatus         `json:"status" enum:"approved,declined"`
		Reason *VerificationDeclineReason `json:"reason,omitempty" enum:"unreadable,not_student_id,expired_document,name_mismatch,other" doc:"Required when declining"`
		Note   *string                    `json:"note,omitempty" maxLength:"2000" doc:"Shown to the student; up to 500 characters after cleaning" example:"The photo is blurry, please retake it in daylight."`
	}
}

var decideVerificationOperation = auth.Authorized(huma.Operation{
	OperationID:   "decideVerification",
	Method:        http.MethodPut,
	Path:          "/moderation/verifications/{id}/decision",
	Summary:       "Approve or decline a student verification request",
	Description:   "Approving verifies the student. Either way the photo is deleted and the student gets a push notification. 409 verification_decided when the request was already decided. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *verificationHandler) decideVerification(ctx context.Context, in *decideVerificationInput) (*struct{}, error) {
	actorID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	d := verificationDecision{Status: in.Body.Status, Reason: in.Body.Reason, Note: in.Body.Note}
	if err := h.moderation.decideVerification(ctx, actorID, in.ID, d); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type revokeVerificationInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var revokeVerificationOperation = auth.Authorized(huma.Operation{
	OperationID:   "revokeVerification",
	Method:        http.MethodDelete,
	Path:          "/moderation/users/{id}/verification",
	Summary:       "Take back a student's verification made from a student ID photo",
	Description:   "The student can send a new request. 409 verified_by_university for students verified through USOS or their university email. Revoking an unverified student changes nothing. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound, http.StatusConflict},
}, auth.RoleModerator, auth.RoleAdmin)

func (h *verificationHandler) revokeVerification(ctx context.Context, in *revokeVerificationInput) (*struct{}, error) {
	actorID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.revokeVerification(ctx, actorID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
