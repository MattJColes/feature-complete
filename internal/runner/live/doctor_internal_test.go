package live

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/deps"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
)

func doctorManifest() contract.Manifest {
	return contract.Manifest{
		App: contract.App{
			Build: "docker compose build", Start: "docker compose up -d app",
			Health: "http://app:8080/health", BaseURL: "http://app:8080",
		},
		Setup: []string{"docker compose exec -T app migrate", "docker compose exec -T app seed"},
		Auth:  &contract.Auth{Users: []contract.TestUser{{Role: "admin"}, {Role: "member"}}},
	}
}

func TestBootStepsFollowTheManifest(t *testing.T) {
	m := doctorManifest()
	if got := strings.Join(bootSteps(m), " "); got != "build start health setup[0] setup[1] login" {
		t.Errorf("steps %q", got)
	}
	m.App.Build, m.Setup, m.Auth = "", nil, nil
	if got := strings.Join(bootSteps(m), " "); got != "start health login" {
		t.Errorf("steps with no build, setup or users %q", got)
	}
}

func statusLine(checks []contract.DoctorCheck) string {
	var parts []string
	for _, c := range checks {
		parts = append(parts, c.Name+":"+c.Status)
	}
	return strings.Join(parts, " ")
}

func TestABootFailurePassesTheStepsBeforeItAndSkipsTheRest(t *testing.T) {
	steps := bootSteps(doctorManifest())
	for _, c := range []struct {
		err       error
		want, fix string
	}{
		{
			&sandbox.BootError{Step: "health", ExitCode: 7, Output: "starting\ncurl: (7) Failed to connect\n"},
			"build:pass start:pass health:fail setup[0]:skip setup[1]:skip login:skip", "app.health answers 2xx",
		},
		{
			fmt.Errorf("live: %w", &sandbox.BootError{Step: "setup[1]", ExitCode: 1, Output: "seed: no such table"}),
			"build:pass start:pass health:pass setup[0]:pass setup[1]:fail login:skip", "fix setup[1]",
		},
		{
			&sandbox.BootError{Step: "build", ExitCode: 1},
			"build:fail start:skip health:skip setup[0]:skip setup[1]:skip login:skip", "fix app.build",
		},
		{
			&sandbox.BootError{Step: "start", ExitCode: -1, Err: errors.New("service app has a build section")},
			"build:pass start:fail health:skip setup[0]:skip setup[1]:skip login:skip", "fix app.start",
		},
		{
			&sandbox.BootError{Step: "login", ExitCode: -1, Err: errors.New("log in as member: no session cookie")},
			"build:pass start:pass health:pass setup[0]:pass setup[1]:pass login:fail", "password_env",
		},
	} {
		checks, ok := bootFailure(steps, c.err, nil)
		if !ok {
			t.Errorf("%v: not a boot failure", c.err)
			continue
		}
		if got := statusLine(checks); got != c.want {
			t.Errorf("%v:\n got %s\nwant %s", c.err, got, c.want)
		}
		for _, ch := range checks {
			if ch.Status == contract.DoctorFail && !strings.Contains(ch.Fix, c.fix) {
				t.Errorf("%s fix %q, want it to mention %q", ch.Name, ch.Fix, c.fix)
			}
		}
	}
}

func TestAFailedStepShowsItsExitCodeAndLastLine(t *testing.T) {
	checks, _ := bootFailure(bootSteps(doctorManifest()), &sandbox.BootError{Step: "health", ExitCode: 7, Output: "starting\ncurl: (7) Failed to connect\n\n"}, nil)
	if got := checks[2].Detail; got != "exit code 7: curl: (7) Failed to connect" {
		t.Errorf("detail %q", got)
	}
	checks, _ = bootFailure(bootSteps(doctorManifest()), &sandbox.BootError{Step: "login", ExitCode: -1, Err: errors.New("log in as member: no cookie")}, nil)
	if got := checks[5].Detail; got != "log in as member: no cookie" {
		t.Errorf("detail with no output %q", got)
	}
	long := strings.Repeat("x", 1000)
	checks, _ = bootFailure(bootSteps(doctorManifest()), &sandbox.BootError{Step: "build", ExitCode: 2, Output: long}, nil)
	if n := len(checks[0].Detail); n > detailMax {
		t.Errorf("a detail of %d bytes, over the cap of %d", n, detailMax)
	}
}

func TestARefusedBuildNamesTheHostToAdd(t *testing.T) {
	checks, _ := bootFailure(bootSteps(doctorManifest()), &sandbox.BootError{Step: "build", ExitCode: 1}, []string{"example.com"})
	if fix := checks[0].Fix; !strings.Contains(fix, "example.com") || !strings.Contains(fix, "egress.build") {
		t.Errorf("fix %q, want it to name example.com and egress.build", fix)
	}
	checks, _ = bootFailure(bootSteps(doctorManifest()), &sandbox.BootError{Step: "start", ExitCode: 1}, []string{"example.com"})
	if fix := checks[1].Fix; strings.Contains(fix, "example.com") {
		t.Errorf("a start failure blames the build's refused host: %q", fix)
	}
}

