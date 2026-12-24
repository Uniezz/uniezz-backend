package meetups

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/google/uuid"
)

const (
	minCapacity         = 2
	maxCapacity         = 20
	maxOfficialCapacity = 500
	minDuration         = 15 * time.Minute
	maxDuration         = 12 * time.Hour
	maxLead             = 92 * 24 * time.Hour
	maxActive           = 5
	adultAge            = 18
	maxPins             = 500
	gridCells           = 8
	maxLatitude         = 90
	maxLongitude        = 180
)

type meetupChange struct {
	Goal            string
	Place           string
	Latitude        float64
	Longitude       float64
	StartsAt        time.Time
	DurationMinutes int
	Capacity        int
	Key             string
	Official        bool
}

func (c meetupChange) fields(now time.Time) (meetupFields, error) {
	var key *uuid.UUID
	if c.Key != "" {
		parsed, err := uuid.Parse(c.Key)
		if err != nil {
			return meetupFields{}, ErrInvalidInput
		}
		key = &parsed
	}
	goal, err := cleanGoal(c.Goal)
	if err != nil {
		return meetupFields{}, err
	}
	place, err := cleanPlace(c.Place)
	if err != nil {
		return meetupFields{}, err
	}
	startsAt := c.StartsAt.UTC()
	capacityLimit := maxCapacity
	if c.Official {
		capacityLimit = maxOfficialCapacity
	}
	duration := time.Duration(c.DurationMinutes) * time.Minute
	switch {
	case !startsAt.After(now), startsAt.After(now.Add(maxLead)):
		return meetupFields{}, ErrInvalidInput
	case duration < minDuration, duration > maxDuration:
		return meetupFields{}, ErrInvalidInput
	case c.Capacity < minCapacity, c.Capacity > capacityLimit:
		return meetupFields{}, ErrInvalidInput
	case c.Latitude < -maxLatitude, c.Latitude > maxLatitude, c.Longitude < -maxLongitude, c.Longitude > maxLongitude:
		return meetupFields{}, ErrInvalidInput
	}
	publicLatitude, publicLongitude := c.Latitude, c.Longitude
	if !c.Official {
		publicLatitude, publicLongitude = publicPoint(c.Latitude, c.Longitude, rand.Float64(), rand.Float64())
	}
	return meetupFields{
		Key:             key,
		Goal:            goal,
		Place:           place,
		Latitude:        c.Latitude,
		Longitude:       c.Longitude,
		PublicLatitude:  publicLatitude,
		PublicLongitude: publicLongitude,
		StartsAt:        startsAt,
		EndsAt:          startsAt.Add(duration),
		Capacity:        c.Capacity,
		Official:        c.Official,
	}, nil
}

func (m Module) createMeetup(ctx context.Context, authorID uuid.UUID, c meetupChange) (*Meetup, bool, error) {
	f, err := c.fields(m.now())
	if err != nil {
		return nil, false, err
	}
	if f.Key != nil {
		meetup, err := m.replayMeetup(ctx, authorID, *f.Key)
		if !errors.Is(err, ErrNotFound) {
			return meetup, err == nil, err
		}
	}
	adult, err := m.meetups.isAdult(ctx, authorID, adultAge)
	if err != nil {
		return nil, false, err
	}
	if !adult {
		return nil, false, ErrAdultsOnly
	}

	var id uuid.UUID
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if !c.Official {
			if err := m.meetups.lockAuthor(ctx, authorID); err != nil {
				return err
			}
			active, err := m.meetups.countActive(ctx, authorID)
			if err != nil {
				return err
			}
			if active >= maxActive {
				return ErrTooManyMeetups
			}
			if err := m.limiter.Allow(ctx, authorID.String()); err != nil {
				if errors.Is(err, ratelimit.ErrLimited) {
					return errors.Join(ErrRateLimited, err)
				}
				return err
			}
		}
		var err error
		id, err = m.meetups.create(ctx, authorID, f)
		if err != nil {
			return err
		}
		if _, err := m.participants.insert(ctx, id, authorID); err != nil {
			return err
		}
		if err := m.chat.JoinMeetupChat(ctx, id, f.Goal, authorID); err != nil {
			return err
		}
		if c.Official {
			return nil
		}
		followers, err := m.meetups.followers(ctx, authorID, adultAge)
		if err != nil {
			return err
		}
		if err := m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupNew, RecipientIDs: followers, ActorID: authorID, MeetupID: &id, Preview: f.Goal}); err != nil {
			return err
		}
		return m.jobs.Enqueue(ctx, AnnounceMeetupArgs{MeetupID: id})
	})
	if errors.Is(err, errKeyTaken) {
		meetup, err := m.replayMeetup(ctx, authorID, *f.Key)
		return meetup, err == nil, err
	}
	if err != nil {
		return nil, false, err
	}

	meetup, err := m.getMeetup(ctx, authorID, id)
	return meetup, false, err
}

func (m Module) replayMeetup(ctx context.Context, authorID, key uuid.UUID) (*Meetup, error) {
	id, err := m.meetups.byKey(ctx, authorID, key)
	if err != nil {
		return nil, err
	}
	return m.getMeetup(ctx, authorID, id)
}

func (r meetupRow) closed(now time.Time) bool {
	return r.CanceledAt != nil || !r.StartsAt.After(now)
}

func (r meetupRow) over(now time.Time) bool {
	return r.CanceledAt != nil || !r.EndsAt.After(now)
}

func (r meetupRow) requestStatus(now time.Time) *RequestStatus {
	if r.Refused == nil {
		return nil
	}
	status := RequestPending
	if *r.Refused || !r.StartsAt.After(now) {
		status = RequestRefused
	}
	return &status
}

