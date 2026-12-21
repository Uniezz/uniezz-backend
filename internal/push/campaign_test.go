package push

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestCampaignPush(t *testing.T) {
	e := newTestEnv(t)
	english, german := e.user(t, "en"), e.user(t, "de")
	tokens := map[uuid.UUID]string{english.id: newToken(), german.id: newToken()}
	e.register(t, english, tokens[english.id])
	e.register(t, german, tokens[german.id])
	link, image := "https://uniezz.pl/rewards", "https://media.test/a.jpg"
	c := Campaign{ID: uuid.New(), Link: &link, ImageURL: &image, Texts: map[string]CampaignText{"pl": {Title: "Nowości", Text: "Cześć"}, "en": {Title: "News", Text: "Hi"}}}

	if err := e.module.send(context.Background(), SendArgs{Event: EventCampaign, RecipientIDs: []uuid.UUID{english.id, german.id}, Campaign: &c}); err != nil {
		t.Fatal(err)
	}
	for id, title := range map[uuid.UUID]string{english.id: "News", german.id: "Nowości"} {
		got := e.expo.to(tokens[id])
		if len(got) != 1 || got[0].Title != title || got[0].Data["link"] != link || got[0].Data["campaignId"] != c.ID.String() || got[0].RichContent == nil {
			t.Errorf("push = %+v", got)
		}
	}
	if err := e.module.send(context.Background(), SendArgs{Event: EventNudge, RecipientIDs: []uuid.UUID{english.id}}); err != nil {
		t.Fatal(err)
	}
	if got := e.expo.to(tokens[english.id]); len(got) != 2 || got[1].Title != fallbackTitle || got[1].Body == "" {
		t.Errorf("nudge = %+v", got)
	}
}
