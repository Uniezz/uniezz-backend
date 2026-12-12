package moderation

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/google/uuid"
)

type VerificationStatus string

const (
	VerificationPending  VerificationStatus = "pending"
	VerificationApproved VerificationStatus = "approved"
	VerificationDeclined VerificationStatus = "declined"
)

type VerificationDeclineReason string

const (
	DeclineUnreadable      VerificationDeclineReason = "unreadable"
	DeclineNotStudentID    VerificationDeclineReason = "not_student_id"
	DeclineExpiredDocument VerificationDeclineReason = "expired_document"
	DeclineNameMismatch    VerificationDeclineReason = "name_mismatch"
	DeclineNotReviewed     VerificationDeclineReason = "not_reviewed"
	DeclineOther           VerificationDeclineReason = "other"
)

var moderatorDeclineReasons = []VerificationDeclineReason{DeclineUnreadable, DeclineNotStudentID, DeclineExpiredDocument, DeclineNameMismatch, DeclineOther}

type verificationDecision struct {
	Status VerificationStatus
	Reason *VerificationDeclineReason
	Note   *string
}

func (d verificationDecision) fields(actorID uuid.UUID) (verificationDecisionFields, error) {
	f := verificationDecisionFields{Status: d.Status, ActorID: &actorID}
	switch d.Status {
	case VerificationApproved:
		if d.Reason != nil {
			return verificationDecisionFields{}, ErrInvalidInput
		}
	case VerificationDeclined:
		if d.Reason == nil || !isModeratorDeclineReason(*d.Reason) {
			return verificationDecisionFields{}, ErrInvalidInput
		}
		f.Reason = d.Reason
	default:
		return verificationDecisionFields{}, ErrInvalidInput
	}
	if d.Note != nil {
		note, err := cleanNote(*d.Note)
		if err != nil {
			return verificationDecisionFields{}, err
		}
		if note != "" {
			f.Note = &note
		}
	}
	return f, nil
}

func isModeratorDeclineReason(r VerificationDeclineReason) bool {
	for _, allowed := range moderatorDeclineReasons {
		if r == allowed {
			return true
		}
	}
	return false
}

// verificationPhotos are the media of one request: the student ID's front, and its back when sent.
type verificationPhotos struct {
	Front uuid.UUID
	Back  *uuid.UUID
}

func (p verificationPhotos) ids() []uuid.UUID {
	if p.Back == nil {
		return []uuid.UUID{p.Front}
	}
	return []uuid.UUID{p.Front, *p.Back}
}

func (m Module) requestVerification(ctx context.Context, userID uuid.UUID, photos verificationPhotos) (*VerificationRequest, error) {
	if photos.Back != nil && *photos.Back == photos.Front {
		return nil, ErrInvalidPhoto
	}
	verified, err := m.staff.IsVerified(ctx, userID)
	if errors.Is(err, auth.ErrUserNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if verified {
		return nil, ErrAlreadyVerified
	}
	var claimed []uuid.UUID
	for _, id := range photos.ids() {
		err = m.media.Claim(ctx, id, userID, media.KindStudentID)
		if errors.Is(err, media.ErrNotFound) || errors.Is(err, media.ErrUploadMismatch) {
			err = ErrInvalidPhoto
		}
		if err != nil {
			m.discardPhotos(ctx, claimed)
			return nil, err
		}
		claimed = append(claimed, id)
	}

	var row verificationRow
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.verifyLimiter.Allow(ctx, userID.String()); err != nil {
			if errors.Is(err, ratelimit.ErrLimited) {
				return ErrRateLimited
			}
			return err
		}
		var err error
		if row, err = m.verifications.create(ctx, userID, photos); err != nil {
			return err
		}
		return m.runner.Enqueue(ctx, AnnounceVerificationArgs{})
	})
	if err != nil {
		m.discardPhotos(ctx, claimed)
		return nil, err
	}
	out := VerificationRequest(row)
	return &out, nil
}

