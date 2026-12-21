package campaigns

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"github.com/Uniezz/uniezz-backend/internal/mail"
	"github.com/Uniezz/uniezz-backend/internal/push"
)

type emailPhrases struct {
	Open        string
	Why         string
	Unsubscribe string
}

var phrases = map[string]emailPhrases{
	"pl": {"Zobacz", "Dostajesz ten e-mail, bo masz włączone nowości od uniezz.", "Wypisz się"},
	"en": {"Open", "You get this email because you turned on uniezz news.", "Unsubscribe"},
	"uk": {"Відкрити", "Ви отримали цей лист, бо ввімкнули новини uniezz.", "Відписатися"},
	"ru": {"Открыть", "Вы получили это письмо, потому что включили новости uniezz.", "Отписаться"},
	"be": {"Адкрыць", "Вы атрымалі гэты ліст, бо ўключылі навіны uniezz.", "Адпісацца"},
	"de": {"Öffnen", "Du bekommst diese E-Mail, weil du uniezz-Neuigkeiten aktiviert hast.", "Abmelden"},
	"es": {"Abrir", "Recibes este correo porque activaste las novedades de uniezz.", "Darse de baja"},
}

var emailTemplate = template.Must(template.New("campaign").Parse(`<!doctype html>
<html lang="{{.Language}}"><body style="margin:0;padding:24px;background:#f5f3f7;font-family:Arial,sans-serif;color:#1c1420">
<div style="max-width:560px;margin:0 auto;background:#fff;border-radius:16px;padding:24px">
{{if .ImageURL}}<img src="{{.ImageURL}}" alt="" width="512" style="width:100%;height:auto;border-radius:12px;display:block;margin-bottom:20px">{{end}}
<h1 style="font-size:22px;line-height:1.3;margin:0 0 12px">{{.Title}}</h1>
{{range .Paragraphs}}<p style="font-size:16px;line-height:1.5;margin:0 0 12px">{{.}}</p>{{end}}
{{if .Link}}<p style="margin:20px 0 0"><a href="{{.Link}}" style="display:inline-block;background:#7c3aed;color:#fff;text-decoration:none;font-weight:bold;padding:12px 24px;border-radius:999px">{{.Phrases.Open}}</a></p>{{end}}
</div>
<p style="max-width:560px;margin:16px auto 0;font-size:12px;line-height:1.5;color:#6b6272;text-align:center">{{.Phrases.Why}} <a href="{{.UnsubscribeURL}}" style="color:#6b6272">{{.Phrases.Unsubscribe}}</a></p>
</body></html>`))

func (m Module) email(c push.Campaign, to emailTarget) (mail.CampaignEmail, error) {
	language := to.Language
	if _, ok := c.Texts[language]; !ok {
		language = defaultLanguage
	}
	content := c.Texts[language]
	link, image := "", ""
	if c.Link != nil {
		link = *c.Link
	}
	if c.ImageURL != nil {
		image = *c.ImageURL
	}
	unsubscribe := m.webURL + "/unsubscribe?id=" + to.DeliveryID.String()

	var html bytes.Buffer
	err := emailTemplate.Execute(&html, map[string]any{
		"Language": language, "Title": content.Title, "Paragraphs": strings.FieldsFunc(content.Text, func(r rune) bool { return r == '\n' }),
		"ImageURL": image, "Link": link, "Phrases": phrases[language], "UnsubscribeURL": unsubscribe,
	})
	if err != nil {
		return mail.CampaignEmail{}, fmt.Errorf("render campaign email: %w", err)
	}
	plain := content.Text + "\n\n"
	if link != "" {
		plain += link + "\n\n"
	}
	return mail.CampaignEmail{
		To:             to.Email,
		Subject:        content.Title,
		HTML:           html.String(),
		Text:           plain + phrases[language].Why + " " + phrases[language].Unsubscribe + ": " + unsubscribe + "\n",
		DeliveryID:     to.DeliveryID.String(),
		UnsubscribeURL: m.apiURL + "/campaigns/unsubscribe/" + to.DeliveryID.String(),
	}, nil
}
