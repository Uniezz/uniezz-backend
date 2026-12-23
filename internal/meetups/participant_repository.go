package meetups

import (
	"context"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type participantRepository struct {
	db database.DB
}

func newParticipantRepository(db database.DB) *participantRepository {
	return &participantRepository{db: db}
}

func (r *participantRepository) insert(ctx context.Context, meetupID, userID uuid.UUID) (bool, error) {
	const query = `INSERT INTO meetup_participants (meetup_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	result, err := r.db.Conn(ctx).Exec(ctx, query, meetupID, userID)
	if err != nil {
		return false, fmt.Errorf("insert participant: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *participantRepository) exists(ctx context.Context, meetupID, userID uuid.UUID) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM meetup_participants WHERE meetup_id = $1 AND user_id = $2)`
	var exists bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, meetupID, userID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check participant: %w", err)
	}
	return exists, nil
}

func (r *participantRepository) delete(ctx context.Context, meetupID, userID uuid.UUID) (bool, error) {
	const query = `DELETE FROM meetup_participants WHERE meetup_id = $1 AND user_id = $2`
	result, err := r.db.Conn(ctx).Exec(ctx, query, meetupID, userID)
	if err != nil {
		return false, fmt.Errorf("delete participant: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *participantRepository) list(ctx context.Context, viewerID, meetupID uuid.UUID) ([]uuid.UUID, error) {
	query := `SELECT p.user_id FROM meetup_participants p
		WHERE p.meetup_id = $2 AND ` + auth.NotHidden("$1", "p.user_id") + `
		ORDER BY p.created_at, p.user_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, viewerID, meetupID)
	if err != nil {
		return nil, fmt.Errorf("list participants: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list participants: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list participants: %w", err)
	}
	return ids, nil
}
