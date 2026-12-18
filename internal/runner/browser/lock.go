package browser

import "github.com/MattJColes/feature-complete/internal/core/origin"

// Lock limits the browser to the application origins.
type Lock = origin.Lock

// BlockedError describes attempted navigation outside those origins.
type BlockedError = origin.BlockedError

// NewLock shares the origin policy with the host's evidence validator.
func NewLock(baseURL string, extraOrigins []string) (*Lock, error) {
	return origin.NewLock(baseURL, extraOrigins)
}
