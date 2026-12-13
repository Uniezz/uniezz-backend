package housing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type dormRow struct {
	ID                uuid.UUID
	Name              string
	Address           *string
	Latitude          *float64
	Longitude         *float64
	Description       *string
	PriceMin          *int
	PriceMax          *int
	PricesCheckedOn   *time.Time
	UniversityIDs     []string
	GoogleMapsURL     *string
	GoogleRating      *float64
	GoogleReviewCount *int
	RatingCount       int
	RatingSum         int
	MyRating          *int
	CoverKind         *string
	CoverObjectKey    *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type dormFields struct {
	Name            string
	Address         *string
	Latitude        *float64
	Longitude       *float64
	Description     *string
	PriceMin        *int
	PriceMax        *int
	PricesCheckedOn *time.Time
	UniversityIDs   []string
	GoogleMapsURL   *string
}

type googleFields struct {
	PlaceID     string
	Address     *string
	Latitude    *float64
	Longitude   *float64
	Rating      *float64
	ReviewCount int
}

type dormFilter struct {
	ViewerID     *uuid.UUID
	UniversityID string
	After        *nameCursor
	Limit        int
}

type nameCursor struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

func decodeNameCursor(cursor string) (*nameCursor, error) {
	if cursor == "" {
		return nil, nil
	}
	var after nameCursor
	if err := httpapi.DecodeCursor(cursor, &after); err != nil {
		return nil, err
	}
	return &after, nil
}

type dormRepository struct {
	db database.DB
}

func newDormRepository(db database.DB) *dormRepository {
	return &dormRepository{db: db}
}

const dormColumns = `d.id, d.name, d.address, d.latitude, d.longitude, d.description,
	d.price_min_pln, d.price_max_pln, d.prices_checked_on,
	ARRAY(
		SELECT du.university_id::text FROM dorm_universities du
		JOIN supported_universities su ON su.id = du.university_id
		WHERE du.dorm_id = d.id ORDER BY du.university_id
	),
	d.google_maps_url, d.google_rating::float8, d.google_review_count,
	d.rating_count, d.rating_sum, d.created_at, d.updated_at`

func dormFrom(approved string) string {
	return `dorms d LEFT JOIN LATERAL (
		SELECT m.kind, m.object_key FROM dorm_photos p
		JOIN ready_media m ON m.id = p.media_id
		WHERE p.dorm_id = d.id AND p.status = ` + approved + `
		ORDER BY p.id IS NOT DISTINCT FROM d.cover_photo_id DESC, p.created_at DESC, p.id DESC LIMIT 1
	) cover ON TRUE`
}

func myRatingOf(viewer string) string {
	return `(SELECT rating::int FROM dorm_reviews WHERE dorm_id = d.id AND author_id = ` + viewer + `)`
}

func scanDorm(row pgx.Row) (*dormRow, error) {
	var d dormRow
	err := row.Scan(&d.ID, &d.Name, &d.Address, &d.Latitude, &d.Longitude, &d.Description,
		&d.PriceMin, &d.PriceMax, &d.PricesCheckedOn, &d.UniversityIDs,
		&d.GoogleMapsURL, &d.GoogleRating, &d.GoogleReviewCount,
		&d.RatingCount, &d.RatingSum, &d.CreatedAt, &d.UpdatedAt, &d.MyRating, &d.CoverKind, &d.CoverObjectKey)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *dormRepository) list(ctx context.Context, f dormFilter) ([]dormRow, error) {
	var args database.Args
	arg := args.Add

	var where []string
	if f.UniversityID != "" {
		where = append(where, "EXISTS (SELECT 1 FROM dorm_universities du WHERE du.dorm_id = d.id AND du.university_id = "+arg(f.UniversityID)+")")
	}
	if f.After != nil {
		where = append(where, "(d.name, d.id) > ("+arg(f.After.Name)+", "+arg(f.After.ID)+")")
	}
	query := `SELECT ` + dormColumns + `, ` + myRatingOf(arg(f.ViewerID)) + `, cover.kind, cover.object_key FROM ` + dormFrom(arg(PhotoStatusApproved))
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` ORDER BY d.name, d.id LIMIT ` + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list dorms: %w", err)
	}
	defer rows.Close()

	var dorms []dormRow
	for rows.Next() {
		dorm, err := scanDorm(rows)
		if err != nil {
			return nil, fmt.Errorf("scan dorm: %w", err)
		}
		dorms = append(dorms, *dorm)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list dorms: %w", err)
	}
	return dorms, nil
}

func (r *dormRepository) get(ctx context.Context, viewerID *uuid.UUID, id uuid.UUID) (*dormRow, error) {
	var args database.Args
	arg := args.Add
	query := `SELECT ` + dormColumns + `, ` + myRatingOf(arg(viewerID)) + `, cover.kind, cover.object_key FROM ` +
		dormFrom(arg(PhotoStatusApproved)) + ` WHERE d.id = ` + arg(id)
	row, err := scanDorm(r.db.Conn(ctx).QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get dorm: %w", err)
	}
	return row, nil
}

