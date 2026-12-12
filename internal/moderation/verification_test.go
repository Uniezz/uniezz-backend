package moderation

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fakeMedia writes real media rows, which verification_requests refers to.
type fakeMedia struct {
	pool    *pgxpool.Pool
	mu      sync.Mutex
	deleted map[uuid.UUID]bool
}

func (f *fakeMedia) Claim(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error {
	var n int
	err := f.pool.QueryRow(ctx, `UPDATE media SET status = 'ready' WHERE id = $1 AND owner_user_id = $2 AND kind = $3 AND status = 'pending' RETURNING 1`,
		mediaID, ownerUserID, kind).Scan(&n)
	if err != nil {
		return media.ErrNotFound
	}
	return nil
}

func (f *fakeMedia) URLOrNil(_ context.Context, ref *media.Ref) *string {
	if ref == nil {
		return nil
	}
	url := "https://media.test/" + ref.ObjectKey
	return &url
}

func (f *fakeMedia) MarkDeleting(ctx context.Context, mediaID uuid.UUID) error {
	_, err := f.pool.Exec(ctx, `UPDATE media SET status = 'deleting' WHERE id = $1`, mediaID)
	return err
}

func (f *fakeMedia) Delete(ctx context.Context, mediaID uuid.UUID) error {
	f.mu.Lock()
	f.deleted[mediaID] = true
	f.mu.Unlock()
	_, err := f.pool.Exec(ctx, `DELETE FROM media WHERE id = $1`, mediaID)
	return err
}

func (e *testEnv) unverifiedUser(t *testing.T) testUser {
	t.Helper()
	u := e.user(t)
	if _, err := e.pool.Exec(context.Background(), "UPDATE users SET email = NULL, verified_at = NULL, verified_by = NULL WHERE id = $1", u.id); err != nil {
		t.Fatalf("unverify user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM rate_limits WHERE key = $1", "verification:"+u.id.String())
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM jobs WHERE kind = $1", AnnounceVerificationArgs{}.Kind())
	})
	return u
}

func (e *testEnv) studentIDPhoto(t *testing.T, owner testUser) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := e.pool.QueryRow(context.Background(), `
		INSERT INTO media (owner_user_id, kind, object_key, content_type, size_bytes)
		VALUES ($1, 'student_id', $2, 'image/jpeg', 100) RETURNING id`, owner.id, "student-ids/"+uuid.NewString()+".jpg").Scan(&id)
	if err != nil {
		t.Fatalf("create media: %v", err)
	}
	t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), "DELETE FROM media WHERE id = $1", id) })
	return id
}

func (e *testEnv) requestVerification(t *testing.T, u testUser) VerificationRequest {
	t.Helper()
	rec := e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": e.studentIDPhoto(t, u)})
	return decode[VerificationRequest](t, rec, http.StatusCreated)
}

func (e *testEnv) verified(t *testing.T, u testUser) bool {
	t.Helper()
	var ok bool
	if err := e.pool.QueryRow(context.Background(), "SELECT verified_at IS NOT NULL FROM users WHERE id = $1", u.id).Scan(&ok); err != nil {
		t.Fatalf("read verified: %v", err)
	}
	return ok
}

func (e *testEnv) pushed(userID uuid.UUID, event push.Event) bool {
	e.push.mu.Lock()
	defer e.push.mu.Unlock()
	return slices.ContainsFunc(e.push.sent, func(a push.SendArgs) bool {
		return a.Event == event && slices.Contains(a.RecipientIDs, userID)
	})
}

