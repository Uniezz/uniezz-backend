package mail

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/config"
)

func TestParseWebhook(t *testing.T) {
	key := []byte("test-signing-key")
	sender := NewResendCampaignSender(&config.Config{ResendAPIKey: "re_test", ResendWebhookSecret: "whsec_" + base64.StdEncoding.EncodeToString(key)})
	payload := `{"type":"email.opened","data":{"email_id":"1","tags":{"delivery":"abc"}}}`
	now := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("msg_1." + now + "." + payload))
	good := WebhookSignature{ID: "msg_1", Timestamp: now, Signature: "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))}

	got, err := sender.ParseWebhook([]byte(payload), good)
	if err != nil || got != (WebhookEvent{Type: EventOpened, DeliveryID: "abc"}) {
		t.Errorf("event = %+v, %v", got, err)
	}
	if _, err := sender.ParseWebhook([]byte(payload+" "), good); !errors.Is(err, ErrInvalidWebhook) {
		t.Errorf("a changed payload gave %v", err)
	}
	unset := NewResendCampaignSender(&config.Config{ResendAPIKey: "re_test"})
	if _, err := unset.ParseWebhook([]byte(payload), good); !errors.Is(err, ErrInvalidWebhook) {
		t.Errorf("a server without a secret gave %v", err)
	}
}
