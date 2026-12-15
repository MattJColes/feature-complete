package live

import (
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/featuremap"
)

func TestADraftHidesATestUsersPasswordThatAPageShows(t *testing.T) {
	c := featuremap.Crawl{Roles: []string{"admin"}, Pages: []featuremap.Page{{
		Path: "/settings/team", Heading: "Team, invite with s3cret-Passw0rd", Roles: []string{"admin"},
		Links: []featuremap.Link{{Text: "Reset to s3cret-Passw0rd", Path: "/"}},
	}}}
	got := draft(c, []string{"s3cret-Passw0rd"})
	if strings.Contains(got, "s3cret-Passw0rd") {
		t.Fatalf("the draft holds the password:\n%s", got)
	}
	if !strings.Contains(got, "## Team") {
		t.Errorf("the draft lost its entry:\n%s", got)
	}
}
