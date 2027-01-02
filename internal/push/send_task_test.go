package push

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSend(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a direct message goes to every device of the recipient, titled with the sender's name and stacked by conversation", func(t *testing.T) {
		sender, recipient := e.user(t, "pl"), e.user(t, "pl")
		phone, tablet := newToken(), newToken()
		e.register(t, recipient, phone)
		e.register(t, e.session(t, recipient.id), tablet)
		conversationID := uuid.New()

		badges := map[uuid.UUID]int{recipient.id: 7}
		err := e.module.send(ctx, SendArgs{Event: EventMessage, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id, ConversationID: &conversationID, Preview: "hej", Badges: badges})
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{phone, tablet} {
			got := e.expo.to(token)
			if len(got) != 1 || got[0].Title != "Jan" || got[0].Body != "hej" ||
				got[0].Data["event"] != "message" || got[0].Data["conversationId"] != conversationID.String() ||
				got[0].ThreadID != conversationID.String() || got[0].Badge == nil || *got[0].Badge != 7 {
				t.Errorf("messages to %s = %+v", token, got)
			}
		}
	})

	t.Run("a quiet recipient gets the message without a sound on the quiet channel, the others as usual", func(t *testing.T) {
		sender, quiet, loud := e.user(t, "pl"), e.user(t, "pl"), e.user(t, "pl")
		quietToken, loudToken := newToken(), newToken()
		e.register(t, quiet, quietToken)
		e.register(t, loud, loudToken)
		conversationID := uuid.New()

		err := e.module.send(ctx, SendArgs{Event: EventMessage, RecipientIDs: []uuid.UUID{quiet.id, loud.id}, ActorID: sender.id, ConversationID: &conversationID, Preview: "hej", Quiet: []uuid.UUID{quiet.id}})
		if err != nil {
			t.Fatal(err)
		}
		if got := e.expo.to(quietToken); len(got) != 1 || got[0].Body != "hej" || got[0].Sound != "" || got[0].ChannelID != quietChannel {
			t.Errorf("quiet = %+v", got)
		}
		if got := e.expo.to(loudToken); len(got) != 1 || got[0].Sound != "default" || got[0].ChannelID != "default" {
			t.Errorf("loud = %+v", got)
		}
	})

	t.Run("a group message names the group and the sender, a photo shows as an icon", func(t *testing.T) {
		sender, recipient := e.user(t, "pl"), e.user(t, "pl")
		token := newToken()
		e.register(t, recipient, token)
		conversationID := uuid.New()
		group := "Informatyka"

		if err := e.module.send(ctx, SendArgs{Event: EventMessage, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id, ConversationID: &conversationID, GroupName: &group}); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Title != group || got[0].Body != "Jan: "+photoPreview {
			t.Errorf("messages = %+v", got)
		}
	})

	t.Run("a match speaks the recipient's language and points at the other student", func(t *testing.T) {
		liker, recipient := e.user(t, "pl"), e.user(t, "en")
		token := newToken()
		e.register(t, recipient, token)

		if err := e.module.send(ctx, SendArgs{Event: EventMatch, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: liker.id}); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Body != phrase(EventMatch, "en") || got[0].Data["userId"] != liker.id.String() {
			t.Errorf("messages = %+v", got)
		}
	})

	t.Run("students who turned notifications off or whose session ended get nothing", func(t *testing.T) {
		sender := e.user(t, "pl")
		off, expired := e.user(t, "pl"), e.user(t, "pl")
		offToken, expiredToken := newToken(), newToken()
		e.register(t, off, offToken)
		e.register(t, expired, expiredToken)
		if _, err := e.module.settings.update(ctx, off.id, settingsFields{Enabled: new(false)}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, "UPDATE sessions SET expires_at = $2 WHERE id = $1", expired.sessionID, time.Now().Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}

		if err := e.module.send(ctx, SendArgs{Event: EventMatch, RecipientIDs: []uuid.UUID{off.id, expired.id}, ActorID: sender.id}); err != nil {
			t.Fatal(err)
		}
		if len(e.expo.to(offToken)) != 0 || len(e.expo.to(expiredToken)) != 0 {
			t.Errorf("a push went to a student who should get none")
		}
	})

	t.Run("tokens Expo no longer knows are dropped", func(t *testing.T) {
		sender, recipient := e.user(t, "pl"), e.user(t, "pl")
		token := newToken()
		e.register(t, recipient, token)
		e.expo.mu.Lock()
		e.expo.invalid[token] = true
		e.expo.mu.Unlock()

		if err := e.module.send(ctx, SendArgs{Event: EventMatch, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id}); err != nil {
			t.Fatal(err)
		}
		if len(e.tokensOf(t, recipient.id)) != 0 {
			t.Errorf("unregistered token was kept")
		}
	})
}

