package profile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	announceNewcomerTimeout  = 30 * time.Second
	announceNewcomerAttempts = 5
)

type AnnounceNewcomerArgs struct {
	UserID uuid.UUID `json:"userId"`
}

func (AnnounceNewcomerArgs) Kind() string { return "profile.announce-newcomer.v1" }

func (m Module) announceNewcomer(ctx context.Context, args AnnounceNewcomerArgs) error {
	n, err := m.profiles.getNewcomer(ctx, args.UserID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.newcomers.Send(ctx, newcomerText(n))
}

func newcomerText(n *newcomerRow) string {
	return fmt.Sprintf("👋 New student: %s · %s · %s · #%d", studentName(n.FirstName, n.LastName, n.Username), strings.ToUpper(n.UniversityID), verifiedByText(n.VerifiedBy), n.Number)
}

var verifiedByTexts = map[string]string{"usos": "USOS", "email": "email", "document": "document"}

func verifiedByText(by *string) string {
	if by == nil {
		return "⏳ not verified"
	}
	return verifiedByTexts[*by]
}

type AnnounceVerifiedArgs struct {
	UserID uuid.UUID `json:"userId"`
}

func (AnnounceVerifiedArgs) Kind() string { return "profile.announce-verified.v1" }

// announceVerified follows up on a newcomer who was announced before they verified their student status.
func (m Module) announceVerified(ctx context.Context, args AnnounceVerifiedArgs) error {
	n, err := m.profiles.getNewcomer(ctx, args.UserID)
	if errors.Is(err, ErrNotFound) || (err == nil && n.VerifiedBy == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.newcomers.Send(ctx, fmt.Sprintf("✅ Verified: %s · %s · %s · #%d", studentName(n.FirstName, n.LastName, n.Username), strings.ToUpper(n.UniversityID), verifiedByText(n.VerifiedBy), n.Number))
}

func studentName(first, last, username *string) string {
	name := strings.TrimSpace(strings.Join([]string{deref(first), deref(last)}, " "))
	if name != "" {
		return name
	}
	if username != nil {
		return "@" + *username
	}
	return "(no name yet)"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
