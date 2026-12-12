package profile

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

var errRollback = errors.New("rollback")

func TestCountProfiles(t *testing.T) {
	e := newTestEnv(t)

	t.Run("anyone can read the count without a session and caches it", func(t *testing.T) {
		e.otpUser(t)
		rec := e.api.Get("/profiles/count")
		body := decode[struct {
			Count int64 `json:"count"`
		}](t, rec, http.StatusOK)
		if body.Count < 1 {
			t.Errorf("count = %d, want at least the student just onboarded", body.Count)
		}
		if got := rec.Header().Get("Cache-Control"); got != countCacheControl {
			t.Errorf("Cache-Control = %q, want %q", got, countCacheControl)
		}
	})

	t.Run("only onboarded students who are neither deleted nor banned count", func(t *testing.T) {
		err := e.module.tx.WithTx(context.Background(), func(ctx context.Context) error {
			if _, err := e.module.profiles.db.Conn(ctx).Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ"); err != nil {
				return err
			}
			before, err := e.module.countProfiles(ctx)
			if err != nil {
				return err
			}
			_, err = e.module.profiles.db.Conn(ctx).Exec(ctx, `
				INSERT INTO users (university_id, email, onboarded_at, deleted_at, banned_at, verified_at, verified_by)
				VALUES ('kul', $1, NOW(), NULL, NULL, NOW(), 'email'),
				       ('kul', $2, NULL, NULL, NULL, NOW(), 'email'),
				       ('kul', $3, NOW(), NOW(), NULL, NOW(), 'email'),
				       ('kul', $4, NOW(), NULL, NOW(), NOW(), 'email'),
				       ('kul', NULL, NOW(), NULL, NULL, NULL, NULL)`,
				"count-"+uuid.NewString()+"@student.kul.pl", "count-"+uuid.NewString()+"@student.kul.pl",
				"count-"+uuid.NewString()+"@student.kul.pl", "count-"+uuid.NewString()+"@student.kul.pl")
			if err != nil {
				return err
			}
			after, err := e.module.countProfiles(ctx)
			if err != nil {
				return err
			}
			if after != before+1 {
				t.Errorf("count went from %d to %d, want one more", before, after)
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatalf("count in transaction: %v", err)
		}
	})
}