func TestSendEvents(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a like with others names the latest student and how many more", func(t *testing.T) {
		liker, author := e.user(t, "ru"), e.user(t, "ru")
		token := newToken()
		e.register(t, author, token)
		postID, notificationID := uuid.New(), uuid.New()

		args := SendArgs{Event: EventPostLike, RecipientIDs: []uuid.UUID{author.id}, ActorID: liker.id, PostID: &postID, Others: 4, Notifications: map[uuid.UUID]uuid.UUID{author.id: notificationID}}
		if err := e.module.send(ctx, args); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Title != "Jan и ещё 4" || got[0].Body != "Нравится ваш пост" ||
			got[0].Data["postId"] != postID.String() || got[0].Data["notificationId"] != notificationID.String() || got[0].Data["userId"] != liker.id.String() {
			t.Errorf("messages = %+v", got)
		}
	})

	t.Run("a reaction in a group names the group, the student, the emoji and the message", func(t *testing.T) {
		reactor, author := e.user(t, "en"), e.user(t, "en")
		token := newToken()
		e.register(t, author, token)
		conversationID, messageID := uuid.New(), uuid.New()
		group := "Maths"

		args := SendArgs{Event: EventReaction, RecipientIDs: []uuid.UUID{author.id}, ActorID: reactor.id, ConversationID: &conversationID, MessageID: &messageID, GroupName: &group, Emoji: "🔥", Preview: "notes"}
		if err := e.module.send(ctx, args); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Title != group || got[0].Body != "Jan: Reacted 🔥 to “notes”" || got[0].Badge != nil || got[0].ThreadID != conversationID.String() {
			t.Errorf("messages = %+v", got)
		}
	})

	t.Run("a chat request says that someone new wants to talk", func(t *testing.T) {
		sender, recipient := e.user(t, "en"), e.user(t, "en")
		token := newToken()
		e.register(t, recipient, token)
		conversationID := uuid.New()
		if err := e.module.send(ctx, SendArgs{Event: EventRequest, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: sender.id, ConversationID: &conversationID, Preview: "hello"}); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Title != "Jan wants to get to know you" || got[0].Body != "hello" {
			t.Errorf("messages = %+v", got)
		}
	})

	t.Run("a moderation decision comes from Uniezz in the student's language", func(t *testing.T) {
		student := e.user(t, "en")
		token := newToken()
		e.register(t, student, token)
		if err := e.module.send(ctx, SendArgs{Event: EventModeration, RecipientIDs: []uuid.UUID{student.id}}); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Title != fallbackTitle || got[0].Body != phrases[EventModeration]["en"] {
			t.Errorf("messages = %+v", got)
		}
	})

	t.Run("a coin gift comes from uniezz with the amount, unless rewards are turned off", func(t *testing.T) {
		student := e.user(t, "en")
		token := newToken()
		e.register(t, student, token)
		gift := SendArgs{Event: EventCoinGift, RecipientIDs: []uuid.UUID{student.id}, Coins: 500}
		if err := e.module.send(ctx, gift); err != nil {
			t.Fatal(err)
		}
		if _, err := e.module.settings.update(ctx, student.id, settingsFields{Rewards: new(false)}); err != nil {
			t.Fatal(err)
		}
		if err := e.module.send(ctx, gift); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Title != fallbackTitle || got[0].Body != "A gift for you from uniezz: coins +500" || got[0].Data["event"] != "coin_gift" {
			t.Errorf("messages = %+v, want one", got)
		}
	})

	t.Run("the pushes that call a student back come from uniezz with their numbers", func(t *testing.T) {
		student := e.user(t, "en")
		token := newToken()
		e.register(t, student, token)
		postID := uuid.New()
		for _, args := range []SendArgs{
			{Event: EventLikesWaiting, Count: 8},
			{Event: EventQuestsWaiting},
			{Event: EventWeeklyDigest, Count: 12, Coins: 40},
			{Event: EventPostMilestone, Count: 25, PostID: &postID},
		} {
			args.RecipientIDs = []uuid.UUID{student.id}
			if err := e.module.send(ctx, args); err != nil {
				t.Fatal(err)
			}
		}
		got := e.expo.to(token)
		now := time.Now()
		want := []string{fmt.Sprintf(wordingOfDay(EventLikesWaiting, "en", now), 8), wordingOfDay(EventQuestsWaiting, "en", now), "Your week on uniezz: likes 12 · coins +40", "Your post has 25 likes"}
		if len(got) != len(want) {
			t.Fatalf("messages = %+v", got)
		}
		for i, m := range got {
			if m.Title != fallbackTitle || m.Body != want[i] || m.Data["userId"] != "" {
				t.Errorf("message %d = %+v, want %q", i, m, want[i])
			}
		}
		if got[3].Data["postId"] != postID.String() {
			t.Errorf("milestone data = %+v", got[3].Data)
		}
	})

	t.Run("meetup pushes open the meetup and name its goal", func(t *testing.T) {
		actor, student := e.user(t, "en"), e.user(t, "en")
		token := newToken()
		e.register(t, student, token)
		meetupID := uuid.New()
		want := []struct {
			args        SendArgs
			title, body string
		}{
			{SendArgs{Event: EventMeetupRequest, ActorID: actor.id}, "Jan", "Asks to join your plan: Coffee"},
			{SendArgs{Event: EventMeetupLeft, ActorID: actor.id}, "Jan", "Is no longer joining your plan: Coffee"},
			{SendArgs{Event: EventMeetupRequestsWaiting, Count: 2}, "Coffee", "Requests waiting for your answer: 2. The plan starts soon."},
			{SendArgs{Event: EventMeetupAccepted}, "Coffee", phrases[EventMeetupAccepted]["en"]},
			{SendArgs{Event: EventMeetupRemoved}, "Coffee", phrases[EventMeetupRemoved]["en"]},
			{SendArgs{Event: EventMeetupCanceled}, "Coffee", phrases[EventMeetupCanceled]["en"]},
		}
		for _, w := range want {
			w.args.RecipientIDs, w.args.MeetupID, w.args.Preview = []uuid.UUID{student.id}, &meetupID, "Coffee"
			if err := e.module.send(ctx, w.args); err != nil {
				t.Fatal(err)
			}
		}
		got := e.expo.to(token)
		if len(got) != len(want) {
			t.Fatalf("messages = %+v", got)
		}
		for i, m := range got {
			if m.Title != want[i].title || m.Body != want[i].body || m.Data["meetupId"] != meetupID.String() {
				t.Errorf("message %d = %+v, want %q: %q", i, m, want[i].title, want[i].body)
			}
		}
	})

	t.Run("a turned off category stops only its own pushes", func(t *testing.T) {
		actor, recipient := e.user(t, "pl"), e.user(t, "pl")
		token := newToken()
		e.register(t, recipient, token)
		if _, err := e.module.settings.update(ctx, recipient.id, settingsFields{Social: new(false)}); err != nil {
			t.Fatal(err)
		}

		for _, event := range []Event{EventFollow, EventMatch} {
			if err := e.module.send(ctx, SendArgs{Event: event, RecipientIDs: []uuid.UUID{recipient.id}, ActorID: actor.id}); err != nil {
				t.Fatal(err)
			}
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Data["event"] != string(EventMatch) {
			t.Errorf("messages = %+v, want only the match", got)
		}
	})

	t.Run("a read conversation sends a silent push with the new badge", func(t *testing.T) {
		reader := e.user(t, "pl")
		token := newToken()
		e.register(t, reader, token)
		conversationID := uuid.New()

		if err := e.module.send(ctx, SendArgs{Event: EventRead, RecipientIDs: []uuid.UUID{reader.id}, ActorID: reader.id, ConversationID: &conversationID, Badges: map[uuid.UUID]int{reader.id: 2}}); err != nil {
			t.Fatal(err)
		}
		got := e.expo.to(token)
		if len(got) != 1 || got[0].Title != "" || got[0].Body != "" || got[0].Sound != "" || !got[0].ContentAvailable ||
			got[0].Data["conversationId"] != conversationID.String() || got[0].Badge == nil || *got[0].Badge != 2 {
			t.Errorf("messages = %+v", got)
		}
	})
}

func TestNotificationSettings(t *testing.T) {
	e := newTestEnv(t)

	t.Run("categories start on and change one at a time", func(t *testing.T) {
		u := e.user(t, "pl")
		got := decode[NotificationSettings](t, e.api.Get("/push/settings/me", u.bearer), http.StatusOK)
		if !got.Enabled || !got.Messages || !got.Matches || !got.Social || !got.Rewards {
			t.Fatalf("defaults = %+v", got)
		}
		got = decode[NotificationSettings](t, e.api.Patch("/push/settings/me", u.bearer, map[string]any{"social": false}), http.StatusOK)
		if !got.Enabled || !got.Messages || !got.Matches || got.Social || !got.Rewards {
			t.Errorf("after social off = %+v", got)
		}
		got = decode[NotificationSettings](t, e.api.Patch("/push/settings/me", u.bearer, map[string]any{"rewards": false}), http.StatusOK)
		if got.Social || got.Rewards || !got.Messages {
			t.Errorf("after rewards off = %+v", got)
		}
	})
}
