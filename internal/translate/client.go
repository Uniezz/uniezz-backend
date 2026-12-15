// Package translate detects the language of student-written text and
// translates it with Google Cloud Translation. A client without an API key
// translates nothing, so local runs and tests never spend Google credit.
package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	APIURL = "https://translation.googleapis.com"

	httpTimeout  = 30 * time.Second
	maxBody      = 1 << 20
	maxErrorBody = 4 << 10

	undetermined = "und"
)

var languageCode = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,4})?$`)

var (
	ErrDisabled = errors.New("google translate key not configured")
	ErrRejected = errors.New("google translate rejected the request")
)

type Client struct {
	baseURL string
	key     string
	http    *http.Client
}

func New(baseURL, key string) Client {
	return Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		key:     key,
		http:    &http.Client{Timeout: httpTimeout},
	}
}

func (c Client) Enabled() bool {
	return c.key != ""
}

type translateRequest struct {
	Q      []string `json:"q"`
	Target string   `json:"target"`
	Source string   `json:"source,omitempty"`
	Format string   `json:"format"`
}

type translateAnswer struct {
	Data struct {
		Translations []struct {
			TranslatedText         string `json:"translatedText"`
			DetectedSourceLanguage string `json:"detectedSourceLanguage"`
		} `json:"translations"`
	} `json:"data"`
}

type errorAnswer struct {
	Error struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c Client) Translate(ctx context.Context, texts []string, source string, target Language) ([]string, string, error) {
	if !c.Enabled() {
		return nil, "", ErrDisabled
	}

	out := make([]string, len(texts))
	var q []string
	var at []int
	for i, s := range texts {
		if strings.TrimSpace(s) == "" {
			continue
		}
		q = append(q, s)
		at = append(at, i)
	}
	if len(q) == 0 {
		return out, "", nil
	}

	body, err := json.Marshal(translateRequest{Q: q, Target: string(target), Source: source, Format: "text"})
	if err != nil {
		return nil, "", fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/language/translate/v2", bytes.NewReader(body))
	if err != nil {
		return nil, "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", c.key)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("translate text: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var answer errorAnswer
		_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&answer)
		err := fmt.Errorf("translate text: google answered %d: %s: %s", resp.StatusCode, answer.Error.Status, answer.Error.Message)
		if resp.StatusCode == http.StatusBadRequest {
			return nil, "", errors.Join(ErrRejected, err)
		}
		return nil, "", err
	}

	var answer translateAnswer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&answer); err != nil {
		return nil, "", fmt.Errorf("decode translations: %w", err)
	}
	if len(answer.Data.Translations) != len(q) {
		return nil, "", fmt.Errorf("decode translations: got %d for %d texts", len(answer.Data.Translations), len(q))
	}

	detected := source
	for i, t := range answer.Data.Translations {
		out[at[i]] = t.TranslatedText
		if detected == "" && t.DetectedSourceLanguage != undetermined && languageCode.MatchString(t.DetectedSourceLanguage) {
			detected = t.DetectedSourceLanguage
		}
	}
	return out, detected, nil
}
