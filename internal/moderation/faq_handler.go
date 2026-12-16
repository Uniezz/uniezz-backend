package moderation

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type faqHandler struct {
	moderation Module
}

type rejectFaqProposalInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var rejectFaqProposalOperation = auth.Authorized(huma.Operation{
	OperationID:   "rejectFaqProposal",
	Method:        http.MethodDelete,
	Path:          "/moderation/faq/{id}/approval",
	Summary:       "Reject an FAQ proposal",
	Description:   "The proposal leaves the pending queue and its author sees it as rejected. Rejecting it again succeeds. A published or unknown entry is 404.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
}, auth.PermissionFAQ)

func (h *faqHandler) rejectFaqProposal(ctx context.Context, in *rejectFaqProposalInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.rejectFaqProposal(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeFaqEntryOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeFaqEntry",
	Method:        http.MethodDelete,
	Path:          "/moderation/faq/{id}",
	Summary:       "Remove any student's FAQ entry or proposal",
	Description:   "Deletes the entry and tells its author why; coins paid for it stay. Removing an entry that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionFAQ)

func (h *faqHandler) removeFaqEntry(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeFaqEntry(ctx, userID, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
