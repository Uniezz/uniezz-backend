package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

type testUniversity struct {
	id   string
	city string
}

func (e *testEnv) university(t *testing.T) testUniversity {
	t.Helper()
	u := testUniversity{id: "t-" + uuid.NewString()[:8], city: "City " + uuid.NewString()[:8]}
	_, err := e.pool.Exec(context.Background(),
		"INSERT INTO universities (id, name, auth_type, position, city) VALUES ($1, 'Test University', 'OTP', 999, $2)", u.id, u.city)
	if err != nil {
		t.Fatalf("create university: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.pool.Exec(ctx, `
			DELETE FROM chat_conversations WHERE id IN (
				SELECT conversation_id FROM chat_auto_groups
				WHERE (scope = $1 AND key = $2) OR (scope = $3 AND key = $4)
				   OR (scope = $5 AND key IN (SELECT id::text FROM programmes WHERE university_id = $2)))`,
			scopeUniversity, u.id, scopeCity, u.city, scopeProgramme)
		_, _ = e.pool.Exec(ctx, "DELETE FROM universities WHERE id = $1", u.id)
	})
	return u
}

func (e *testEnv) programme(t *testing.T, u testUniversity, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := e.pool.QueryRow(context.Background(),
		"INSERT INTO programmes (university_id, name, level) VALUES ($1, $2, 'first_cycle') RETURNING id", u.id, name).Scan(&id)
	if err != nil {
		t.Fatalf("create programme: %v", err)
	}
	return id
}

func (e *testEnv) student(t *testing.T, u testUniversity) testUser {
	t.Helper()
	s := e.user(t)
	_, err := e.pool.Exec(context.Background(),
		"UPDATE users SET university_id = $2, onboarded_at = NOW() WHERE id = $1", s.id, u.id)
	if err != nil {
		t.Fatalf("onboard student: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `
			DELETE FROM chat_members WHERE user_id = $1
			  AND conversation_id IN (SELECT conversation_id FROM chat_auto_groups WHERE scope = $2)`, s.id, scopeEveryone)
	})
	return s
}

func (e *testEnv) study(t *testing.T, s testUser, programmeID uuid.UUID) {
	t.Helper()
	_, err := e.pool.Exec(context.Background(),
		"INSERT INTO student_programmes (user_id, programme_id, faculty_name, programme_name) VALUES ($1, $2, 'Wydział', 'Kierunek')", s.id, programmeID)
	if err != nil {
		t.Fatalf("add programme: %v", err)
	}
}

func (e *testEnv) join(t *testing.T, s testUser, programmeID *uuid.UUID) {
	t.Helper()
	if err := e.module.joinAutoGroups(context.Background(), JoinAutoGroupsArgs{UserID: s.id, ProgrammeID: programmeID}); err != nil {
		t.Fatalf("join auto groups: %v", err)
	}
}

type autoMembership struct {
	ConversationID uuid.UUID
	Muted          bool
	Role           Role
}

func (e *testEnv) autoGroupOf(t *testing.T, s testUser, scope autoScope, key string) *autoMembership {
	t.Helper()
	var m autoMembership
	err := e.pool.QueryRow(context.Background(), `
		SELECT g.conversation_id, m.muted, m.role
		FROM chat_auto_groups g
		JOIN chat_members m ON m.conversation_id = g.conversation_id AND m.user_id = $1
		WHERE g.scope = $2 AND g.key = $3`, s.id, scope, key).Scan(&m.ConversationID, &m.Muted, &m.Role)
	if err != nil {
		return nil
	}
	return &m
}

func (e *testEnv) joinedPushes(s testUser) []push.SendArgs {
	var out []push.SendArgs
	for _, n := range e.push.notices() {
		if n.Event == push.EventGroupJoined && n.RecipientIDs[0] == s.id {
			out = append(out, n)
		}
	}
	return out
}

func (e *testEnv) systemEvents(t *testing.T, conversationID uuid.UUID) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(),
		"SELECT payload FROM chat_messages WHERE conversation_id = $1 AND kind = 'system' ORDER BY seq", conversationID)
	if err != nil {
		t.Fatalf("list system messages: %v", err)
	}
	defer rows.Close()
	var events []string
	for rows.Next() {
		var payload systemPayload
		if err := rows.Scan(&payload); err != nil {
			t.Fatalf("scan system message: %v", err)
		}
		events = append(events, string(payload.Event))
	}
	return events
}

func TestJoinAutoGroups(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a new student is in the uniezz, city and university groups, muted", func(t *testing.T) {
		u := e.university(t)
		s := e.student(t, u)

		e.join(t, s, nil)

		for _, tc := range []struct {
			scope autoScope
			key   string
		}{{scopeEveryone, ""}, {scopeCity, u.city}, {scopeUniversity, u.id}} {
			m := e.autoGroupOf(t, s, tc.scope, tc.key)
			if m == nil {
				t.Fatalf("not in the %s group", tc.scope)
			}
			if !m.Muted || m.Role != RoleMember {
				t.Errorf("%s membership = %+v, want muted member", tc.scope, m)
			}
		}
		university := e.autoGroupOf(t, s, scopeUniversity, u.id)
		if events := e.systemEvents(t, university.ConversationID); len(events) != 0 {
			t.Errorf("system messages in a big group = %v, want none", events)
		}
		pushes := e.joinedPushes(s)
		if len(pushes) != 1 || *pushes[0].ConversationID != university.ConversationID || *pushes[0].GroupName != "Test University" {
			t.Errorf("pushes = %+v, want one for the university group", pushes)
		}
	})

	t.Run("a programme nobody has yet gets a group with the student as its first member", func(t *testing.T) {
		u := e.university(t)
		programmeID := e.programme(t, u, "Informatyka")
		s := e.student(t, u)
		e.study(t, s, programmeID)

		e.join(t, s, nil)

		m := e.autoGroupOf(t, s, scopeProgramme, programmeID.String())
		if m == nil {
			t.Fatal("not in the programme group")
		}
		if m.Muted {
			t.Error("programme group joined muted")
		}
		c := e.conversation(t, s, m.ConversationID)
		want := "Informatyka · " + strings.ToUpper(u.id) + " · I st."
		if c.Name == nil || *c.Name != want {
			t.Errorf("name = %v, want %q", c.Name, want)
		}
		if events := e.systemEvents(t, m.ConversationID); len(events) != 1 || events[0] != string(systemMemberJoined) {
			t.Errorf("system messages = %v, want one member_joined", events)
		}
		pushes := e.joinedPushes(s)
		if len(pushes) != 1 || *pushes[0].ConversationID != m.ConversationID {
			t.Errorf("pushes = %+v, want one for the programme group", pushes)
		}
	})

	t.Run("a second student joins the group the first one started", func(t *testing.T) {
		u := e.university(t)
		programmeID := e.programme(t, u, "Biologia")
		first, second := e.student(t, u), e.student(t, u)
		e.study(t, first, programmeID)
		e.join(t, first, nil)
		e.study(t, second, programmeID)

		e.join(t, second, &programmeID)

		a, b := e.autoGroupOf(t, first, scopeProgramme, programmeID.String()), e.autoGroupOf(t, second, scopeProgramme, programmeID.String())
		if a == nil || b == nil || a.ConversationID != b.ConversationID {
			t.Fatalf("memberships = %+v, %+v, want the same group", a, b)
		}
		if e.autoGroupOf(t, second, scopeUniversity, u.id) != nil {
			t.Error("adding a programme joined the university group too")
		}
		if events := e.systemEvents(t, a.ConversationID); len(events) != 2 {
			t.Errorf("system messages = %v, want two member_joined", events)
		}
	})

	t.Run("joining again changes nothing and pushes nothing", func(t *testing.T) {
		u := e.university(t)
		s := e.student(t, u)
		e.join(t, s, nil)

		e.join(t, s, nil)

		if pushes := e.joinedPushes(s); len(pushes) != 1 {
			t.Errorf("pushes = %d, want 1", len(pushes))
		}
	})

	t.Run("a student who has not onboarded joins nothing", func(t *testing.T) {
		u := e.university(t)
		s := e.student(t, u)
		if _, err := e.pool.Exec(ctx, "UPDATE users SET onboarded_at = NULL WHERE id = $1", s.id); err != nil {
			t.Fatal(err)
		}

		e.join(t, s, nil)

		if e.autoGroupOf(t, s, scopeUniversity, u.id) != nil || len(e.joinedPushes(s)) != 0 {
			t.Error("a student who has not onboarded joined a group")
		}
	})

	t.Run("the student is told on the stream which groups they joined", func(t *testing.T) {
		u := e.university(t)
		s := e.student(t, u)
		sub, err := e.module.hub.subscribe(s.id, s.sessionID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.module.hub.unsubscribe(sub) })

		e.join(t, s, nil)

		scopes := map[autoScope]bool{}
		for len(sub.events) > 0 {
			frame := string(<-sub.events)
			if !strings.HasPrefix(frame, "event: group.joined\n") {
				continue
			}
			var got groupJoinedEvent
			if err := json.Unmarshal([]byte(strings.TrimSpace(strings.SplitN(frame, "data: ", 2)[1])), &got); err != nil {
				t.Fatal(err)
			}
			scopes[got.Scope] = true
		}
		if !scopes[scopeEveryone] || !scopes[scopeCity] || !scopes[scopeUniversity] {
			t.Errorf("group.joined scopes = %v", scopes)
		}
	})

	t.Run("two students starting the same programme at once share one group", func(t *testing.T) {
		u := e.university(t)
		programmeID := e.programme(t, u, "Chemia")
		students := []testUser{e.student(t, u), e.student(t, u), e.student(t, u)}
		for _, s := range students {
			e.study(t, s, programmeID)
		}

		var wg sync.WaitGroup
		errs := make([]error, len(students))
		for i, s := range students {
			wg.Go(func() {
				errs[i] = e.module.joinAutoGroups(ctx, JoinAutoGroupsArgs{UserID: s.id, ProgrammeID: &programmeID})
			})
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}

		groups := e.countRows(t, "SELECT COUNT(*) FROM chat_auto_groups WHERE scope = $1 AND key = $2", scopeProgramme, programmeID.String())
		members := e.countRows(t, `
			SELECT COUNT(*) FROM chat_members m JOIN chat_auto_groups g ON g.conversation_id = m.conversation_id
			WHERE g.scope = $1 AND g.key = $2`, scopeProgramme, programmeID.String())
		if groups != 1 || members != len(students) {
			t.Errorf("groups = %d, members = %d, want 1 and %d", groups, members, len(students))
		}
	})

	t.Run("nobody can rename an automatic group", func(t *testing.T) {
		u := e.university(t)
		s := e.student(t, u)
		e.join(t, s, nil)
		m := e.autoGroupOf(t, s, scopeUniversity, u.id)

		rec := e.api.Patch("/chat/conversations/"+m.ConversationID.String(), s.bearer, map[string]any{"name": "Mine"})
		expectError(t, rec, http.StatusForbidden, "forbidden")
	})

	t.Run("a student who left a group is not put back", func(t *testing.T) {
		u := e.university(t)
		s := e.student(t, u)
		e.join(t, s, nil)
		m := e.autoGroupOf(t, s, scopeUniversity, u.id)

		rec := e.api.Delete("/chat/conversations/"+m.ConversationID.String()+"/members/me", s.bearer)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("leave: %d %s", rec.Code, rec.Body.String())
		}
		e.join(t, s, nil)

		if e.autoGroupOf(t, s, scopeUniversity, u.id) != nil {
			t.Error("put back into the university group")
		}
		if e.countRows(t, "SELECT COUNT(*) FROM chat_conversations WHERE id = $1", m.ConversationID) != 1 {
			t.Error("the last member leaving deleted the automatic group")
		}
		if events := e.systemEvents(t, m.ConversationID); len(events) != 0 {
			t.Errorf("system messages = %v, want none", events)
		}
	})

	t.Run("adding the programme again puts a student back into its group", func(t *testing.T) {
		u := e.university(t)
		programmeID := e.programme(t, u, "Fizyka")
		s := e.student(t, u)
		e.study(t, s, programmeID)
		e.join(t, s, nil)
		m := e.autoGroupOf(t, s, scopeProgramme, programmeID.String())
		if rec := e.api.Delete("/chat/conversations/"+m.ConversationID.String()+"/members/me", s.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("leave: %d", rec.Code)
		}
		e.join(t, s, nil)
		if e.autoGroupOf(t, s, scopeProgramme, programmeID.String()) != nil {
			t.Fatal("put back without adding the programme")
		}

		e.join(t, s, &programmeID)

		if e.autoGroupOf(t, s, scopeProgramme, programmeID.String()) == nil {
			t.Error("not back in the programme group")
		}
		want := []string{string(systemMemberJoined), string(systemMemberLeft), string(systemMemberJoined)}
		if got := e.systemEvents(t, m.ConversationID); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("system messages = %v, want %v", got, want)
		}
	})

	t.Run("a student who has not verified can mute, read and leave a group they were put into", func(t *testing.T) {
		u := e.university(t)
		s := e.student(t, u)
		if _, err := e.pool.Exec(ctx, "UPDATE users SET verified_at = NULL, verified_by = NULL WHERE id = $1", s.id); err != nil {
			t.Fatal(err)
		}
		e.join(t, s, nil)
		m := e.autoGroupOf(t, s, scopeUniversity, u.id)
		path := "/chat/conversations/" + m.ConversationID.String()

		if rec := e.api.Post(path+"/messages", s.bearer, keyHeader(uuid.New()), map[string]any{"body": "hej"}); rec.Code != http.StatusForbidden {
			t.Errorf("send: %d, want 403", rec.Code)
		}
		if rec := e.api.Patch(path+"/me", s.bearer, map[string]any{"muted": false}); rec.Code != http.StatusOK {
			t.Errorf("unmute: %d %s", rec.Code, rec.Body.String())
		}
		if rec := e.api.Put(path+"/read", s.bearer, map[string]any{"seq": 0}); rec.Code >= 300 {
			t.Errorf("read: %d %s", rec.Code, rec.Body.String())
		}
		if rec := e.api.Delete(path+"/members/me", s.bearer); rec.Code != http.StatusNoContent {
			t.Errorf("leave: %d %s", rec.Code, rec.Body.String())
		}
	})
}
