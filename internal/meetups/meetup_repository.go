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
	ChatArchivedAt   *time.Time
	ParticipantCount int
	Joined           bool
	Refused          *bool
	RequestCount     int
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
	m.starts_at, m.ends_at, m.capacity, m.official, m.canceled_at, m.chat_archived_at,
	(SELECT COUNT(*) FROM meetup_participants p WHERE p.meetup_id = m.id)`

func waitingRequests() string {
	return `SELECT COUNT(*) FROM meetup_requests w
		WHERE w.meetup_id = m.id AND w.refused_at IS NULL AND ` + auth.NotHidden("m.author_id", "w.user_id")
}

func viewerColumns(viewer string) string {
	return `EXISTS (SELECT 1 FROM meetup_participants j WHERE j.meetup_id = m.id AND j.user_id = ` + viewer + `),
		(SELECT q.refused_at IS NOT NULL FROM meetup_requests q WHERE q.meetup_id = m.id AND q.user_id = ` + viewer + `),
		CASE WHEN m.author_id = ` + viewer + ` AND m.canceled_at IS NULL AND m.starts_at > NOW() THEN (` + waitingRequests() + `) ELSE 0 END`
}

func scanMeetup(row pgx.Row) (*meetupRow, error) {
	var m meetupRow
	err := row.Scan(&m.ID, &m.AuthorID, &m.Goal, &m.Place, &m.Latitude, &m.Longitude, &m.PublicLatitude, &m.PublicLongitude,
		&m.StartsAt, &m.EndsAt, &m.Capacity, &m.Official, &m.CanceledAt, &m.ChatArchivedAt, &m.ParticipantCount, &m.Joined, &m.Refused, &m.RequestCount)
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

func (r *meetupRepository) listActive(ctx context.Context, authorID uuid.UUID) ([]uuid.UUID, error) {
	const query = `SELECT id FROM meetups WHERE author_id = $1 AND canceled_at IS NULL AND ends_at > NOW() ORDER BY id`
	return r.ids(ctx, "list active meetups", query, authorID)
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
	query := `SELECT ` + meetupColumns + `, ` + viewerColumns(viewer) + ` FROM meetups m
		WHERE m.id = ` + arg(id) + ` AND ` + auth.NotHidden(viewer, "m.author_id")
	row, err := scanMeetup(r.db.Conn(ctx).QueryRow(ctx, query, args...))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("get meetup: %w", err)
	}
	return row, err
}

func (r *meetupRepository) getAny(ctx context.Context, id uuid.UUID) (*meetupRow, error) {
	query := `SELECT ` + meetupColumns + `, FALSE, NULL::boolean, 0 FROM meetups m WHERE m.id = $1`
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

// visibleIn matches the point the viewer gets on the map: the real place for
// those who take part, the public one for others.
func visibleIn(f meetupFilter, arg func(any) string) string {
	viewer := arg(f.ViewerID)
	box := `box(point(` + arg(f.MinLng) + `, ` + arg(f.MinLat) + `), point(` + arg(f.MaxLng) + `, ` + arg(f.MaxLat) + `))`
	joined := `m.id = ANY(ARRAY(SELECT j.meetup_id FROM meetup_participants j WHERE j.user_id = ` + viewer + `))`
	return `m.canceled_at IS NULL
		AND ((point(m.public_longitude, m.public_latitude) <@ ` + box + ` AND NOT ` + joined + `)
			OR (point(m.longitude, m.latitude) <@ ` + box + ` AND ` + joined + `))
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
	query := `SELECT ` + meetupColumns + `, ` + viewerColumns(arg(f.ViewerID)) + ` FROM meetups m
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

func (r *meetupRepository) cancel(ctx context.Context, id uuid.UUID) error {
	const query = `UPDATE meetups SET canceled_at = NOW() WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("cancel meetup: %w", err)
	}
	return nil
}

func (r *meetupRepository) audience(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	const query = `
		SELECT user_id FROM meetup_participants WHERE meetup_id = $1
		UNION
		SELECT user_id FROM meetup_requests WHERE meetup_id = $1 AND refused_at IS NULL`
	return r.ids(ctx, "list audience", query, id)
}

