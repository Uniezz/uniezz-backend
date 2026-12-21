package campaigns

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestSendCampaign(t *testing.T) {
	e := newTestEnv(t)
	admin := e.admin(t)
	polish, english, silent, banned := e.user(t, "pl"), e.user(t, "en"), e.user(t, "uk"), e.user(t, "pl")
	for _, u := range []testUser{polish, english, silent, banned} {
		e.device(t, u)
	}
	for _, u := range []testUser{english, silent, banned} {
		e.api.Patch("/push/settings/me", u.bearer, map[string]any{"emailNews": true})
	}
	e.api.Patch("/push/settings/me", silent.bearer, map[string]any{"campaigns": false})
	e.exec(t, "UPDATE users SET banned_at = NOW() WHERE id = $1", banned.id)

	c := e.create(t, admin, nil)
	path := "/campaigns/" + c.ID.String()
	e.send(t, c.ID)
	if len(e.mail.sent) != 0 {
		t.Fatal("a draft was sent")
	}
	if got := decode[Campaign](t, e.api.Put(path+"/schedule", admin.bearer, map[string]any{}), http.StatusOK); got.Status != StatusScheduled {
		t.Fatalf("status = %s", got.Status)
	}
	e.send(t, c.ID)
	e.send(t, c.ID)

	sent := map[string]mail.CampaignEmail{}
	for _, email := range e.mail.sent {
		sent[email.To] = email
	}
	if len(e.mail.sent) != 2 || sent[english.email].Subject != "News" || sent[silent.email].Subject != "Nowości" {
		t.Fatalf("emails = %+v", e.mail.sent)
	}
	email := sent[english.email]
	if !strings.Contains(email.HTML, "https://web.test/unsubscribe?id="+email.DeliveryID) || !strings.Contains(email.HTML, "https://uniezz.pl/rewards") ||
		email.UnsubscribeURL != "https://api.test/campaigns/unsubscribe/"+email.DeliveryID {
		t.Errorf("email = %+v", email)
	}

	pushes := jobsOf[push.SendArgs](t, e, "payload->'campaign'->>'id' = $2", c.ID.String())
	if len(pushes) != 1 || !slices.Contains(pushes[0].RecipientIDs, polish.id) || !slices.Contains(pushes[0].RecipientIDs, english.id) || len(pushes[0].RecipientIDs) != 2 {
		t.Errorf("pushes = %+v", pushes)
	}
	list := decode[struct{ Items []push.Notification }](t, e.api.Get("/push/notifications/me", silent.bearer), http.StatusOK).Items
	if len(list) != 1 || list[0].Event != push.EventCampaign || list[0].Campaign == nil || list[0].Campaign.Title != "Nowości" || *list[0].Campaign.Link != "https://uniezz.pl/rewards" {
		t.Errorf("notifications = %+v", list)
	}

	for range 2 {
		if rec := e.api.Put(path+"/opened", polish.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("opened: %d", rec.Code)
		}
	}
	e.mail.event = mail.WebhookEvent{Type: mail.EventClicked, DeliveryID: email.DeliveryID}
	expectError(t, e.api.Post("/campaigns/webhooks/resend", strings.NewReader("{}")), http.StatusUnauthorized, "invalid_webhook")
	if rec := e.api.Post("/campaigns/webhooks/resend", "svix-signature: good", strings.NewReader("{}")); rec.Code != http.StatusNoContent {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body)
	}
	got := decode[Campaign](t, e.api.Get(path, admin.bearer), http.StatusOK)
	want := CampaignStats{PushSent: 2, PushOpened: 1, EmailSent: 2, EmailDelivered: 1, EmailOpened: 1, EmailClicked: 1}
	if got.Status != StatusSent || got.Stats != want {
		t.Errorf("status %s, stats %+v, want %+v", got.Status, got.Stats, want)
	}
	expectError(t, e.api.Delete(path+"/schedule", admin.bearer), http.StatusConflict, "campaign_sent")
	expectError(t, e.api.Delete(path, admin.bearer), http.StatusConflict, "campaign_not_draft")

	for range 2 {
		if rec := e.api.Post("/campaigns/unsubscribe/"+email.DeliveryID, "Content-Type: application/x-www-form-urlencoded", strings.NewReader("List-Unsubscribe=One-Click")); rec.Code != http.StatusNoContent {
			t.Fatalf("unsubscribe: %d %s", rec.Code, rec.Body)
		}
	}
	if s := decode[push.NotificationSettings](t, e.api.Get("/push/settings/me", english.bearer), http.StatusOK); s.EmailNews || !s.Campaigns || !s.Enabled {
		t.Errorf("settings after unsubscribing = %+v", s)
	}
}

