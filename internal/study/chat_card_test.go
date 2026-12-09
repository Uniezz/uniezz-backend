package study

import (
	"context"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

func TestChatCards(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("a course gives its name and faculty", func(t *testing.T) {
		author := e.student(t)
		course := e.course(t, author, nil)

		cards, err := e.module.CourseCards(ctx, []uuid.UUID{course.ID, uuid.New()})
		if err != nil {
			t.Fatalf("CourseCards: %v", err)
		}
		if card, ok := cards[course.ID]; len(cards) != 1 || !ok || card.Title != course.Name || card.Subtitle != course.Faculty {
			t.Errorf("cards = %+v", cards)
		}
	})

	t.Run("notes give their title and course, and are left out when their author is blocked", func(t *testing.T) {
		author, viewer := e.student(t), e.student(t)
		course := e.course(t, author, nil)
		file := e.file(t, author, course.ID, "Exam 2025")

		cards, err := e.module.NotesCards(ctx, viewer.id, []uuid.UUID{file.ID})
		if err != nil {
			t.Fatalf("NotesCards: %v", err)
		}
		if card := cards[file.ID]; card.Title != "Exam 2025" || card.Subtitle != course.Name {
			t.Errorf("cards = %+v", cards)
		}

		e.block(t, viewer.id, author.id)
		cards, err = e.module.NotesCards(ctx, viewer.id, []uuid.UUID{file.ID})
		if err != nil || len(cards) != 0 {
			t.Errorf("after block = %v, %v", cards, err)
		}
	})

	t.Run("an empty list returns no cards", func(t *testing.T) {
		cards, err := e.module.NotesCards(ctx, uuid.New(), nil)
		if err != nil || len(cards) != 0 {
			t.Errorf("cards = %v, %v", cards, err)
		}
	})
	t.Run("a course card carries its university, difficulty and rating", func(t *testing.T) {
		author := e.student(t)
		course := e.course(t, author, nil)

		cards, err := e.module.CourseCards(ctx, []uuid.UUID{course.ID})
		if err != nil {
			t.Fatalf("CourseCards: %v", err)
		}
		card := cards[course.ID]
		if card.UniversityID != course.UniversityID || card.Faculty != course.Faculty || card.Difficulty != course.Difficulty ||
			card.RatingAverage != course.RatingAverage || card.RatingCount != course.RatingCount {
			t.Errorf("card = %+v, course = %+v", card, course)
		}
	})

	t.Run("a notes card carries its type, course and date, and an image only for image files", func(t *testing.T) {
		author, viewer := e.student(t), e.student(t)
		course := e.course(t, author, nil)
		pdf := e.file(t, author, course.ID, "Exam PDF")
		photo := e.file(t, author, course.ID, "Exam photo")
		if _, err := e.pool.Exec(ctx, `
			UPDATE media SET content_type = 'image/jpeg'
			WHERE id = (SELECT media_id FROM course_files WHERE id = $1)`, photo.ID); err != nil {
			t.Fatalf("make photo: %v", err)
		}

		cards, err := e.module.NotesCards(ctx, viewer.id, []uuid.UUID{pdf.ID, photo.ID})
		if err != nil {
			t.Fatalf("NotesCards: %v", err)
		}
		card := cards[pdf.ID]
		if card.Type != pdf.Type || card.CourseName != course.Name || card.UniversityID != course.UniversityID ||
			!card.CreatedAt.Equal(pdf.CreatedAt) {
			t.Errorf("pdf card = %+v", card)
		}
		if card.Image != nil {
			t.Errorf("pdf image = %+v, want nil", card.Image)
		}
		if image := cards[photo.ID].Image; image == nil || image.Kind != media.KindExam {
			t.Errorf("photo image = %+v, want the exam file", image)
		}
	})
}
