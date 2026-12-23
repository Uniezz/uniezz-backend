package meetups

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var errKeyTaken = errors.New("meetup key taken by a concurrent request")

type meetupRow struct {
	ID               uuid.UUID
	AuthorID         uuid.UUID
	Goal             string
	Place            string
	Latitude         float64
	Longitude        float64
	PublicLatitude   float64
	PublicLongitude  float64
	StartsAt         time.Time
	EndsAt           time.Time
	Capacity         int
	Official         bool
	CanceledAt       *time.Time
	ParticipantCount int
	Joined           bool
}

type meetupFields struct {
	Key             *uuid.UUID
	Goal            string
	Place           string
	Latitude        float64
	Longitude       float64
	PublicLatitude  float64
	PublicLongitude float64
	StartsAt        time.Time
	EndsAt          time.Time
	Capacity        int
	Official        bool
}

type meetupFilter struct {
	ViewerID uuid.UUID
	MinLat   float64
	MaxLat   float64
	MinLng   float64
	MaxLng   float64
	From     time.Time
	To       time.Time
}

type cellRow struct {
	Latitude  float64
	Longitude float64
	Count     int
}

type meetupRepository struct {
	db database.DB
}

func newMeetupRepository(db database.DB) *meetupRepository {
	return &meetupRepository{db: db}
}

const meetupColumns = `m.id, m.author_id, m.goal, m.place, m.latitude, m.longitude, m.public_latitude, m.public_longitude,
	m.starts_at, m.ends_at, m.capacity, m.official, m.canceled_at,
	(SELECT COUNT(*) FROM meetup_participants p WHERE p.meetup_id = m.id)`

func joinedBy(viewer string) string {
	return `EXISTS (SELECT 1 FROM meetup_participants j WHERE j.meetup_id = m.id AND j.user_id = ` + viewer + `)`
}

