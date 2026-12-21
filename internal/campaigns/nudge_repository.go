package campaigns

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type nudgeRepository struct {
	db database.DB
}

func newNudgeRepository(db database.DB) *nudgeRepository {
	return &nudgeRepository{db: db}
}

func (r *nudgeRepository) take(ctx context.Context, after, until time.Duration) ([]uuid.UUID, error) {
	const query = `
		INSERT INTO onboarding_nudges (user_id)
		SELECT o.user_id FROM student_onboarding o
		WHERE o.onboarded_at <= NOW() - $1::interval AND o.onboarded_at > NOW() - $2::interval AND NOT o.active
		  AND NOT EXISTS (SELECT 1 FROM banned_users b WHERE b.id = o.user_id)
		  AND NOT EXISTS (SELECT 1 FROM chat_activity a WHERE a.user_id = o.user_id)
		  AND NOT EXISTS (SELECT 1 FROM connection_activity a WHERE a.user_id = o.user_id)
		  AND NOT EXISTS (SELECT 1 FROM feed_activity a WHERE a.user_id = o.user_id)
		  AND NOT EXISTS (SELECT 1 FROM study_activity a WHERE a.user_id = o.user_id)
		ON CONFLICT DO NOTHING
		RETURNING user_id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, after, until)
	if err != nil {
		return nil, fmt.Errorf("take students to nudge: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("take students to nudge: %w", err)
	}
	return ids, nil
}