func TestScheduleCampaign(t *testing.T) {
	e := newTestEnv(t)
	admin := e.admin(t)
	later := map[string]any{"sendAt": time.Now().Add(time.Hour)}

	t.Run("a scheduled campaign waits, is not editable and can be cancelled", func(t *testing.T) {
		c := e.create(t, admin, nil)
		path := "/campaigns/" + c.ID.String()
		expectError(t, e.api.Put(path+"/schedule", admin.bearer, map[string]any{"sendAt": time.Now().Add(-time.Hour)}), http.StatusBadRequest, "invalid_input")
		decode[Campaign](t, e.api.Put(path+"/schedule", admin.bearer, later), http.StatusOK)
		e.send(t, c.ID)
		body := map[string]any{"push": true, "email": false, "texts": map[string]any{"pl": map[string]any{"title": "A", "text": "B"}}}
		expectError(t, e.api.Put(path, admin.bearer, body), http.StatusConflict, "campaign_not_draft")
		if got := decode[Campaign](t, e.api.Delete(path+"/schedule", admin.bearer), http.StatusOK); got.Status != StatusDraft || got.SendAt != nil {
			t.Errorf("cancelled = %+v", got)
		}
		if got := decode[Campaign](t, e.api.Put(path, admin.bearer, body), http.StatusOK); got.Email || got.Link != nil || len(got.UniversityIDs) != 0 {
			t.Errorf("replaced = %+v", got)
		}
		for range 2 {
			if rec := e.api.Delete(path, admin.bearer); rec.Code != http.StatusNoContent {
				t.Fatalf("delete: %d", rec.Code)
			}
		}
	})

	t.Run("a test goes only to the admin and counts nowhere", func(t *testing.T) {
		c := e.create(t, admin, nil)
		if rec := e.api.Post("/campaigns/"+c.ID.String()+"/test", admin.bearer); rec.Code != http.StatusNoContent {
			t.Fatalf("test: %d %s", rec.Code, rec.Body)
		}
		if n := len(e.mail.sent); n != 1 || e.mail.sent[0].To != admin.email {
			t.Errorf("emails = %+v", e.mail.sent)
		}
		pushes := jobsOf[push.SendArgs](t, e, "payload->'campaign'->>'id' = $2", c.ID.String())
		if len(pushes) != 1 || len(pushes[0].RecipientIDs) != 1 || pushes[0].RecipientIDs[0] != admin.id {
			t.Errorf("pushes = %+v", pushes)
		}
		if got := decode[Campaign](t, e.api.Get("/campaigns/"+c.ID.String(), admin.bearer), http.StatusOK); got.Status != StatusDraft || got.Stats != (CampaignStats{}) {
			t.Errorf("campaign = %+v", got)
		}
	})

	t.Run("email needs a sender address", func(t *testing.T) {
		c := e.create(t, admin, nil)
		e.mail.disabled = true
		defer func() { e.mail.disabled = false }()
		expectError(t, e.api.Put("/campaigns/"+c.ID.String()+"/schedule", admin.bearer, later), http.StatusConflict, "email_disabled")
	})

	t.Run("bad content is refused", func(t *testing.T) {
		pl := map[string]any{"title": "A", "text": "B"}
		for name, body := range map[string]map[string]any{
			"no Polish":   {"push": true, "email": false, "texts": map[string]any{"en": pl}},
			"no channel":  {"push": false, "email": false, "texts": map[string]any{"pl": pl}},
			"http link":   {"push": true, "email": false, "texts": map[string]any{"pl": pl}, "link": "http://uniezz.pl"},
			"script link": {"push": true, "email": false, "texts": map[string]any{"pl": pl}, "link": "javascript:alert(1)"},
			"language":    {"push": true, "email": false, "texts": map[string]any{"pl": pl, "xx": pl}},
		} {
			if rec := e.api.Post("/campaigns", admin.bearer, body); rec.Code != http.StatusBadRequest {
				t.Errorf("%s: %d", name, rec.Code)
			}
		}
	})
}

func TestNudge(t *testing.T) {
	e := newTestEnv(t)
	onboarded := func(ago string) testUser {
		u := e.user(t, "pl")
		e.exec(t, "UPDATE users SET onboarded_at = NOW() - $2::text::interval WHERE id = $1", u.id, ago)
		return u
	}
	idle, fresh, old, active := onboarded("25 hours"), onboarded("23 hours"), onboarded("49 hours"), onboarded("25 hours")
	e.exec(t, "INSERT INTO profile_follows (follower_id, followed_id) VALUES ($1, $2)", active.id, idle.id)

	for range 2 {
		if err := e.module.nudge(context.Background(), NudgeArgs{}); err != nil {
			t.Fatal(err)
		}
	}
	for u, want := range map[testUser]int{idle: 1, fresh: 0, old: 0, active: 0} {
		got := jobsOf[push.SendArgs](t, e, "payload->>'event' = 'nudge' AND payload->'recipientIds' ? $2", u.id.String())
		if len(got) != want {
			t.Errorf("nudges = %d, want %d", len(got), want)
		}
	}
}

func TestCampaignsNeedAdmin(t *testing.T) {
	e := newTestEnv(t)
	student, path := e.user(t, "pl"), "/campaigns/"+uuid.NewString()
	body := map[string]any{"push": true, "email": false, "texts": map[string]any{"pl": map[string]any{"title": "A", "text": "B"}}}
	for _, who := range []struct {
		header string
		status int
		code   string
	}{{"X-None: 1", http.StatusUnauthorized, "unauthorized"}, {student.bearer, http.StatusForbidden, "forbidden"}} {
		expectError(t, e.api.Get("/campaigns", who.header), who.status, who.code)
		expectError(t, e.api.Post("/campaigns", who.header, body), who.status, who.code)
		expectError(t, e.api.Get(path, who.header), who.status, who.code)
		expectError(t, e.api.Put(path, who.header, body), who.status, who.code)
		expectError(t, e.api.Delete(path, who.header), who.status, who.code)
		expectError(t, e.api.Put(path+"/schedule", who.header, map[string]any{}), who.status, who.code)
		expectError(t, e.api.Delete(path+"/schedule", who.header), who.status, who.code)
		expectError(t, e.api.Post(path+"/test", who.header), who.status, who.code)
	}
	expectError(t, e.api.Put(path+"/opened"), http.StatusUnauthorized, "unauthorized")
}
