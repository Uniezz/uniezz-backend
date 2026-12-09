package housing

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAnnouncePhotos(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("posts the dorm name and how many photos wait", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), map[string]any{"name": "DS Announce " + uuid.NewString()[:8]})
		e.proposal(t, e.student(t), dorm.ID)
		before := len(e.moderators.sent())

		if err := e.module.announcePhotos(ctx, AnnouncePhotosArgs{DormID: dorm.ID, Added: 3}); err != nil {
			t.Fatalf("announcePhotos: %v", err)
		}
		sent := e.moderators.sent()[before:]
		if len(sent) != 1 || !strings.HasPrefix(sent[0], "📷 3 new photos of "+dorm.Name+" wait for approval · ") {
			t.Errorf("sent = %q", sent)
		}
	})

	t.Run("a dorm that is gone is not announced", func(t *testing.T) {
		before := len(e.moderators.sent())
		if err := e.module.announcePhotos(ctx, AnnouncePhotosArgs{DormID: uuid.New(), Added: 1}); err != nil {
			t.Fatalf("announcePhotos: %v", err)
		}
		if sent := e.moderators.sent()[before:]; len(sent) != 0 {
			t.Errorf("sent = %q, want none", sent)
		}
	})

	t.Run("a failed send is returned so the job retries", func(t *testing.T) {
		dorm := e.dorm(t, e.moderator(t), nil)
		e.proposal(t, e.student(t), dorm.ID)
		failure := errors.New("telegram is down")
		e.moderators.mu.Lock()
		e.moderators.err = failure
		e.moderators.mu.Unlock()
		t.Cleanup(func() {
			e.moderators.mu.Lock()
			e.moderators.err = nil
			e.moderators.mu.Unlock()
		})

		if err := e.module.announcePhotos(ctx, AnnouncePhotosArgs{DormID: dorm.ID, Added: 1}); !errors.Is(err, failure) {
			t.Errorf("err = %v, want %v", err, failure)
		}
	})
}

func TestPhotosText(t *testing.T) {
	if got := photosText("DS Femina", 1, 4); got != "📷 1 new photo of DS Femina waits for approval · 4 pending in total" {
		t.Errorf("one photo: %q", got)
	}
}
