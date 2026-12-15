package feed

import (
	"context"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type ChatCard struct {
	ID            uuid.UUID
	Title         string
	Subtitle      string
	Image         *media.Ref
	Author        Author
	Type          string
	CreatedAt     time.Time
	LikesCount    int
	CommentsCount int
}

func (m Module) ChatCards(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]ChatCard, error) {
	cards := map[uuid.UUID]ChatCard{}
	if len(ids) == 0 {
		return cards, nil
	}
	rows, err := m.posts.chatCards(ctx, viewerID, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		cards[row.Post.ID] = ChatCard{
			ID:            row.Post.ID,
			Title:         row.Post.Title,
			Subtitle:      authorName(row.Post.Author.FirstName, row.Post.Author.LastName, row.Post.Author.Username),
			Image:         row.Image,
			Author:        m.toAuthor(ctx, row.Post.Author),
			Type:          row.Post.Type,
			CreatedAt:     row.Post.CreatedAt,
			LikesCount:    row.Post.LikesCount,
			CommentsCount: row.Post.CommentsCount,
		}
	}
	return cards, nil
}

func authorName(first, last, username *string) string {
	parts := make([]string, 0, 2)
	for _, part := range []*string{first, last} {
		if part != nil && *part != "" {
			parts = append(parts, *part)
		}
	}
	if len(parts) == 0 && username != nil {
		return "@" + *username
	}
	return strings.Join(parts, " ")
}
