package moderation

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type removalHandler struct {
	moderation Module
}

type removeContentInput struct {
	ID     uuid.UUID `path:"id" format:"uuid"`
	Reason string    `query:"reason" required:"true" enum:"spam,harassment,hate_speech,sexual_content,csae,illegal_content,impersonation,intellectual_property,other" doc:"The ground of the decision, named in the statement of reasons the author gets"`
	Note   string    `query:"note" maxLength:"2000" doc:"Optional explanation for the author; up to 500 characters after HTML is stripped. It travels in the URL, so leave out names and other personal data" example:"Links to a paid exam answers service."`
}

var removePostOperation = auth.Authorized(huma.Operation{
	OperationID:   "removePost",
	Method:        http.MethodDelete,
	Path:          "/moderation/posts/{id}",
	Summary:       "Remove any student's post",
	Description:   "Deletes the post with its comments, likes and media, and marks its pending reports reviewed. Removing a post that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removePost(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetPost, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeCommentOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeComment",
	Method:        http.MethodDelete,
	Path:          "/moderation/comments/{id}",
	Summary:       "Remove any student's comment",
	Description:   "Deletes the comment, or leaves an anonymous placeholder when it still has replies, and marks its pending reports reviewed. Removing a comment that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removeComment(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetComment, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeFileOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeCourseFile",
	Method:        http.MethodDelete,
	Path:          "/moderation/files/{id}",
	Summary:       "Remove any student's exam file",
	Description:   "Deletes the file and marks its pending reports reviewed. Removing a file that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removeFile(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetFile, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeCourseOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeCourse",
	Method:        http.MethodDelete,
	Path:          "/moderation/courses/{id}",
	Summary:       "Remove any course",
	Description:   "Deletes the course with every student's files and comments on it, and marks its pending reports reviewed. Removing a course that is already gone succeeds. Admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionCourses)

func (h *removalHandler) removeCourse(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetCourse, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeCourseCommentOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeCourseComment",
	Method:        http.MethodDelete,
	Path:          "/moderation/course-comments/{id}",
	Summary:       "Remove any student's comment on a course",
	Description:   "Deletes the comment and marks its pending reports reviewed. Removing a comment that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removeCourseComment(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetCourseComment, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeProfessorReviewOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeProfessorReview",
	Method:        http.MethodDelete,
	Path:          "/moderation/professor-reviews/{id}",
	Summary:       "Remove any student's review of a professor",
	Description:   "Deletes the review and marks its pending reports reviewed. Removing a review that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removeProfessorReview(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetProfessorReview, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeDormReviewOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeDormReview",
	Method:        http.MethodDelete,
	Path:          "/moderation/dorm-reviews/{id}",
	Summary:       "Remove any student's review of a dorm",
	Description:   "Deletes the review, removes its rating from the dorm's average and marks its pending reports reviewed. Removing a review that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removeDormReview(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetDormReview, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeMeetupOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeMeetup",
	Method:        http.MethodDelete,
	Path:          "/moderation/meetups/{id}",
	Summary:       "Remove any student's meetup from the map",
	Description:   "Deletes the meetup, tells the students who take part or ask to that it is canceled, and marks its pending reports reviewed; its chat stays. Removing a meetup that is already gone succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removeMeetup(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetMeetup, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var removeChatMessageOperation = auth.Authorized(huma.Operation{
	OperationID:   "removeChatMessage",
	Method:        http.MethodDelete,
	Path:          "/moderation/messages/{id}",
	Summary:       "Remove any student's chat message",
	Description:   "Leaves an empty tombstone in place of the message, as a sender delete does, and marks its pending reports reviewed. Removing a message that is already deleted succeeds. Moderators and admins only.",
	Tags:          []string{"moderation"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}, auth.PermissionReports)

func (h *removalHandler) removeChatMessage(ctx context.Context, in *removeContentInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.moderation.removeContent(ctx, userID, targetMessage, in.ID, decision{Reason: DecisionReason(in.Reason), Note: in.Note}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
