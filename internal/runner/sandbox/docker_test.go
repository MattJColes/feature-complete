package sandbox

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// requireDocker skips without a Docker daemon, unless FC_REQUIRE_DOCKER=1
// says this run must have one (CI on Linux sets it).
func requireDocker(t *testing.T) {
	t.Helper()
	if err := exec.CommandContext(t.Context(), "docker", "info").Run(); err != nil {
		if os.Getenv("FC_REQUIRE_DOCKER") == "1" {
			t.Fatalf("FC_REQUIRE_DOCKER=1 but Docker is not reachable: %v", err)
		}
		t.Skipf("Docker is not reachable: %v", err)
	}
}

// helperBinary builds a static Linux fc-runner for the helper image.
func helperBinary(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "fc-runner")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, "../../../cmd/fc-runner")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fc-runner: %v\n%s", err, b)
	}
	return out
}

func invoicesDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../../../testdata/apps/invoices")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// loadManifest reads one of the invoices app's manifests the way the host
// does: YAML to JSON to the contract type.
func loadManifest(t *testing.T, name string) contract.Manifest {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(invoicesDir(t), name))
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	j, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var m contract.Manifest
	if err := json.Unmarshal(j, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// lockedBuffer collects boot output from several goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p) //nolint:wrapcheck // a bytes.Buffer never fails
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func bootOptions(t *testing.T, manifest string, log *lockedBuffer) Options {
	t.Helper()
	id := make([]byte, 4)
	_, _ = rand.Read(id)
	opts := Options{
		Workspace: invoicesDir(t),
		Manifest:  loadManifest(t, manifest),
		ID:        hex.EncodeToString(id),
		Helper:    helperBinary(t),
		Log:       log,
	}
	// A registry mirror for hosts where Docker Hub limits pulls. The mirror
	// must also be in egress.build, since pulls go through the build proxy.
	if mirror := os.Getenv("FC_TEST_REGISTRY_MIRROR"); mirror != "" {
		opts.RegistryMirrors = []string{mirror}
		opts.Manifest.Egress.Build = append(opts.Manifest.Egress.Build, mirror)
	}
	// A CA for hosts whose network re-signs TLS.
	opts.RegistryCA = os.Getenv("FC_TEST_REGISTRY_CA")
	return opts
}

func docker(t *testing.T, args ...string) (string, error) {
	t.Helper()
	b, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
	return strings.TrimSpace(string(b)), err //nolint:wrapcheck // the caller reports it
}

func TestBootInvoicesHardenedAndClosed(t *testing.T) {
	requireDocker(t)
	log := &lockedBuffer{}
	opts := bootOptions(t, ".feature-complete.yml", log)
	sb, err := Boot(t.Context(), opts)
	if err != nil {
		t.Fatalf("Boot: %v\n%s", err, log)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = sb.Close(t.Context())
		}
	})

	t.Run("boot ran the setup in order", func(t *testing.T) {
		out := log.String()
		migrate, seed := strings.Index(out, "migrate: schema invoices v1 ready"), strings.Index(out, "seed: 2 users")
		if migrate < 0 || seed < migrate {
			t.Errorf("setup output out of order or missing:\n%s", out)
		}
		if !strings.Contains(out, "healthy: http://app:8080/health") {
			t.Errorf("no health line in:\n%s", out)
		}
	})

	t.Run("the app container cannot reach the internet", func(t *testing.T) {
		out, code, err := sb.Exec(t.Context(), "app", "/invoices", "fetch", "http://example.com/")
		if err != nil {
			t.Fatal(err)
		}
		if code == 0 {
			t.Fatalf("a request to example.com succeeded from inside the sandbox: %s", out)
		}
		t.Logf("fetch from the app container: exit %d: %s", code, out)
	})

	t.Run("docker inspect shows least privilege", func(t *testing.T) {
		id, err := sb.Container(t.Context(), "app")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := docker(t, "inspect", id)
		if err != nil {
			t.Fatal(err)
		}
		var got []struct {
			Config struct {
				User string
			}
			HostConfig struct {
				CapDrop        []string
				CapAdd         []string
				ReadonlyRootfs bool
				SecurityOpt    []string
				Privileged     bool
				Memory         int64
				NanoCpus       int64
				PidsLimit      int64
				PortBindings   map[string]any
				Binds          []string
				Tmpfs          map[string]string
			}
			NetworkSettings struct {
				Networks map[string]any
			}
		}
		if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got) != 1 {
			t.Fatalf("inspect: %v %s", err, raw)
		}
		c := got[0]
		t.Logf("app container: user %q, CapDrop %v, ReadonlyRootfs %v, SecurityOpt %v, Memory %d, NanoCpus %d, PidsLimit %d, networks %v",
			c.Config.User, c.HostConfig.CapDrop, c.HostConfig.ReadonlyRootfs, c.HostConfig.SecurityOpt,
			c.HostConfig.Memory, c.HostConfig.NanoCpus, c.HostConfig.PidsLimit, keys(c.NetworkSettings.Networks))
		if isRoot(c.Config.User) {
			t.Errorf("user %q is root", c.Config.User)
		}
		if !slices.Equal(c.HostConfig.CapDrop, []string{"ALL"}) || len(c.HostConfig.CapAdd) > 0 {
			t.Errorf("CapDrop %v CapAdd %v", c.HostConfig.CapDrop, c.HostConfig.CapAdd)
		}
		if !c.HostConfig.ReadonlyRootfs {
			t.Error("the root filesystem is writable")
		}
		if !slices.Contains(c.HostConfig.SecurityOpt, "no-new-privileges:true") {
			t.Errorf("SecurityOpt %v lacks no-new-privileges", c.HostConfig.SecurityOpt)
		}
		if c.HostConfig.Privileged {
			t.Error("privileged")
		}
		if c.HostConfig.Memory != 4<<30 || c.HostConfig.NanoCpus != 2e9 || c.HostConfig.PidsLimit != 512 {
			t.Errorf("limits: memory %d, cpus %d, pids %d", c.HostConfig.Memory, c.HostConfig.NanoCpus, c.HostConfig.PidsLimit)
		}
		if len(c.HostConfig.PortBindings) > 0 {
			t.Errorf("ports published to the host: %v", c.HostConfig.PortBindings)
		}
		if _, ok := c.HostConfig.Tmpfs["/tmp"]; !ok {
			t.Errorf("no tmpfs at /tmp: %v", c.HostConfig.Tmpfs)
		}
		if nets := keys(c.NetworkSettings.Networks); !slices.Equal(nets, []string{sb.RunNetwork()}) {
			t.Errorf("networks %v, want only %s", nets, sb.RunNetwork())
		}
		internal, err := docker(t, "network", "inspect", "--format", "{{.Internal}}", sb.RunNetwork())
		if err != nil || internal != "true" {
			t.Errorf("run network internal = %q (%v)", internal, err)
		}
	})

	t.Run("passwords come from the app container", func(t *testing.T) {
		pw, err := sb.Password(t.Context(), opts.Manifest.Auth.Users[0])
		if err != nil {
			t.Fatal(err)
		}
		if pw != "fc-fake-admin-7c1e" { //nolint:gosec // the seeded fake from compose.fc.yml
			t.Errorf("admin password %q", pw)
		}
		if strings.Contains(log.String(), pw) {
			t.Error("the boot log contains a password")
		}
		_, err = sb.Password(t.Context(), contract.TestUser{Role: "ghost", PasswordEnv: "FC_NOPE_PW"}) //nolint:gosec // a variable name, not a value
		if err == nil || !strings.Contains(err.Error(), "FC_NOPE_PW") {
			t.Errorf("a missing variable gave %v", err)
		}
	})

	if err := sb.Close(t.Context()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	closed = true
	if out, err := docker(t, "network", "inspect", sb.RunNetwork()); err == nil {
		t.Errorf("the run network survived Close: %s", out)
	}
	if out, _ := docker(t, "ps", "-aq", "--filter", "label=com.docker.compose.project="+sb.Project()); out != "" {
		t.Errorf("containers survived Close: %s", out)
	}
}

