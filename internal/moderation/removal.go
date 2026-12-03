package moderation

import (
	"context"
	"errors"

	"github.com/Uniezz/uniezz-backend/internal/chat"
	"github.com/Uniezz/uniezz-backend/internal/feed"
	"github.com/Uniezz/uniezz-backend/internal/study"
	"github.com/google/uuid"
)

func (m Module) removeContent(ctx context.Context, actorID uuid.UUID, targetType string, id uuid.UUID, d decision) error {
	d, err := d.clean()
	if err != nil {
		return err
	}

	var action ActionType
	var authorID uuid.UUID
	switch targetType {
	case targetPost, targetComment:
		authorID, _, err = m.feed.ReportTarget(ctx, targetType, id)
		if errors.Is(err, feed.ErrNotFound) {
			err = nil
		}
	case targetMessage:
	case targetFile, targetCourse, targetCourseComment, targetProfessorReview:
		authorID, _, err = m.study.ReportTarget(ctx, targetType, id)
		if errors.Is(err, study.ErrNotFound) {
			err = nil
		}
	default:
		return ErrInvalidInput
	}
	if err != nil {
		return err
	}

	switch targetType {
	case targetPost:
		action, err = ActionRemovePost, m.feed.RemovePost(ctx, id)
	case targetComment:
		action, err = ActionRemoveComment, m.feed.RemoveComment(ctx, id)
	case targetFile:
		action, err = ActionRemoveFile, m.study.RemoveFile(ctx, id)
	case targetCourse:
		action, err = ActionRemoveCourse, m.study.RemoveCourse(ctx, id)
	case targetCourseComment:
		action, err = ActionRemoveCourseComment, m.study.RemoveCourseComment(ctx, id)
	case targetProfessorReview:
		action, err = ActionRemoveProfessorReview, m.study.RemoveProfessorReview(ctx, id)
	case targetMessage:
		action = ActionRemoveMessage
		authorID, err = m.chat.RemoveMessage(ctx, id)
		if errors.Is(err, chat.ErrNotFound) {
			err = nil
		}
	}
	if err != nil {
		return err
	}
	if err := m.queue.resolveTarget(ctx, targetType, id, ReportReviewed); err != nil {
		return err
	}
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.actions.createDecision(ctx, actorID, action, id, d); err != nil {
			return err
		}
		if authorID == uuid.Nil {
			return nil
		}
		return m.queueStatement(ctx, SendStatementArgs{UserID: authorID, Action: action, Reason: d.Reason, Note: d.Note})
	})
	if err == nil && authorID != uuid.Nil {
		m.runner.Wake()
		m.push.Wake()
	}
	return err
}
