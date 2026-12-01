package chat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

type reactionPage struct {
	Items      []Reaction `json:"items"`
	NextCursor *string    `json:"nextCursor"`
}

func (e *testEnv) rawReact(u testUser, messageID uuid.UUID, emoji Emoji) *httptest.ResponseRecorder {
	return e.api.Put("/chat/messages/"+messageID.String()+"/reaction", u.bearer, map[string]any{"emoji": emoji})
}

func (e *testEnv) react(t *testing.T, u testUser, messageID uuid.UUID, emoji Emoji) Message {
	t.Helper()
	return decode[Message](t, e.rawReact(u, messageID, emoji), http.StatusOK)
}

func (e *testEnv) reactionPushes(messageID uuid.UUID) []push.SendArgs {
	var out []push.SendArgs
	for _, n := range e.push.notices() {
		if n.Event == push.EventReaction && n.MessageID != nil && *n.MessageID == messageID {
			out = append(out, n)
		}
	}
	return out
}

func TestReactToMessage(t *testing.T) {
	e := newTestEnv(t)

	t.Run("same emojis stack, the viewer's own is marked and the author gets a push", func(t *testing.T) {
		owner, a, b := e.user(t), e.user(t), e.user(t)
		e.connect(t, owner, a)
		e.connect(t, owner, b)
		group := e.group(t, owner, "Maths", a, b)
		message := e.send(t, owner, group.ID, "notes are up")

		e.react(t, a, message.ID, EmojiFire)
		e.react(t, b, message.ID, EmojiFire)
		got := e.react(t, owner, message.ID, EmojiHeart)

		want := []ReactionCount{{Emoji: EmojiFire, Count: 2}, {Emoji: EmojiHeart, Count: 1, Mine: true}}
		if len(got.Reactions) != 2 || got.Reactions[0] != want[0] || got.Reactions[1] != want[1] {
			t.Errorf("reactions = %+v, want %+v", got.Reactions, want)
		}
		pushes := e.reactionPushes(message.ID)
		if len(pushes) != 2 {
			t.Fatalf("pushes = %+v, want one per other student", pushes)
		}
		p := pushes[0]
		if p.RecipientIDs[0] != owner.id || p.ActorID != a.id || p.Emoji != string(EmojiFire) || p.Preview != "notes are up" || p.GroupName == nil || *p.GroupName != "Maths" {
			t.Errorf("push = %+v", p)
		}
	})

	t.Run("a new emoji replaces the old one and the same emoji again changes nothing", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "hi")

		e.react(t, b, message.ID, EmojiThumbsUp)
		changeSeq := e.react(t, b, message.ID, EmojiThumbsUp).ChangeSeq
		got := e.react(t, b, message.ID, EmojiLaugh)

		if len(got.Reactions) != 1 || got.Reactions[0] != (ReactionCount{Emoji: EmojiLaugh, Count: 1, Mine: true}) {
			t.Errorf("reactions = %+v", got.Reactions)
		}
		if got.ChangeSeq <= changeSeq {
			t.Errorf("changeSeq did not move: %d after %d", got.ChangeSeq, changeSeq)
		}
		if n := len(e.reactionPushes(message.ID)); n != 2 {
			t.Errorf("pushes = %d, want 2 (the repeat sends none)", n)
		}
	})

	t.Run("taking a reaction back removes it, and taking back a missing one succeeds", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "hi")
		e.react(t, b, message.ID, EmojiHeart)

		for range 2 {
			if rec := e.api.Delete("/chat/messages/"+message.ID.String()+"/reaction", b.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("delete = %d: %s", rec.Code, rec.Body.String())
			}
		}
		got := decode[Message](t, e.api.Get("/chat/messages/"+message.ID.String(), b.bearer), http.StatusOK)
		if len(got.Reactions) != 0 {
			t.Errorf("reactions = %+v, want none", got.Reactions)
		}
	})

	t.Run("reacting to one's own message sends no push", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "hi")
		e.react(t, a, message.ID, EmojiHundred)
		if pushes := e.reactionPushes(message.ID); len(pushes) != 0 {
			t.Errorf("pushes = %+v, want none", pushes)
		}
	})

	t.Run("unknown emojis, system and hidden messages are refused", func(t *testing.T) {
		a, b := e.friends(t)
		outsider := e.user(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "hi")
		expectError(t, e.rawReact(b, message.ID, "🍕"), http.StatusBadRequest, "invalid_input")
		expectError(t, e.rawReact(outsider, message.ID, EmojiHeart), http.StatusNotFound, "not_found")

		group := e.group(t, a, "Group", b)
		system := e.history(t, b, group.ID, "").Items
		expectError(t, e.rawReact(b, system[len(system)-1].ID, EmojiHeart), http.StatusBadRequest, "invalid_input")

		e.block(t, a, b)
		expectError(t, e.rawReact(b, message.ID, EmojiHeart), http.StatusNotFound, "not_found")
	})

	t.Run("deleting the message removes its reactions", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "hi")
		e.react(t, b, message.ID, EmojiHeart)
		if rec := e.api.Delete("/chat/messages/"+message.ID.String(), a.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("delete = %d", rec.Code)
		}
		var n int
		if err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM chat_message_reactions WHERE message_id = $1", message.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%d reactions left", n)
		}
	})

	t.Run("reacting at once keeps one row per student", func(t *testing.T) {
		a, b := e.friends(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "hi")
		var wg sync.WaitGroup
		for _, emoji := range []Emoji{EmojiHeart, EmojiFire, EmojiClap, EmojiParty} {
			wg.Go(func() { e.rawReact(b, message.ID, emoji) })
		}
		wg.Wait()
		var n int
		if err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM chat_message_reactions WHERE message_id = $1 AND user_id = $2", message.ID, b.id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("%d rows, want 1", n)
		}
	})
}

