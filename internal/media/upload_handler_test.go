package media

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newGuardedAPI(t *testing.T, pool *pgxpool.Pool) humatest.TestAPI {
	t.Helper()

	authModule, err := auth.New(pool, &config.Config{UsosConfigs: map[string]config.UsosCredentials{
		"umcs":  {BaseURL: "https://usos.test", ConsumerKey: "key", ConsumerSecret: "secret"},
		"umlub": {BaseURL: "https://usos.test", ConsumerKey: "key", ConsumerSecret: "secret"},
	}}, nil, nil, nil, nil, nil, jobs.NewRunner(pool, 1, 0))
	if err != nil {
		t.Fatalf("auth.New failed: %v", err)
	}

	_, api := humatest.New(t, httpapi.NewConfig(&config.Config{}))
	api.UseMiddleware(authModule.Guard(api))
	return api
}

func bearerFor(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) string {
	t.Helper()

	token := auth.GenerateSessionToken()
	hash := token.Hash()
	if _, err := auth.NewSessionRepository(database.New(pool)).CreateSession(context.Background(), userID, hash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	return "Authorization: Bearer " + token.String()
}

func TestUploadHandler(t *testing.T) {
	pool := setupTestDB(t)
	ownerID := createTestUser(t, pool)
	api := newGuardedAPI(t, pool)
	m := Module{storage: newTestStorage(t), repo: newRepository(database.New(pool))}
	m.Register(api)
	bearer := bearerFor(t, pool, ownerID)

	t.Run("creates a pending upload owned by the caller", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "avatar", "contentType": "image/png", "size": 2048})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}

		var body struct {
			MediaID   string    `json:"mediaId"`
			UploadURL string    `json:"uploadUrl"`
			ExpiresAt time.Time `json:"expiresAt"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if !strings.HasPrefix(body.UploadURL, "http://localhost:9000/uniezz-media/avatars/") || body.ExpiresAt.IsZero() {
			t.Errorf("unexpected upload %+v", body)
		}

		item, err := newRepository(database.New(pool)).getOwnedPending(context.Background(), uuid.MustParse(body.MediaID), ownerID, KindAvatar)
		if err != nil {
			t.Fatalf("expected a pending media row owned by the caller: %v", err)
		}
		if item.ContentType != "image/png" || item.SizeBytes != 2048 {
			t.Errorf("stored %q / %d, want image/png / 2048", item.ContentType, item.SizeBytes)
		}
	})

	t.Run("an avatar over the size limit is a 400", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "avatar", "contentType": "image/png", "size": 5<<20 + 1})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_upload")
	})

	t.Run("an unsupported content type is a 400", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "avatar", "contentType": "image/svg+xml", "size": 10})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_input")
	})

	t.Run("an exam PDF up to 20 MiB is accepted", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "exam", "contentType": "application/pdf", "size": 15 << 20})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("a dorm photo takes images only", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "dorm", "contentType": "image/webp", "size": 2 << 20})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}

		rec = api.Post("/media/uploads", bearer, map[string]any{"kind": "dorm", "contentType": "application/pdf", "size": 1024})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_upload")
	})

	t.Run("a PDF outside exam or an exam PDF over 20 MiB is a 400", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "feed", "contentType": "application/pdf", "size": 1024})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_upload")

		rec = api.Post("/media/uploads", bearer, map[string]any{"kind": "exam", "contentType": "application/pdf", "size": 25 << 20})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_upload")
	})

	t.Run("a chat file is stored with its cleaned name", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{
			"kind":        "chat",
			"contentType": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			"size":        20 << 20,
			"fileName":    "C:\\Users\\me\\<b>Notes</b> week 3.docx",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var body struct {
			MediaID   uuid.UUID `json:"mediaId"`
			UploadURL string    `json:"uploadUrl"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if !strings.Contains(body.UploadURL, "/chat/") || !strings.Contains(body.UploadURL, ".docx") {
			t.Errorf("upload URL = %s, want a chat .docx key", body.UploadURL)
		}
		item, err := newRepository(database.New(pool)).getOwnedPending(context.Background(), body.MediaID, ownerID, KindChat)
		if err != nil {
			t.Fatalf("expected a pending chat file: %v", err)
		}
		if item.FileName == nil || *item.FileName != "Notes week 3.docx" {
			t.Errorf("file name = %v, want Notes week 3.docx", item.FileName)
		}
	})

	t.Run("a chat file without a name is a 400", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "chat", "contentType": "application/zip", "size": 1024})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_upload")
	})

	t.Run("a chat file over 20 MiB is a 400", func(t *testing.T) {
		rec := api.Post("/media/uploads", bearer, map[string]any{"kind": "chat", "contentType": "text/plain", "size": 20<<20 + 1, "fileName": "a.txt"})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_upload")
	})

	t.Run("a file cannot be an avatar, a banner or a feed image", func(t *testing.T) {
		for _, kind := range []string{"avatar", "banner", "feed"} {
			rec := api.Post("/media/uploads", bearer, map[string]any{"kind": kind, "contentType": "application/zip", "size": 1024, "fileName": "a.zip"})
			expectError(t, rec.Code, rec.Body.Bytes(), http.StatusBadRequest, "invalid_upload")
		}
	})

	t.Run("no session is a 401", func(t *testing.T) {
		rec := api.Post("/media/uploads", map[string]any{"kind": "avatar", "contentType": "image/png", "size": 10})
		expectError(t, rec.Code, rec.Body.Bytes(), http.StatusUnauthorized, "unauthorized")
	})
}

func expectError(t *testing.T, gotStatus int, body []byte, wantStatus int, wantCode string) {
	t.Helper()

	if gotStatus != wantStatus {
		t.Fatalf("expected %d, got %d: %s", wantStatus, gotStatus, body)
	}
	var e struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil || e.Error != wantCode {
		t.Errorf(`expected {"error":%q}, got %s`, wantCode, body)
	}
}
