package media

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

func TestCopy(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRepository(database.New(pool))
	ctx := context.Background()

	t.Run("a copy is a pending upload of the new owner with its own object", func(t *testing.T) {
		ownerID, forwarderID := createTestUser(t, pool), createTestUser(t, pool)
		objects := &fakeObjects{}
		m := Module{repo: repo, storage: objects}
		source, err := repo.createPending(ctx, ownerID, KindChat, objectKey(KindChat, "image/png"), "image/png", 42, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.markReady(ctx, source.ID, ownerID, KindChat); err != nil {
			t.Fatal(err)
		}

		id, err := m.Copy(ctx, source.ID, forwarderID, KindChat)
		if err != nil {
			t.Fatalf("Copy() error = %v", err)
		}
		copied, err := repo.getOwnedPending(ctx, id, forwarderID, KindChat)
		if err != nil {
			t.Fatalf("copy is not a pending upload of the forwarder: %v", err)
		}
		if copied.ObjectKey == source.ObjectKey || copied.ContentType != "image/png" || copied.SizeBytes != 42 {
			t.Errorf("copy = %+v", copied)
		}
		if objects.copied[copied.ObjectKey] != source.ObjectKey {
			t.Errorf("copied objects = %v", objects.copied)
		}
	})

	t.Run("a copied file keeps its name and type", func(t *testing.T) {
		ownerID, forwarderID := createTestUser(t, pool), createTestUser(t, pool)
		objects := &fakeObjects{}
		m := Module{repo: repo, storage: objects}
		name := "slides.pptx"
		contentType := "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		source, err := repo.createPending(ctx, ownerID, KindChat, objectKey(KindChat, contentType), contentType, 42, &name)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.markReady(ctx, source.ID, ownerID, KindChat); err != nil {
			t.Fatal(err)
		}

		id, err := m.Copy(ctx, source.ID, forwarderID, KindChat)
		if err != nil {
			t.Fatalf("Copy() error = %v", err)
		}
		copied, err := repo.getOwnedPending(ctx, id, forwarderID, KindChat)
		if err != nil {
			t.Fatal(err)
		}
		if copied.FileName == nil || *copied.FileName != name || copied.ContentType != contentType {
			t.Errorf("copy = %+v", copied)
		}
		if !strings.HasSuffix(copied.ObjectKey, ".pptx") {
			t.Errorf("copy key = %s, want .pptx", copied.ObjectKey)
		}
		if objects.copied[copied.ObjectKey] != source.ObjectKey {
			t.Errorf("copied objects = %v", objects.copied)
		}
	})

	t.Run("media of another kind or not ready is not found", func(t *testing.T) {
		ownerID := createTestUser(t, pool)
		m := Module{repo: repo, storage: &fakeObjects{}}
		avatar := readyMedia(t, repo, ownerID)
		pending, err := repo.createPending(ctx, ownerID, KindChat, objectKey(KindChat, "image/png"), "image/png", 1, nil)
		if err != nil {
			t.Fatal(err)
		}

		for _, id := range []uuid.UUID{avatar.ID, pending.ID, uuid.New()} {
			if _, err := m.Copy(ctx, id, ownerID, KindChat); !errors.Is(err, ErrNotFound) {
				t.Errorf("Copy(%s) error = %v, want ErrNotFound", id, err)
			}
		}
	})
}

func TestCopyObject(t *testing.T) {
	storage := newMinioStorage(t)
	ctx := context.Background()

	body := []byte("chat image")
	source, key := objectKey(KindChat, "image/png"), objectKey(KindChat, "image/png")
	t.Cleanup(func() {
		_ = storage.deleteObject(context.Background(), source)
		_ = storage.deleteObject(context.Background(), key)
	})
	if err := storage.putObject(ctx, source, "image/png", body); err != nil {
		t.Fatal(err)
	}

	if err := storage.copyObject(ctx, source, key); err != nil {
		t.Fatalf("copyObject() error = %v", err)
	}
	size, contentType, err := storage.headObject(ctx, key)
	if err != nil || size != int64(len(body)) || contentType != "image/png" {
		t.Errorf("copy = %d %q %v", size, contentType, err)
	}
}
