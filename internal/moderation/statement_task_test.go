package moderation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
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

	t.Run("banning a student twice queues one statement and no push", func(t *testing.T) {
		moderator, student := e.staff(t, auth.RoleModerator), e.user(t)
		for range 2 {
			if rec := e.api.Put("/moderation/users/"+student.id.String()+"/ban?reason=spam", moderator.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
		if got := statements(t, student.id); len(got) != 1 || got[0] != ActionBan {
			t.Errorf("statements = %v, want [ban]", got)
		}
		if n := e.push.to(student.id); n != 0 {
			t.Errorf("moderation pushes = %d, want 0", n)
		}
	})

	t.Run("removing a chat message queues a statement for its sender, a deleted one none", func(t *testing.T) {
		moderator, sender := e.staff(t, auth.RoleModerator), e.user(t)
		message, deleted := uuid.New(), uuid.New()
		e.messages.authors[message] = sender.id
		for _, id := range []uuid.UUID{message, deleted} {
			if rec := e.api.Delete("/moderation/messages/"+id.String()+"?reason=spam", moderator.bearer); rec.Code != http.StatusNoContent {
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
		if rec := e.api.Delete("/moderation/posts/"+post.String()+"?reason=spam", moderator.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := statements(t, author.id); len(got) != 1 || got[0] != ActionRemovePost {
			t.Errorf("statements = %v, want [remove_post]", got)
		}
	})

	t.Run("a removal records its ground and note, and the statement and a push carry them", func(t *testing.T) {
		moderator, admin, author := e.staff(t, auth.RoleModerator), e.staff(t, auth.RoleAdmin), e.user(t)
		post := uuid.New()
		e.targets.authors[post] = author.id
		path := "/moderation/posts/" + post.String() + "?" + url.Values{"reason": {"harassment"}, "note": {"<b>Insults</b> in the comments"}}.Encode()
		if rec := e.api.Delete(path, moderator.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if n := e.push.to(author.id); n != 1 {
			t.Errorf("moderation pushes = %d, want 1", n)
		}

		actions := decode[struct{ Items []Action }](t, e.api.Get("/moderation/actions?limit=50", admin.bearer), http.StatusOK)
		i := slices.IndexFunc(actions.Items, func(a Action) bool { return a.TargetID == post })
		if i < 0 || actions.Items[i].Reason == nil || *actions.Items[i].Reason != ReasonHarassment ||
			actions.Items[i].Note == nil || *actions.Items[i].Note != "Insults in the comments" {
			t.Fatalf("action = %+v", actions.Items)
		}

		var args SendStatementArgs
		if err := e.pool.QueryRow(ctx, "SELECT payload FROM jobs WHERE kind = $1 AND payload->>'userId' = $2", SendStatementArgs{}.Kind(), author.id.String()).Scan(&args); err != nil {
			t.Fatal(err)
		}
		if err := e.module.sendStatement(ctx, args); err != nil {
			t.Fatal(err)
		}
		sent := *e.mail.sent
		if text := sent[len(sent)-1].text; !strings.Contains(text, "Ground: harassment or bullying.") || !strings.Contains(text, "explanation: Insults in the comments") {
			t.Errorf("statement = %s", text)
		}
	})

	t.Run("a removal or ban needs a known ground and a note of at most 500 characters", func(t *testing.T) {
		moderator, student := e.staff(t, auth.RoleModerator), e.user(t)
		post := uuid.New()
		if rec := e.api.Delete("/moderation/posts/"+post.String(), moderator.bearer); rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("without a ground = %d, want 4xx", rec.Code)
		}
		expectError(t, e.api.Delete("/moderation/posts/"+post.String()+"?reason=rude", moderator.bearer), http.StatusBadRequest, "invalid_input")
		expectError(t, e.api.Put("/moderation/users/"+student.id.String()+"/ban?reason=rude", moderator.bearer), http.StatusBadRequest, "invalid_input")
		long := url.Values{"reason": {"spam"}, "note": {strings.Repeat("a", maxNoteLength+1)}}.Encode()
		expectError(t, e.api.Delete("/moderation/posts/"+post.String()+"?"+long, moderator.bearer), http.StatusBadRequest, "invalid_input")
		if _, removed := e.targets.removed[post]; removed {
			t.Error("an invalid removal removed the post")
		}
	})

	t.Run("lifting a ban tells the student once, lifting none tells nobody", func(t *testing.T) {
		moderator, admin, student := e.staff(t, auth.RoleModerator), e.staff(t, auth.RoleAdmin), e.user(t)
		ban := "/moderation/users/" + student.id.String() + "/ban"
		for _, rec := range []*httptest.ResponseRecorder{
			e.api.Put(ban+"?reason=spam", moderator.bearer),
			e.api.Delete(ban, admin.bearer),
			e.api.Delete(ban, admin.bearer),
		} {
			if rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
		}
		if got := statements(t, student.id); !slices.Equal(got, []ActionType{ActionBan, ActionUnban}) {
			t.Errorf("statements = %v, want [ban unban]", got)
		}
		if err := e.module.sendStatement(ctx, SendStatementArgs{UserID: student.id, Action: ActionUnban}); err != nil {
			t.Fatal(err)
		}
		sent := *e.mail.sent
		if text := sent[len(sent)-1].text; !strings.Contains(text, "lifted the ban on your account") {
			t.Errorf("unban statement = %s", text)
		}
	})

	t.Run("two lifts of one ban at once tell the student once", func(t *testing.T) {
		moderator, admin, student := e.staff(t, auth.RoleModerator), e.staff(t, auth.RoleAdmin), e.user(t)
		ban := "/moderation/users/" + student.id.String() + "/ban"
		if rec := e.api.Put(ban+"?reason=spam", moderator.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}

		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				if rec := e.api.Delete(ban, admin.bearer); rec.Code != http.StatusNoContent {
					t.Errorf("expected 204, got %d: %s", rec.Code, rec.Body.String())
				}
			})
		}
		wg.Wait()
		if got := statements(t, student.id); !slices.Equal(got, []ActionType{ActionBan, ActionUnban}) {
			t.Errorf("statements = %v, want [ban unban]", got)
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
