package push

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type notificationPage struct {
	Items      []Notification `json:"items"`
	NextCursor *string        `json:"nextCursor"`
}

func TestNotifications(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("likes of one post share an entry that names the latest student and counts the others", func(t *testing.T) {
		author, first, second := e.user(t, "pl"), e.user(t, "pl"), e.user(t, "pl")
		username := "liker" + uuid.NewString()[:8]
		if _, err := e.pool.Exec(ctx, "UPDATE users SET username = $2 WHERE id = $1", second.id, username); err != nil {
			t.Fatal(err)
		}
		postID := uuid.New()
		for i, liker := range []testUser{first, second} {
			if err := e.module.Notify(ctx, SendArgs{Event: EventPostLike, RecipientIDs: []uuid.UUID{author.id}, ActorID: liker.id, PostID: &postID, Others: i}); err != nil {
				t.Fatal(err)
			}
		}

		page := decode[notificationPage](t, e.api.Get("/push/notifications/me", author.bearer), http.StatusOK)
		if len(page.Items) != 1 {
			t.Fatalf("items = %+v, want one", page.Items)
		}
		got := page.Items[0]
		if got.Event != EventPostLike || got.Actor.ID != second.id || got.Actor.Username == nil || *got.Actor.Username != username ||
			got.Others != 1 || got.PostID == nil || *got.PostID != postID || got.Preview != nil {
			t.Errorf("notification = %+v", got)
		}
		if jobs := e.queued(t, postID); len(jobs) != 1 {
			t.Errorf("queued %d like pushes, want 1 within the hour", len(jobs))
		}
	})

	t.Run("a comment keeps its text and the student's own actions are skipped", func(t *testing.T) {
		author, commenter := e.user(t, "pl"), e.user(t, "pl")
		postID, commentID := uuid.New(), uuid.New()
		args := SendArgs{Event: EventComment, RecipientIDs: []uuid.UUID{author.id}, ActorID: commenter.id, PostID: &postID, CommentID: &commentID, Preview: "super"}
		if err := e.module.Notify(ctx, args); err != nil {
			t.Fatal(err)
		}
		args.RecipientIDs, args.ActorID = []uuid.UUID{author.id}, author.id
		if err := e.module.Notify(ctx, args); err != nil {
			t.Fatal(err)
		}

		page := decode[notificationPage](t, e.api.Get("/push/notifications/me", author.bearer), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].Preview == nil || *page.Items[0].Preview != "super" || page.Items[0].Actor.ID != commenter.id {
			t.Errorf("items = %+v", page.Items)
		}
	})

	t.Run("entries from a blocked student are left out", func(t *testing.T) {
		author, follower := e.user(t, "pl"), e.user(t, "pl")
		if err := e.module.Notify(ctx, SendArgs{Event: EventFollow, RecipientIDs: []uuid.UUID{author.id}, ActorID: follower.id}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "INSERT INTO blocks (blocker_id, blocked_id) VALUES ($1, $2)", author.id, follower.id); err != nil {
			t.Fatal(err)
		}

		page := decode[notificationPage](t, e.api.Get("/push/notifications/me", author.bearer), http.StatusOK)
		if len(page.Items) != 0 {
			t.Errorf("items = %+v, want none", page.Items)
		}
	})

	t.Run("pages follow the cursor newest first", func(t *testing.T) {
		author := e.user(t, "pl")
		var actors []uuid.UUID
		for range 3 {
			follower := e.user(t, "pl")
			actors = append(actors, follower.id)
			if err := e.module.Notify(ctx, SendArgs{Event: EventFollow, RecipientIDs: []uuid.UUID{author.id}, ActorID: follower.id}); err != nil {
				t.Fatal(err)
			}
		}

		first := decode[notificationPage](t, e.api.Get("/push/notifications/me?limit=2", author.bearer), http.StatusOK)
		if len(first.Items) != 2 || first.NextCursor == nil || first.Items[0].Actor.ID != actors[2] {
			t.Fatalf("first page = %+v", first)
		}
		second := decode[notificationPage](t, e.api.Get("/push/notifications/me?limit=2&cursor="+*first.NextCursor, author.bearer), http.StatusOK)
		if len(second.Items) != 1 || second.NextCursor != nil || second.Items[0].Actor.ID != actors[0] {
			t.Errorf("second page = %+v", second)
		}
		expectError(t, e.api.Get("/push/notifications/me?cursor=broken", author.bearer), http.StatusBadRequest, "invalid_cursor")
	})

	t.Run("an opened entry is removed, and removing it again or another student's entry succeeds", func(t *testing.T) {
		author, other, follower := e.user(t, "pl"), e.user(t, "pl"), e.user(t, "pl")
		if err := e.module.Notify(ctx, SendArgs{Event: EventFollow, RecipientIDs: []uuid.UUID{author.id, other.id}, ActorID: follower.id}); err != nil {
			t.Fatal(err)
		}
		page := decode[notificationPage](t, e.api.Get("/push/notifications/me", author.bearer), http.StatusOK)
		if len(page.Items) != 1 {
			t.Fatalf("items = %+v", page.Items)
		}
		path := "/push/notifications/" + page.Items[0].ID.String()

		for _, u := range []testUser{other, author, author} {
			if rec := e.api.Delete(path, u.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
			}
		}
		if page := decode[notificationPage](t, e.api.Get("/push/notifications/me", author.bearer), http.StatusOK); len(page.Items) != 0 {
			t.Errorf("author still has %+v", page.Items)
		}
		if page := decode[notificationPage](t, e.api.Get("/push/notifications/me", other.bearer), http.StatusOK); len(page.Items) != 1 {
			t.Errorf("other lost their entry: %+v", page.Items)
		}
	})

	t.Run("clearing the list removes every entry of the student", func(t *testing.T) {
		author, follower := e.user(t, "pl"), e.user(t, "pl")
		postID := uuid.New()
		for _, args := range []SendArgs{
			{Event: EventFollow, RecipientIDs: []uuid.UUID{author.id}, ActorID: follower.id},
			{Event: EventPostLike, RecipientIDs: []uuid.UUID{author.id}, ActorID: follower.id, PostID: &postID},
		} {
			if err := e.module.Notify(ctx, args); err != nil {
				t.Fatal(err)
			}
		}
		if rec := e.api.Delete("/push/notifications/me", author.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete all = %d: %s", rec.Code, rec.Body.String())
		}
		if page := decode[notificationPage](t, e.api.Get("/push/notifications/me", author.bearer), http.StatusOK); len(page.Items) != 0 {
			t.Errorf("items = %+v, want none", page.Items)
		}
	})

	t.Run("chat events never enter the list", func(t *testing.T) {
		recipient, sender := e.user(t, "pl"), e.user(t, "pl")
		conversationID, messageID := uuid.New(), uuid.New()
		if err := e.module.Notify(ctx, SendArgs{Event: EventReaction, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id, ConversationID: &conversationID, MessageID: &messageID, Emoji: "👍"}); err != nil {
			t.Fatal(err)
		}
		if page := decode[notificationPage](t, e.api.Get("/push/notifications/me", recipient.bearer), http.StatusOK); len(page.Items) != 0 {
			t.Errorf("items = %+v, want none", page.Items)
		}
	})
}