func TestListReactions(t *testing.T) {
	e := newTestEnv(t)

	t.Run("lists who reacted, latest first, filtered by emoji and paged", func(t *testing.T) {
		owner, a, b, c := e.user(t), e.user(t), e.user(t), e.user(t)
		for _, u := range []testUser{a, b, c} {
			e.connect(t, owner, u)
		}
		group := e.group(t, owner, "Maths", a, b, c)
		message := e.send(t, owner, group.ID, "exam on friday")
		e.react(t, a, message.ID, EmojiHeart)
		e.react(t, b, message.ID, EmojiSad)
		e.react(t, c, message.ID, EmojiHeart)
		path := "/chat/messages/" + message.ID.String() + "/reactions"

		all := decode[reactionPage](t, e.api.Get(path, owner.bearer), http.StatusOK)
		if len(all.Items) != 3 || *all.Items[0].Student.ID != c.id || all.Items[0].Emoji != EmojiHeart {
			t.Fatalf("all = %+v", all.Items)
		}
		hearts := decode[reactionPage](t, e.api.Get(path+"?limit=1&emoji="+url.QueryEscape(string(EmojiHeart)), owner.bearer), http.StatusOK)
		if len(hearts.Items) != 1 || *hearts.Items[0].Student.ID != c.id || hearts.NextCursor == nil {
			t.Fatalf("first heart page = %+v", hearts)
		}
		next := decode[reactionPage](t, e.api.Get(path+"?limit=1&emoji="+url.QueryEscape(string(EmojiHeart))+"&cursor="+*hearts.NextCursor, owner.bearer), http.StatusOK)
		if len(next.Items) != 1 || *next.Items[0].Student.ID != a.id || next.NextCursor != nil {
			t.Errorf("second heart page = %+v", next)
		}
	})

	t.Run("blocked students are left out of the list but stay in the count", func(t *testing.T) {
		owner, a, b := e.user(t), e.user(t), e.user(t)
		e.connect(t, owner, a)
		e.connect(t, owner, b)
		group := e.group(t, owner, "Maths", a, b)
		message := e.send(t, owner, group.ID, "hi")
		e.react(t, a, message.ID, EmojiHeart)
		e.react(t, b, message.ID, EmojiHeart)
		e.block(t, owner, b)

		page := decode[reactionPage](t, e.api.Get("/chat/messages/"+message.ID.String()+"/reactions", owner.bearer), http.StatusOK)
		if len(page.Items) != 1 || *page.Items[0].Student.ID != a.id {
			t.Errorf("items = %+v", page.Items)
		}
		got := decode[Message](t, e.api.Get("/chat/messages/"+message.ID.String(), owner.bearer), http.StatusOK)
		if len(got.Reactions) != 1 || got.Reactions[0].Count != 2 {
			t.Errorf("reactions = %+v", got.Reactions)
		}
	})

	t.Run("strangers and bad input are refused", func(t *testing.T) {
		a, b := e.friends(t)
		outsider := e.user(t)
		message := e.send(t, a, e.direct(t, a, b).ID, "hi")
		path := "/chat/messages/" + message.ID.String() + "/reactions"
		expectError(t, e.api.Get(path, outsider.bearer), http.StatusNotFound, "not_found")
		expectError(t, e.api.Get(path+"?cursor=broken", a.bearer), http.StatusBadRequest, "invalid_cursor")
		if rec := e.api.Get(path+"?emoji=x", a.bearer); rec.Code != http.StatusBadRequest {
			t.Errorf("unknown emoji = %d", rec.Code)
		}
	})

	t.Run("every reaction operation needs a session", func(t *testing.T) {
		path := "/chat/messages/" + uuid.NewString()
		for _, rec := range []*httptest.ResponseRecorder{
			e.api.Put(path+"/reaction", map[string]any{"emoji": EmojiHeart}),
			e.api.Delete(path + "/reaction"),
			e.api.Get(path + "/reactions"),
		} {
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
		}
	})
}
