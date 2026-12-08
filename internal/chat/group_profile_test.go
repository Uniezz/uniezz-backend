package chat

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func (e *testEnv) groupAvatarID(t *testing.T, conversationID uuid.UUID) *uuid.UUID {
	t.Helper()
	var id *uuid.UUID
	if err := e.pool.QueryRow(context.Background(), "SELECT avatar_media_id FROM chat_conversations WHERE id = $1", conversationID).Scan(&id); err != nil {
		t.Fatalf("read group photo: %v", err)
	}
	return id
}

func TestGroupProfile(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a new group and a direct conversation have no photo or description", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		direct := e.direct(t, owner, b)

		for _, c := range []Conversation{group, e.conversation(t, owner, direct.ID)} {
			if c.AvatarURL != nil || c.Description != nil {
				t.Errorf("%s conversation: avatarUrl %v, description %v, want null", c.Kind, c.AvatarURL, c.Description)
			}
		}
	})

	t.Run("the owner sets, keeps and clears the description", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()

		set := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"description": " <b>Notes</b> for\nyear 1 "}), http.StatusOK)
		if set.Description == nil || *set.Description != "Notes for\nyear 1" || set.Name == nil || *set.Name != "Group" {
			t.Errorf("set = description %v, name %v", set.Description, set.Name)
		}
		same := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"description": "Notes for\nyear 1"}), http.StatusOK)
		if same.LastSeq != set.LastSeq {
			t.Errorf("sending the current description added a message: lastSeq %d, want %d", same.LastSeq, set.LastSeq)
		}
		seen := decode[Conversation](t, e.api.Get(url, b.bearer), http.StatusOK)
		if seen.Description == nil || *seen.Description != "Notes for\nyear 1" {
			t.Errorf("member sees description %v", seen.Description)
		}

		cleared := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"description": " "}), http.StatusOK)
		if cleared.Description != nil {
			t.Errorf("cleared description = %q", *cleared.Description)
		}
		again := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"description": ""}), http.StatusOK)
		if again.LastSeq != cleared.LastSeq {
			t.Errorf("clearing an empty description added a message")
		}

		history := e.history(t, b, group.ID, "limit=50").Items
		if events := systemEvents(history); !slices.Equal(events, []string{"description_removed", "description_changed", "group_created"}) {
			t.Errorf("events = %v", events)
		}
		params, _ := history[1].Payload["params"].(map[string]any)
		if got := params["description"]; got != "Notes for\nyear 1" {
			t.Errorf("description_changed params = %v", got)
		}
	})

	t.Run("a description over 500 characters is rejected", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()

		expectError(t, e.api.Patch(url, owner.bearer, map[string]any{"description": strings.Repeat("ł", maxDescriptionLength+1)}), http.StatusBadRequest, "invalid_input")
		decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"description": strings.Repeat("ł", maxDescriptionLength)}), http.StatusOK)
	})

	t.Run("one request changes the name and the description together", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)

		changed := decode[Conversation](t, e.api.Patch("/chat/conversations/"+group.ID.String(), owner.bearer,
			map[string]any{"name": "Renamed", "description": "About"}), http.StatusOK)
		if *changed.Name != "Renamed" || *changed.Description != "About" || changed.LastSeq != group.LastSeq+2 {
			t.Errorf("changed = %+v", changed)
		}
		if events := systemEvents(e.history(t, b, group.ID, "limit=50").Items); !slices.Equal(events, []string{"description_changed", "renamed", "group_created"}) {
			t.Errorf("events = %v", events)
		}
	})

	t.Run("the owner sets a photo, and replacing it deletes the old one", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()
		first := e.pendingGroupAvatar(t, owner)

		set := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": first}), http.StatusOK)
		if set.AvatarURL == nil || *set.AvatarURL != "https://media.test/group-avatars/"+first.String()+".png" {
			t.Errorf("avatarUrl = %v", set.AvatarURL)
		}
		if status := e.mediaStatus(t, first); status != "ready" {
			t.Errorf("photo status = %s, want ready", status)
		}
		same := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": first}), http.StatusOK)
		if same.LastSeq != set.LastSeq || e.media.wasDeleted(first) {
			t.Errorf("sending the current photo again changed something")
		}

		second := e.pendingGroupAvatar(t, owner)
		replaced := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": second}), http.StatusOK)
		if replaced.AvatarURL == nil || !strings.Contains(*replaced.AvatarURL, second.String()) {
			t.Errorf("avatarUrl = %v", replaced.AvatarURL)
		}
		if !e.media.wasDeleted(first) || e.mediaStatus(t, first) != "gone" {
			t.Errorf("old photo not deleted: %s", e.mediaStatus(t, first))
		}
		if events := systemEvents(e.history(t, b, group.ID, "limit=50").Items); !slices.Equal(events, []string{"avatar_changed", "avatar_changed", "group_created"}) {
			t.Errorf("events = %v", events)
		}
	})

	t.Run("a photo that is someone else's, not uploaded or of another kind is rejected", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()
		othersPhoto := e.pendingGroupAvatar(t, b)
		chatImage := e.pendingImage(t, owner)

		for _, id := range []uuid.UUID{othersPhoto, chatImage, uuid.New()} {
			expectError(t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": id}), http.StatusBadRequest, "invalid_avatar")
		}
		if status := e.mediaStatus(t, othersPhoto); status != "pending" {
			t.Errorf("someone else's upload = %s, want pending", status)
		}

		used := e.pendingGroupAvatar(t, owner)
		decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": used}), http.StatusOK)
		other := e.group(t, owner, "Other", b)
		expectError(t, e.api.Patch("/chat/conversations/"+other.ID.String(), owner.bearer, map[string]any{"avatarMediaId": used}), http.StatusBadRequest, "invalid_avatar")
		if got := e.groupAvatarID(t, group.ID); got == nil || *got != used {
			t.Errorf("group photo = %v, want %s", got, used)
		}
	})

	t.Run("a rejected change leaves the photo and the other fields as they were", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()

		expectError(t, e.api.Patch(url, owner.bearer, map[string]any{"name": "Renamed", "avatarMediaId": uuid.New()}), http.StatusBadRequest, "invalid_avatar")
		if c := e.conversation(t, owner, group.ID); *c.Name != "Group" || c.LastSeq != group.LastSeq {
			t.Errorf("name %q lastSeq %d after a rejected change", *c.Name, c.LastSeq)
		}
	})

	t.Run("only the owner changes the photo or the description", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()
		stranger := e.user(t)
		photo := e.pendingGroupAvatar(t, b)

		expectError(t, e.api.Patch(url, b.bearer, map[string]any{"description": "Mine"}), http.StatusForbidden, "forbidden")
		expectError(t, e.api.Patch(url, b.bearer, map[string]any{"avatarMediaId": photo}), http.StatusForbidden, "forbidden")
		expectError(t, e.api.Delete(url+"/avatar", b.bearer), http.StatusForbidden, "forbidden")
		expectError(t, e.api.Patch(url, stranger.bearer, map[string]any{"description": "Mine"}), http.StatusNotFound, "not_found")
		expectError(t, e.api.Delete(url+"/avatar", stranger.bearer), http.StatusNotFound, "not_found")

		if status := e.mediaStatus(t, photo); status != "pending" {
			t.Errorf("a member's rejected photo = %s, want pending", status)
		}
		if c := e.conversation(t, owner, group.ID); c.Description != nil || c.LastSeq != group.LastSeq {
			t.Errorf("group changed: %+v", c)
		}
	})

	t.Run("a direct conversation has no photo or description to set", func(t *testing.T) {
		a, b := e.friends(t)
		direct := e.direct(t, a, b)
		url := "/chat/conversations/" + direct.ID.String()

		expectError(t, e.api.Patch(url, a.bearer, map[string]any{"description": "Us"}), http.StatusBadRequest, "invalid_input")
		expectError(t, e.api.Delete(url+"/avatar", a.bearer), http.StatusBadRequest, "invalid_input")
	})

	t.Run("removing the photo deletes it and removing it again succeeds", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()
		photo := e.pendingGroupAvatar(t, owner)
		decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": photo}), http.StatusOK)

		for range 2 {
			if rec := e.api.Delete(url+"/avatar", owner.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("remove photo: %d %s", rec.Code, rec.Body.String())
			}
		}
		if c := e.conversation(t, b, group.ID); c.AvatarURL != nil {
			t.Errorf("avatarUrl = %v after removal", *c.AvatarURL)
		}
		if e.mediaStatus(t, photo) != "gone" {
			t.Errorf("removed photo = %s, want gone", e.mediaStatus(t, photo))
		}
		if events := systemEvents(e.history(t, b, group.ID, "limit=50").Items); !slices.Equal(events, []string{"avatar_removed", "avatar_changed", "group_created"}) {
			t.Errorf("events = %v", events)
		}
	})

	t.Run("a photo removed by a moderator disappears from the group", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()
		photo := e.pendingGroupAvatar(t, owner)
		decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": photo}), http.StatusOK)

		if _, err := e.pool.Exec(context.Background(), "UPDATE media SET status = 'removed' WHERE id = $1", photo); err != nil {
			t.Fatal(err)
		}
		if c := e.conversation(t, b, group.ID); c.AvatarURL != nil {
			t.Errorf("avatarUrl = %v after moderator removal", *c.AvatarURL)
		}

		next := e.pendingGroupAvatar(t, owner)
		replaced := decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": next}), http.StatusOK)
		if replaced.AvatarURL == nil {
			t.Errorf("a new photo after a removed one is not shown")
		}
	})

	t.Run("deleting the group deletes its photo", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()
		photo := e.pendingGroupAvatar(t, owner)
		decode[Conversation](t, e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": photo}), http.StatusOK)

		for _, u := range []testUser{b, owner} {
			if rec := e.api.Delete(url+"/members/me", u.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("leave: %d %s", rec.Code, rec.Body.String())
			}
		}
		if !e.media.wasDeleted(photo) || e.mediaStatus(t, photo) != "gone" {
			t.Errorf("photo of a deleted group = %s, want gone", e.mediaStatus(t, photo))
		}
	})

	t.Run("two photos sent at once leave one set and the other deleted", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		url := "/chat/conversations/" + group.ID.String()
		photos := []uuid.UUID{e.pendingGroupAvatar(t, owner), e.pendingGroupAvatar(t, owner)}

		var wg sync.WaitGroup
		codes := make([]int, len(photos))
		for i, photo := range photos {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[i] = e.api.Patch(url, owner.bearer, map[string]any{"avatarMediaId": photo}).Code
			}()
		}
		wg.Wait()

		if codes[0] != http.StatusOK || codes[1] != http.StatusOK {
			t.Fatalf("codes = %v", codes)
		}
		set := e.groupAvatarID(t, group.ID)
		if set == nil || !slices.Contains(photos, *set) {
			t.Fatalf("group photo = %v", set)
		}
		for _, photo := range photos {
			want := "gone"
			if photo == *set {
				want = "ready"
			}
			if got := e.mediaStatus(t, photo); got != want {
				t.Errorf("photo %s = %s, want %s", photo, got, want)
			}
		}
	})
}