func TestVerification(t *testing.T) {
	t.Run("an unverified student sends a photo and sees the request pending", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)

		created := e.requestVerification(t, u)

		got := decode[VerificationRequest](t, e.api.Get("/moderation/verifications/me", u.bearer), http.StatusOK)
		if got.ID != created.ID || got.Status != VerificationPending || got.Reason != nil {
			t.Errorf("unexpected request %+v", got)
		}
	})

	t.Run("a second request while one is pending is 409", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		e.requestVerification(t, u)

		rec := e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": e.studentIDPhoto(t, u)})
		expectError(t, rec, http.StatusConflict, "verification_pending")
	})

	t.Run("a photo sent while a request is pending is deleted", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		e.requestVerification(t, u)
		photo := e.studentIDPhoto(t, u)

		expectError(t, e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": photo}), http.StatusConflict, "verification_pending")
		if !e.media.deleted[photo] {
			t.Error("expected the rejected photo to be deleted")
		}
	})

	t.Run("a verified student cannot send a request", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.user(t)

		rec := e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": e.studentIDPhoto(t, u)})
		expectError(t, rec, http.StatusConflict, "already_verified")
	})

	t.Run("a photo of another student is 400 invalid_photo", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)

		rec := e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": e.studentIDPhoto(t, e.user(t))})
		expectError(t, rec, http.StatusBadRequest, "invalid_photo")
	})

	t.Run("a student without a request gets 404", func(t *testing.T) {
		e := newTestEnv(t)

		expectError(t, e.api.Get("/moderation/verifications/me", e.unverifiedUser(t).bearer), http.StatusNotFound, "not_found")
	})

	t.Run("approving verifies the student, deletes the photo and notifies them", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		mod := e.staff(t, auth.RoleModerator)
		photo := e.studentIDPhoto(t, u)
		created := decode[VerificationRequest](t, e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": photo}), http.StatusCreated)

		list := decode[listVerificationsOutputBody](t, e.api.Get("/moderation/verifications?limit=50", mod.bearer), http.StatusOK)
		if !slices.ContainsFunc(list.Items, func(q QueuedVerification) bool { return q.ID == created.ID && q.PhotoURL != nil }) {
			t.Fatalf("expected the request with a photo in the queue, got %+v", list.Items)
		}

		rec := e.api.Put("/moderation/verifications/"+created.ID.String()+"/decision", mod.bearer, map[string]any{"status": "approved"})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if !e.verified(t, u) {
			t.Error("expected the student to be verified")
		}
		if !e.media.deleted[photo] {
			t.Error("expected the photo to be deleted")
		}
		if !e.pushed(u.id, push.EventVerificationApproved) {
			t.Error("expected an approval push")
		}
		rec = e.api.Put("/moderation/verifications/"+created.ID.String()+"/decision", mod.bearer, map[string]any{"status": "declined", "reason": "unreadable"})
		expectError(t, rec, http.StatusConflict, "verification_decided")
	})

	t.Run("the front and back of the student ID make one request, and deciding deletes both", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		mod := e.staff(t, auth.RoleModerator)
		front, back := e.studentIDPhoto(t, u), e.studentIDPhoto(t, u)
		created := decode[VerificationRequest](t, e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": front, "backMediaId": back}), http.StatusCreated)

		list := decode[listVerificationsOutputBody](t, e.api.Get("/moderation/verifications?limit=50", mod.bearer), http.StatusOK)
		i := slices.IndexFunc(list.Items, func(q QueuedVerification) bool { return q.ID == created.ID })
		if i < 0 || list.Items[i].PhotoURL == nil || list.Items[i].BackPhotoURL == nil || *list.Items[i].PhotoURL == *list.Items[i].BackPhotoURL {
			t.Fatalf("expected one request with both photos in the queue, got %+v", list.Items)
		}

		rec := e.api.Put("/moderation/verifications/"+created.ID.String()+"/decision", mod.bearer, map[string]any{"status": "approved"})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if !e.media.deleted[front] || !e.media.deleted[back] {
			t.Error("expected both photos to be deleted")
		}
	})

	t.Run("the same photo as front and back is 400 invalid_photo", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		photo := e.studentIDPhoto(t, u)

		rec := e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": photo, "backMediaId": photo})
		expectError(t, rec, http.StatusBadRequest, "invalid_photo")
	})

	t.Run("a back photo of another student is 400 and the claimed front is deleted", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		front := e.studentIDPhoto(t, u)

		rec := e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": front, "backMediaId": e.studentIDPhoto(t, e.user(t))})
		expectError(t, rec, http.StatusBadRequest, "invalid_photo")
		if !e.media.deleted[front] {
			t.Error("expected the claimed front photo to be deleted")
		}
	})

	t.Run("declining keeps the student unverified, deletes the photo and shows the reason", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		mod := e.staff(t, auth.RoleModerator)
		photo := e.studentIDPhoto(t, u)
		created := decode[VerificationRequest](t, e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": photo}), http.StatusCreated)

		rec := e.api.Put("/moderation/verifications/"+created.ID.String()+"/decision", mod.bearer, map[string]any{"status": "declined", "reason": "unreadable", "note": " Too <b>blurry</b> "})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if e.verified(t, u) {
			t.Error("expected the student to stay unverified")
		}
		if !e.media.deleted[photo] {
			t.Error("expected the photo to be deleted")
		}
		got := decode[VerificationRequest](t, e.api.Get("/moderation/verifications/me", u.bearer), http.StatusOK)
		if got.Status != VerificationDeclined || got.Reason == nil || *got.Reason != DeclineUnreadable || got.Note == nil || *got.Note != "Too blurry" {
			t.Errorf("unexpected request %+v", got)
		}
		if !e.pushed(u.id, push.EventVerificationDeclined) {
			t.Error("expected a decline push")
		}
	})

	t.Run("declining without a reason is 400", func(t *testing.T) {
		e := newTestEnv(t)
		created := e.requestVerification(t, e.unverifiedUser(t))

		rec := e.api.Put("/moderation/verifications/"+created.ID.String()+"/decision", e.staff(t, auth.RoleModerator).bearer, map[string]any{"status": "declined"})
		expectError(t, rec, http.StatusBadRequest, "invalid_input")
	})

	t.Run("deciding an unknown request is 404", func(t *testing.T) {
		e := newTestEnv(t)

		rec := e.api.Put("/moderation/verifications/"+uuid.NewString()+"/decision", e.staff(t, auth.RoleModerator).bearer, map[string]any{"status": "approved"})
		expectError(t, rec, http.StatusNotFound, "not_found")
	})

	t.Run("a revoke takes back a document verification but not a university one", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		mod := e.staff(t, auth.RoleModerator)
		created := e.requestVerification(t, u)
		e.api.Put("/moderation/verifications/"+created.ID.String()+"/decision", mod.bearer, map[string]any{"status": "approved"})

		if rec := e.api.Delete("/moderation/users/"+u.id.String()+"/verification", mod.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
		if e.verified(t, u) {
			t.Error("expected the verification to be revoked")
		}
		rec := e.api.Delete("/moderation/users/"+e.user(t).id.String()+"/verification", mod.bearer)
		expectError(t, rec, http.StatusConflict, "verified_by_university")
	})

	t.Run("students cannot list or decide requests", func(t *testing.T) {
		e := newTestEnv(t)
		student := e.user(t)

		expectError(t, e.api.Get("/moderation/verifications", student.bearer), http.StatusForbidden, "forbidden")
		expectError(t, e.api.Put("/moderation/verifications/"+uuid.NewString()+"/decision", student.bearer, map[string]any{"status": "approved"}), http.StatusForbidden, "forbidden")
	})

	t.Run("every operation without a session is 401", func(t *testing.T) {
		e := newTestEnv(t)

		expectError(t, e.api.Post("/moderation/verifications", map[string]any{"mediaId": uuid.New()}), http.StatusUnauthorized, "unauthorized")
		expectError(t, e.api.Get("/moderation/verifications/me"), http.StatusUnauthorized, "unauthorized")
		expectError(t, e.api.Get("/moderation/verifications"), http.StatusUnauthorized, "unauthorized")
		expectError(t, e.api.Put("/moderation/verifications/"+uuid.NewString()+"/decision", map[string]any{"status": "approved"}), http.StatusUnauthorized, "unauthorized")
		expectError(t, e.api.Delete("/moderation/users/"+uuid.NewString()+"/verification"), http.StatusUnauthorized, "unauthorized")
	})
}

