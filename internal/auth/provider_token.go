package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Provider string

const (
	ProviderGoogle Provider = "google"
	ProviderApple  Provider = "apple"
)

const (
	providerKeysTTL      = time.Hour
	providerKeysMinFetch = time.Minute
	providerHTTPTimeout  = 5 * time.Second
	providerMaxBody      = 1 << 20
	googleKeysURL        = "https://www.googleapis.com/oauth2/v3/certs"
	appleKeysURL         = "https://appleid.apple.com/auth/keys"
	appleIssuer          = "https://appleid.apple.com"
)

var providerIssuers = map[Provider][]string{
	ProviderGoogle: {"https://accounts.google.com", "accounts.google.com"},
	ProviderApple:  {appleIssuer},
}

type providerAccount struct {
	Provider  Provider
	Subject   string
	FirstName string
	LastName  string
}

type providerClaims struct {
	jwt.RegisteredClaims
	GivenName  string `json:"given_name"`
	FamilyName string `json:"family_name"`
}

type providerVerifier struct {
	audiences map[Provider][]string
	keys      map[Provider]*providerKeys
}

func newProviderVerifier(client *http.Client, googleClientIDs []string, appleClientID string) *providerVerifier {
	v := &providerVerifier{
		audiences: map[Provider][]string{ProviderGoogle: googleClientIDs},
		keys: map[Provider]*providerKeys{
			ProviderGoogle: {url: googleKeysURL, client: client, now: time.Now},
			ProviderApple:  {url: appleKeysURL, client: client, now: time.Now},
		},
	}
	if appleClientID != "" {
		v.audiences[ProviderApple] = []string{appleClientID}
	}
	return v
}

func (v *providerVerifier) enabled(p Provider) bool {
	return len(v.audiences[p]) > 0
}

func (v *providerVerifier) verify(ctx context.Context, p Provider, raw string) (providerAccount, error) {
	var claims providerClaims
	if err := v.parse(ctx, p, raw, &claims, true); err != nil {
		return providerAccount{}, err
	}
	if claims.Subject == "" {
		return providerAccount{}, fmt.Errorf("%w: no subject", ErrInvalidProviderToken)
	}
	return providerAccount{Provider: p, Subject: claims.Subject, FirstName: claims.GivenName, LastName: claims.FamilyName}, nil
}

type appleEvent struct {
	Type    string `json:"type"`
	Subject string `json:"sub"`
}

// verifyAppleEvent reads a server-to-server notification, whose events claim is a JSON string.
func (v *providerVerifier) verifyAppleEvent(ctx context.Context, raw string) (appleEvent, error) {
	var claims struct {
		jwt.RegisteredClaims
		Events string `json:"events"`
	}
	// Apple's notifications carry iat but no exp; replaying one is harmless, as removing a login twice changes nothing
	if err := v.parse(ctx, ProviderApple, raw, &claims, false); err != nil {
		return appleEvent{}, err
	}
	var ev appleEvent
	if err := json.Unmarshal([]byte(claims.Events), &ev); err != nil || ev.Subject == "" {
		return appleEvent{}, fmt.Errorf("%w: bad events claim", ErrInvalidProviderToken)
	}
	return ev, nil
}

func (v *providerVerifier) parse(ctx context.Context, p Provider, raw string, claims jwt.Claims, requireExpiry bool) error {
	if !v.enabled(p) {
		return ErrProviderDisabled
	}
	opts := []jwt.ParserOption{jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuedAt(), jwt.WithLeeway(time.Minute)}
	if requireExpiry {
		opts = append(opts, jwt.WithExpirationRequired())
	}
	_, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return v.keys[p].key(ctx, kid)
	}, opts...)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidProviderToken, err)
	}
	issuer, _ := claims.GetIssuer()
	if !slices.Contains(providerIssuers[p], issuer) {
		return fmt.Errorf("%w: issuer %q", ErrInvalidProviderToken, issuer)
	}
	audience, _ := claims.GetAudience()
	if !slices.ContainsFunc(audience, func(aud string) bool { return slices.Contains(v.audiences[p], aud) }) {
		return fmt.Errorf("%w: audience %v", ErrInvalidProviderToken, audience)
	}
	return nil
}

type providerKeys struct {
	url    string
	client *http.Client
	now    func() time.Time

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
}

func (k *providerKeys) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	key, ok := k.keys[kid]
	age := k.now().Sub(k.fetched)
	// an unknown kid means the provider rotated its keys, but refetching on every bad token would let anyone hammer it
	if ok && age < providerKeysTTL || !ok && age < providerKeysMinFetch {
		if !ok {
			return nil, fmt.Errorf("unknown key %q", kid)
		}
		return key, nil
	}
	keys, err := fetchProviderKeys(ctx, k.client, k.url)
	if err != nil {
		if ok {
			return key, nil
		}
		return nil, fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	k.keys, k.fetched = keys, k.now()
	if key, ok = keys[kid]; !ok {
		return nil, fmt.Errorf("unknown key %q", kid)
	}
	return key, nil
}

func fetchProviderKeys(ctx context.Context, client *http.Client, url string) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build keys request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch keys: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch keys: status %d", resp.StatusCode)
	}
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, providerMaxBody)).Decode(&set); err != nil {
		return nil, fmt.Errorf("decode keys: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, jwk := range set.Keys {
		if jwk.Kty != "RSA" {
			continue
		}
		n, errN := base64.RawURLEncoding.DecodeString(jwk.N)
		e, errE := base64.RawURLEncoding.DecodeString(jwk.E)
		if errN != nil || errE != nil || len(e) > 4 {
			continue
		}
		keys[jwk.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	return keys, nil
}
