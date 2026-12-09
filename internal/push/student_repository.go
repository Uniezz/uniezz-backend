package push

import (
	"context"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type studentRepository struct {
	db database.DB
}

func newStudentRepository(db database.DB) *studentRepository {
	return &studentRepository{db: db}
}

func (r *studentRepository) displayName(ctx context.Context, userID uuid.UUID) (*string, error) {
	const query = `
		SELECT COALESCE(
			NULLIF(BTRIM(COALESCE(first_name, '') || ' ' || COALESCE(last_name, '')), ''),
			'@' || username
		)
		FROM public_profiles WHERE id = $1`
	var name *string
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get student display name: %w", err)
	}
	return name, nil
}
