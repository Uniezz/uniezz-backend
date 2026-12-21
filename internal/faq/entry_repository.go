package faq

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type entryRow struct {
	ID        uuid.UUID
	Question  string
	Answer    string
	Language  string
	Status    string
	CreatedAt time.Time
	IsMine    bool
}

type entryFields struct {
	AuthorID uuid.UUID
	Language string
	Texts    map[string]EntryText
	Status   string
}

type entryFilter struct {
	Language         string
	ViewerID         *uuid.UUID
	AuthorID         *uuid.UUID
	Status           string
	WithOwnProposals bool
	Words            []string
	After            *pageCursor
	Limit            int
}

type entryRepository struct {
	db database.DB
}

func newEntryRepository(db database.DB) *entryRepository {
	return &entryRepository{db: db}
}

func (r *entryRepository) insert(ctx context.Context, f entryFields) (*entryRow, error) {
	row := entryRow{
		Question: f.Texts[f.Language].Question,
		Answer:   f.Texts[f.Language].Answer,
		Language: f.Language,
		Status:   f.Status,
		// the caller is the author of what they propose or publish
		IsMine: true,
	}
	err := r.db.Conn(ctx).QueryRow(ctx, `
		INSERT INTO faq_entries (author_id, language, texts, status)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`, f.AuthorID, f.Language, f.Texts, f.Status).Scan(&row.ID, &row.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert faq entry: %w", err)
	}
	return &row, nil
}

func (r *entryRepository) userLanguage(ctx context.Context, userID uuid.UUID) (string, error) {
	var lang string
	err := r.db.Conn(ctx).QueryRow(ctx, `SELECT language FROM users WHERE id = $1`, userID).Scan(&lang)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get user language: %w", err)
	}
	return lang, nil
}

func (r *entryRepository) list(ctx context.Context, f entryFilter) ([]entryRow, error) {
	args := database.Args{}
	lang := args.Add(f.Language) + "::text"
	isMine := "FALSE"
	if f.ViewerID != nil {
		isMine = "e.author_id = " + args.Add(*f.ViewerID)
	}
	// l.lang: the requested language when the entry has it, otherwise the author's.
	query := `
		SELECT e.id, e.texts -> l.lang ->> 'question', e.texts -> l.lang ->> 'answer', l.lang, e.status, e.created_at, ` + isMine + `
		FROM faq_entries e
		CROSS JOIN LATERAL (
			SELECT CASE WHEN e.texts ? ` + lang + ` THEN ` + lang + ` ELSE e.language END AS lang
		) l`
	where := []string{"TRUE"}
	if f.AuthorID != nil {
		where = append(where, "e.author_id = "+args.Add(*f.AuthorID))
	}
	switch {
	case f.Status != "" && f.WithOwnProposals && f.ViewerID != nil:
		where = append(where, "(e.status = "+args.Add(f.Status)+
			" OR (e.status = "+args.Add(statusProposed)+" AND "+isMine+"))")
	case f.Status != "":
		where = append(where, "e.status = "+args.Add(f.Status))
	}
	for _, word := range f.Words {
		where = append(where, "public.search_text((e.texts -> l.lang ->> 'question') || ' ' || (e.texts -> l.lang ->> 'answer')) LIKE "+
			database.SearchPattern(args.Add(word)))
	}
	if f.After != nil {
		where = append(where, "(e.created_at, e.id) < ("+args.Add(f.After.CreatedAt)+", "+args.Add(f.After.ID)+")")
	}
	query += ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY e.created_at DESC, e.id DESC LIMIT ` + args.Add(f.Limit)
	rows, err := r.db.Conn(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list faq entries: %w", err)
	}
	defer rows.Close()
	var entries []entryRow
	for rows.Next() {
		var entry entryRow
		if err := rows.Scan(&entry.ID, &entry.Question, &entry.Answer, &entry.Language, &entry.Status, &entry.CreatedAt, &entry.IsMine); err != nil {
			return nil, fmt.Errorf("scan faq entry: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list faq entries: %w", err)
	}
	return entries, nil
}

// publishProposal publishes a proposal with its text in every language; on a published entry it replaces the texts.
func (r *entryRepository) publishProposal(ctx context.Context, id uuid.UUID, texts map[string]EntryText) (*entryRow, uuid.UUID, error) {
	const query = `
		UPDATE faq_entries SET status = $2, texts = $4
		WHERE id = $1 AND status IN ($2, $3)
		RETURNING id, texts -> language ->> 'question', texts -> language ->> 'answer', language, status, created_at, author_id`
	var entry entryRow
	var authorID uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, id, statusPublished, statusProposed, texts).
		Scan(&entry.ID, &entry.Question, &entry.Answer, &entry.Language, &entry.Status, &entry.CreatedAt, &authorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, uuid.Nil, ErrNotFound
	}
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("publish faq proposal: %w", err)
	}
	return &entry, authorID, nil
}

func (r *entryRepository) reject(ctx context.Context, id uuid.UUID) error {
	const query = `
		UPDATE faq_entries SET status = $2
		WHERE id = $1 AND status IN ($2, $3)`
	tag, err := r.db.Conn(ctx).Exec(ctx, query, id, statusRejected, statusProposed)
	if err != nil {
		return fmt.Errorf("reject faq proposal: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *entryRepository) delete(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	const query = `DELETE FROM faq_entries WHERE id = $1 RETURNING author_id`
	var authorID uuid.UUID
	err := r.db.Conn(ctx).QueryRow(ctx, query, id).Scan(&authorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("delete faq entry: %w", err)
	}
	return authorID, nil
}