func TestAnUnavailableSandboxIsOneFailedCheck(t *testing.T) {
	checks, ok := bootFailure(bootSteps(doctorManifest()), fmt.Errorf("live: %w", &sandbox.UnavailableError{Err: errors.New("no Docker")}), nil)
	if !ok {
		t.Fatal("an unavailable sandbox is not reported")
	}
	if got := statusLine(checks); got != "sandbox:fail build:skip start:skip health:skip setup[0]:skip setup[1]:skip login:skip" {
		t.Errorf("checks %s", got)
	}
	if !strings.Contains(checks[0].Fix, "Docker") {
		t.Errorf("fix %q", checks[0].Fix)
	}
}

func TestOtherErrorsAreDoctorsOwn(t *testing.T) {
	for _, err := range []error{
		errors.New("disk full"),
		&sandbox.BootError{Step: "tests", ExitCode: 1},
	} {
		if _, ok := bootFailure(bootSteps(doctorManifest()), err, nil); ok {
			t.Errorf("%v is reported as a failed check", err)
		}
	}
}

func TestPassedChecksNameWhatRan(t *testing.T) {
	m := doctorManifest()
	for step, want := range map[string]string{
		"build": "docker compose build", "start": "docker compose up -d app", "health": "http://app:8080/health answered",
		"setup[1]": "docker compose exec -T app seed", "login": "admin, member logged in",
	} {
		c := passed(step, m)
		if c.Status != contract.DoctorPass || c.Detail != want {
			t.Errorf("%s: %s %q, want pass %q", step, c.Status, c.Detail, want)
		}
	}
	m.Auth = nil
	if c := passed("login", m); c.Status != contract.DoctorSkip {
		t.Errorf("login with no users is %s", c.Status)
	}
	// A long command is cut to the report's cap, and says it was cut.
	m.App.Build = strings.Repeat("x", 400)
	if c := passed("build", m); len(c.Detail) != detailMax || !strings.HasSuffix(c.Detail, "...") {
		t.Errorf("a 400 character build is %d characters: %q", len(c.Detail), c.Detail[len(c.Detail)-5:])
	}
}

func TestRefusalsKeepEachRefusedHostOnce(t *testing.T) {
	var log strings.Builder
	r := &refusals{next: &log}
	lines := "fc-sandbox: build: docker compose\n" +
		"fc-proxy: refused GET http://example.com/: example.com is not in egress.build\n" +
		"fc-proxy: refused CONNECT evil.test:443: evil.test is not in egress.build\nfc-proxy: refu"
	for _, chunk := range []string{lines[:40], lines[40:90], lines[90:]} {
		if _, err := r.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := io.WriteString(r, "sed GET http://example.com/again: refused\n"); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"fc-proxy: refused GET", "fc-proxy: refused", "fc-proxy: refused GET :"} {
		if host := refusedHost(line); host != "" {
			t.Errorf("%q gave host %q", line, host)
		}
	}
	if got := strings.Join(r.hosts(), " "); got != "example.com evil.test" {
		t.Errorf("hosts %q", got)
	}
	if !strings.Contains(log.String(), "fc-proxy: refused GET http://example.com/") {
		t.Error("the log did not pass through")
	}
}

func TestPhotoNamesAreSafeFileNames(t *testing.T) {
	for role, want := range map[string]string{"admin": "admin.png", "": "logged-out.png", "../etc/x y": "___etc_x_y.png"} {
		if got := photoName(role); got != want {
			t.Errorf("photoName(%q) = %q, want %q", role, got, want)
		}
	}
}

// Roles that sanitise to the same file name must not overwrite each other's
// photo.
func TestPhotoNamesStayUnique(t *testing.T) {
	used := map[string]bool{}
	var got []string
	for _, role := range []string{"a/b", "a?b", "a.b", "admin", "a/b", "admin-2", "admin"} {
		got = append(got, uniqueName(used, photoName(role)))
	}
	want := []string{"a_b.png", "a_b-2.png", "a_b-3.png", "admin.png", "a_b-4.png", "admin-2.png", "admin-3.png"}
	if !slices.Equal(got, want) {
		t.Errorf("names %v, want %v", got, want)
	}
}

