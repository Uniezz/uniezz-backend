package chat

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) meetupChat(t *testing.T) uuid.UUID {
	t.Helper()
	meetupID := uuid.New()
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(),
			"DELETE FROM chat_conversations WHERE id IN (SELECT conversation_id FROM chat_auto_groups WHERE scope = $1 AND key = $2)",
			scopeMeetup, meetupID.String())
	})
	return meetupID
}

func TestMeetupChat(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("participants share one chat named after the goal, and a leave and a rejoin are announced", func(t *testing.T) {
		meetupID := e.meetupChat(t)
		author, guest := e.user(t), e.user(t)
		for _, s := range []testUser{author, guest} {
			if err := e.module.joinMeetupChat(ctx, JoinMeetupChatArgs{MeetupID: meetupID, Name: "Kawa po zajęciach", UserID: s.id}); err != nil {
				t.Fatalf("join: %v", err)
			}
		}
		a, b := e.autoGroupOf(t, author, scopeMeetup, meetupID.String()), e.autoGroupOf(t, guest, scopeMeetup, meetupID.String())
		if a == nil || b == nil || a.ConversationID != b.ConversationID {
			t.Fatalf("memberships = %+v, %+v, want the same chat", a, b)
		}
		id, err := e.module.MeetupChat(ctx, meetupID)
		if err != nil || id == nil || *id != a.ConversationID {
			t.Fatalf("MeetupChat = %v, %v, want %s", id, err, a.ConversationID)
		}

		if err := e.module.leaveMeetupChat(ctx, LeaveMeetupChatArgs{MeetupID: meetupID, UserID: guest.id}); err != nil {
			t.Fatalf("leave: %v", err)
		}
		if e.autoGroupOf(t, guest, scopeMeetup, meetupID.String()) != nil {
			t.Error("the guest is still in the chat after leaving")
		}
		if err := e.module.joinMeetupChat(ctx, JoinMeetupChatArgs{MeetupID: meetupID, Name: "Kawa po zajęciach", UserID: guest.id}); err != nil {
			t.Fatalf("rejoin: %v", err)
		}
		if e.autoGroupOf(t, guest, scopeMeetup, meetupID.String()) == nil {
			t.Error("the guest could not rejoin after leaving")
		}
		want := []string{string(systemMemberJoined), string(systemMemberJoined), string(systemMemberLeft), string(systemMemberJoined)}
		if got := e.systemEvents(t, a.ConversationID); len(got) != len(want) {
			t.Errorf("system messages = %v, want %v", got, want)
		}
	})

	t.Run("leaving a chat that does not exist or was left already succeeds", func(t *testing.T) {
		meetupID := e.meetupChat(t)
		s := e.user(t)
		for range 2 {
			if err := e.module.leaveMeetupChat(ctx, LeaveMeetupChatArgs{MeetupID: meetupID, UserID: s.id}); err != nil {
				t.Fatalf("leave: %v", err)
			}
		}
		if id, err := e.module.MeetupChat(ctx, meetupID); err != nil || id != nil {
			t.Errorf("MeetupChat = %v, %v, want nil", id, err)
		}
	})

	t.Run("archiving takes everyone out and keeps the messages", func(t *testing.T) {
		meetupID := e.meetupChat(t)
		author, guest := e.user(t), e.user(t)
		for _, s := range []testUser{author, guest} {
			if err := e.module.joinMeetupChat(ctx, JoinMeetupChatArgs{MeetupID: meetupID, Name: "Kawa", UserID: s.id}); err != nil {
				t.Fatalf("join: %v", err)
			}
		}
		id := e.autoGroupOf(t, author, scopeMeetup, meetupID.String()).ConversationID
		before := len(e.systemEvents(t, id))
		for range 2 {
			if err := e.module.archiveMeetupChat(ctx, ArchiveMeetupChatArgs{MeetupID: meetupID}); err != nil {
				t.Fatalf("archive: %v", err)
			}
		}
		for _, s := range []testUser{author, guest} {
			if e.autoGroupOf(t, s, scopeMeetup, meetupID.String()) != nil {
				t.Error("a student is still in the archived chat")
			}
		}
		if after := len(e.systemEvents(t, id)); after != before || before == 0 {
			t.Errorf("system messages = %d, want %d", after, before)
		}
	})
}
