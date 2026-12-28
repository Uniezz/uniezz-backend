package connections

import (
	"context"
	"errors"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/telemetry"
	"github.com/Uniezz/uniezz-backend/internal/text"
	"github.com/google/uuid"
)

const (
	actionCooldown    = 3 * 24 * time.Hour
	candidateLifetime = 30 * 24 * time.Hour
)

type discoveryQuery struct {
	ViewerID        uuid.UUID
	Mode            Mode
	Universities    []string
	Faculty         string
	Levels          []string
	Gender          string
	SharedInterests bool
	Limit           int
}

func (q discoveryQuery) filter() (discoveryFilter, error) {
	if !q.Mode.valid() {
		return discoveryFilter{}, ErrInvalidInput
	}
	f := discoveryFilter{
		ViewerID:        q.ViewerID,
		Mode:            q.Mode,
		Universities:    q.Universities,
		Gender:          q.Gender,
		SharedInterests: q.SharedInterests,
		ActionCooldown:  actionCooldown,
		Limit:           q.Limit,
	}
	if q.Mode == ModeStudyBuddy {
		f.Faculty = q.Faculty
		f.Levels = q.Levels
	}
	return f, nil
}

// deck is a page of cards and the likes the viewer has left to give them.
type deck struct {
	cards          []Card
	likesRemaining int
	likesResetAt   time.Time

	superLikesRemaining int
}

func (m Module) discover(ctx context.Context, q discoveryQuery) (*deck, error) {
	f, err := q.filter()
	if err != nil {
		return nil, err
	}
	d := &deck{cards: []Card{}}
	d.likesRemaining, d.likesResetAt, err = m.likes.Remaining(ctx, q.ViewerID.String())
	if err != nil {
		return nil, err
	}
	d.superLikesRemaining, _, err = m.superLikes.Remaining(ctx, q.ViewerID.String())
	if err != nil {
		return nil, err
	}
	lang, err := m.readingLanguage(ctx, q.ViewerID)
	if err != nil {
		return nil, err
	}
	f.Language = string(lang)
	rows, err := m.discovery.find(ctx, f)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return d, nil
	}

	userIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		userIDs = append(userIDs, row.UserID)
	}
	candidates, err := m.discovery.candidates(ctx, q.ViewerID, userIDs)
	if err != nil {
		return nil, err
	}
	summaries, err := m.profiles.Summaries(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	photos, err := m.profiles.Photos(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	cards := make([]Card, 0, len(rows))
	for _, row := range rows {
		candidateID, ok := candidates[row.UserID]
		if !ok {
			continue
		}
		student, ok := summaries[row.UserID]
		if !ok {
			continue
		}
		cards = append(cards, Card{
			CandidateID:     candidateID,
			Student:         student,
			Photos:          text.NonNil(photos[row.UserID]),
			Intent:          row.Intent,
			Bio:             row.Bio,
			Interests:       text.NonNil(row.Interests),
			SharedInterests: text.NonNil(row.SharedInterests),
			UniversityID:    row.UniversityID,
			Level:           row.Level,
			Age:             row.Age,
			SuperLiked:      row.SuperLiked,
		})
	}
	d.cards = cards
	return d, nil
}

func (m Module) act(ctx context.Context, viewerID, candidateID uuid.UUID, mode Mode, a action, price int) (*ActionResult, error) {
	super := a == actionSuperLike
	if super {
		a = actionLike
	}
	if !mode.valid() || (a != actionLike && a != actionPass) {
		return nil, ErrInvalidInput
	}
	targetID, err := m.discovery.lookup(ctx, viewerID, candidateID)
	if err != nil {
		return nil, err
	}

	var match *connectionRow
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.discovery.lockPair(ctx, viewerID, targetID); err != nil {
			return err
		}
		ok, err := m.discovery.canMeet(ctx, viewerID, targetID, mode)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		if a == actionLike {
			if err := m.likes.Allow(ctx, viewerID.String()); err != nil {
				if errors.Is(err, ratelimit.ErrLimited) {
					return errors.Join(ErrRateLimited, err)
				}
				return err
			}
		}
		added, err := m.discovery.act(ctx, viewerID, targetID, mode, a, super, actionCooldown)
		if err != nil {
			return err
		}
		if super && added {
			if err := m.paySuperLike(ctx, viewerID, targetID, price); err != nil {
				return err
			}
		}
		if a != actionLike {
			return m.discovery.withdrawLike(ctx, viewerID, targetID, mode, actionCooldown)
		}

		reciprocal, err := m.discovery.liked(ctx, targetID, viewerID, mode)
		if err != nil {
			return err
		}
		if !reciprocal {
			if !super || !added {
				return nil
			}
			return m.push.Notify(ctx, push.SendArgs{Event: push.EventSuperLike, RecipientIDs: []uuid.UUID{targetID}, ActorID: viewerID, Mode: string(mode)})
		}
		if match, err = m.connections.create(ctx, viewerID, targetID, mode); err != nil {
			return err
		}
		for _, id := range []uuid.UUID{viewerID, targetID} {
			if _, err := m.rewards.Track(ctx, id, rewards.ActionConnectionMade); err != nil {
				return err
			}
		}
		return m.push.Notify(ctx, push.SendArgs{Event: push.EventMatch, RecipientIDs: []uuid.UUID{targetID}, ActorID: viewerID})
	})
	if err != nil {
		return nil, err
	}

	result := &ActionResult{Matched: match != nil}
	if match == nil {
		return result, nil
	}
	if err := m.chat.OpenConnectionChat(ctx, viewerID, targetID); err != nil {
		telemetry.ReportError(ctx, "open connection chat", err)
	}
	connections, err := m.withProfiles(ctx, []connectionRow{*match})
	if err != nil {
		return nil, err
	}
	if len(connections) == 1 {
		result.Connection = &connections[0]
	}
	return result, nil
}

func (m Module) paySuperLike(ctx context.Context, viewerID, targetID uuid.UUID, price int) error {
	err := m.superLikes.Allow(ctx, viewerID.String())
	if errors.Is(err, ratelimit.ErrLimited) {
		return errors.Join(ErrSuperLikeLimit, err)
	}
	if err != nil {
		return err
	}
	err = m.rewards.Spend(ctx, viewerID, rewards.SpendSuperLike, &targetID, price)
	if errors.Is(err, rewards.ErrNotEnoughCoins) {
		return ErrNotEnoughCoins
	}
	if errors.Is(err, rewards.ErrPriceChanged) {
		return ErrPriceChanged
	}
	return err
}
