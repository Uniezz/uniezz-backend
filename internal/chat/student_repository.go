package chat

import (
	"context"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type studentRow struct {
	ID           uuid.UUID
	FirstName    *string
	LastName     *string
	Username     *string
	UniversityID string
	Avatar       *media.Ref
	Roles        []auth.Role
}

type profileCardRow struct {
	ID        uuid.UUID
	FirstName *string
	LastName  *string
	Username  *string
	Programme string
	Avatar    *media.Ref
}

type studentRepository struct {
	db database.DB
}

func newStudentRepository(db database.DB) *studentRepository {
	return &studentRepository{db: db}
}

func (r *studentRepository) getMany(ctx context.Context, ids []uuid.UUID) ([]studentRow, error) {
	const query = `
		SELECT u.id, u.first_name, u.last_name, u.username, u.university_id, a.kind, a.object_key,
			ARRAY(SELECT s.role FROM staff_roles s WHERE s.user_id = u.id ORDER BY s.role)
		FROM public_profiles u
		LEFT JOIN ready_media a ON a.id = u.avatar_media_id
		WHERE u.id = ANY($1)`
	rows, err := r.db.Conn(ctx).Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("list students: %w", err)
	}
	defer rows.Close()

	var students []studentRow
	for rows.Next() {
		var s studentRow
		var kind, key *string
		if err := rows.Scan(&s.ID, &s.FirstName, &s.LastName, &s.Username, &s.UniversityID, &kind, &key, &s.Roles); err != nil {
			return nil, fmt.Errorf("scan student: %w", err)
		}
		s.Avatar = media.RefOf(kind, key)
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list students: %w", err)
	}
	return students, nil
}

func (r *studentRepository) listBlocked(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	const query = `SELECT other_id FROM blocked_pairs WHERE user_id = $1 AND other_id = ANY($2)`
	blocked, err := scanUUIDs(ctx, r.db, "list blocked students", query, viewerID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]bool, len(blocked))
	for _, id := range blocked {
		out[id] = true
	}
	return out, nil
}

func (r *studentRepository) cards(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) ([]profileCardRow, error) {
	const query = `
		SELECT p.id, p.first_name, p.last_name, p.username, COALESCE(p.programme_name, ''), a.kind, a.object_key
		FROM profile_cards p
		LEFT JOIN ready_media a ON a.id = p.avatar_media_id
		WHERE p.id = ANY($2)
		  AND NOT EXISTS (SELECT 1 FROM blocked_pairs b WHERE b.user_id = $1 AND b.other_id = p.id)`
	rows, err := r.db.Conn(ctx).Query(ctx, query, viewerID, ids)
	if err != nil {
		return nil, fmt.Errorf("list profile cards: %w", err)
	}
	defer rows.Close()

	var cards []profileCardRow
	for rows.Next() {
		var c profileCardRow
		var kind, key *string
		if err := rows.Scan(&c.ID, &c.FirstName, &c.LastName, &c.Username, &c.Programme, &kind, &key); err != nil {
			return nil, fmt.Errorf("scan profile card: %w", err)
		}
		c.Avatar = media.RefOf(kind, key)
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list profile cards: %w", err)
	}
	return cards, nil
}
