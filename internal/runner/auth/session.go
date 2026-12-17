package auth

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// ParseSessions checks the command's output without exposing tokens in errors.
func ParseSessions(data []byte, roles []string) (map[string]string, error) {
	v, err := contract.NewValidator()
	if err != nil {
		return nil, fmt.Errorf("token login schema: %w", err)
	}
	var sessions map[string]string
	if v.Validate(contract.KindSessions, data) != nil || json.Unmarshal(data, &sessions) != nil || len(sessions) != len(roles) {
		return nil, errors.New("token login needs one JSON string per test role")
	}
	for _, role := range roles {
		if sessions[role] == "" {
			return nil, fmt.Errorf("token login has no session for %s", role)
		}
	}
	return sessions, nil
}
