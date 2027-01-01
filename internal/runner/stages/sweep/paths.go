package sweep

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"

	"github.com/MattJColes/feature-complete/internal/runner/browser"
)

// notSlug is what a folder name built from a route cannot hold.
var notSlug = regexp.MustCompile(`[^A-Za-z0-9]+`)

// slug turns a route into a folder name.
func slug(p string) string {
	s := strings.Trim(notSlug.ReplaceAllString(p, "-"), "-")
	return cmp.Or(strings.ToLower(s), "root")
}

// folder names a route's evidence folder: its slug plus a short hash of
// the route, so routes that differ only in punctuation never share one.
func folder(p string) string {
	sum := sha256.Sum256([]byte(p))
	return slug(p) + "-" + hex.EncodeToString(sum[:4])
}

// requestKey names a request a page made by its method and path.
func requestKey(f browser.FailedRequest) string {
	return f.Method + " " + pathOf(f.URL)
}

func pathOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return cmp.Or(u.Path, "/")
}
