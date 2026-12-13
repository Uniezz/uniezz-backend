package housing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const dormPhotoDormForeignKey = "dorm_photos_dorm_id_fkey"

type photoRow struct {
	ID        uuid.UUID
	DormID    uuid.UUID
	MediaID   uuid.UUID
	Source    PhotoSource
	Status    PhotoStatus
	CreatedAt time.Time
	MediaKind media.Kind
	ObjectKey string
	IsCover   bool
}

type photoFields struct {
	DormID     uuid.UUID
	MediaID    uuid.UUID
	UploadedBy uuid.UUID
	Source     PhotoSource
	Status     PhotoStatus
	SourceURL  *string
}

type photoFilter struct {
	DormID *uuid.UUID
	Status PhotoStatus
	After  *photoCursor
	Limit  int
}

// photoCursor marks when the last photo was the dorm's chosen cover, which comes first whatever its date.
type photoCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
	Cover     bool      `json:"v,omitempty"`
}

func decodePhotoCursor(cursor string) (*photoCursor, error) {
	if cursor == "" {
		return nil, nil
	}
	var after photoCursor
	if err := httpapi.DecodeCursor(cursor, &after); err != nil {
		return nil, err
	}
	return &after, nil
}

type photoRepository struct {
	db database.DB
}

func newPhotoRepository(db database.DB) *photoRepository {
	return &photoRepository{db: db}
}

const (
	photoColumns = `p.id, p.dorm_id, p.media_id, p.source, p.status, p.created_at, m.kind, m.object_key, p.id IS NOT DISTINCT FROM d.cover_photo_id`
	photoFrom    = `dorm_photos p JOIN ready_media m ON m.id = p.media_id JOIN dorms d ON d.id = p.dorm_id`
)

func scanPhoto(row pgx.Row) (*photoRow, error) {
	var p photoRow
	if err := row.Scan(&p.ID, &p.DormID, &p.MediaID, &p.Source, &p.Status, &p.CreatedAt, &p.MediaKind, &p.ObjectKey, &p.IsCover); err != nil {
		return nil, err
	}
	return &p, nil
}

// create returns false when the dorm already has a photo imported from the
// same source URL.
func (r *photoRepository) create(ctx context.Context, f photoFields) (uuid.UUID, bool, error) {
	const query = `
		INSERT INTO dorm_photos (dorm_id, media_id, uploaded_by, source, status, source_url)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (dorm_id, source_url) DO NOTHING
		RETURNING id`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, f.DormID, f.MediaID, f.UploadedBy, f.Source, f.Status, f.SourceURL).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == dormPhotoDormForeignKey {
		return uuid.Nil, false, ErrNotFound
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("create dorm photo: %w", err)
	}
	return id, true, nil
}

func (r *photoRepository) get(ctx context.Context, id uuid.UUID) (*photoRow, error) {
	const query = `SELECT ` + photoColumns + ` FROM ` + photoFrom + ` WHERE p.id = $1`
	row, err := scanPhoto(r.db.Conn(ctx).QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get dorm photo: %w", err)
	}
	return row, nil
}

func (r *photoRepository) list(ctx context.Context, f photoFilter) ([]photoRow, error) {
	var args database.Args
	arg := args.Add

	where := []string{"p.status = " + arg(f.Status)}
	if f.DormID != nil {
		where = append(where, "p.dorm_id = "+arg(*f.DormID))
	}
	if f.After != nil {
		where = append(where, "p.id IS DISTINCT FROM d.cover_photo_id")
		if !f.After.Cover {
			where = append(where, "(p.created_at, p.id) < ("+arg(f.After.CreatedAt)+", "+arg(f.After.ID)+")")
		}
	}
	query := `SELECT ` + photoColumns + ` FROM ` + photoFrom + `
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY p.id IS NOT DISTINCT FROM d.cover_photo_id DESC, p.created_at DESC, p.id DESC LIMIT ` + arg(f.Limit)

	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list dorm photos: %w", err)
	}
	defer rows.Close()

	var photos []photoRow
	for rows.Next() {
		photo, err := scanPhoto(rows)
		if err != nil {
			return nil, fmt.Errorf("scan dorm photo: %w", err)
		}
		photos = append(photos, *photo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list dorm photos: %w", err)
	}
	return photos, nil
}

func (r *photoRepository) setStatus(ctx context.Context, id uuid.UUID, status PhotoStatus) error {
	const query = `UPDATE dorm_photos SET status = $2 WHERE id = $1 AND status IS DISTINCT FROM $2`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, id, status)
	if err != nil {
		return fmt.Errorf("set dorm photo status: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	const exists = `SELECT EXISTS (SELECT 1 FROM dorm_photos WHERE id = $1)`
	var found bool
	if err := r.db.Conn(ctx).QueryRow(ctx, exists, id).Scan(&found); err != nil {
		return fmt.Errorf("set dorm photo status: %w", err)
	}
	if !found {
		return ErrNotFound
	}
	return nil
}

func (r *photoRepository) setCover(ctx context.Context, id uuid.UUID) error {
	const query = `
		UPDATE dorms d SET cover_photo_id = p.id
		FROM dorm_photos p
		WHERE p.id = $1 AND p.dorm_id = d.id AND p.status = $2`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, id, PhotoStatusApproved)
	if err != nil {
		return fmt.Errorf("set dorm cover: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *photoRepository) unsetCover(ctx context.Context, id uuid.UUID) error {
	const query = `UPDATE dorms SET cover_photo_id = NULL WHERE cover_photo_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("unset dorm cover: %w", err)
	}
	return nil
}

func (r *photoRepository) delete(ctx context.Context, id uuid.UUID) (uuid.UUID, bool, error) {
	const query = `DELETE FROM dorm_photos WHERE id = $1 RETURNING media_id`
	var mediaID uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&mediaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("delete dorm photo: %w", err)
	}
	return mediaID, true, nil
}

func (r *photoRepository) countByStatus(ctx context.Context, status PhotoStatus) (int, error) {
	const query = `SELECT COUNT(*) FROM dorm_photos WHERE status = $1`
	var n int
	if err := r.db.Conn(ctx).QueryRow(ctx, query, status).Scan(&n); err != nil {
		return 0, fmt.Errorf("count dorm photos: %w", err)
	}
	return n, nil
}

func (r *photoRepository) sourceURLs(ctx context.Context, dormID uuid.UUID) ([]string, error) {
	const query = `SELECT source_url FROM dorm_photos WHERE dorm_id = $1 AND source_url IS NOT NULL`
	rows, err := r.db.Conn(ctx).Query(ctx, query, dormID)
	if err != nil {
		return nil, fmt.Errorf("list dorm photo sources: %w", err)
	}
	urls, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list dorm photo sources: %w", err)
	}
	return urls, nil
}

func (r *photoRepository) idsByUploader(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	const query = `SELECT id FROM dorm_photos WHERE uploaded_by = $1`
	rows, err := r.db.Conn(ctx).Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list dorm photos by uploader: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list dorm photos by uploader: %w", err)
	}
	return ids, nil
}
