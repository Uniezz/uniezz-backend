package push

import (
	"context"

	"github.com/google/uuid"
)

type CampaignText struct {
	Title string `json:"title" minLength:"1" maxLength:"400" doc:"At most 100 characters" example:"Nowy semestr w uniezz"`
	Text  string `json:"text" minLength:"1" maxLength:"8000" doc:"At most 2000 characters; a push shows the first 150" example:"Dodaj swój kierunek i zobacz, kto z Tobą studiuje."`
}

type Campaign struct {
	ID       uuid.UUID               `json:"id"`
	Texts    map[string]CampaignText `json:"texts"`
	Link     *string                 `json:"link,omitempty"`
	ImageURL *string                 `json:"imageUrl,omitempty"`
}

// CampaignTextIn returns the text in the student's language, and the Polish one when there is none.
func CampaignTextIn(texts map[string]CampaignText, language string) CampaignText {
	if t, ok := texts[language]; ok {
		return t
	}
	return texts[defaultLanguage]
}

// NotifyCampaign adds the campaign to the students' notification lists, queues the push and returns those with a device that will get it.
func (m Module) NotifyCampaign(ctx context.Context, c Campaign, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if err := m.notifications.addCampaign(ctx, c.ID, userIDs); err != nil {
		return nil, err
	}
	targets, err := m.tokens.listTargets(ctx, userIDs, categoryCampaigns)
	if err != nil || len(targets) == 0 {
		return nil, err
	}
	var reached []uuid.UUID
	for _, t := range targets {
		if len(reached) == 0 || reached[len(reached)-1] != t.UserID {
			reached = append(reached, t.UserID)
		}
	}
	return reached, m.runner.Enqueue(ctx, SendArgs{Event: EventCampaign, RecipientIDs: reached, Campaign: &c})
}

// TestCampaign sends the push to one student only, without an entry in the notification list.
func (m Module) TestCampaign(ctx context.Context, c Campaign, userID uuid.UUID) error {
	return m.runner.Enqueue(ctx, SendArgs{Event: EventCampaign, RecipientIDs: []uuid.UUID{userID}, Campaign: &c})
}

// SetEmailNews turns news by email on or off for one student.
func (m Module) SetEmailNews(ctx context.Context, userID uuid.UUID, on bool) error {
	_, err := m.settings.update(ctx, userID, settingsFields{EmailNews: &on})
	return err
}

func campaignMessage(c Campaign, t targetRow, data map[string]string) expoMessage {
	text := CampaignTextIn(c.Texts, t.Language)
	data["campaignId"] = c.ID.String()
	if c.Link != nil {
		data["link"] = *c.Link
	}
	msg := expoMessage{To: t.Token, Title: text.Title, Body: shortPreview(text.Text), Data: data, Sound: "default", ChannelID: "default"}
	if c.ImageURL != nil {
		msg.RichContent = &expoRichContent{Image: *c.ImageURL}
	}
	return msg
}
