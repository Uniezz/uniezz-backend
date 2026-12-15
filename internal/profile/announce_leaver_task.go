package profile

import (
	"context"
	"fmt"
	"strings"
)

type AnnounceLeaverArgs struct {
	FirstName    *string `json:"firstName"`
	LastName     *string `json:"lastName"`
	Username     *string `json:"username"`
	UniversityID string  `json:"universityId"`
}

func (AnnounceLeaverArgs) Kind() string { return "profile.announce-leaver.v1" }

func (m Module) announceLeaver(ctx context.Context, args AnnounceLeaverArgs) error {
	students, err := m.profiles.countStudents(ctx)
	if err != nil {
		return err
	}
	return m.newcomers.Send(ctx, leaverText(args, students))
}

func leaverText(args AnnounceLeaverArgs, students int) string {
	return fmt.Sprintf("🚪 Student left: %s · %s · %d students now", studentName(args.FirstName, args.LastName, args.Username), strings.ToUpper(args.UniversityID), students)
}
