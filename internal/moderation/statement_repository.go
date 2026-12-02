package moderation

import (
	"context"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type statementRepository struct {
	db database.DB
}

func newStatementRepository(db database.DB) *statementRepository {
	return &statementRepository{db: db}
}

func (r *statementRepository) email(ctx context.Context, userID uuid.UUID) (*string, error) {
	const query = `SELECT email FROM user_emails WHERE id = $1`
	var email *string
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user email: %w", err)
	}
	return email, nil
}
