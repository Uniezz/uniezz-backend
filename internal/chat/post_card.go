package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/google/uuid"
)

type CardType string

const (
	CardPost    CardType = "post"
	CardCourse  CardType = "course"
	CardNotes   CardType = "notes"
	CardProfile CardType = "profile"
)

type cardChange struct {
	ItemType CardType
	ItemID   uuid.UUID
}

type cardPayload struct {
	ItemType CardType  `json:"itemType"`
	ItemID   uuid.UUID `json:"itemId"`
}

var cardBodies = map[CardType]string{
	CardPost:    "Shared a post",
	CardCourse:  "Shared a course",
	CardNotes:   "Shared notes",
	CardProfile: "Shared a profile",
}

func (c cardChange) payload() (cardPayload, error) {
	if _, ok := cardBodies[c.ItemType]; !ok || c.ItemID == uuid.Nil {
		return cardPayload{}, ErrInvalidInput
	}
	return cardPayload(c), nil
}

type resolvedCard struct {
	Title    string
	Subtitle string
	Image    *media.Ref
	Post     *SharedPost
	Course   *SharedCourse
	Notes    *SharedNotes
	Profile  *profileCardRow
}

func (m Module) resolveCards(ctx context.Context, viewerID uuid.UUID, byType map[CardType][]uuid.UUID) (map[uuid.UUID]resolvedCard, error) {
	resolved := map[uuid.UUID]resolvedCard{}
	if ids := byType[CardPost]; len(ids) > 0 {
		posts, err := m.posts.ChatCards(ctx, viewerID, ids)
		if err != nil {
			return nil, err
		}
		for id, c := range posts {
			resolved[id] = resolvedCard{Title: c.Title, Subtitle: c.Subtitle, Image: c.Image, Post: &SharedPost{
				Author:        c.Author,
				CreatedAt:     c.CreatedAt,
				Type:          c.Type,
				LikesCount:    c.LikesCount,
				CommentsCount: c.CommentsCount,
			}}
		}
	}
	if ids := byType[CardCourse]; len(ids) > 0 {
		courses, err := m.study.CourseCards(ctx, ids)
		if err != nil {
			return nil, err
		}
		for id, c := range courses {
			resolved[id] = resolvedCard{Title: c.Title, Subtitle: c.Subtitle, Course: &SharedCourse{
				UniversityID:  c.UniversityID,
				Faculty:       c.Faculty,
				Difficulty:    c.Difficulty,
				RatingAverage: c.RatingAverage,
				RatingCount:   c.RatingCount,
			}}
		}
	}
	if ids := byType[CardNotes]; len(ids) > 0 {
		notes, err := m.study.NotesCards(ctx, viewerID, ids)
		if err != nil {
			return nil, err
		}
		for id, c := range notes {
			resolved[id] = resolvedCard{Title: c.Title, Subtitle: c.Subtitle, Image: c.Image, Notes: &SharedNotes{
				Type:         c.Type,
				CourseName:   c.CourseName,
				UniversityID: c.UniversityID,
				CreatedAt:    c.CreatedAt,
			}}
		}
	}
	if ids := byType[CardProfile]; len(ids) > 0 {
		profiles, err := m.students.cards(ctx, viewerID, ids)
		if err != nil {
			return nil, err
		}
		for _, p := range profiles {
			title := strings.TrimSpace(strings.Join([]string{deref(p.FirstName), deref(p.LastName)}, " "))
			if title == "" && p.Username != nil {
				title = "@" + *p.Username
			}
			resolved[p.ID] = resolvedCard{Title: title, Subtitle: p.Programme, Image: p.Avatar, Profile: &p}
		}
	}

	return resolved, nil
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (m Module) checkCard(ctx context.Context, senderID uuid.UUID, in sendInput) error {
	if in.Kind != MessagePost {
		return nil
	}
	var p cardPayload
	if err := json.Unmarshal(in.Payload, &p); err != nil {
		return fmt.Errorf("decode card: %w", err)
	}
	resolved, err := m.resolveCards(ctx, senderID, map[CardType][]uuid.UUID{p.ItemType: {p.ItemID}})
	if err != nil {
		return err
	}
	if _, ok := resolved[p.ItemID]; !ok {
		return ErrNotFound
	}
	return nil
}

func (m Module) cardViews(ctx context.Context, viewerID uuid.UUID, rows []messageRow) (map[uuid.UUID]*SharedCard, error) {
	cards := map[uuid.UUID]*SharedCard{}
	byType := map[CardType][]uuid.UUID{}
	for _, row := range rows {
		if row.Kind != MessagePost || row.DeletedAt != nil {
			continue
		}
		var p cardPayload
		if err := json.Unmarshal(row.Payload, &p); err != nil {
			return nil, fmt.Errorf("decode card: %w", err)
		}
		cards[row.ID] = &SharedCard{ItemType: p.ItemType, ItemID: p.ItemID}
		byType[p.ItemType] = append(byType[p.ItemType], p.ItemID)
	}
	if len(cards) == 0 || viewerID == uuid.Nil {
		return cards, nil
	}

	resolved, err := m.resolveCards(ctx, viewerID, byType)
	if err != nil {
		return nil, err
	}
	for _, card := range cards {
		item, ok := resolved[card.ItemID]
		if !ok {
			continue
		}
		title, subtitle := item.Title, item.Subtitle
		card.Available = true
		card.Title = &title
		if subtitle != "" {
			card.Subtitle = &subtitle
		}
		card.ImageURL = m.media.URLOrNil(ctx, item.Image)
		card.Post, card.Course, card.Notes = item.Post, item.Course, item.Notes
		if p := item.Profile; p != nil {
			card.Profile = &SharedProfile{AvatarURL: card.ImageURL, UniversityID: p.UniversityID, Style: p.Style}
			if p.Programme != "" {
				card.Profile.Programme = &p.Programme
			}
		}
	}
	return cards, nil
}
