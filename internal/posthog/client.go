// Package posthog reads from PostHog with SQL queries. A client without a
// personal API key reads nothing, so local runs and tests never call PostHog.
package posthog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	APIURL = "https://eu.posthog.com"

	httpTimeout  = 8 * time.Second
	maxBody      = 8 << 20
	maxErrorBody = 4 << 10
)

var ErrDisabled = errors.New("posthog personal api key not configured")

type Client struct {
	baseURL   string
	key       string
	projectID string
	http      *http.Client
}

func New(baseURL, key, projectID string) Client {
	return Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		key:       key,
		projectID: projectID,
		http:      &http.Client{Timeout: httpTimeout},
	}
}

type queryRequest struct {
	Query hogQLQuery `json:"query"`
}

type hogQLQuery struct {
	Kind  string `json:"kind"`
	Query string `json:"query"`
}

type queryAnswer struct {
	Results [][]json.RawMessage `json:"results"`
}

type errorAnswer struct {
	Detail string `json:"detail"`
}

// Query returns the rows of a HogQL query, each a list of JSON columns.
func (c Client) Query(ctx context.Context, query string) ([][]json.RawMessage, error) {
	if c.key == "" {
		return nil, ErrDisabled
	}

	body, err := json.Marshal(queryRequest{Query: hogQLQuery{Kind: "HogQLQuery", Query: query}})
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	endpoint := c.baseURL + "/api/projects/" + url.PathEscape(c.projectID) + "/query/"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query posthog: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var answer errorAnswer
		_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&answer)
		return nil, fmt.Errorf("query posthog: answered %d: %s", resp.StatusCode, answer.Detail)
	}
	var answer queryAnswer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("decode query results: %w", err)
	}
	return answer.Results, nil
}
