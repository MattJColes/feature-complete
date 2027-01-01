package sandbox

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

// listing is one line of the reaper's network or container listing.
func listing(project string, created time.Time, maxAge time.Duration, dockerCreated time.Time) string {
	c, m, d := "", "", ""
	if !created.IsZero() {
		c = fmt.Sprint(created.Unix())
	}
	if maxAge != 0 {
		m = fmt.Sprint(int(maxAge.Seconds()))
	}
	if !dockerCreated.IsZero() {
		d = dockerCreated.UTC().Format("2006-01-02 15:04:05.999999999 -0700 MST")
	}
	return strings.Join([]string{project, c, m, d, ""}, "|")
}

// ownedListing is a listing line for a resource whose labels name the
// process that made it.
func ownedListing(project string, created time.Time, maxAge time.Duration, owner string) string {
	l := listing(project, created, maxAge, created)
	return strings.TrimSuffix(l, "|") + "|" + owner
}

func reaper(t *testing.T, d *dockerCLI, log *bytes.Buffer) *Sandbox {
	t.Helper()
	return &Sandbox{opts: Options{Log: log, OrphanAge: 3 * time.Hour}, project: "fc-mine0001", docker: d}
}

// TestReapRemovesOnlyOldProjects checks which projects count as orphans:
// those whose newest resource is past its own max age, or past the
// reaper's when the resources predate the label. Fresh projects, projects
// with a long max age, the reaper's own project and anything that is not a
// sandbox project are left alone.
func TestReapRemovesOnlyOldProjects(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	nets := strings.Join([]string{
		listing("fc-old111", now.Add(-4*time.Hour), time.Hour, now.Add(-4*time.Hour)),
		listing("fc-new222", now.Add(-10*time.Minute), time.Hour, now.Add(-10*time.Minute)),
		listing("fc-legacy3", time.Time{}, 0, now.Add(-5*time.Hour)),
		listing("fc-long444", now.Add(-4*time.Hour), 10*time.Hour, now.Add(-4*time.Hour)),
		listing("fc-mixed5", now.Add(-4*time.Hour), time.Hour, now.Add(-4*time.Hour)),
		listing("fc-young6", now.Add(-20*time.Minute), time.Minute, now.Add(-20*time.Minute)),
		listing("fc-mine0001", now.Add(-9*time.Hour), time.Hour, now.Add(-9*time.Hour)),
		listing("other-thing", now.Add(-9*time.Hour), time.Hour, now.Add(-9*time.Hour)),
		listing("fc-nodate7", time.Time{}, 0, time.Time{}),
		listing("fc-wide888", now.Add(-4*time.Hour), 10*time.Hour, now.Add(-4*time.Hour)),
	}, "\n") + "\n"
	// fc-wide888's network asks for ten hours and its container for one: the
	// longest age wins, whichever is listed last.
	ctrs := listing("fc-mixed5", now.Add(-5*time.Minute), time.Hour, now.Add(-5*time.Minute)) + "\n" +
		listing("fc-wide888", now.Add(-4*time.Hour), time.Hour, now.Add(-4*time.Hour)) + "\n"
	f, d := newFakeDocker(t,
		rule{pattern: "network ls --filter label=dev.feature-complete.sandbox --format*", output: nets},
		rule{pattern: "ps -a --filter label=dev.feature-complete.sandbox --format*", output: ctrs},
		rule{pattern: "ps -aq --filter label=dev.feature-complete.sandbox=fc-old111", output: "c1\n"},
		rule{pattern: "ps -aq --filter label=com.docker.compose.project=fc-old111", output: "c2\nc1\n"},
		rule{pattern: "ps -a --filter name=buildx_buildkit_fc-old1110 --format*", output: "buildx_buildkit_fc-old1110\nbuildx_buildkit_fc-old11105\n"},
		rule{pattern: "volume ls -q --filter label=com.docker.compose.project=fc-old111", output: "fc-old111_data\n"},
		rule{pattern: "volume ls -q --filter name=buildx_buildkit_fc-old1110_state", output: "buildx_buildkit_fc-old1110_state\nbuildx_buildkit_fc-old11105_state\n"},
		rule{pattern: "volume ls -q --filter label=dev.feature-complete.sandbox=fc-old111", output: "fc-old111-gateway-ca\n"},
		rule{pattern: "image ls -q --filter label=dev.feature-complete.sandbox=fc-old111", output: "sha256:i1\n"},
		rule{pattern: "image ls -q --filter label=com.docker.compose.project=fc-old111", output: "sha256:i2\n"},
		rule{pattern: "network ls -q --filter label=dev.feature-complete.sandbox=fc-old111", output: "n1\nn2\n"},
		rule{pattern: "network ls -q --filter label=dev.feature-complete.sandbox=fc-legacy3", output: "n3\n"},
	)
	var log bytes.Buffer
	reaper(t, d, &log).reapOrphans(t.Context(), now)
	calls := f.calls()
	for _, keep := range []string{"fc-new222", "fc-long444", "fc-mixed5", "fc-young6", "fc-mine0001", "other-thing", "fc-nodate7", "fc-wide888"} {
		for _, c := range calls {
			if strings.Contains(c, "="+keep) || strings.Contains(c, "_"+keep) || strings.HasSuffix(c, " "+keep) {
				t.Errorf("the reaper touched %s, which is not an orphan: %q", keep, c)
			}
		}
	}
	for _, want := range []string{
		"rm -f -v c1 c2",
		"rm -f -v buildx_buildkit_fc-old1110",
		"volume rm -f fc-old111_data buildx_buildkit_fc-old1110_state fc-old111-gateway-ca",
		"image rm -f sha256:i1",
		"image rm -f sha256:i2",
		"network rm n1 n2",
		"network rm n3",
	} {
		if !containsCall(calls, want) {
			t.Errorf("the reaper never ran %q; calls:\n%s", want, strings.Join(calls, "\n"))
		}
	}
	for _, c := range calls {
		if strings.Contains(c, "fc-old11105") {
			t.Errorf("the reaper removed another project's builder by a name prefix: %q", c)
		}
	}
	ctr, builder, net := indexExact(calls, "rm -f -v c1 c2"), indexExact(calls, "rm -f -v buildx_buildkit_fc-old1110"), indexExact(calls, "network rm n1 n2")
	if ctr >= builder || builder >= net {
		t.Errorf("removal order containers %d, builder %d, networks %d; want containers, then the builder, then networks", ctr, builder, net)
	}
	for _, p := range []string{"fc-old111", "fc-legacy3"} {
		if !strings.Contains(log.String(), "removed orphaned sandbox "+p) {
			t.Errorf("the log does not name %s:\n%s", p, log.String())
		}
	}
}

