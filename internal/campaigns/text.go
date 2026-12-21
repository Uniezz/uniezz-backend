package campaigns

import (
	"net/url"
	"slices"
	"unicode/utf8"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/text"
)

const (
	defaultLanguage = "pl"
	maxTitle        = 100
	maxText         = 2000
)

var languages = []string{defaultLanguage, "en", "uk", "ru", "be", "de", "es"}

func cleanTexts(in map[string]push.CampaignText) (map[string]push.CampaignText, error) {
	if _, ok := in[defaultLanguage]; !ok {
		return nil, ErrInvalidInput
	}
	out := make(map[string]push.CampaignText, len(in))
	for language, t := range in {
		title, body := text.Plain(t.Title, false), text.Plain(t.Text, true)
		if !slices.Contains(languages, language) || title == "" || body == "" ||
			utf8.RuneCountInString(title) > maxTitle || utf8.RuneCountInString(body) > maxText {
			return nil, ErrInvalidInput
		}
		out[language] = push.CampaignText{Title: title, Text: body}
	}
	return out, nil
}

func checkLink(link *string) error {
	if link == nil {
		return nil
	}
	u, err := url.Parse(*link)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ErrInvalidInput
	}
	return nil
}
