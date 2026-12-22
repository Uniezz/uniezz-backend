package connections

import (
	"context"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type blockHandler struct {
	connections Module
}

type BlockedStudent struct {
	ID           uuid.UUID            `json:"id" format:"uuid"`
	FirstName    *string              `json:"firstName" nullable:"true" example:"Jan"`
	LastName     *string              `json:"lastName" nullable:"true" example:"Kowalski"`
	UniversityID string               `json:"universityId" example:"umcs"`
	AvatarURL    *string              `json:"avatarUrl" nullable:"true"`
	Style        rewards.StudentStyle `json:"style" doc:"What the student wears from the shop; show it wherever the name or avatar is shown"`
	BlockedAt    time.Time            `json:"blockedAt"`
}

type listBlockedStudentsInput struct {
	httpapi.PageQuery
}

type listBlockedStudentsOutput struct {
	Body struct {
		Items      []BlockedStudent `json:"items"`
		NextCursor *string          `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

var listBlockedStudentsOperation = auth.Authenticated(huma.Operation{
	OperationID: "listBlockedStudents",
	Method:      http.MethodGet,
	Path:        "/connections/blocks",
	Summary:     "List blocked students",
	Description: "Newest blocks first, paginated by cursor.",
	Tags:        []string{"connections"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *blockHandler) listBlockedStudents(ctx context.Context, in *listBlockedStudentsInput) (*listBlockedStudentsOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	items, next, err := h.connections.listBlocked(ctx, blockedUserQuery{
		BlockerID: userID,
		Cursor:    in.Cursor,
		Limit:     in.Limit,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listBlockedStudentsOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type blockStudentInput struct {
	ID uuid.UUID `path:"id" format:"uuid" doc:"The blocked student's profile id"`
}

var blockStudentOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "blockStudent",
	Method:        http.MethodPut,
	Path:          "/connections/blocks/{id}",
	Summary:       "Block a student",
	Description:   "Each student stops seeing the other in discovery, the profile list, the profile, connections, and the feed: posts, comments and the featured list. Blocking also removes follows in both directions and prevents new ones until unblocked. Blocking twice changes nothing. A student with a staff role cannot be blocked: 409 target_is_staff.",
	Tags:          []string{"connections"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
}))

func (h *blockHandler) blockStudent(ctx context.Context, in *blockStudentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.connections.block(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type unblockStudentInput struct {
	ID uuid.UUID `path:"id" format:"uuid" doc:"The blocked student's profile id"`
}

var unblockStudentOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "unblockStudent",
	Method:        http.MethodDelete,
	Path:          "/connections/blocks/{id}",
	Summary:       "Remove a block",
	Description:   "Succeeds when there is no such block.",
	Tags:          []string{"connections"},
	DefaultStatus: http.StatusNoContent,
}))

func (h *blockHandler) unblockStudent(ctx context.Context, in *unblockStudentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.connections.unblock(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
