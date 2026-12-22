package sandbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	testToolsRepo   = "ghcr.io/mattjcoles/feature-complete-mutation-tools"
	testToolsDigest = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	testToolsRef    = testToolsRepo + "@" + testToolsDigest
)

func TestMutationToolsRefusesAnImageNotPinnedByDigest(t *testing.T) {
	for name, ref := range map[string]string{
		"no image pinned":   "",
		"a tag":             testToolsRepo + ":latest",
		"a short digest":    testToolsRepo + "@sha256:1234",
		"another algorithm": testToolsRepo + "@sha512:" + strings.Repeat("1", 64),
		"no repository":     "@" + testToolsDigest,
		"a tag and digest":  testToolsRepo + ":latest@" + testToolsDigest + "x",
		"upper case digest": testToolsRepo + "@sha256:" + strings.Repeat("A", 64),
	} {
		t.Run(name, func(t *testing.T) {
			f, d := newFakeDocker(t)
			_, err := prepareTools(t.Context(), d, ref)
			var unavailable *ToolsUnavailableError
			if !errors.As(err, &unavailable) {
				t.Fatalf("prepareTools(%q) = %v, want a ToolsUnavailableError", ref, err)
			}
			if unavailable.Reason == "" {
				t.Error("the skip names no reason")
			}
			if calls := f.calls(); len(calls) != 0 {
				t.Errorf("docker ran for an unpinned image: %q", calls)
			}
		})
	}
}

func TestMutationToolsWithNoPinSaysSo(t *testing.T) {
	_, d := newFakeDocker(t)
	_, err := prepareTools(t.Context(), d, "")
	var unavailable *ToolsUnavailableError
	if !errors.As(err, &unavailable) || !strings.Contains(unavailable.Reason, "pins no mutation tools image") {
		t.Fatalf("err = %v, want the missing pin named", err)
	}
}

func TestMutationToolsSkipsWhenThePullFails(t *testing.T) {
	f, d := newFakeDocker(t, rule{pattern: "pull *", code: 1, output: "manifest unknown"})
	_, err := prepareTools(t.Context(), d, testToolsRef)
	var unavailable *ToolsUnavailableError
	if !errors.As(err, &unavailable) || !strings.Contains(unavailable.Reason, testToolsDigest) {
		t.Fatalf("err = %v, want a skip naming the digest", err)
	}
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "run ") || strings.HasPrefix(c, "volume ") {
			t.Errorf("a tool step ran after a failed pull: %q", c)
		}
	}
}

func TestMutationToolsRefusesAnImageWithAnotherDigest(t *testing.T) {
	other := testToolsRepo + "@sha256:" + strings.Repeat("2", 64)
	f, d := newFakeDocker(t,
		rule{pattern: "image inspect *", output: `["` + other + `"]`},
	)
	_, err := prepareTools(t.Context(), d, testToolsRef)
	var unavailable *ToolsUnavailableError
	if !errors.As(err, &unavailable) || !strings.Contains(unavailable.Reason, "does not match") {
		t.Fatalf("err = %v, want a digest mismatch", err)
	}
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "run ") || strings.HasPrefix(c, "volume ") {
			t.Errorf("a tool step ran for an image with another digest: %q", c)
		}
	}
}

func TestMutationToolsRefusesTheDigestUnderAnotherRepository(t *testing.T) {
	_, d := newFakeDocker(t,
		rule{pattern: "image inspect *", output: `["evil.example/tools@` + testToolsDigest + `"]`},
	)
	_, err := prepareTools(t.Context(), d, testToolsRef)
	var unavailable *ToolsUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("err = %v, want a refusal", err)
	}
}

func TestMutationToolsFillsAVolumeOnceAndMountsItReadOnly(t *testing.T) {
	f, d := newFakeDocker(t,
		rule{pattern: "image inspect *", output: `["` + testToolsRef + `"]`},
		// The first look finds no marker; the fill writes it.
		rule{pattern: "run * cat /check/.digest", code: 1, once: "empty"},
		rule{pattern: "run * cat /check/.digest", output: testToolsDigest + "\n"},
	)
	tools, err := prepareTools(t.Context(), d, testToolsRef)
	if err != nil {
		t.Fatal(err)
	}
	if tools.Ref != testToolsRef || !strings.HasPrefix(tools.Volume, "fc-mutation-tools-111111111111") {
		t.Fatalf("tools = %+v", tools)
	}
	if want := "type=volume,src=" + tools.Volume + ",dst=" + ToolsDir + ",readonly"; tools.Mount() != want {
		t.Errorf("Mount() = %q, want %q", tools.Mount(), want)
	}
	fills := 0
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "run ") && strings.Contains(c, "cp -R /tools/.") {
			fills++
			for _, want := range []string{"--network none", "--cap-drop ALL", "no-new-privileges", "--read-only", testToolsRef} {
				if !strings.Contains(c, want) {
					t.Errorf("the fill lacks %q: %q", want, c)
				}
			}
		}
	}
	if fills != 1 {
		t.Fatalf("filled the volume %d times, want 1: %q", fills, f.calls())
	}

	// A second run finds the marker and copies nothing.
	before := len(f.calls())
	if _, err := prepareTools(t.Context(), d, testToolsRef); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls()[before:] {
		if strings.Contains(c, "cp -R") {
			t.Errorf("refilled a volume that holds the tools: %q", c)
		}
	}
}

