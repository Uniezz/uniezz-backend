package auth

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const appleClientSecretTTL = 5 * time.Minute

// appleClient exchanges sign-in codes for refresh tokens and revokes them, which Apple requires when an account is deleted.
type appleClient struct {
	baseURL  string
	clientID string
	teamID   string
	keyID    string
	key      *ecdsa.PrivateKey
	http     *http.Client
}

func newAppleClient(client *http.Client, clientID, teamID, keyID, privateKey string) (*appleClient, error) {
	if clientID == "" || teamID == "" || keyID == "" || privateKey == "" {
		return nil, nil
	}
	key, err := jwt.ParseECPrivateKeyFromPEM([]byte(strings.ReplaceAll(privateKey, `\n`, "\n")))
	if err != nil {
		return nil, fmt.Errorf("parse apple private key: %w", err)
	}
	return &appleClient{baseURL: appleIssuer, clientID: clientID, teamID: teamID, keyID: keyID, key: key, http: client}, nil
}

func (c *appleClient) clientSecret() (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{
		Issuer:    c.teamID,
		Subject:   c.clientID,
		Audience:  jwt.ClaimStrings{appleIssuer},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(appleClientSecretTTL)),
	})
	token.Header["kid"] = c.keyID
	return token.SignedString(c.key)
}

func (c *appleClient) exchange(ctx context.Context, code string) (string, error) {
	var out struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := c.post(ctx, "/auth/token", url.Values{"code": {code}, "grant_type": {"authorization_code"}}, &out); err != nil {
		return "", fmt.Errorf("exchange apple code: %w", err)
	}
	return out.RefreshToken, nil
}

func (c *appleClient) revoke(ctx context.Context, refreshToken string) error {
	if err := c.post(ctx, "/auth/revoke", url.Values{"token": {refreshToken}, "token_type_hint": {"refresh_token"}}, nil); err != nil {
		return fmt.Errorf("revoke apple token: %w", err)
	}
	return nil
}

func (c *appleClient) post(ctx context.Context, path string, form url.Values, out any) error {
	secret, err := c.clientSecret()
	if err != nil {
		return fmt.Errorf("sign client secret: %w", err)
	}
	form.Set("client_id", c.clientID)
	form.Set("client_secret", secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusBadRequest:
		return fmt.Errorf("%w: apple answered 400", ErrInvalidProviderToken)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: apple answered %d", ErrUpstream, resp.StatusCode)
	case out == nil:
		return nil
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, providerMaxBody)).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