func (m Module) myVerification(ctx context.Context, userID uuid.UUID) (*VerificationRequest, error) {
	row, err := m.verifications.latest(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := VerificationRequest(row)
	return &out, nil
}

type verificationQuery struct {
	Cursor string
	Limit  int
}

func (m Module) listVerifications(ctx context.Context, q verificationQuery) ([]QueuedVerification, *string, error) {
	filter := verificationFilter{Limit: q.Limit + 1}
	if q.Cursor != "" {
		var after verificationCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return nil, nil, err
		}
		filter.After = &after
	}
	rows, err := m.verifications.listPending(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last queuedVerificationRow) any {
		return verificationCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}

	items := make([]QueuedVerification, 0, len(rows))
	for _, row := range rows {
		items = append(items, QueuedVerification{
			ID:           row.ID,
			UserID:       row.UserID,
			FirstName:    row.FirstName,
			LastName:     row.LastName,
			UniversityID: row.University,
			PhotoURL:     m.media.URLOrNil(ctx, media.RefOf(row.PhotoKind, row.PhotoKey)),
			BackPhotoURL: m.media.URLOrNil(ctx, media.RefOf(row.BackPhotoKind, row.BackPhotoKey)),
			CreatedAt:    row.CreatedAt,
		})
	}
	return items, next, nil
}

func (m Module) decideVerification(ctx context.Context, actorID, id uuid.UUID, d verificationDecision) error {
	f, err := d.fields(actorID)
	if err != nil {
		return err
	}

	var decided decidedVerificationRow
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		decided, err = m.verifications.decide(ctx, id, f)
		if errors.Is(err, ErrVerificationDecided) {
			ok, existsErr := m.verifications.exists(ctx, id)
			if existsErr != nil {
				return existsErr
			}
			if !ok {
				return ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		action, event := ActionDeclineVerification, push.EventVerificationDeclined
		if f.Status == VerificationApproved {
			action, event = ActionApproveVerification, push.EventVerificationApproved
			if err := m.staff.Verify(ctx, decided.UserID); err != nil && !errors.Is(err, auth.ErrUserNotFound) {
				return err
			}
		}
		if err := m.actions.create(ctx, actorID, action, decided.UserID); err != nil {
			return err
		}
		if err := m.markPhotosDeleting(ctx, decided); err != nil {
			return err
		}
		return m.push.Notify(ctx, push.SendArgs{Event: event, RecipientIDs: []uuid.UUID{decided.UserID}})
	})
	if err != nil {
		return err
	}
	m.deletePhotos(ctx, decided)
	return nil
}

func (m Module) revokeVerification(ctx context.Context, actorID, userID uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		err := m.staff.RevokeVerification(ctx, userID)
		if errors.Is(err, auth.ErrUserNotFound) {
			return ErrNotFound
		}
		if errors.Is(err, auth.ErrVerifiedByUniversity) {
			return ErrVerifiedByUniversity
		}
		if err != nil {
			return err
		}
		return m.actions.create(ctx, actorID, ActionRevokeVerification, userID)
	})
}

// discardPhotos deletes claimed photos no request points at, which would otherwise never be cleaned up.
func (m Module) discardPhotos(ctx context.Context, ids []uuid.UUID) {
	for _, id := range ids {
		if err := m.media.MarkDeleting(ctx, id); err != nil {
			slog.WarnContext(ctx, "discard student id photo", slog.String("media_id", id.String()), slog.Any("error", err))
			continue
		}
		m.deletePhoto(ctx, &id)
	}
}

// markPhotosDeleting marks a decided request's photos for deletion, inside the decision's transaction.
func (m Module) markPhotosDeleting(ctx context.Context, d decidedVerificationRow) error {
	for _, id := range []*uuid.UUID{d.MediaID, d.BackMediaID} {
		if id == nil {
			continue
		}
		if err := m.media.MarkDeleting(ctx, *id); err != nil {
			return err
		}
	}
	return nil
}

// deletePhotos removes a decided request's photos right away; the media cleanup retries what fails here.
func (m Module) deletePhotos(ctx context.Context, d decidedVerificationRow) {
	m.deletePhoto(ctx, d.MediaID)
	m.deletePhoto(ctx, d.BackMediaID)
}

func (m Module) deletePhoto(ctx context.Context, mediaID *uuid.UUID) {
	if mediaID == nil {
		return
	}
	if err := m.media.Delete(ctx, *mediaID); err != nil {
		slog.WarnContext(ctx, "delete student id photo", slog.String("media_id", mediaID.String()), slog.Any("error", err))
	}
}