func TestPythonInstallTakesOnlyTheWheelhouseForItsMinor(t *testing.T) {
	args, err := PythonInstall("3.12")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(args, " ")
	for _, want := range []string{"-m pip install", "--no-index", "--find-links " + ToolsDir + "/python/3.12", "mutmut==" + MutmutVersion} {
		if !strings.Contains(got, want) {
			t.Errorf("PythonInstall = %q, lacks %q", got, want)
		}
	}
	for _, minor := range []string{"3.9", "3.15", "2.7", "3.12; rm -rf /", ""} {
		if _, err := PythonInstall(minor); err == nil || !strings.Contains(err.Error(), "3.10") {
			t.Errorf("PythonInstall(%q) = %v, want a refusal naming the supported versions", minor, err)
		}
	}
}

func TestStrykerInstallRunsOfflineFromACopyOfTheCache(t *testing.T) {
	script, err := StrykerInstallScript("/tmp/fc-npm")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cp -R " + ToolsDir + "/node/cache /tmp/fc-npm", "npm ci --offline", "--cache /tmp/fc-npm", "--ignore-scripts", "node_modules/@stryker-mutator", "node_modules/.bin/stryker"} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q:\n%s", want, script)
		}
	}
	for _, bad := range []string{"", "relative", "/tmp/a b", "/tmp/$(id)", "/tmp/a;b"} {
		if _, err := StrykerInstallScript(bad); err == nil {
			t.Errorf("StrykerInstallScript(%q) took an unsafe folder", bad)
		}
	}
}

// TestToolVersionsMatchTheImage holds the runner's constants to the files
// the tools image is built from, so a bump cannot change one and not the
// other.
func TestToolVersionsMatchTheImage(t *testing.T) {
	root := filepath.Join("..", "..", "..", "images", "mutation-tools")
	raw, err := os.ReadFile(filepath.Join(root, "VERSIONS"))
	if err != nil {
		t.Fatal(err)
	}
	versions := map[string][]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		fields := strings.Fields(line)
		versions[fields[0]] = fields[1:]
	}
	for key, want := range map[string]string{"gremlins": GremlinsVersion, "mutmut": MutmutVersion, "stryker": StrykerVersion} {
		if got := versions[key]; len(got) != 1 || got[0] != want {
			t.Errorf("VERSIONS %s = %q, the runner says %q", key, got, want)
		}
	}
	if !slices.Equal(versions["python"], PythonMinors()) {
		t.Errorf("VERSIONS python = %q, the runner says %q", versions["python"], PythonMinors())
	}
	for _, minor := range PythonMinors() {
		lock, err := os.ReadFile(filepath.Join(root, "python", "requirements-"+minor+".txt"))
		if err != nil {
			t.Errorf("no lock for Python %s: %v", minor, err)
			continue
		}
		if !slices.Contains(strings.Fields(string(lock)), "mutmut=="+MutmutVersion) {
			t.Errorf("the lock for Python %s does not pin mutmut==%s", minor, MutmutVersion)
		}
	}
	// The Dockerfile names the gremlins version and the Python minors itself,
	// so it has to agree with the runner too.
	dockerfile, err := os.ReadFile(filepath.Join("..", "..", "..", "Dockerfile.mutation-tools"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dockerfile), "/cmd/gremlins@"+GremlinsVersion+" ") {
		t.Errorf("Dockerfile.mutation-tools does not install gremlins@%s", GremlinsVersion)
	}
	var built []string
	for line := range strings.SplitSeq(string(dockerfile), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "for minor in "); ok {
			list, _, _ := strings.Cut(rest, ";")
			built = strings.Fields(list)
		}
	}
	if !slices.Equal(built, PythonMinors()) {
		t.Errorf("Dockerfile.mutation-tools builds wheels for Python %q, the runner says %q", built, PythonMinors())
	}
	in, err := os.ReadFile(filepath.Join(root, "python", "requirements.in"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(in)) != "mutmut=="+MutmutVersion {
		t.Errorf("requirements.in = %q", in)
	}
	pkg, err := os.ReadFile(filepath.Join(root, "node", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(pkg, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"@stryker-mutator/core", "@stryker-mutator/jest-runner", "@stryker-mutator/vitest-runner"} {
		if manifest.Dependencies[name] != StrykerVersion {
			t.Errorf("package.json %s = %q, the runner says %q", name, manifest.Dependencies[name], StrykerVersion)
		}
	}
}

// A run asks for the tools again before each mutant, because a resumed
// run's sandbox may be on a machine that never filled the volume. The
// sandbox prepares them once and answers the rest from what it holds.
func TestASandboxPreparesTheToolsOnce(t *testing.T) {
	f, d := newFakeDocker(t,
		rule{pattern: "image inspect *", output: `["` + testToolsRef + `"]`},
		rule{pattern: "run * cat /check/.digest", output: testToolsDigest + "\n"},
	)
	s := &Sandbox{docker: d}
	for range 3 {
		if _, err := s.MutationTools(t.Context(), testToolsRef); err != nil {
			t.Fatal(err)
		}
	}
	pulls := 0
	for _, c := range f.calls() {
		if strings.HasPrefix(c, "pull ") {
			pulls++
		}
	}
	if pulls != 1 {
		t.Errorf("pulled %d times, want 1: %q", pulls, f.calls())
	}
}