func TestExpireVerifications(t *testing.T) {
	t.Run("a request nobody decided in time is declined and its photo deleted", func(t *testing.T) {
		e := newTestEnv(t)
		u := e.unverifiedUser(t)
		photo := e.studentIDPhoto(t, u)
		created := decode[VerificationRequest](t, e.api.Post("/moderation/verifications", u.bearer, map[string]any{"mediaId": photo}), http.StatusCreated)
		if _, err := e.pool.Exec(context.Background(), "UPDATE verification_requests SET created_at = NOW() - INTERVAL '15 days' WHERE id = $1", created.ID); err != nil {
			t.Fatalf("age request: %v", err)
		}

		if err := e.module.expireVerifications(context.Background(), ExpireVerificationsArgs{}); err != nil {
			t.Fatalf("expireVerifications failed: %v", err)
		}
		got := decode[VerificationRequest](t, e.api.Get("/moderation/verifications/me", u.bearer), http.StatusOK)
		if got.Status != VerificationDeclined || got.Reason == nil || *got.Reason != DeclineNotReviewed {
			t.Errorf("expected declined as not_reviewed, got %+v", got)
		}
		if !e.media.deleted[photo] {
			t.Error("expected the photo to be deleted")
		}
	})
}

type listVerificationsOutputBody struct {
	Items      []QueuedVerification `json:"items"`
	NextCursor *string              `json:"nextCursor"`
}