func TestBootBrokenVariantEndsAtSetup1(t *testing.T) {
	requireDocker(t)
	log := &lockedBuffer{}
	opts := bootOptions(t, "broken.feature-complete.yml", log)
	sb, err := Boot(t.Context(), opts)
	if err == nil {
		_ = sb.Close(t.Context())
		t.Fatal("the broken variant booted")
	}
	var be *BootError
	if !errors.As(err, &be) {
		t.Fatalf("Boot error %v, want a *BootError", err)
	}
	t.Logf("boot_failed: %v", be)
	if be.Reason() != "boot_failed" || be.Step != "setup[1]" || be.ExitCode != 1 {
		t.Errorf("reason %s step %q exit %d", be.Reason(), be.Step, be.ExitCode)
	}
	if !strings.Contains(be.Output, "duplicate key fc-admin") {
		t.Errorf("output %q does not carry the failing step's output", be.Output)
	}
	project := "fc-" + opts.ID
	if out, _ := docker(t, "ps", "-aq", "--filter", "label=com.docker.compose.project="+project); out != "" {
		t.Errorf("a failed boot left containers: %s", out)
	}
	if out, err := docker(t, "network", "ls", "-q", "--filter", "name="+project); err != nil || out != "" {
		t.Errorf("a failed boot left networks: %s", out)
	}
}

