package moderation

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/google/uuid"
)

func TestStatements(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	statements := func(t *testing.T, userID uuid.UUID) []ActionType {
		t.Helper()
		rows, err := e.pool.Query(ctx, "SELECT payload->>'action' FROM jobs WHERE kind = $1 AND payload->>'userId' = $2",
			SendStatementArgs{}.Kind(), userID.String())
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []ActionType
		for rows.Next() {
			var action ActionType
			if err := rows.Scan(&action); err != nil {
				t.Fatal(err)
			}
			got = append(got, action)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return got
	}

	t.Run("banning a student twice queues one statement", func(t *testing.T) {
		moderator, student := e.staff(t, auth.RoleModerator), e.user(t)
		for range 2 {
			if rec := e.api.Put("/moderation/users/"+student.id.String()+"/ban", moderator.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
		if got := statements(t, student.id); len(got) != 1 || got[0] != ActionBan {
			t.Errorf("statements = %v, want [ban]", got)
		}
	})

	t.Run("removing a chat message queues a statement for its sender, a deleted one none", func(t *testing.T) {
		moderator, sender := e.staff(t, auth.RoleModerator), e.user(t)
		message, deleted := uuid.New(), uuid.New()
		e.messages.authors[message] = sender.id
		for _, id := range []uuid.UUID{message, deleted} {
			if rec := e.api.Delete("/moderation/messages/"+id.String(), moderator.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
		if got := statements(t, sender.id); len(got) != 1 || got[0] != ActionRemoveMessage {
			t.Errorf("statements = %v, want [remove_message]", got)
		}
	})

	t.Run("removing a post queues a statement for its author", func(t *testing.T) {
		moderator, author := e.staff(t, auth.RoleModerator), e.user(t)
		post := uuid.New()
		e.targets.authors[post] = author.id
		if rec := e.api.Delete("/moderation/posts/"+post.String(), moderator.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := statements(t, author.id); len(got) != 1 || got[0] != ActionRemovePost {
			t.Errorf("statements = %v, want [remove_post]", got)
		}
	})

	t.Run("the statement is emailed to the student", func(t *testing.T) {
		student := e.user(t)
		if err := e.module.sendStatement(ctx, SendStatementArgs{UserID: student.id, Action: ActionRemoveComment}); err != nil {
			t.Fatal(err)
		}
		sent := *e.mail.sent
		last := sent[len(sent)-1]
		if !strings.HasPrefix(last.to, "moderation-") || !strings.Contains(last.text, "removed a comment you published") {
			t.Errorf("sent %+v", last)
		}
	})

	t.Run("a deleted student gets no email", func(t *testing.T) {
		before := len(*e.mail.sent)
		if err := e.module.sendStatement(ctx, SendStatementArgs{UserID: uuid.New(), Action: ActionBan}); err != nil {
			t.Fatal(err)
		}
		if len(*e.mail.sent) != before {
			t.Error("an email was sent")
		}
	})
}