func scanMeetup(row pgx.Row) (*meetupRow, error) {
	var m meetupRow
	err := row.Scan(&m.ID, &m.AuthorID, &m.Goal, &m.Place, &m.Latitude, &m.Longitude, &m.PublicLatitude, &m.PublicLongitude,
		&m.StartsAt, &m.EndsAt, &m.Capacity, &m.Official, &m.CanceledAt, &m.ParticipantCount, &m.Joined)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *meetupRepository) isAdult(ctx context.Context, userID uuid.UUID, age int) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1 FROM connection_preferences
			WHERE user_id = $1 AND birth_date <= CURRENT_DATE - make_interval(years => $2)
		)`
	var adult bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, age).Scan(&adult); err != nil {
		return false, fmt.Errorf("check adult: %w", err)
	}
	return adult, nil
}

// lockAuthor serialises one student's creates, so two at once cannot both
// pass the limit of active meetups.
func (r *meetupRepository) lockAuthor(ctx context.Context, authorID uuid.UUID) error {
	const query = `SELECT pg_advisory_xact_lock(hashtextextended('meetups:' || $1::text, 0))`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, authorID); err != nil {
		return fmt.Errorf("lock author: %w", err)
	}
	return nil
}

func (r *meetupRepository) countActive(ctx context.Context, authorID uuid.UUID) (int, error) {
	const query = `SELECT COUNT(*) FROM meetups WHERE author_id = $1 AND canceled_at IS NULL AND ends_at > NOW()`
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, authorID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count active meetups: %w", err)
	}
	return n, nil
}

func (r *meetupRepository) create(ctx context.Context, authorID uuid.UUID, f meetupFields) (uuid.UUID, error) {
	const query = `
		INSERT INTO meetups (author_id, client_key, goal, place, latitude, longitude, public_latitude, public_longitude,
			starts_at, ends_at, capacity, official)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (author_id, client_key) DO NOTHING
		RETURNING id`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, authorID, f.Key, f.Goal, f.Place, f.Latitude, f.Longitude,
		f.PublicLatitude, f.PublicLongitude, f.StartsAt, f.EndsAt, f.Capacity, f.Official).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errKeyTaken
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("create meetup: %w", err)
	}
	return id, nil
}

func (r *meetupRepository) byKey(ctx context.Context, authorID, key uuid.UUID) (uuid.UUID, error) {
	const query = `SELECT id FROM meetups WHERE author_id = $1 AND client_key = $2`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, authorID, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("get meetup by key: %w", err)
	}
	return id, nil
}

func (r *meetupRepository) get(ctx context.Context, viewerID, id uuid.UUID) (*meetupRow, error) {
	var args database.Args
	arg := args.Add
	viewer := arg(viewerID)
	query := `SELECT ` + meetupColumns + `, ` + joinedBy(viewer) + ` FROM meetups m
		WHERE m.id = ` + arg(id) + ` AND ` + auth.NotHidden(viewer, "m.author_id")
	row, err := scanMeetup(r.db.Conn(ctx).QueryRow(ctx, query, args...))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("get meetup: %w", err)
	}
	return row, err
}

func (r *meetupRepository) getAny(ctx context.Context, id uuid.UUID) (*meetupRow, error) {
	query := `SELECT ` + meetupColumns + `, FALSE FROM meetups m WHERE m.id = $1`
	row, err := scanMeetup(r.db.Conn(ctx).QueryRow(ctx, query, id))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("get meetup: %w", err)
	}
	return row, err
}

func (r *meetupRepository) lock(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	const query = `SELECT author_id FROM meetups WHERE id = $1 FOR NO KEY UPDATE`
	var authorID uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&authorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock meetup: %w", err)
	}
	return authorID, nil
}

func visibleIn(f meetupFilter, arg func(any) string) string {
	viewer := arg(f.ViewerID)
	return `m.canceled_at IS NULL
		AND point(m.public_longitude, m.public_latitude) <@ box(point(` + arg(f.MinLng) + `, ` + arg(f.MinLat) + `), point(` + arg(f.MaxLng) + `, ` + arg(f.MaxLat) + `))
		AND m.ends_at > NOW() AND m.starts_at < ` + arg(f.To) + ` AND m.ends_at > ` + arg(f.From) + `
		AND ` + auth.NotHidden(viewer, "m.author_id")
}

func (r *meetupRepository) count(ctx context.Context, f meetupFilter) (int, error) {
	var args database.Args
	query := `SELECT COUNT(*) FROM meetups m WHERE ` + visibleIn(f, args.Add)
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count meetups: %w", err)
	}
	return n, nil
}

func (r *meetupRepository) list(ctx context.Context, f meetupFilter) ([]meetupRow, error) {
	var args database.Args
	arg := args.Add
	query := `SELECT ` + meetupColumns + `, ` + joinedBy(arg(f.ViewerID)) + ` FROM meetups m
		WHERE ` + visibleIn(f, arg) + ` ORDER BY m.starts_at, m.id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list meetups: %w", err)
	}
	defer rows.Close()

	var items []meetupRow
	for rows.Next() {
		m, err := scanMeetup(rows)
		if err != nil {
			return nil, fmt.Errorf("list meetups: %w", err)
		}
		items = append(items, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list meetups: %w", err)
	}
	return items, nil
}

func (r *meetupRepository) cells(ctx context.Context, f meetupFilter, grid int) ([]cellRow, error) {
	var args database.Args
	arg := args.Add
	n := arg(grid)
	query := `
		SELECT AVG(m.public_latitude), AVG(m.public_longitude), COUNT(*)
		FROM meetups m
		WHERE ` + visibleIn(f, arg) + `
		GROUP BY width_bucket(m.public_latitude, ` + arg(f.MinLat) + `, ` + arg(f.MaxLat) + `, ` + n + `),
			width_bucket(m.public_longitude, ` + arg(f.MinLng) + `, ` + arg(f.MaxLng) + `, ` + n + `)`
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list meetup cells: %w", err)
	}
	defer rows.Close()

	var items []cellRow
	for rows.Next() {
		var c cellRow
		if err := rows.Scan(&c.Latitude, &c.Longitude, &c.Count); err != nil {
			return nil, fmt.Errorf("list meetup cells: %w", err)
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list meetup cells: %w", err)
	}
	return items, nil
}

func (r *meetupRepository) cancel(ctx context.Context, authorID, id uuid.UUID) error {
	const query = `UPDATE meetups SET canceled_at = COALESCE(canceled_at, NOW()) WHERE id = $1 AND author_id = $2`
	result, err := r.db.Conn(ctx).Exec(ctx, query, id, authorID)
	if err != nil {
		return fmt.Errorf("cancel meetup: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *meetupRepository) delete(ctx context.Context, id uuid.UUID) error {
	const query = `DELETE FROM meetups WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("delete meetup: %w", err)
	}
	return nil
}
