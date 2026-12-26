package sandbox

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/gateway"
)

func TestGatewayTimeoutReportsOnlyObservedState(t *testing.T) {
	for _, tc := range []struct {
		name, state, logs, want string
		exit                    int
	}{
		{"running and bound", "running", "fc-gateway: listening on [::]:3128\nprivate", "running, reported listening", 0},
		{"IPv4", "running", "fc-gateway: listening on 0.0.0.0:3128\n", "running, reported listening", 0},
		{"no readiness message", "running", "private", "running, no listening message", 0},
		{"truncated logs", "running", "fc-gateway: listening on [::]:3128\n" + strings.Repeat("private", 1000), "logs unavailable", 0},
		{"container exited", "exited", "private", "container exited", 0},
		{"unrecognised state", "private", "private", "state unavailable", 0},
		{"inspection failed", "private", "private", "state unavailable", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, d := newFakeDocker(t,
				rule{pattern: "inspect --format {{.State.Status}} fc-abcdef12-gateway", output: tc.state, code: tc.exit},
				rule{pattern: "logs --tail 10 fc-abcdef12-gateway", output: tc.logs},
			)
			sb := withGateway(t, d)
			err := sb.waitGateway(t.Context(), "192.168.97.2:3128", 0)
			if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("wanted timeout with %q, got %v", tc.want, err)
			}
		})
	}
}

func TestGatewayReadyDoesNotStartDiagnostics(t *testing.T) {
	f, d := newFakeDocker(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if err := withGateway(t, d).waitGateway(t.Context(), srv.Listener.Addr().String(), gatewayWait); err != nil || len(f.calls()) != 0 {
		t.Fatalf("wanted a successful probe without extra commands, got %v and %v", err, f.calls())
	}
}

func TestGatewayCancellationDoesNotStartDiagnostics(t *testing.T) {
	f, d := newFakeDocker(t)
	err := withGateway(t, d).waitGateway(cancelled(), "192.168.97.2:3128", gatewayWait)
	if !errors.Is(err, context.Canceled) || len(f.calls()) != 0 {
		t.Fatalf("wanted cancellation without extra commands, got %v and %v", err, f.calls())
	}
}

// withGateway is a booted sandbox whose gateway and CA volume are up.
func withGateway(t *testing.T, d *dockerCLI) *Sandbox {
	t.Helper()
	sb := booted(t, d)
	sb.gateway = "fc-abcdef12-gateway"
	sb.gatewayVolume = "fc-abcdef12-gateway-ca"
	return sb
}

// TestCloseRemovesTheGatewayAndItsVolume: the gateway goes with the
// sandbox, and its CA volume once nothing mounts it: after compose down.
// A removal that fails is tried again by the next Close.
func TestCloseRemovesTheGatewayAndItsVolume(t *testing.T) {
	f, d := newFakeDocker(t,
		rule{pattern: "rm -f fc-abcdef12-gateway", code: 1, once: "gw"},
		rule{pattern: "volume rm -f fc-abcdef12-gateway-ca", code: 1, once: "vol"},
	)
	sb := withGateway(t, d)
	if err := sb.Close(t.Context()); err == nil {
		t.Fatal("the first Close reported no error")
	}
	if err := sb.Close(t.Context()); err != nil {
		t.Fatalf("the second Close: %v", err)
	}
	calls := f.calls()
	for _, c := range []string{"rm -f fc-abcdef12-gateway", "volume rm -f fc-abcdef12-gateway-ca"} {
		if n := count(calls, c); n != 2 {
			t.Errorf("%q ran %d times, want 2; calls:\n%v", c, n, calls)
		}
	}
	if down, vol := index(calls, "compose --project-directory"), index(calls, "volume rm -f fc-abcdef12-gateway-ca"); vol < down {
		t.Errorf("the CA volume was removed at %d, before compose down at %d", vol, down)
	}
	if gw, net := index(calls, "rm -f fc-abcdef12-gateway"), index(calls, "network rm fc-abcdef12-run"); net < gw {
		t.Errorf("the run network was removed at %d, before the gateway at %d", net, gw)
	}
}

// fakesWorkspace is a checkout with the given files under fc/fakes.
func fakesWorkspace(t *testing.T, files map[string]string) string {
	t.Helper()
	ws := t.TempDir()
	dir := filepath.Join(ws, "fc", "fakes")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

const okFake = "- {request: {method: GET, path: /}, response: {status: 200}}\n"

func TestReadFakesReadsTheHeadsFakeFiles(t *testing.T) {
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	ws := fakesWorkspace(t, map[string]string{"api.a.test.yml": okFake, "api.b.test.yml": okFake, "README.md": "notes"})
	files, err := readFakes(ws, v)
	if err != nil {
		t.Fatalf("readFakes: %v", err)
	}
	if len(files) != 2 || files[0].Path != "fc/fakes/api.a.test.yml" || files[1].Host != "api.b.test" {
		t.Errorf("read %+v", files)
	}
	none, err := readFakes(t.TempDir(), v)
	if err != nil || len(none) != 0 {
		t.Errorf("a checkout with no fc/fakes gave %v, %v", none, err)
	}
}

// TestReadFakesRefuses: a fake file comes from the pull request, so one
// that leaves the checkout, is too big or does not parse stops the boot
// with the file named.
func TestReadFakesRefuses(t *testing.T) {
	v, err := contract.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.yml")
	if err := os.WriteFile(outside, []byte(okFake), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		setup func(t *testing.T) string
		want  string
	}{
		{"link out of the checkout", func(t *testing.T) string {
			ws := fakesWorkspace(t, nil)
			if err := os.Symlink(outside, filepath.Join(ws, "fc", "fakes", "api.x.test.yml")); err != nil {
				t.Fatal(err)
			}
			return ws
		}, "api.x.test.yml"},
		{"too big", func(t *testing.T) string {
			return fakesWorkspace(t, map[string]string{"api.x.test.yml": okFake + "#" + strings.Repeat("x", maxFakeFile)})
		}, "api.x.test.yml"},
		{"does not parse", func(t *testing.T) string {
			return fakesWorkspace(t, map[string]string{"api.x.test.yml": "- request: ["})
		}, "api.x.test.yml"},
		{"yaml suffix", func(t *testing.T) string {
			return fakesWorkspace(t, map[string]string{"api.x.test.yaml": okFake})
		}, "api.x.test.yaml"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := readFakes(c.setup(t), v)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("readFakes = %v, want an error naming %s", err, c.want)
			}
		})
	}
}

// TestRefusedDuringBootNamesTheHosts: when a boot fails, the hosts the
// gateway answered with nothing are read before the sandbox goes, so
// doctor can name the fake files to add.
func TestRefusedDuringBootNamesTheHosts(t *testing.T) {
	token := strings.Repeat("t", 40)
	srv, err := gateway.New(token)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	proxy, _ := url.Parse(ts.URL)
	app := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	for _, u := range []string{"http://api.payments.test/v1/charges", "http://api.maps.test/", "http://api.payments.test/again"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := app.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	sb := &Sandbox{gw: &gateway.Client{Base: ts.URL, Token: token}, opts: Options{Log: io.Discard}}
	if got := sb.refusedOutside(t.Context()); !slices.Equal(got, []string{"api.payments.test", "api.maps.test"}) {
		t.Errorf("refused %v", got)
	}
	if got := (&Sandbox{opts: Options{Log: io.Discard}}).refusedOutside(t.Context()); got != nil {
		t.Errorf("no gateway, refused %v", got)
	}
}
