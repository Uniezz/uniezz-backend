package rewards

import (
	"context"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type styleRepository struct {
	db database.DB
}

func newStyleRepository(db database.DB) *styleRepository {
	return &styleRepository{db: db}
}

func (r *styleRepository) setHue(ctx context.Context, userID uuid.UUID, c styleColor, hue int) (bool, error) {
	query := `
		INSERT INTO worn_styles AS w (user_id, ` + c.column + `) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET ` + c.column + ` = EXCLUDED.` + c.column + `
		WHERE w.` + c.column + ` IS DISTINCT FROM EXCLUDED.` + c.column
	result, err := r.db.Conn(ctx).Exec(ctx, query, userID, hue)
	if err != nil {
		return false, fmt.Errorf("set style hue: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *styleRepository) clearHue(ctx context.Context, userID uuid.UUID, c styleColor) error {
	query := `UPDATE worn_styles SET ` + c.column + ` = NULL WHERE user_id = $1`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("clear style hue: %w", err)
	}
	return nil
}

func (r *styleRepository) wear(ctx context.Context, userID, itemID uuid.UUID) error {
	const query = `
		INSERT INTO worn_styles AS w (user_id, badge, frame)
		SELECT o.user_id, CASE WHEN i.kind = $3 THEN i.value END, CASE WHEN i.kind = $4 THEN i.value END
		FROM owned_items o
		JOIN shop_items i ON i.id = o.item_id
		WHERE o.user_id = $1 AND o.item_id = $2 AND i.kind IN ($3, $4)
		ON CONFLICT (user_id) DO UPDATE SET
			badge = COALESCE(EXCLUDED.badge, w.badge),
			frame = COALESCE(EXCLUDED.frame, w.frame)`
	result, err := r.db.Conn(ctx).Exec(ctx, query, userID, itemID, ItemBadge, ItemFrame)
	if err != nil {
		return fmt.Errorf("wear shop item: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *styleRepository) takeOff(ctx context.Context, userID, itemID uuid.UUID) error {
	const query = `
		UPDATE worn_styles w SET
			badge = CASE WHEN i.kind = $3 AND w.badge = i.value THEN NULL ELSE w.badge END,
			frame = CASE WHEN i.kind = $4 AND w.frame = i.value THEN NULL ELSE w.frame END
		FROM shop_items i
		WHERE w.user_id = $1 AND i.id = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID, itemID, ItemBadge, ItemFrame); err != nil {
		return fmt.Errorf("take off shop item: %w", err)
	}
	return nil
}
