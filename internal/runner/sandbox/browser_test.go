package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitListeningRetriesStalledDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
			attempts++
			if attempts == 1 {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			client, server := net.Pipe()
			t.Cleanup(func() { _ = server.Close() })
			return client, nil
		}
		start := time.Now()
		if err := waitListeningWithDial(t.Context(), "gateway:3128", gatewayWait, dial); err != nil {
			t.Fatal(err)
		}
		if attempts != 2 || time.Since(start) >= gatewayWait {
			t.Fatalf("got %d dials in %s, want a retry before the deadline", attempts, time.Since(start))
		}
	})
}

func TestWaitListeningHonoursEarlierDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		attempts := 0
		dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
			attempts++
			<-ctx.Done()
			return nil, ctx.Err()
		}
		err := waitListeningWithDial(ctx, "gateway:3128", gatewayWait, dial)
		if attempts != 1 || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %d dials and %v, want one dial before the parent deadline", attempts, err)
		}
	})
}

func TestWaitListeningSkipsCancelledDial(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dial := func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("dial after cancellation")
		return nil, nil
	}
	if err := waitListeningWithDial(ctx, "gateway:3128", gatewayWait, dial); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}

func TestBrowserPolicy(t *testing.T) {
	raw, err := browserPolicy([]string{"app", "api.test", "web"})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HSTSPolicyBypassList []string
		ProxyMode            string
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.HSTSPolicyBypassList, []string{"app", "web"}) {
		t.Errorf("HSTSPolicyBypassList = %v, want the single-label hosts only", got.HSTSPolicyBypassList)
	}
	if got.ProxyMode != "direct" {
		t.Errorf("ProxyMode = %q, want direct so no host proxy is ever used", got.ProxyMode)
	}
}

func TestBrowserContextCopiesTheDriverAndChecksItsVersion(t *testing.T) {
	driver := t.TempDir()
	pkg := filepath.Join(driver, "package")
	if err := os.MkdirAll(filepath.Join(pkg, "lib"), 0o750); err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(pkg, p), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"name":"playwright-core","version":"1.64.1"}`)
	write("cli.js", "// cli")
	write("lib/x.js", "// lib")
	if err := os.Symlink("/etc/passwd", filepath.Join(pkg, "lib", "link.js")); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	if err := browserContext(dir, driver, "mcr.example/playwright:v1.64.1-noble@sha256:abc", []string{"app"}, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"package/cli.js", "package/lib/x.js", "fc.json", "Dockerfile"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "package", "lib", "link.js")); err == nil {
		t.Error("a symlink in the driver was copied into the build context")
	}
	df, _ := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	for _, want := range []string{"FROM mcr.example/playwright:v1.64.1-noble@sha256:abc", "/etc/opt/chrome_for_testing/policies/managed/fc.json", "USER pwuser", "run-server"} {
		if !strings.Contains(string(df), want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}

	if strings.Contains(string(df), "x11vnc") {
		t.Error("headless image installs a viewer")
	}
	dir = t.TempDir()
	if err := browserContext(dir, driver, "mcr.example/playwright:v1.64.1-noble", nil, true); err != nil {
		t.Fatal(err)
	}
	df, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(df), " -ac") {
		t.Fatal("X access control disabled")
	}
	for _, want := range []string{"x11vnc=", "ENV DISPLAY=:99", "xvfb-run", "--auth-file", "/tmp/drive.xauth", "-nolisten tcp", "USER pwuser"} {
		if !strings.Contains(string(df), want) {
			t.Errorf("headed Dockerfile lacks %q", want)
		}
	}
	if err := browserContext(t.TempDir(), driver, "mcr.example/playwright:v1.65.0-noble", nil, false); err == nil || !strings.Contains(err.Error(), "1.64.1") {
		t.Errorf("a base image for another Playwright version was accepted: %v", err)
	}
}

// TestStartBrowserRefusesAnEmptyContainerIP: an empty inspect IP joined with
// the port would dial the runner's own localhost:3000, so the address is
// checked the way the gateway's is.
func TestStartBrowserRefusesAnEmptyContainerIP(t *testing.T) {
	driver := t.TempDir()
	pkg := filepath.Join(driver, "package")
	if err := os.MkdirAll(pkg, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"playwright-core","version":"1.64.1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	inspect := `[{"Config":{"User":"1001:1001"},"HostConfig":{"CapDrop":["ALL"],"ReadonlyRootfs":true,"SecurityOpt":["no-new-privileges:true"],"Memory":2147483648,"NanoCpus":2000000000,"PidsLimit":1024},"NetworkSettings":{"Networks":{"fc-abcdef12-run":{}}}}]`
	f, d := newFakeDocker(t, rule{pattern: "inspect fc-abcdef12-browser", output: inspect})
	state := t.TempDir()
	sb := &Sandbox{
		opts:     Options{Workspace: t.TempDir(), Log: io.Discard},
		project:  "fc-abcdef12",
		stateDir: state,
		frozen:   state + "/compose.json",
		docker:   d,
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := sb.StartBrowser(ctx, BrowserOptions{DriverDir: driver, Image: "mcr.example/playwright:v1.64.1-noble", Hosts: []string{"app"}})
	if err == nil || !strings.Contains(err.Error(), "not on the run network") {
		t.Fatalf("StartBrowser error %v, want the empty container IP refused", err)
	}
	if calls := f.calls(); len(calls) == 0 || !strings.HasPrefix(calls[len(calls)-1], "inspect --format") {
		t.Errorf("the empty IP must be refused straight from the IP inspect, calls %q", calls)
	}
}

func TestRelayUsesOnlyBrowserLoopbackAndCloses(t *testing.T) {
	f, d := newFakeDocker(t)
	sb := booted(t, d)
	sb.browserImage = "test-image"
	if err := sb.RelayViewer(t.Context(), strings.NewReader(""), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := sb.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	calls := f.calls()
	if len(calls) < 2 || !strings.Contains(calls[0], "x11vnc -display :99 -auth /tmp/drive.xauth -localhost") || !strings.Contains(calls[1], "--network container:fc-abcdef12-browser") || !strings.Contains(calls[1], "--rm") || strings.Contains(calls[1], "--publish") || strings.Contains(calls[1], " -p ") {
		t.Fatalf("viewer calls %q", calls)
	}
	for _, want := range []string{"rm -f fc-abcdef12-browser", "image rm -f test-image", "network rm fc-abcdef12-run"} {
		if index(calls, want) < 0 {
			t.Errorf("missing %s", want)
		}
	}
}
