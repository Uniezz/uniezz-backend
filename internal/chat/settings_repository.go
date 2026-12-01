package chat

import (
	"context"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type settingsRow struct {
	WhoCanMessage   WhoCanMessage
	LastSeenVisible bool
}

type settingsFields struct {
	WhoCanMessage   *WhoCanMessage
	LastSeenVisible *bool
}

type settingsRepository struct {
	db database.DB
}

func newSettingsRepository(db database.DB) *settingsRepository {
	return &settingsRepository{db: db}
}

func (r *settingsRepository) get(ctx context.Context, userID uuid.UUID, fallback WhoCanMessage) (*settingsRow, error) {
	const query = `
		SELECT COALESCE(s.who_can_message, $2), COALESCE(s.last_seen_visible, TRUE)
		FROM (SELECT $1::uuid AS user_id) u
		LEFT JOIN chat_settings s ON s.user_id = u.user_id`
	var row settingsRow
	if err := r.db.Conn(ctx).QueryRow(ctx, query, userID, fallback).Scan(&row.WhoCanMessage, &row.LastSeenVisible); err != nil {
		return nil, fmt.Errorf("get chat settings: %w", err)
	}
	return &row, nil
}

func (r *settingsRepository) update(ctx context.Context, userID uuid.UUID, f settingsFields, fallback WhoCanMessage) error {
	const query = `
		INSERT INTO chat_settings (user_id, who_can_message, last_seen_visible)
		VALUES ($1, COALESCE($2, $4), COALESCE($3, TRUE))
		ON CONFLICT (user_id) DO UPDATE SET
			who_can_message = COALESCE($2, chat_settings.who_can_message),
			last_seen_visible = COALESCE($3, chat_settings.last_seen_visible)`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID, f.WhoCanMessage, f.LastSeenVisible, fallback); err != nil {
		return fmt.Errorf("update chat settings: %w", err)
	}
	return nil
}

func (r *settingsRepository) delete(ctx context.Context, userID uuid.UUID) error {
	const query = `DELETE FROM chat_settings WHERE user_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("delete chat settings: %w", err)
	}
	return nil
}