func (m Module) getMeetup(ctx context.Context, viewerID, id uuid.UUID) (*Meetup, error) {
	row, err := m.meetups.get(ctx, viewerID, id)
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{row.AuthorID}
	if row.Joined {
		participantIDs, err := m.participants.list(ctx, viewerID, id)
		if err != nil {
			return nil, err
		}
		ids = append(ids, participantIDs...)
	}
	summaries, err := m.profiles.Summaries(ctx, ids)
	if err != nil {
		return nil, err
	}

	meetup := &Meetup{
		ID:               row.ID,
		Goal:             row.Goal,
		Latitude:         row.PublicLatitude,
		Longitude:        row.PublicLongitude,
		StartsAt:         row.StartsAt,
		EndsAt:           row.EndsAt,
		Capacity:         row.Capacity,
		ParticipantCount: row.ParticipantCount,
		Official:         row.Official,
		Joined:           row.Joined,
		RequestStatus:    row.requestStatus(m.now()),
		RequestCount:     row.RequestCount,
		CanceledAt:       row.CanceledAt,
		Author:           summaryOf(summaries, row.AuthorID),
		Participants:     make([]profile.ProfileSummary, 0, len(ids)-1),
	}
	if row.Joined || row.Official {
		meetup.Place = &row.Place
		meetup.ExactLatitude = &row.Latitude
		meetup.ExactLongitude = &row.Longitude
	}
	if !row.Joined {
		return meetup, nil
	}
	for _, id := range ids[1:] {
		meetup.Participants = append(meetup.Participants, summaryOf(summaries, id))
	}
	if row.ChatArchivedAt != nil {
		return meetup, nil
	}
	meetup.ConversationID, err = m.chat.MeetupChat(ctx, id)
	if err != nil {
		return nil, err
	}
	return meetup, nil
}

func summaryOf(summaries map[uuid.UUID]profile.ProfileSummary, id uuid.UUID) profile.ProfileSummary {
	if s, ok := summaries[id]; ok {
		return s
	}
	return profile.ProfileSummary{ID: id, Roles: []auth.Role{}}
}

type meetupQuery struct {
	ViewerID uuid.UUID
	MinLat   float64
	MaxLat   float64
	MinLng   float64
	MaxLng   float64
	From     time.Time
	To       time.Time
}

func (q meetupQuery) filter(now time.Time) (meetupFilter, error) {
	if q.MinLat >= q.MaxLat || q.MinLng >= q.MaxLng {
		return meetupFilter{}, ErrInvalidInput
	}
	from, to := now, now.Add(maxLead)
	if !q.From.IsZero() {
		from = q.From.UTC()
	}
	if !q.To.IsZero() {
		to = q.To.UTC()
	}
	if !to.After(from) {
		return meetupFilter{}, ErrInvalidInput
	}
	return meetupFilter{
		ViewerID: q.ViewerID,
		MinLat:   q.MinLat,
		MaxLat:   q.MaxLat,
		MinLng:   q.MinLng,
		MaxLng:   q.MaxLng,
		From:     from,
		To:       to,
	}, nil
}

func (m Module) listMeetups(ctx context.Context, q meetupQuery) ([]MeetupPin, []MeetupCell, error) {
	f, err := q.filter(m.now())
	if err != nil {
		return nil, nil, err
	}
	count, err := m.meetups.count(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	if count > maxPins {
		rows, err := m.meetups.cells(ctx, f, gridCells)
		if err != nil {
			return nil, nil, err
		}
		cells := make([]MeetupCell, 0, len(rows))
		for _, r := range rows {
			cells = append(cells, MeetupCell(r))
		}
		return []MeetupPin{}, cells, nil
	}
	rows, err := m.meetups.list(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	pins := make([]MeetupPin, 0, len(rows))
	for _, r := range rows {
		latitude, longitude := r.PublicLatitude, r.PublicLongitude
		if r.Joined {
			latitude, longitude = r.Latitude, r.Longitude
		}
		pins = append(pins, MeetupPin{
			ID:               r.ID,
			Goal:             r.Goal,
			Latitude:         latitude,
			Longitude:        longitude,
			StartsAt:         r.StartsAt,
			EndsAt:           r.EndsAt,
			Capacity:         r.Capacity,
			ParticipantCount: r.ParticipantCount,
			Official:         r.Official,
			Joined:           r.Joined,
			Mine:             r.AuthorID == q.ViewerID,
			Requested:        r.Refused != nil && !*r.Refused,
			RequestCount:     r.RequestCount,
		})
	}
	return pins, []MeetupCell{}, nil
}

func (m Module) cancelMeetup(ctx context.Context, authorID, id uuid.UUID) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.lockOwn(ctx, authorID, id); err != nil {
			return err
		}
		row, err := m.meetups.getAny(ctx, id)
		if err != nil || row.CanceledAt != nil {
			return err
		}
		if err := m.meetups.cancel(ctx, id); err != nil {
			return err
		}
		if row.ParticipantCount == 1 {
			if err := m.meetups.markChatArchived(ctx, id); err != nil {
				return err
			}
			if err := m.chat.ArchiveMeetupChat(ctx, id); err != nil {
				return err
			}
		}
		return m.notifyCanceled(ctx, row)
	})
}

func (m Module) notifyCanceled(ctx context.Context, row *meetupRow) error {
	if row.over(m.now()) {
		return nil
	}
	userIDs, err := m.meetups.audience(ctx, row.ID)
	if err != nil {
		return err
	}
	userIDs = slices.DeleteFunc(userIDs, func(userID uuid.UUID) bool { return userID == row.AuthorID })
	return m.push.Notify(ctx, push.SendArgs{Event: push.EventMeetupCanceled, RecipientIDs: userIDs, MeetupID: &row.ID, Preview: row.Goal})
}