// TestReapRemovesProjectsWhoseRunDied checks a project whose process has
// exited is removed at once, long before its max age, while a project
// whose owner still runs, or whose owner the reaper cannot check, waits for
// its age.
func TestReapRemovesProjectsWhoseRunDied(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	made := now.Add(-5 * time.Minute)
	nets := strings.Join([]string{
		ownedListing("fc-dead111", made, time.Hour, "dead"),
		ownedListing("fc-live222", made, time.Hour, "alive"),
		ownedListing("fc-elsewhere3", made, time.Hour, "unknown"),
		ownedListing("fc-split444", made, time.Hour, "dead"),
		listing("fc-unowned5", made, time.Hour, made),
		ownedListing("fc-halfowned6", made, time.Hour, "dead"),
	}, "\n") + "\n"
	// fc-split444's container was made by a process that still runs, and
	// fc-halfowned6's by one that wrote no owner: neither can be judged dead.
	ctrs := ownedListing("fc-split444", made, time.Hour, "alive") + "\n" +
		listing("fc-halfowned6", made, time.Hour, made) + "\n" +
		ownedListing("fc-dead111", made, time.Hour, "dead") + "\n"
	f, d := newFakeDocker(t,
		rule{pattern: "network ls --filter label=dev.feature-complete.sandbox --format*", output: nets},
		rule{pattern: "ps -a --filter label=dev.feature-complete.sandbox --format*", output: ctrs},
		rule{pattern: "ps -aq --filter label=dev.feature-complete.sandbox=fc-dead111", output: "c1\n"},
		rule{pattern: "network ls -q --filter label=dev.feature-complete.sandbox=fc-dead111", output: "n1\n"},
	)
	var log bytes.Buffer
	r := reaper(t, d, &log)
	r.gone = func(owner string) bool { return owner == "dead" }
	r.reapOrphans(t.Context(), now)
	calls := f.calls()
	for _, want := range []string{"rm -f -v c1", "network rm n1"} {
		if !containsCall(calls, want) {
			t.Errorf("the reaper never ran %q; calls:\n%s", want, strings.Join(calls, "\n"))
		}
	}
	for _, keep := range []string{"fc-live222", "fc-elsewhere3", "fc-split444", "fc-unowned5", "fc-halfowned6"} {
		for _, c := range calls {
			if strings.Contains(c, "="+keep) || strings.Contains(c, "_"+keep) {
				t.Errorf("the reaper touched %s, whose run may still be going: %q", keep, c)
			}
		}
	}
	if !strings.Contains(log.String(), "removed sandbox fc-dead111 left by a run that is no longer running") {
		t.Errorf("the log does not say why fc-dead111 went:\n%s", log.String())
	}
}