func TestBootBuildCannotLeaveTheAllowlist(t *testing.T) {
	requireDocker(t)
	log := &lockedBuffer{}
	sb, err := Boot(t.Context(), bootOptions(t, "egress.feature-complete.yml", log))
	if err == nil {
		_ = sb.Close(t.Context())
		t.Fatal("a build that reaches example.com booted")
	}
	var be *BootError
	if !errors.As(err, &be) || be.Step != StepBuild {
		t.Fatalf("Boot error %v, want boot_failed at build", err)
	}
	if !strings.Contains(be.Output, "direct egress blocked") {
		t.Errorf("the direct connection step did not report itself blocked:\n%s", be.Output)
	}
	if !strings.Contains(be.Output, "403") {
		t.Errorf("the proxied request was not refused with 403:\n%s", be.Output)
	}
	if !strings.Contains(log.String(), "fc-proxy: refused GET example.com:80") {
		t.Errorf("the proxy did not log the refusal:\n%s", log)
	}
}

func TestBootRequiresGVisorWhenAsked(t *testing.T) {
	requireDocker(t)
	if out, _ := docker(t, "info", "--format", "{{json .Runtimes}}"); strings.Contains(out, "runsc") {
		t.Skip("runsc is installed here")
	}
	opts := bootOptions(t, ".feature-complete.yml", &lockedBuffer{})
	opts.RequireGVisor = true
	_, err := Boot(t.Context(), opts)
	var ue *UnavailableError
	if !errors.As(err, &ue) || ue.Reason() != "sandbox_unavailable" || !strings.Contains(err.Error(), "runsc") {
		t.Fatalf("Boot error %v, want sandbox_unavailable naming runsc", err)
	}
}

func TestBootRefusesCommandsBeforeTouchingDocker(t *testing.T) {
	m := contract.Manifest{App: contract.App{
		Start: "npm start", Health: "http://app:3000/health", BaseURL: "http://app:3000",
	}}
	_, err := Boot(t.Context(), Options{Workspace: t.TempDir(), Manifest: m, ID: "abcdef12", Docker: "/nonexistent/docker"})
	var be *BootError
	if !errors.As(err, &be) || be.Step != StepStart || !errors.Is(err, ErrUnsupportedCommand) {
		t.Fatalf("Boot error %v, want boot_failed at start for an unsupported command", err)
	}

	m.App.Start = "docker compose -f a.yml up -d"
	m.Setup = []string{"docker compose -f b.yml exec -T app seed"}
	_, err = Boot(t.Context(), Options{Workspace: t.TempDir(), Manifest: m, ID: "abcdef12", Docker: "/nonexistent/docker"})
	if !errors.As(err, &be) || be.Step != "setup[0]" || !strings.Contains(err.Error(), "same compose files") {
		t.Fatalf("Boot error %v, want boot_failed at setup[0] for a different compose file", err)
	}
}

func TestBootValidatesItsOptions(t *testing.T) {
	m := contract.Manifest{App: contract.App{Start: "docker compose up -d", Health: "http://app/", BaseURL: "http://app"}}
	for _, id := range []string{"", "UPPER", "a/b", "x"} {
		if _, err := Boot(t.Context(), Options{Workspace: t.TempDir(), Manifest: m, ID: id}); err == nil {
			t.Errorf("ID %q was accepted", id)
		}
	}
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
