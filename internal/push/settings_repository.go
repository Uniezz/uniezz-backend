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

	Campaigns bool
	EmailNews bool
}

type settingsFields struct {
	Enabled  *bool
	Messages *bool
	Matches  *bool
	Social   *bool
	Rewards  *bool

	Campaigns *bool
	EmailNews *bool
}

type settingsRepository struct {
	db database.DB
}

func newSettingsRepository(db database.DB) *settingsRepository {
	return &settingsRepository{db: db}
}

func (r *settingsRepository) get(ctx context.Context, userID uuid.UUID) (*settingsRow, error) {
	const query = `
		SELECT COALESCE(p.enabled, TRUE), COALESCE(p.messages, TRUE), COALESCE(p.matches, TRUE), COALESCE(p.social, TRUE), COALESCE(p.rewards, TRUE),
			COALESCE(p.campaigns, TRUE), p.email_news_at IS NOT NULL
		FROM (SELECT 1) one
		LEFT JOIN push_settings p ON p.user_id = $1`
	var s settingsRow
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&s.Enabled, &s.Messages, &s.Matches, &s.Social, &s.Rewards, &s.Campaigns, &s.EmailNews); err != nil {
		return nil, fmt.Errorf("get push settings: %w", err)
	}
	return &s, nil
}

func (r *settingsRepository) update(ctx context.Context, userID uuid.UUID, f settingsFields) (*settingsRow, error) {
	const query = `
		INSERT INTO push_settings (user_id, enabled, messages, matches, social, rewards, campaigns, email_news_at)
		VALUES ($1, COALESCE($2, TRUE), COALESCE($3, TRUE), COALESCE($4, TRUE), COALESCE($5, TRUE), COALESCE($6, TRUE), COALESCE($7, TRUE), CASE WHEN $8 THEN NOW() END)
		ON CONFLICT (user_id) DO UPDATE SET
			enabled = COALESCE($2, push_settings.enabled),
			messages = COALESCE($3, push_settings.messages),
			matches = COALESCE($4, push_settings.matches),
			social = COALESCE($5, push_settings.social),
			rewards = COALESCE($6, push_settings.rewards),
			campaigns = COALESCE($7, push_settings.campaigns),
			email_news_at = CASE WHEN $8::boolean IS NULL THEN push_settings.email_news_at WHEN $8 THEN COALESCE(push_settings.email_news_at, NOW()) END
		RETURNING enabled, messages, matches, social, rewards, campaigns, email_news_at IS NOT NULL`
	var s settingsRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID, f.Enabled, f.Messages, f.Matches, f.Social, f.Rewards, f.Campaigns, f.EmailNews).
		Scan(&s.Enabled, &s.Messages, &s.Matches, &s.Social, &s.Rewards, &s.Campaigns, &s.EmailNews)
	if err != nil {
		return nil, fmt.Errorf("update push settings: %w", err)
	}
	return &s, nil
}