// TestReapLogsFailuresAndKeepsTheNetworkAnchor checks a reaper error never
// stops the run, and that the project's network is kept when another
// removal failed: the network is how a later boot finds the project, so the
// leftovers can be reaped instead of leaking.
func TestReapLogsFailuresAndKeepsTheNetworkAnchor(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	f, d := newFakeDocker(t,
		rule{pattern: "network ls --filter label=dev.feature-complete.sandbox --format*", code: 1},
		rule{pattern: "ps -a --filter label=dev.feature-complete.sandbox --format*", output: listing("fc-old111", now.Add(-4*time.Hour), time.Hour, time.Time{}) + "\n"},
		rule{pattern: "ps -aq --filter label=dev.feature-complete.sandbox=fc-old111", output: "c1\n"},
		rule{pattern: "rm -f -v c1", code: 1},
		rule{pattern: "network ls -q --filter label=dev.feature-complete.sandbox=fc-old111", output: "n1\n"},
	)
	var log bytes.Buffer
	reaper(t, d, &log).reapOrphans(t.Context(), now)
	if containsCall(f.calls(), "network rm n1") {
		t.Errorf("the network went while the containers failed, so a later boot cannot find the project; calls:\n%s", strings.Join(f.calls(), "\n"))
	}
	for _, want := range []string{"list the sandbox networks", "remove the containers", "keeping the network of fc-old111"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log does not mention %q:\n%s", want, log.String())
		}
	}
}

// TestReapWithACancelledContextDoesNothing checks a cancelled boot does not
// block on the reaper.
func TestReapWithACancelledContextDoesNothing(t *testing.T) {
	f, d := newFakeDocker(t)
	var log bytes.Buffer
	reaper(t, d, &log).reapOrphans(cancelled(), time.Now())
	if n := len(f.calls()); n != 0 {
		t.Errorf("the reaper ran %d calls on a cancelled context", n)
	}
	if log.Len() != 0 {
		t.Errorf("the reaper logged on a cancelled context:\n%s", log.String())
	}
}

