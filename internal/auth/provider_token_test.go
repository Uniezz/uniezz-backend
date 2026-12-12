package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testGoogleClientID = "test-client.apps.googleusercontent.com"

type testProvider struct {
	key     *rsa.PrivateKey
	fetches atomic.Int32
	server  *httptest.Server
}

func newTestProvider(t *testing.T) *testProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	p := &testProvider{key: key}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		p.fetches.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "k1",
			"kty": "RSA",
			"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(p.server.Close)
	return p
}

func (p *testProvider) verifier() *providerVerifier {
	v := newProviderVerifier(p.server.Client(), []string{testGoogleClientID}, "com.uniezz")
	v.keys[ProviderGoogle].url = p.server.URL
	v.keys[ProviderApple].url = p.server.URL
	return v
}

func (p *testProvider) token(t *testing.T, claims providerClaims, kid string) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	signed, err := token.SignedString(p.key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func googleClaims(subject string) providerClaims {
	return providerClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "https://accounts.google.com",
			Audience:  jwt.ClaimStrings{testGoogleClientID},
			Subject:   subject,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		GivenName:  "Jan",
		FamilyName: "Kowalski",
	}
}

func TestProviderVerifier(t *testing.T) {
	ctx := context.Background()

	t.Run("a valid google token gives the account and its names", func(t *testing.T) {
		p := newTestProvider(t)

		acc, err := p.verifier().verify(ctx, ProviderGoogle, p.token(t, googleClaims("123"), "k1"))
		if err != nil {
			t.Fatalf("verify failed: %v", err)
		}
		if acc.Subject != "123" || acc.FirstName != "Jan" || acc.LastName != "Kowalski" {
			t.Errorf("unexpected account %+v", acc)
		}
	})

	for _, tc := range []struct {
		name   string
		change func(*providerClaims)
	}{
		{"an expired token", func(c *providerClaims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour)) }},
		{"a token for another app", func(c *providerClaims) { c.Audience = jwt.ClaimStrings{"other-app"} }},
		{"a token from another issuer", func(c *providerClaims) { c.Issuer = "https://evil.example" }},
		{"a token without a subject", func(c *providerClaims) { c.Subject = "" }},
		{"a token without an expiry", func(c *providerClaims) { c.ExpiresAt = nil }},
	} {
		t.Run(tc.name+" is rejected", func(t *testing.T) {
			p := newTestProvider(t)
			claims := googleClaims("123")
			tc.change(&claims)

			_, err := p.verifier().verify(ctx, ProviderGoogle, p.token(t, claims, "k1"))
			if !errors.Is(err, ErrInvalidProviderToken) {
				t.Errorf("expected ErrInvalidProviderToken, got %v", err)
			}
		})
	}

	t.Run("a google token is not accepted as an apple token", func(t *testing.T) {
		p := newTestProvider(t)

		_, err := p.verifier().verify(ctx, ProviderApple, p.token(t, googleClaims("123"), "k1"))
		if !errors.Is(err, ErrInvalidProviderToken) {
			t.Errorf("expected ErrInvalidProviderToken, got %v", err)
		}
	})

	t.Run("a token signed by another key is rejected", func(t *testing.T) {
		p := newTestProvider(t)
		other := newTestProvider(t)

		_, err := p.verifier().verify(ctx, ProviderGoogle, other.token(t, googleClaims("123"), "k1"))
		if !errors.Is(err, ErrInvalidProviderToken) {
			t.Errorf("expected ErrInvalidProviderToken, got %v", err)
		}
	})

	t.Run("unknown key ids do not refetch the keys on every token", func(t *testing.T) {
		p := newTestProvider(t)
		v := p.verifier()

		for range 3 {
			_, _ = v.verify(ctx, ProviderGoogle, p.token(t, googleClaims("123"), "unknown"))
		}
		if n := p.fetches.Load(); n != 1 {
			t.Errorf("expected 1 key fetch, got %d", n)
		}
	})

	t.Run("a provider without a client id is disabled", func(t *testing.T) {
		p := newTestProvider(t)
		v := newProviderVerifier(p.server.Client(), nil, "")

		_, err := v.verify(ctx, ProviderGoogle, p.token(t, googleClaims("123"), "k1"))
		if !errors.Is(err, ErrProviderDisabled) {
			t.Errorf("expected ErrProviderDisabled, got %v", err)
		}
	})
}
