package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestTestProviderSignsOnlyForThisRun(t *testing.T) {
	const issuer = "https://auth.test/pool"
	config := contract.Auth{Provider: &contract.Provider{Issuer: issuer, ClientID: "client"}, Users: []contract.TestUser{{Role: "admin", Email: "admin@fc.test", Claims: map[string]any{"team": "test"}}}}
	g := start(t)
	tokens, err := g.control.Provider(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	ctx := oidc.ClientContext(t.Context(), g.app)
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		t.Fatal(err)
	}
	verifier := p.Verifier(&oidc.Config{ClientID: "client"})
	id, err := verifier.Verify(ctx, tokens["admin"])
	if err != nil || id.Subject != "admin" {
		t.Fatalf("verification: %+v %v", id, err)
	}
	foreign, err := start(t).control.Provider(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(ctx, foreign["admin"]); err == nil {
		t.Fatal("accepted a foreign signature")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://auth.test/", strings.NewReader(`{"AuthParameters":{"USERNAME":"admin@fc.test"}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Amz-Target", "AWSCognitoIdentityProviderService.InitiateAuth")
	resp, err := g.app.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var got struct {
		AuthenticationResult struct{ IdToken, AccessToken string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	access, err := jwt.Parse(got.AuthenticationResult.AccessToken, func(_ *jwt.Token) (any, error) { return g.srv.provider.PublicKey(), nil }, jwt.WithIssuer(issuer), jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		t.Fatal(err)
	}
	claims := access.Claims.(jwt.MapClaims)
	if claims["token_use"] != "access" || claims["client_id"] != "client" || claims["scope"] != "openid" || claims["aud"] != nil {
		t.Fatal("invalid Cognito access claims")
	}
	decoded, err := jwt.Parse(got.AuthenticationResult.IdToken, func(_ *jwt.Token) (any, error) { return g.srv.provider.PublicKey(), nil }, jwt.WithIssuer(issuer), jwt.WithAudience("client"), jwt.WithValidMethods([]string{"RS256"}))
	if err != nil || decoded.Claims.(jwt.MapClaims)["team"] != "test" {
		t.Fatalf("cognito: %v", err)
	}
	for _, c := range g.calls(t) {
		if strings.Contains(c.Response.Body, tokens["admin"]) {
			t.Fatal("token in gateway evidence")
		}
	}
}