func TestReportGroupTarget(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a member reports a group with its name, description and photo, owned by its owner", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		photo := e.pendingGroupAvatar(t, owner)
		decode[Conversation](t, e.api.Patch("/chat/conversations/"+group.ID.String(), owner.bearer,
			map[string]any{"description": "About", "avatarMediaId": photo}), http.StatusOK)

		ownerID, snapshot, err := e.module.ReportTarget(context.Background(), b.id, reportTargetGroup, group.ID)
		if err != nil {
			t.Fatal(err)
		}
		if ownerID != owner.id {
			t.Errorf("owner = %s, want %s", ownerID, owner.id)
		}
		description, _ := snapshot["description"].(*string)
		avatarURL, _ := snapshot["avatarUrl"].(*string)
		if description == nil || *description != "About" || avatarURL == nil {
			t.Errorf("snapshot = %v", snapshot)
		}
	})

	t.Run("a stranger or a direct conversation is not found", func(t *testing.T) {
		owner, b := e.friends(t)
		group := e.group(t, owner, "Group", b)
		direct := e.direct(t, owner, b)

		if _, _, err := e.module.ReportTarget(context.Background(), e.user(t).id, reportTargetGroup, group.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("stranger: err = %v, want ErrNotFound", err)
		}
		if _, _, err := e.module.ReportTarget(context.Background(), owner.id, reportTargetGroup, direct.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("direct: err = %v, want ErrNotFound", err)
		}
	})
}
