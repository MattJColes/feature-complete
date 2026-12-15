package sandbox

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// proxyAllows starts a build through the fake docker with the given
// manifest egress and registry mirrors, and returns the hosts the build
// proxy was started with. The fake fails the next step, so nothing else
// runs.
func proxyAllows(t *testing.T, egress *contract.Egress, mirrors []string) []string {
	t.Helper()
	f, d := newFakeDocker(t, rule{pattern: "inspect *", code: 1})
	sb := &Sandbox{
		opts: Options{
			Workspace:       t.TempDir(),
			Log:             io.Discard,
			Manifest:        contract.Manifest{Egress: egress},
			RegistryMirrors: mirrors,
		},
		project: "fc-abcdef12",
		docker:  d,
		helper:  "fc-helper:test",
	}
	if err := sb.build(t.Context(), Command{}); err == nil {
		t.Fatal("build passed, though the fake fails inspect")
	}
	calls := f.calls()
	i := index(calls, "run -d --name fc-abcdef12-proxy")
	if i < 0 {
		t.Fatalf("the build proxy never started; calls:\n%v", calls)
	}
	_, flags, _ := strings.Cut(calls[i], " sandbox-proxy")
	var allow []string
	fields := strings.Fields(flags)
	for j := 0; j+1 < len(fields); j++ {
		if fields[j] == "--allow" {
			allow = append(allow, fields[j+1])
		}
	}
	return allow
}

// TestTheBuildProxyLetsFcsOwnMirrorThrough is the bug the mirror tests hid:
// the proxy's allowlist was the manifest's egress.build alone, so it
// refused the mirror fcx configured and BuildKit quietly fell back to
// Docker Hub.
func TestTheBuildProxyLetsFcsOwnMirrorThrough(t *testing.T) {
	hub := []string{"registry-1.docker.io", "auth.docker.io"}
	for _, c := range []struct {
		name    string
		egress  *contract.Egress
		mirrors []string
		want    []string
	}{
		{"no mirror", &contract.Egress{Build: hub}, nil, hub},
		{"mirror added", &contract.Egress{Build: hub}, []string{"mirror.gcr.io"}, append(slices.Clone(hub), "mirror.gcr.io")},
		{"no egress.build", nil, []string{"mirror.gcr.io"}, []string{"mirror.gcr.io"}},
		{"listed once", &contract.Egress{Build: []string{"mirror.gcr.io"}}, []string{"mirror.gcr.io"}, []string{"mirror.gcr.io"}},
		{"host of a URL with a port", nil, []string{"https://Mirror.GCR.io.:443"}, []string{"mirror.gcr.io"}},
		{"host with a port", nil, []string{"mirror.example:5000", "m2.example"}, []string{"mirror.example", "m2.example"}},
		{"no host", nil, []string{"", "https://"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := proxyAllows(t, c.egress, c.mirrors); !slices.Equal(got, c.want) {
				t.Errorf("the proxy allows %v, want %v", got, c.want)
			}
			// The fake docker folds an empty --allow away, so check the
			// list itself too.
			var build []string
			if c.egress != nil {
				build = c.egress.Build
			}
			if got := buildAllowlist(build, c.mirrors); !slices.Equal(got, c.want) {
				t.Errorf("buildAllowlist = %q, want %q", got, c.want)
			}
		})
	}
}

// TestTheMirrorsLeaveTheManifestAlone checks the allowlist is a copy: the
// manifest the run reports and re-checks still lists only what the base
// branch asked for.
func TestTheMirrorsLeaveTheManifestAlone(t *testing.T) {
	build := make([]string, 1, 4)
	build[0] = "registry-1.docker.io"
	egress := &contract.Egress{Build: build}
	proxyAllows(t, egress, []string{"mirror.gcr.io"})
	if got := egress.Build; !slices.Equal(got, []string{"registry-1.docker.io"}) {
		t.Errorf("egress.build became %v", got)
	}
	if spare := build[len(build):cap(build)]; slices.ContainsFunc(spare, func(h string) bool { return h != "" }) {
		t.Errorf("the manifest's backing array now holds %q", spare)
	}
}

// TestTheProxyMatchesTheMirrorsHost checks MirrorHost gives the name the
// proxy compares against, for each way a mirror can be written.
func TestTheProxyMatchesTheMirrorsHost(t *testing.T) {
	for in, want := range map[string]string{
		"mirror.gcr.io":              "mirror.gcr.io",
		"mirror.gcr.io:443":          "mirror.gcr.io",
		"https://Mirror.gcr.io:443/": "mirror.gcr.io",
		"mirror.gcr.io.":             "mirror.gcr.io",
		"mirror.example/v2":          "mirror.example",
		"":                           "",
		"https://":                   "",
	} {
		if got := MirrorHost(in); got != want {
			t.Errorf("MirrorHost(%q) = %q, want %q", in, got, want)
		}
	}
}
