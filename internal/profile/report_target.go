package profile

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/text"
	"github.com/google/uuid"
)

// ReportTarget returns a copy of the student's public identity, bio, song link and interests, kept
// with a report about them. Email and study programmes are left out.
func (m Module) ReportTarget(ctx context.Context, _ uuid.UUID, _ string, userID uuid.UUID) (uuid.UUID, map[string]any, error) {
	p, err := m.profiles.get(ctx, userID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	return userID, map[string]any{
		"firstName":    p.FirstName,
		"lastName":     p.LastName,
		"username":     p.Username,
		"universityId": p.UniversityID,
		"bio":          p.Bio,
		"songUrl":      p.SongURL,
		"interests":    text.NonNil(p.Interests),
	}, nil
}