// TestTheRegistryMirrorIsNotTheAppsHost checks doctor's fix line leaves
// fcx's own mirror out. The build proxy lets the mirror's host through, so
// it is refused only on another port or at an address that is not public:
// egress.build cannot fix either.
func TestTheRegistryMirrorIsNotTheAppsHost(t *testing.T) {
	for _, c := range []struct {
		mirrors []string
		want    string
	}{
		{nil, "mirror.gcr.io example.com"},
		{[]string{"mirror.gcr.io"}, "example.com"},
		{[]string{"https://mirror.gcr.io:443"}, "example.com"},
		{[]string{"Mirror.GCR.io."}, "example.com"},
		{[]string{"other.mirror"}, "mirror.gcr.io example.com"},
	} {
		if got := strings.Join(appHosts([]string{"mirror.gcr.io", "example.com"}, c.mirrors), " "); got != c.want {
			t.Errorf("mirrors %v: hosts %q, want %q", c.mirrors, got, c.want)
		}
	}
	// A mirror on its own port: the proxy refuses the port, and the host
	// it logs is still the mirror's.
	line := "fc-proxy: refused CONNECT mirror.local:5000: refused: port 5000 is not allowed"
	if got := appHosts([]string{refusedHost(line)}, []string{"mirror.local:5000"}); len(got) != 0 {
		t.Errorf("the mirror on port 5000 reached the fix line as %v", got)
	}
}

// A boot whose app called a host no fake file answers names the fake file
// to add, whichever step failed after the build.
func TestARefusedOutsideCallNamesTheFakeFile(t *testing.T) {
	for _, step := range []string{"start", "health", "setup[1]"} {
		checks, _ := bootFailure(bootSteps(doctorManifest()), &sandbox.BootError{
			Step: step, ExitCode: 1, Refused: []string{"api.payments.test", "odd host\n# Verified"},
		}, nil)
		var fix string
		for _, c := range checks {
			if c.Status == contract.DoctorFail {
				fix = c.Fix
			}
		}
		if !strings.Contains(fix, "api.payments.test") || !strings.Contains(fix, "fc/fakes/api.payments.test.yml") || strings.Contains(fix, "odd") {
			t.Errorf("%s: fix %q, want it to name fc/fakes/api.payments.test.yml and not the odd host", step, fix)
		}
	}
}

// The outside calls check lists the hosts the app called during boot, and
// fails naming the fake file to add for each one nothing answered. Calls the
// test provider or a synthesised answer answered are answered, not refused.
func TestTheOutsideCallsCheckListsBootsHosts(t *testing.T) {
	answered := deps.Call{Scope: "boot", Host: "api.payments.test", AnsweredBy: deps.AnsweredFake, FakeFile: "fc/fakes/api.payments.test.yml"}
	refusedCall := deps.Call{Scope: "boot", Host: "telemetry.example.com", AnsweredBy: deps.AnsweredRefused}
	later := deps.Call{Scope: "ac-1/a1", Host: "later.example.com", AnsweredBy: deps.AnsweredRefused}
	provider := deps.Call{Scope: "boot", Host: "api.anthropic.com", AnsweredBy: "provider"}
	synthesised := deps.Call{Scope: "boot", Host: "bedrock.example.com", AnsweredBy: deps.AnsweredSynthesised}
	handshake := deps.Call{Scope: "boot", Host: "tls.example.com", AnsweredBy: deps.AnsweredHandshakeFailed}
	for name, tc := range map[string]struct {
		calls              []deps.Call
		status             string
		detail, fix, never string
	}{
		"none":     {nil, contract.DoctorPass, "no outside calls during boot", "", ""},
		"answered": {[]deps.Call{answered, answered}, contract.DoctorPass, "api.payments.test (fc/fakes/api.payments.test.yml)", "", "later"},
		"refused": {[]deps.Call{answered, refusedCall, later}, contract.DoctorFail, "telemetry.example.com (refused)",
			"fc/fakes/telemetry.example.com.yml", "later"},
		"provider answered":    {[]deps.Call{provider}, contract.DoctorPass, "api.anthropic.com (provider)", "", "refused"},
		"synthesised answered": {[]deps.Call{synthesised}, contract.DoctorPass, "bedrock.example.com (synthesised)", "", "refused"},
		"handshake failed": {[]deps.Call{handshake}, contract.DoctorFail, "tls.example.com (refused)",
			"fc/fakes/tls.example.com.yml", "provider"},
	} {
		t.Run(name, func(t *testing.T) {
			c := outsideCheck(tc.calls)
			if c.Name != checkOutside || c.Status != tc.status || !strings.Contains(c.Detail, tc.detail) || !strings.Contains(c.Fix, tc.fix) {
				t.Errorf("check %+v", c)
			}
			if tc.never != "" && strings.Contains(c.Detail+c.Fix, tc.never) {
				t.Errorf("check %+v names a call after boot", c)
			}
		})
	}
}
