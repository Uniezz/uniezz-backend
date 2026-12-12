package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type usosLinkRepository struct {
	db database.DB
}

func newUsosLinkRepository(db database.DB) *usosLinkRepository {
	return &usosLinkRepository{db: db}
}

func (r *usosLinkRepository) create(ctx context.Context, codeHash []byte, userID uuid.UUID, id Identity, ttl time.Duration) error {
	const query = `INSERT INTO usos_links (code_hash, user_id, identity, expires_at) VALUES ($1, $2, $3, NOW() + $4::interval)`
	identity, err := json.Marshal(id)
	if err != nil {
		return fmt.Errorf("encode usos link: %w", err)
	}
	if _, err := r.db.Conn(ctx).Exec(ctx, query, codeHash, userID, identity, ttl); err != nil {
		return fmt.Errorf("create usos link: %w", err)
	}
	return nil
}

// consume takes the link only for the student who started it, so a link finished in someone else's browser is useless.
func (r *usosLinkRepository) consume(ctx context.Context, codeHash []byte, userID uuid.UUID) (Identity, error) {
	const query = `
		DELETE FROM usos_links
		WHERE code_hash = $1 AND user_id = $2 AND expires_at > NOW()
		RETURNING identity`
	var raw []byte
	err := r.db.Conn(ctx).QueryRow(ctx, query, codeHash, userID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, ErrWrongVerificationCode
	}
	if err != nil {
		return Identity{}, fmt.Errorf("consume usos link: %w", err)
	}
	var id Identity
	if err := json.Unmarshal(raw, &id); err != nil {
		return Identity{}, fmt.Errorf("decode usos link: %w", err)
	}
	return id, nil
}

func (r *usosLinkRepository) deleteExpired(ctx context.Context) error {
	const query = `DELETE FROM usos_links WHERE expires_at <= NOW()`
	if _, err := r.db.Conn(ctx).Exec(ctx, query); err != nil {
		return fmt.Errorf("delete expired usos links: %w", err)
	}
	return nil
}
