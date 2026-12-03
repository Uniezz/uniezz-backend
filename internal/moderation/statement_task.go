package moderation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

const statementSubject = "uniezz: decyzja moderacji / moderation decision"

var statementActions = map[ActionType][2]string{
	ActionBan:                   {"zablokował Twoje konto", "banned your account"},
	ActionRemovePost:            {"usunął opublikowany przez Ciebie post", "removed a post you published"},
	ActionRemoveComment:         {"usunął opublikowany przez Ciebie komentarz", "removed a comment you published"},
	ActionRemoveFile:            {"usunął dodany przez Ciebie plik", "removed a file you shared"},
	ActionRemoveCourse:          {"usunął dodany przez Ciebie przedmiot", "removed a course you added"},
	ActionRemoveCourseComment:   {"usunął Twój komentarz do przedmiotu", "removed your comment on a course"},
	ActionRemoveProfessorReview: {"usunął Twoją opinię o prowadzącym", "removed your review of a lecturer"},
	ActionRemoveMessage:         {"usunął wysłaną przez Ciebie wiadomość na czacie", "removed a chat message you sent"},
}

// SendStatementArgs emails a student the statement of reasons for a moderation
// decision against them (DSA Article 17).
type SendStatementArgs struct {
	UserID uuid.UUID  `json:"userId"`
	Action ActionType `json:"action"`
}

func (SendStatementArgs) Kind() string { return "moderation.send-statement.v1" }

func (m Module) sendStatement(ctx context.Context, args SendStatementArgs) error {
	what, ok := statementActions[args.Action]
	if !ok {
		return fmt.Errorf("no statement for action %q", args.Action)
	}
	email, err := m.statements.email(ctx, args.UserID)
	if errors.Is(err, ErrNotFound) || (err == nil && email == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.mail.SendText(ctx, *email, statementSubject, statementText(what))
}

func statementText(what [2]string) string {
	return "Moderator uniezz " + what[0] + " z powodu naruszenia Regulaminu uniezz: https://uniezz.pl/terms\n" +
		"Decyzję podjął moderator, a nie system automatyczny. Możesz się od niej odwołać w ciągu 6 miesięcy, pisząc na info@madis.it.com, a sprawdzimy ją ponownie. Możesz też skorzystać z pozasądowego rozwiązywania sporów lub drogi sądowej.\n\n" +
		"A uniezz moderator " + what[1] + " for a breach of the uniezz Terms: https://uniezz.pl/terms\n" +
		"A moderator made this decision, not an automated system. You can contest it within 6 months by emailing info@madis.it.com, and we will review it again. You can also use out-of-court dispute settlement or the courts.\n"
}