func (r *dormRepository) create(ctx context.Context, f dormFields) (uuid.UUID, error) {
	const query = `
		INSERT INTO dorms (name, address, latitude, longitude, description,
			price_min_pln, price_max_pln, prices_checked_on, google_maps_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, f.Name, f.Address, f.Latitude, f.Longitude, f.Description,
		f.PriceMin, f.PriceMax, f.PricesCheckedOn, f.GoogleMapsURL).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("create dorm: %w", err)
	}
	return id, nil
}

// replace returns whether the Google Maps link changed, so the caller knows
// the Google data must be imported again.
func (r *dormRepository) replace(ctx context.Context, id uuid.UUID, f dormFields) (bool, error) {
	const query = `
		UPDATE dorms d SET
			name = $2, address = $3, latitude = $4, longitude = $5, description = $6,
			price_min_pln = $7, price_max_pln = $8, prices_checked_on = $9,
			google_maps_url = $10,
			google_place_id = CASE WHEN old.google_maps_url IS DISTINCT FROM $10 THEN NULL ELSE d.google_place_id END,
			google_rating = CASE WHEN old.google_maps_url IS DISTINCT FROM $10 THEN NULL ELSE d.google_rating END,
			google_review_count = CASE WHEN old.google_maps_url IS DISTINCT FROM $10 THEN NULL ELSE d.google_review_count END,
			google_imported_at = CASE WHEN old.google_maps_url IS DISTINCT FROM $10 THEN NULL ELSE d.google_imported_at END
		FROM (SELECT id, google_maps_url FROM dorms WHERE id = $1 FOR NO KEY UPDATE) old
		WHERE d.id = old.id
		RETURNING old.google_maps_url IS DISTINCT FROM $10`
	var changed bool
	err := r.db.Conn(ctx).QueryRow(ctx, query, id, f.Name, f.Address, f.Latitude, f.Longitude, f.Description,
		f.PriceMin, f.PriceMax, f.PricesCheckedOn, f.GoogleMapsURL).Scan(&changed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("replace dorm: %w", err)
	}
	return changed, nil
}

// fillFromGoogle sets only the details a moderator left empty, and refreshes
// the Google rating. It changes nothing when the dorm got another link since
// the import started.
func (r *dormRepository) fillFromGoogle(ctx context.Context, id uuid.UUID, mapsURL string, f googleFields) (bool, error) {
	const query = `
		UPDATE dorms SET
			address = COALESCE(address, $3),
			latitude = CASE WHEN latitude IS NULL THEN $4 ELSE latitude END,
			longitude = CASE WHEN latitude IS NULL THEN $5 ELSE longitude END,
			google_place_id = $6,
			google_rating = $7,
			google_review_count = $8,
			google_imported_at = NOW()
		WHERE id = $1 AND google_maps_url = $2`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, id, mapsURL, f.Address, f.Latitude, f.Longitude, f.PlaceID, f.Rating, f.ReviewCount)
	if err != nil {
		return false, fmt.Errorf("fill dorm from google: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *dormRepository) lock(ctx context.Context, id uuid.UUID) error {
	const query = `SELECT id FROM dorms WHERE id = $1 FOR NO KEY UPDATE`
	var found uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock dorm: %w", err)
	}
	return nil
}

func (r *dormRepository) addToRating(ctx context.Context, id uuid.UUID, count, sum int) error {
	const query = `UPDATE dorms SET rating_count = rating_count + $2, rating_sum = rating_sum + $3 WHERE id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id, count, sum); err != nil {
		return fmt.Errorf("update dorm rating: %w", err)
	}
	return nil
}

func (r *dormRepository) replaceUniversities(ctx context.Context, id uuid.UUID, universityIDs []string) error {
	const remove = `DELETE FROM dorm_universities WHERE dorm_id = $1 AND NOT (university_id = ANY($2))`
	if _, err := r.db.Conn(ctx).Exec(ctx, remove, id, universityIDs); err != nil {
		return fmt.Errorf("replace dorm universities: %w", err)
	}
	const add = `
		INSERT INTO dorm_universities (dorm_id, university_id)
		SELECT $1, unnest($2::text[])
		ON CONFLICT DO NOTHING`
	if _, err := r.db.Conn(ctx).Exec(ctx, add, id, universityIDs); err != nil {
		return fmt.Errorf("replace dorm universities: %w", err)
	}
	return nil
}

func (r *dormRepository) countSupportedUniversities(ctx context.Context, ids []string) (int, error) {
	const query = `SELECT COUNT(*) FROM supported_universities WHERE id = ANY($1)`
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, ids).Scan(&n); err != nil {
		return 0, fmt.Errorf("count universities: %w", err)
	}
	return n, nil
}
