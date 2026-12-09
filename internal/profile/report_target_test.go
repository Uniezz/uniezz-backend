package profile

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestReportTarget(t *testing.T) {
	e := newTestEnv(t)
	u := e.otpUser(t)

	authorID, snapshot, err := e.module.ReportTarget(context.Background(), uuid.Nil, "user", u.id)
	if err != nil {
		t.Fatal(err)
	}
	if authorID != u.id {
		t.Errorf("authorID = %s, want %s", authorID, u.id)
	}
	if name, _ := snapshot["firstName"].(*string); name == nil || *name != "Jan" {
		t.Errorf("snapshot = %v", snapshot)
	}

	if _, ok := snapshot["email"]; ok {
		t.Error("the snapshot must not carry the email")
	}

	if _, _, err := e.module.ReportTarget(context.Background(), uuid.Nil, "user", uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: error = %v, want ErrNotFound", err)
	}
}
