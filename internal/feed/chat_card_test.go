package feed

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestChatCards(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a visible post gives its title and author, an empty list makes no query", func(t *testing.T) {
		author, viewer := e.user(t), e.user(t)
		post := e.createPost(t, author, nil)

		cards, err := e.module.ChatCards(ctx, viewer.id, []uuid.UUID{post.ID, uuid.New()})
		if err != nil {
			t.Fatalf("ChatCards: %v", err)
		}
		card, ok := cards[post.ID]
		if len(cards) != 1 || !ok || card.Title != post.Title || card.Subtitle == "" {
			t.Errorf("cards = %+v", cards)
		}
		empty, err := e.module.ChatCards(ctx, viewer.id, nil)
		if err != nil || len(empty) != 0 {
			t.Errorf("empty = %v, %v", empty, err)
		}
	})

	t.Run("a post by a student blocked either way is left out", func(t *testing.T) {
		author, viewer := e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		e.block(t, author, viewer)

		cards, err := e.module.ChatCards(ctx, viewer.id, []uuid.UUID{post.ID})
		if err != nil || len(cards) != 0 {
			t.Errorf("cards = %v, %v", cards, err)
		}
	})
	t.Run("a post whose author has no last name still gives a card", func(t *testing.T) {
		author, viewer := e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		if _, err := e.pool.Exec(ctx, "UPDATE users SET last_name = NULL WHERE id = $1", author.id); err != nil {
			t.Fatalf("clear last name: %v", err)
		}

		cards, err := e.module.ChatCards(ctx, viewer.id, []uuid.UUID{post.ID})
		if err != nil {
			t.Fatalf("ChatCards: %v", err)
		}
		var firstName string
		if err := e.pool.QueryRow(ctx, "SELECT first_name FROM users WHERE id = $1", author.id).Scan(&firstName); err != nil {
			t.Fatalf("read first name: %v", err)
		}
		if card, ok := cards[post.ID]; !ok || card.Subtitle != firstName {
			t.Errorf("cards = %+v, want the first name %q as subtitle", cards, firstName)
		}
	})
	t.Run("a post by a student without names uses the username as subtitle", func(t *testing.T) {
		author, viewer := e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		username := "post" + uuid.NewString()[:8]
		if _, err := e.pool.Exec(ctx, "UPDATE users SET first_name = NULL, last_name = NULL, username = $2 WHERE id = $1", author.id, username); err != nil {
			t.Fatalf("set username: %v", err)
		}

		cards, err := e.module.ChatCards(ctx, viewer.id, []uuid.UUID{post.ID})
		if err != nil {
			t.Fatalf("ChatCards: %v", err)
		}
		if card := cards[post.ID]; card.Subtitle != "@"+username {
			t.Errorf("subtitle = %q, want @%s", card.Subtitle, username)
		}
	})
	t.Run("a post card carries its author, type, date and counts", func(t *testing.T) {
		author, viewer := e.user(t), e.user(t)
		post := e.createPost(t, author, nil)

		cards, err := e.module.ChatCards(ctx, viewer.id, []uuid.UUID{post.ID})
		if err != nil {
			t.Fatalf("ChatCards: %v", err)
		}
		card := cards[post.ID]
		if card.Author.ID != author.id || card.Author.UniversityID != post.Author.UniversityID || card.Type != post.Type ||
			!card.CreatedAt.Equal(post.CreatedAt) || card.LikesCount != post.LikesCount || card.CommentsCount != post.CommentsCount {
			t.Errorf("card = %+v, post = %+v", card, post)
		}
	})
}
