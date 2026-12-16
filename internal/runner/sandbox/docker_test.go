package sandbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox"
	"github.com/MattJColes/feature-complete/internal/runner/sandbox/sandboxtest"
)

func TestBootInvoicesHardenedAndClosed(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, ".feature-complete.yml", log)
	sb, err := sandbox.Boot(t.Context(), opts)
	if err != nil {
		t.Fatalf("Boot: %v\n%s", err, log)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			if err := sb.Close(t.Context()); err != nil {
				t.Errorf("Close: %v", err)
			}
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

	t.Run("the build reached fcx's own registry mirror", func(t *testing.T) {
		// sandboxtest sets the mirror without listing it in egress.build,
		// as fcx does: the proxy must let it through by itself.
		if len(opts.RegistryMirrors) == 0 {
			t.Skip("no FC_TEST_REGISTRY_MIRROR")
		}
		for _, m := range opts.RegistryMirrors {
			if slices.Contains(opts.Manifest.Egress.Build, sandbox.MirrorHost(m)) {
				t.Errorf("the manifest lists the mirror %s, so this proves nothing", m)
			}
			for line := range strings.Lines(log.String()) {
				if strings.Contains(line, "fc-proxy: refused") && strings.Contains(line, sandbox.MirrorHost(m)) {
					t.Errorf("the build proxy refused the mirror: %s", line)
				}
			}
		}
	})

	t.Run("the app's log is read from a time on", func(t *testing.T) {
		logs, err := sb.Logs(t.Context(), time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(logs, "serve: listening on :8080") || strings.Contains(logs, "app-1") {
			t.Errorf("want the start line without a service prefix, got:\n%s", logs)
		}
		later, err := sb.Logs(t.Context(), time.Now().Add(time.Hour))
		if err != nil || later != "" {
			t.Errorf("nothing was logged after now, got %q, %v", later, err)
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

	t.Run("the shell runs each command in a fresh container of its own", func(t *testing.T) {
		app, code, err := sb.Exec(t.Context(), "app", "/invoices", "hostname")
		if err != nil || code != 0 {
			t.Fatalf("hostname in the app container: exit %d: %v: %s", code, err, app)
		}
		ctrs := func() string {
			out, err := sandboxtest.Docker(t, "ps", "-aq", "--filter", "label=com.docker.compose.project="+sb.Project())
			if err != nil {
				t.Fatal(err)
			}
			return strings.TrimSpace(out)
		}
		before := ctrs()
		seen := map[string]bool{strings.TrimSpace(app): true}
		for i := range 2 {
			out, code, err := sb.Run(t.Context(), "app", "/invoices", "hostname")
			if err != nil || code != 0 {
				t.Fatalf("run %d: exit %d: %v: %s", i+1, code, err, out)
			}
			host := strings.TrimSpace(out)
			if seen[host] {
				t.Errorf("run %d ran in container %s, which an earlier command or the app already used", i+1, host)
			}
			seen[host] = true
		}
		if after := ctrs(); after != before {
			t.Errorf("the run containers were not removed: before %q, after %q", before, after)
		}
		// A fresh container shares the app's volumes and run network, as
		// the app's own command line would, and still cannot get out.
		if out, code, err := sb.Run(t.Context(), "app", "/invoices", "migrate"); err != nil || code != 0 {
			t.Errorf("migrate in a fresh container: exit %d: %v: %s", code, err, out)
		}
		if out, code, err := sb.Run(t.Context(), "app", "/invoices", "fetch", "http://example.com/"); err != nil || code == 0 {
			t.Errorf("a fresh container reached example.com: exit %d: %v: %s", code, err, out)
		}
	})

	t.Run("a cut-off command's container is hardened, then removed", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			// serve never exits by itself, so the call ends only when cut off.
			_, _, _ = sb.Run(ctx, "app", "/invoices", "serve")
		}()
		var name string
		for range 100 {
			out, _ := sandboxtest.Docker(t, "ps", "--filter", "name="+sb.Project()+"-cli-", "--format", "{{.Names}}")
			if name = strings.TrimSpace(out); name != "" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if name == "" {
			cancel()
			<-done
			t.Fatal("the command's container never appeared")
		}
		got, err := sandboxtest.Docker(t, "inspect", "--format",
			`{{.Config.User}}|{{.HostConfig.CapDrop}}|{{.HostConfig.ReadonlyRootfs}}|{{.HostConfig.SecurityOpt}}|{{.HostConfig.PortBindings}}|{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}|{{index .Config.Labels "dev.feature-complete.sandbox"}}`, name)
		if err != nil {
			t.Fatal(err)
		}
		want := "65532:65532|[ALL]|true|[no-new-privileges:true]|map[]|" + sb.RunNetwork() + " |" + sb.Project()
		if strings.TrimSpace(got) != want {
			t.Errorf("command container %s:\n got  %s\n want %s", name, strings.TrimSpace(got), want)
		}
		cancel()
		<-done
		if out, err := sandboxtest.Docker(t, "ps", "-a", "--filter", "name="+name, "--format", "{{.Names}}"); err != nil || strings.TrimSpace(out) != "" {
			t.Errorf("the cut-off command's container %s is still there: %q %v", name, out, err)
		}
	})

	t.Run("the runner dials a service by name and nothing else", func(t *testing.T) {
		client := &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: sb.DialContext}}
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://app:8080/health", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("health through the dialer: %s", resp.Status)
		}
		for _, addr := range []string{"example.com:80", "localhost:8080", "--all:8080", "127.0.0.1:8080", "nothing:80"} {
			if conn, err := sb.DialContext(t.Context(), "tcp", addr); err == nil {
				_ = conn.Close()
				t.Errorf("dialled %s, which is not a service of the app", addr)
			}
		}
	})

	t.Run("docker inspect shows least privilege", func(t *testing.T) {
		id, err := sb.Container(t.Context(), "app")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := sandboxtest.Docker(t, "inspect", id)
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
		if user := c.Config.User; user == "" || user == "0" || user == "root" || strings.HasPrefix(user, "0:") || strings.HasPrefix(user, "root:") {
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
		internal, err := sandboxtest.Docker(t, "network", "inspect", "--format", "{{.Internal}}", sb.RunNetwork())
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
	if out, err := sandboxtest.Docker(t, "network", "inspect", sb.RunNetwork()); err == nil {
		t.Errorf("the run network survived Close: %s", out)
	}
	if out, _ := sandboxtest.Docker(t, "ps", "-aq", "--filter", "label=com.docker.compose.project="+sb.Project()); out != "" {
		t.Errorf("containers survived Close: %s", out)
	}
	for _, kind := range []string{"image", "volume"} {
		if out, _ := sandboxtest.Docker(t, kind, "ls", "-q", "--filter", "label=com.docker.compose.project="+sb.Project()); out != "" {
			t.Errorf("%ss survived Close: %s", kind, out)
		}
	}
	if out, _ := sandboxtest.Docker(t, "ps", "-aq", "--filter", "name=buildx_buildkit_"+sb.Project()+"0"); out != "" {
		t.Errorf("the builder survived Close: %s", out)
	}
}

func TestBootBrokenVariantEndsAtSetup1(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	opts := sandboxtest.Options(t, "broken.feature-complete.yml", log)
	sb, err := sandbox.Boot(t.Context(), opts)
	if err == nil {
		if err := sb.Close(t.Context()); err != nil {
			t.Errorf("Close: %v", err)
		}
		t.Fatal("the broken variant booted")
	}
	var be *sandbox.BootError
	if !errors.As(err, &be) {
		t.Fatalf("Boot error %v, want a *sandbox.BootError", err)
	}
	t.Logf("boot_failed: %v", be)
	if be.Reason() != "boot_failed" || be.Step != "setup[1]" || be.ExitCode != 1 {
		t.Errorf("reason %s step %q exit %d", be.Reason(), be.Step, be.ExitCode)
	}
	if !strings.Contains(be.Output, "duplicate key fc-admin") {
		t.Errorf("output %q does not carry the failing step's output", be.Output)
	}
	project := "fc-" + opts.ID
	if out, _ := sandboxtest.Docker(t, "ps", "-aq", "--filter", "label=com.docker.compose.project="+project); out != "" {
		t.Errorf("a failed boot left containers: %s", out)
	}
	if out, err := sandboxtest.Docker(t, "network", "ls", "-q", "--filter", "name="+project); err != nil || out != "" {
		t.Errorf("a failed boot left networks: %s", out)
	}
}

func TestBootBuildCannotLeaveTheAllowlist(t *testing.T) {
	sandboxtest.RequireDocker(t)
	log := &sandboxtest.LockedBuffer{}
	sb, err := sandbox.Boot(t.Context(), sandboxtest.Options(t, "egress.feature-complete.yml", log))
	if err == nil {
		if err := sb.Close(t.Context()); err != nil {
			t.Errorf("Close: %v", err)
		}
		t.Fatal("a build that reaches example.com booted")
	}
	var be *sandbox.BootError
	if !errors.As(err, &be) || be.Step != sandbox.StepBuild {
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
	sandboxtest.RequireDocker(t)
	if out, _ := sandboxtest.Docker(t, "info", "--format", "{{json .Runtimes}}"); strings.Contains(out, "runsc") {
		t.Skip("runsc is installed here")
	}
	opts := sandboxtest.Options(t, ".feature-complete.yml", &sandboxtest.LockedBuffer{})
	opts.RequireGVisor = true
	_, err := sandbox.Boot(t.Context(), opts)
	var ue *sandbox.UnavailableError
	if !errors.As(err, &ue) || ue.Reason() != "sandbox_unavailable" || !strings.Contains(err.Error(), "runsc") {
		t.Fatalf("Boot error %v, want sandbox_unavailable naming runsc", err)
	}
}

func TestBootRefusesCommandsBeforeTouchingDocker(t *testing.T) {
	m := contract.Manifest{App: contract.App{
		Start: "npm start", Health: "http://app:3000/health", BaseURL: "http://app:3000",
	}}
	_, err := sandbox.Boot(t.Context(), sandbox.Options{Workspace: t.TempDir(), Manifest: m, ID: "abcdef12", Docker: "/nonexistent/docker"})
	var be *sandbox.BootError
	if !errors.As(err, &be) || be.Step != sandbox.StepStart || !errors.Is(err, sandbox.ErrUnsupportedCommand) {
		t.Fatalf("Boot error %v, want boot_failed at start for an unsupported command", err)
	}

	m.App.Start = "docker compose -f a.yml up -d"
	m.Setup = []string{"docker compose -f b.yml exec -T app seed"}
	_, err = sandbox.Boot(t.Context(), sandbox.Options{Workspace: t.TempDir(), Manifest: m, ID: "abcdef12", Docker: "/nonexistent/docker"})
	if !errors.As(err, &be) || be.Step != "setup[0]" || !strings.Contains(err.Error(), "same compose files") {
		t.Fatalf("Boot error %v, want boot_failed at setup[0] for a different compose file", err)
	}

	m.Setup = nil
	m.Tests = &contract.TestsConfig{Command: "docker compose -f b.yml run --rm tests go test ./..."}
	_, err = sandbox.Boot(t.Context(), sandbox.Options{Workspace: t.TempDir(), Manifest: m, ID: "abcdef12", Docker: "/nonexistent/docker"})
	if !errors.As(err, &be) || be.Step != sandbox.StepTests || !strings.Contains(err.Error(), "same compose files") {
		t.Fatalf("Boot error %v, want boot_failed at tests for a different compose file", err)
	}
	m.Tests.Command = "docker compose -f a.yml up -d tests"
	_, err = sandbox.Boot(t.Context(), sandbox.Options{Workspace: t.TempDir(), Manifest: m, ID: "abcdef12", Docker: "/nonexistent/docker"})
	if !errors.As(err, &be) || be.Step != sandbox.StepTests || !errors.Is(err, sandbox.ErrUnsupportedCommand) {
		t.Fatalf("Boot error %v, want boot_failed at tests for up", err)
	}
}

func TestBootValidatesItsOptions(t *testing.T) {
	m := contract.Manifest{App: contract.App{Start: "docker compose up -d", Health: "http://app/", BaseURL: "http://app"}}
	for _, id := range []string{"", "UPPER", "a/b", "x"} {
		if _, err := sandbox.Boot(t.Context(), sandbox.Options{Workspace: t.TempDir(), Manifest: m, ID: id}); err == nil {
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
