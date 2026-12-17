// Package auth simulates sign-in for the test users inside one gateway.
package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"

	"github.com/MattJColes/feature-complete/internal/contract"
)

type sessionPair struct{ id, access string }

// Provider contains only the public key and signed test tokens.
type Provider struct {
	issuer, base string
	hosts        []string
	key          jose.JSONWebKey
	users        map[string]sessionPair
}

// PublicKey verifies the tokens this run issued.
func (p *Provider) PublicKey() any { return p.key.Key }

// New signs one token per user and discards the private key.
func New(a contract.Auth) (*Provider, map[string]string, error) {
	if a.Provider == nil {
		return nil, nil, errors.New("missing provider")
	}
	cfg := a.Provider
	u, err := url.Parse(cfg.Issuer)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || cfg.ClientID == "" {
		return nil, nil, errors.New("invalid provider issuer or client ID")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, fmt.Errorf("provider key: %w", err)
	}
	p := &Provider{issuer: strings.TrimSuffix(cfg.Issuer, "/"), base: strings.TrimSuffix(u.Path, "/"), hosts: append(slices.Clone(cfg.Hosts), strings.ToLower(u.Hostname())), users: map[string]sessionPair{}, key: jose.JSONWebKey{Key: &key.PublicKey, KeyID: "fc-test", Algorithm: "RS256", Use: "sig"}}
	tokens := map[string]string{}
	now := time.Now()
	for _, user := range a.Users {
		if _, ok := tokens[user.Role]; ok {
			return nil, nil, errors.New("duplicate test role")
		}
		claims := jwt.MapClaims{}
		for k, v := range user.Claims {
			claims[k] = v
		}
		claims["iss"], claims["aud"], claims["sub"] = p.issuer, cfg.ClientID, user.Role
		claims["role"], claims["email"], claims["token_use"] = user.Role, user.Email, "id"
		claims["iat"], claims["exp"] = now.Unix(), now.Add(time.Hour).Unix()
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = p.key.KeyID
		raw, err := token.SignedString(key)
		if err != nil {
			return nil, nil, fmt.Errorf("mint test token: %w", err)
		}
		tokens[user.Role] = raw
		delete(claims, "aud")
		claims["token_use"], claims["client_id"] = "access", cfg.ClientID
		if _, ok := claims["scope"]; !ok {
			claims["scope"] = "openid"
		}
		access, err := token.SignedString(key)
		if err != nil {
			return nil, nil, fmt.Errorf("mint access token: %w", err)
		}
		if strings.HasPrefix(u.Hostname(), "cognito-idp.") || user.Claims["token_use"] == "access" {
			tokens[user.Role] = access
		}
		pair := sessionPair{id: raw, access: access}
		p.users[user.Role], p.users[user.Email] = pair, pair
	}
	return p, tokens, nil
}

// Answer recognises only configured hosts and the provider's sign-in endpoints.
func (p *Provider) Answer(host, method, path, target string, body []byte) (int, any) {
	if p == nil || !slices.Contains(p.hosts, host) {
		return 0, nil
	}
	switch {
	case method == "GET" && path == p.base+"/.well-known/openid-configuration":
		return 200, map[string]any{"issuer": p.issuer, "jwks_uri": p.issuer + "/.well-known/jwks.json", "token_endpoint": p.issuer + "/token", "id_token_signing_alg_values_supported": []string{"RS256"}}
	case method == "GET" && path == p.base+"/.well-known/jwks.json":
		return 200, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{p.key}}
	case method == "POST" && target == "AWSCognitoIdentityProviderService.InitiateAuth":
		var in struct{ AuthParameters map[string]string }
		if json.Unmarshal(body, &in) == nil {
			if token, ok := p.users[in.AuthParameters["USERNAME"]]; ok {
				return 200, map[string]any{"AuthenticationResult": map[string]any{"IdToken": token.id, "AccessToken": token.access, "TokenType": "Bearer", "ExpiresIn": 3600}}
			}
		}
	case method == "POST" && (path == p.base+"/token" || path == "/oauth2/token"):
		values, err := url.ParseQuery(string(body))
		if err == nil {
			if token, ok := p.users[values.Get("username")]; ok {
				return 200, map[string]any{"id_token": token.id, "access_token": token.access, "token_type": "Bearer", "expires_in": 3600}
			}
		}
	default:
		return 0, nil
	}
	return 400, map[string]string{"error": "invalid_grant"}
}
