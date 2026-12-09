package study

import (
	"context"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type CourseCard struct {
	ID            uuid.UUID
	Title         string
	Subtitle      string
	UniversityID  string
	Faculty       string
	Difficulty    int
	RatingAverage float64
	RatingCount   int
}

type NotesCard struct {
	ID           uuid.UUID
	Title        string
	Subtitle     string
	Type         FileType
	CourseName   string
	UniversityID string
	CreatedAt    time.Time
	Image        *media.Ref
}

func (m Module) CourseCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]CourseCard, error) {
	cards := map[uuid.UUID]CourseCard{}
	if len(ids) == 0 {
		return cards, nil
	}
	rows, err := m.courses.chatCards(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		cards[row.ID] = CourseCard{
			ID:            row.ID,
			Title:         row.Name,
			Subtitle:      row.Faculty,
			UniversityID:  row.UniversityID,
			Faculty:       row.Faculty,
			Difficulty:    row.Difficulty,
			RatingAverage: ratingAverage(row.RatingSum, row.RatingCount),
			RatingCount:   row.RatingCount,
		}
	}
	return cards, nil
}

func (m Module) NotesCards(ctx context.Context, viewerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]NotesCard, error) {
	cards := map[uuid.UUID]NotesCard{}
	if len(ids) == 0 {
		return cards, nil
	}
	rows, err := m.files.chatCards(ctx, viewerID, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		card := NotesCard{
			ID:           row.File.ID,
			Title:        row.File.Title,
			Subtitle:     row.CourseName,
			Type:         row.File.Type,
			CourseName:   row.CourseName,
			UniversityID: row.UniversityID,
			CreatedAt:    row.File.CreatedAt,
		}
		if media.IsImage(row.File.ContentType) {
			card.Image = &media.Ref{Kind: row.File.MediaKind, ObjectKey: row.File.ObjectKey}
		}
		cards[row.File.ID] = card
	}
	return cards, nil
}
