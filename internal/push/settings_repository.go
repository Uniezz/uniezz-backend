package push

import (
	"context"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type settingsRow struct {
	Enabled  bool
	Messages bool
	Matches  bool
	Social   bool
	Rewards  bool
}

type settingsFields struct {
	Enabled  *bool
	Messages *bool
	Matches  *bool
	Social   *bool
	Rewards  *bool
}

type settingsRepository struct {
	db database.DB
}

func newSettingsRepository(db database.DB) *settingsRepository {
	return &settingsRepository{db: db}
}

func (r *settingsRepository) get(ctx context.Context, userID uuid.UUID) (*settingsRow, error) {
	const query = `
		SELECT COALESCE(p.enabled, TRUE), COALESCE(p.messages, TRUE), COALESCE(p.matches, TRUE), COALESCE(p.social, TRUE), COALESCE(p.rewards, TRUE)
		FROM (SELECT 1) one
		LEFT JOIN push_settings p ON p.user_id = $1`
	var s settingsRow
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&s.Enabled, &s.Messages, &s.Matches, &s.Social, &s.Rewards); err != nil {
		return nil, fmt.Errorf("get push settings: %w", err)
	}
	return &s, nil
}

func (r *settingsRepository) update(ctx context.Context, userID uuid.UUID, f settingsFields) (*settingsRow, error) {
	const query = `
		INSERT INTO push_settings (user_id, enabled, messages, matches, social, rewards)
		VALUES ($1, COALESCE($2, TRUE), COALESCE($3, TRUE), COALESCE($4, TRUE), COALESCE($5, TRUE), COALESCE($6, TRUE))
		ON CONFLICT (user_id) DO UPDATE SET
			enabled = COALESCE($2, push_settings.enabled),
			messages = COALESCE($3, push_settings.messages),
			matches = COALESCE($4, push_settings.matches),
			social = COALESCE($5, push_settings.social),
			rewards = COALESCE($6, push_settings.rewards)
		RETURNING enabled, messages, matches, social, rewards`
	var s settingsRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID, f.Enabled, f.Messages, f.Matches, f.Social, f.Rewards).
		Scan(&s.Enabled, &s.Messages, &s.Matches, &s.Social, &s.Rewards)
	if err != nil {
		return nil, fmt.Errorf("update push settings: %w", err)
	}
	return &s, nil
}