func (r *meetupRepository) markChatArchived(ctx context.Context, id uuid.UUID) error {
	const query = `UPDATE meetups SET chat_archived_at = NOW() WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("mark chat archived: %w", err)
	}
	return nil
}

func (r *meetupRepository) markChatsArchived(ctx context.Context, after time.Duration, limit int) ([]uuid.UUID, error) {
	const query = `
		UPDATE meetups SET chat_archived_at = NOW()
		WHERE id IN (
			SELECT id FROM meetups
			WHERE chat_archived_at IS NULL AND LEAST(canceled_at, ends_at) < NOW() - $1::interval
			ORDER BY LEAST(canceled_at, ends_at)
			LIMIT $2
			FOR NO KEY UPDATE SKIP LOCKED
		)
		RETURNING id`
	return r.ids(ctx, "mark chats archived", query, after, limit)
}

func (r *meetupRepository) ids(ctx context.Context, what, query string, args ...any) ([]uuid.UUID, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return ids, nil
}

// follows matches a student who follows the author or is connected with them.
func follows(student, author string) string {
	return `(EXISTS (SELECT 1 FROM student_follows sf WHERE sf.follower_id = ` + student + ` AND sf.followed_id = ` + author + `)
		OR EXISTS (SELECT 1 FROM connected_pairs cp WHERE cp.user_id = ` + student + ` AND cp.other_id = ` + author + `))`
}

// followers lists the verified adults who follow the author or are connected with them.
func (r *meetupRepository) followers(ctx context.Context, authorID uuid.UUID, age int) ([]uuid.UUID, error) {
	query := `
		SELECT v.id
		FROM discovery_profiles v
		JOIN connection_preferences c ON c.user_id = v.id
		WHERE v.id <> $1 AND c.birth_date <= CURRENT_DATE - make_interval(years => $2)
		  AND ` + follows("v.id", "$1") + ` AND ` + auth.NotHidden("v.id", "$1")
	return r.ids(ctx, "list followers", query, authorID, age)
}

type nearbyRow struct {
	Count   int
	UserIDs []uuid.UUID
}

// nearby groups the verified adults by how many meetups of the last `since` they can still join in their city.
// A meetup by someone they follow is left out: it had its own push.
// shortcut: a meetup's city is its author's university's, compare coordinates once students host in other cities.
func (r *meetupRepository) nearby(ctx context.Context, since time.Duration, age int) ([]nearbyRow, error) {
	query := `
		WITH fresh AS (
			SELECT m.id, m.author_id, m.official, u.city
			FROM meetups m
			JOIN public_profiles a ON a.id = m.author_id
			JOIN supported_universities u ON u.id = a.university_id
			WHERE m.created_at > NOW() - $1::interval AND m.canceled_at IS NULL AND m.starts_at > NOW()
			  AND (SELECT COUNT(*) FROM meetup_participants p WHERE p.meetup_id = m.id) < m.capacity
		), counts AS (
			SELECT v.id, COUNT(*)::int AS n
			FROM fresh f
			JOIN supported_universities u ON u.city = f.city
			JOIN discovery_profiles v ON v.university_id = u.id
			JOIN connection_preferences c ON c.user_id = v.id
			WHERE v.id <> f.author_id AND c.birth_date <= CURRENT_DATE - make_interval(years => $2)
			  AND ` + auth.NotHidden("v.id", "f.author_id") + `
			  AND NOT EXISTS (SELECT 1 FROM meetup_participants p WHERE p.meetup_id = f.id AND p.user_id = v.id)
			  AND NOT EXISTS (SELECT 1 FROM meetup_requests q WHERE q.meetup_id = f.id AND q.user_id = v.id)
			  AND (f.official OR NOT ` + follows("v.id", "f.author_id") + `)
			GROUP BY v.id
		)
		SELECT n, array_agg(id) FROM counts GROUP BY n`
	rows, err := r.db.Conn(ctx).Query(ctx, query, since, age)
	if err != nil {
		return nil, fmt.Errorf("count nearby meetups: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[nearbyRow])
	if err != nil {
		return nil, fmt.Errorf("count nearby meetups: %w", err)
	}
	return items, nil
}

type reminderRow struct {
	ID       uuid.UUID
	AuthorID uuid.UUID
	Goal     string
	Waiting  int
}

// markReminded skips requests sent inside the last `before`: their own push has just arrived. A full meetup is left
// for a later run, as its author can accept nobody until a place frees up.
func (r *meetupRepository) markReminded(ctx context.Context, before time.Duration) ([]reminderRow, error) {
	query := `
		UPDATE meetups m SET requests_reminded_at = NOW()
		WHERE m.requests_reminded_at IS NULL AND m.canceled_at IS NULL
		  AND m.starts_at > NOW() AND m.starts_at <= NOW() + $1::interval
		  AND (SELECT COUNT(*) FROM meetup_participants p WHERE p.meetup_id = m.id) < m.capacity
		  AND EXISTS (SELECT 1 FROM meetup_requests q
			WHERE q.meetup_id = m.id AND q.refused_at IS NULL AND q.created_at < m.starts_at - $1::interval
			AND ` + auth.NotHidden("m.author_id", "q.user_id") + `)
		RETURNING m.id, m.author_id, m.goal, (` + waitingRequests() + `)`
	rows, err := r.db.Conn(ctx).Query(ctx, query, before)
	if err != nil {
		return nil, fmt.Errorf("mark reminded: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[reminderRow])
	if err != nil {
		return nil, fmt.Errorf("mark reminded: %w", err)
	}
	return items, nil
}

func (r *meetupRepository) delete(ctx context.Context, id uuid.UUID) error {
	const query = `DELETE FROM meetups WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("delete meetup: %w", err)
	}
	return nil
}
