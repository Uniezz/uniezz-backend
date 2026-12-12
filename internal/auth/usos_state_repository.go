package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/usos"
	"github.com/jackc/pgx/v5"
)

type usosStateRepository struct {
	db database.DB
}

func newUsosStateRepository(db database.DB) *usosStateRepository {
	return &usosStateRepository{db: db}
}

func (r *usosStateRepository) save(ctx context.Context, s usosState) error {
	const query = `
		INSERT INTO oauth_states (request_token, request_secret, university_id, platform, referral_code, link_user_id)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6);
	`

	_, err := r.db.Conn(ctx).Exec(ctx, query, s.RequestToken.Token, s.RequestToken.Secret, s.UniversityID, s.Platform, s.ReferralCode, s.LinkUserID)
	if err != nil {
		return fmt.Errorf("failed to save usos state: %w", err)
	}
	return nil
}

func (r *usosStateRepository) take(ctx context.Context, requestToken string) (usosState, error) {
	const query = `
		DELETE FROM oauth_states
		WHERE request_token = $1
		RETURNING request_secret, university_id, platform, COALESCE(referral_code, ''), link_user_id, expires_at > NOW();
	`

	s := usosState{RequestToken: usos.RequestToken{Token: requestToken}}
	var active bool
	err := r.db.Conn(ctx).QueryRow(ctx, query, requestToken).Scan(
		&s.RequestToken.Secret,
		&s.UniversityID,
		&s.Platform,
		&s.ReferralCode,
		&s.LinkUserID,
		&active,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return usosState{}, ErrStateNotFound
		}
		return usosState{}, fmt.Errorf("failed to take usos state: %w", err)
	}
	if !active {
		return usosState{}, fmt.Errorf("%w: expired", ErrStateNotFound)
	}

	return s, nil
}
