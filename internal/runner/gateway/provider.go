package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/auth"
)

// Provider starts the test provider over the runner-only control path.
func (c *Client) Provider(ctx context.Context, a contract.Auth) (map[string]string, error) {
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, fmt.Errorf("provider: %w", err)
	}
	var tokens map[string]string
	if err := c.do(ctx, http.MethodPut, "provider", raw, &tokens); err != nil {
		return nil, err
	}
	return tokens, nil
}

func (s *Server) startProvider(w http.ResponseWriter, r *http.Request) {
	var a contract.Auth
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&a); err != nil {
		http.Error(w, "invalid provider", 400)
		return
	}
	p, tokens, err := auth.New(a)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	s.mu.Lock()
	s.provider = p
	s.mu.Unlock()
	writeJSON(w, 200, tokens)
}