// TestEveryResourceCarriesTheCreatedAndMaxAgeLabels checks the labels a
// later reaper reads.
func TestEveryResourceCarriesTheCreatedAndMaxAgeLabels(t *testing.T) {
	created := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		age  time.Duration
		want string
	}{
		"the default":         {0, "10800"},
		"a budget's age":      {2 * time.Hour, "7200"},
		"raised to the floor": {time.Minute, "1800"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := &Sandbox{opts: Options{OrphanAge: tc.age}, project: "fc-abcdef12", created: created}
			got := strings.Join(s.labels(), " ")
			want := fmt.Sprintf("--label dev.feature-complete.sandbox=fc-abcdef12 --label dev.feature-complete.created=%d --label dev.feature-complete.max-age=%s", created.Unix(), tc.want)
			if got != want {
				t.Errorf("labels() = %q, want %q", got, want)
			}
		})
	}
	f, d := newFakeDocker(t)
	s := &Sandbox{opts: Options{}, project: "fc-abcdef12", created: created, docker: d}
	if err := s.network(t.Context(), "fc-abcdef12-run", true); err != nil {
		t.Fatal(err)
	}
	if c := f.calls(); len(c) != 1 || !strings.Contains(c[0], "--label dev.feature-complete.created=") {
		t.Errorf("network create without the created label: %v", c)
	}
}

func containsCall(calls []string, want string) bool { return indexExact(calls, want) >= 0 }

func indexExact(calls []string, want string) int {
	for i, c := range calls {
		if c == want {
			return i
		}
	}
	return -1
}

func TestBootRecordsRunnerContainerOwner(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name, inspect, want string
		code                int
	}{
		{"full ID", id, "docker/" + id, 0},
		{"short ID", id[:12], "", 0},
		{"invalid ID", strings.Repeat("g", 64), "", 0},
		{"inspect failed", id, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, d := newFakeDocker(t,
				rule{pattern: "container inspect --format {{.Id}} -- fc-runner-abc", output: tc.inspect, code: tc.code},
				rule{pattern: "info --format*", output: "{}"},
			)
			var log bytes.Buffer
			s := reaper(t, d, &log)
			s.stateDir = t.TempDir()
			s.opts.Self, s.opts.Docker, s.opts.Environ = "fc-runner-abc", d.bin, d.env
			s.opts.RequireGVisor = true // Stop before the build.
			if err := s.boot(t.Context(), plan{}); err == nil {
				t.Fatal("expected missing runtime")
			}
			if s.owner != tc.want {
				t.Fatalf("owner = %q, want %q", s.owner, tc.want)
			}
		})
	}
}

func TestReapChecksContainerOwnersAfterBothListings(t *testing.T) {
	now := time.Now()
	id := strings.Repeat("a", 64)
	owner := "docker/" + id
	line := ownedListing("fc-old111", now, time.Hour, owner)
	for _, tc := range []struct {
		name, other, result   string
		netErr, ctrErr, psErr int
		reap                  bool
	}{
		{name: "removed", other: owner, reap: true},
		{name: "still present including stopped", other: owner, result: id},
		{name: "owner query failed", other: owner, psErr: 1},
		{name: "network listing failed", other: owner, netErr: 1},
		{name: "container listing failed", other: owner, ctrErr: 1},
		{name: "short ID", other: owner[:20]},
		{name: "malformed owner field", other: owner + "|extra"},
		{name: "unknown resource"},
		{name: "different owners", other: "docker/" + strings.Repeat("b", 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const networks = "network ls --filter label=dev.feature-complete.sandbox --format"
			const containers = "ps -a --filter label=dev.feature-complete.sandbox --format"
			query := "ps -aq --no-trunc --filter id=" + id
			f, d := newFakeDocker(t,
				rule{pattern: networks + "*", output: line, code: tc.netErr},
				rule{pattern: containers + "*", output: ownedListing("fc-old111", now, time.Hour, tc.other), code: tc.ctrErr},
				rule{pattern: query, output: tc.result, code: tc.psErr},
				rule{pattern: "network ls -q --filter label=dev.feature-complete.sandbox=fc-old111", output: "n1"},
			)
			var log bytes.Buffer
			reaper(t, d, &log).reapOrphans(t.Context(), now)
			calls := f.calls()
			if got := containsCall(calls, "network rm n1"); got != tc.reap {
				t.Fatalf("removed = %t, want %t: %v", got, tc.reap, calls)
			}
			if tc.reap && (index(calls, query) <= index(calls, networks) || index(calls, query) <= index(calls, containers)) {
				t.Errorf("checked ownership before resource listings: %v", calls)
			}
		})
	}
}
