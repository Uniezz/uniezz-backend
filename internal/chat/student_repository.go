package chat

import (
	"context"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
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
	RoleName     *string
	Style        rewards.StudentStyle
}

type profileCardRow struct {
	ID           uuid.UUID
	FirstName    *string
	LastName     *string
	Username     *string
	UniversityID string
	Programme    string
	Avatar       *media.Ref
	Style        rewards.StudentStyle
}

type studentRepository struct {
	db database.DB
}

func newStudentRepository(db database.DB) *studentRepository {
	return &studentRepository{db: db}
}

func (r *studentRepository) getMany(ctx context.Context, ids []uuid.UUID) ([]studentRow, error) {
	const query = `
		SELECT u.id, u.first_name, u.last_name, u.username, u.university_id, a.kind, a.object_key, u.roles, u.role_name,
			st.name_hue, st.badge, st.frame, st.message_hue
		FROM public_profiles u
		LEFT JOIN ready_media a ON a.id = u.avatar_media_id
		LEFT JOIN student_styles st ON st.user_id = u.id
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
		if err := rows.Scan(&s.ID, &s.FirstName, &s.LastName, &s.Username, &s.UniversityID, &kind, &key, &s.Roles, &s.RoleName,
			&s.Style.NameHue, &s.Style.Badge, &s.Style.Frame, &s.Style.MessageHue); err != nil {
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

func (r *studentRepository) listHidden(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	query := `SELECT s.id FROM unnest($2::uuid[]) s(id) WHERE NOT ` + auth.NotHidden("$1", "s.id")
	hidden, err := scanUUIDs(ctx, r.db, "list hidden students", query, viewerID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]bool, len(hidden))
	for _, id := range hidden {
		out[id] = true
	}
	return out, nil
}

func (r *studentRepository) cards(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) ([]profileCardRow, error) {
	query := `
		SELECT p.id, p.first_name, p.last_name, p.username, p.university_id, COALESCE(p.programme_name, ''), a.kind, a.object_key,
			st.name_hue, st.badge, st.frame, st.message_hue
		FROM profile_cards p
		LEFT JOIN ready_media a ON a.id = p.avatar_media_id
		LEFT JOIN student_styles st ON st.user_id = p.id
		WHERE p.id = ANY($2)
		  AND ` + auth.NotHidden("$1", "p.id")
	rows, err := r.db.Conn(ctx).Query(ctx, query, viewerID, ids)
	if err != nil {
		return nil, fmt.Errorf("list profile cards: %w", err)
	}
	defer rows.Close()

	var cards []profileCardRow
	for rows.Next() {
		var c profileCardRow
		var kind, key *string
		if err := rows.Scan(&c.ID, &c.FirstName, &c.LastName, &c.Username, &c.UniversityID, &c.Programme, &kind, &key,
			&c.Style.NameHue, &c.Style.Badge, &c.Style.Frame, &c.Style.MessageHue); err != nil {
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
