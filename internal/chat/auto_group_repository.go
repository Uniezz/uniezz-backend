package chat

import (
	"context"
	"errors"
	"fmt"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type autoGroupRepository struct {
	db database.DB
}

func newAutoGroupRepository(db database.DB) *autoGroupRepository {
	return &autoGroupRepository{db: db}
}

type affiliationRow struct {
	UniversityID   string
	UniversityName string
	City           string
}

type autoProgrammeRow struct {
	ID           uuid.UUID
	Name         string
	Level        string
	UniversityID string
}

func (r *autoGroupRepository) affiliation(ctx context.Context, userID uuid.UUID) (*affiliationRow, error) {
	const query = `
		SELECT u.id, u.name, u.city
		FROM student_affiliations a
		JOIN supported_universities u ON u.id = a.university_id
		WHERE a.user_id = $1`
	var a affiliationRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, userID).Scan(&a.UniversityID, &a.UniversityName, &a.City)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get affiliation: %w", err)
	}
	return &a, nil
}

func (r *autoGroupRepository) programmes(ctx context.Context, userID uuid.UUID, only *uuid.UUID) ([]autoProgrammeRow, error) {
	const query = `
		SELECT DISTINCT p.id, p.name, p.level, p.university_id
		FROM student_catalogue_programmes s
		JOIN supported_programmes p ON p.id = s.programme_id
		WHERE s.user_id = $1 AND p.active AND ($2::uuid IS NULL OR p.id = $2)
		ORDER BY p.id`
	rows, err := r.db.Conn(ctx).Query(ctx, query, userID, only)
	if err != nil {
		return nil, fmt.Errorf("list programmes: %w", err)
	}
	defer rows.Close()

	var items []autoProgrammeRow
	for rows.Next() {
		var p autoProgrammeRow
		if err := rows.Scan(&p.ID, &p.Name, &p.Level, &p.UniversityID); err != nil {
			return nil, fmt.Errorf("list programmes: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list programmes: %w", err)
	}
	return items, nil
}

func (r *autoGroupRepository) find(ctx context.Context, scope autoScope, key string) (uuid.UUID, error) {
	const query = `SELECT conversation_id FROM chat_auto_groups WHERE scope = $1 AND key = $2`
	var id uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, scope, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find auto group: %w", err)
	}
	return id, nil
}

func (r *autoGroupRepository) create(ctx context.Context, conversationID uuid.UUID, scope autoScope, key string) (bool, error) {
	const query = `
		INSERT INTO chat_auto_groups (conversation_id, scope, key) VALUES ($1, $2, $3)
		ON CONFLICT (scope, key) DO NOTHING`
	result, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, scope, key)
	if err != nil {
		return false, fmt.Errorf("create auto group: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *autoGroupRepository) join(ctx context.Context, conversationID, userID uuid.UUID, muted bool) (bool, error) {
	const query = `
		INSERT INTO chat_members (conversation_id, user_id, role, last_read_seq, muted)
		SELECT c.id, $2, $3, c.last_seq, $4
		FROM chat_conversations c
		WHERE c.id = $1
		  AND NOT EXISTS (SELECT 1 FROM chat_auto_group_exits e WHERE e.conversation_id = $1 AND e.user_id = $2)
		ON CONFLICT (conversation_id, user_id) DO NOTHING`
	result, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID, RoleMember, muted)
	if err != nil {
		return false, fmt.Errorf("join auto group: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *autoGroupRepository) clearExit(ctx context.Context, conversationID, userID uuid.UUID) error {
	const query = `DELETE FROM chat_auto_group_exits WHERE conversation_id = $1 AND user_id = $2`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID); err != nil {
		return fmt.Errorf("clear auto group exit: %w", err)
	}
	return nil
}

func (r *autoGroupRepository) scope(ctx context.Context, conversationID uuid.UUID) (*autoScope, error) {
	const query = `SELECT scope FROM chat_auto_groups WHERE conversation_id = $1`
	var s autoScope
	err := r.db.Conn(ctx).QueryRow(ctx, query, conversationID).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get auto group scope: %w", err)
	}
	return &s, nil
}

func (r *autoGroupRepository) recordExit(ctx context.Context, conversationID, userID uuid.UUID) error {
	const query = `
		INSERT INTO chat_auto_group_exits (conversation_id, user_id) VALUES ($1, $2)
		ON CONFLICT (conversation_id, user_id) DO NOTHING`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, conversationID, userID); err != nil {
		return fmt.Errorf("record auto group exit: %w", err)
	}
	return nil
}
