package sandbox

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// workspace makes a checkout with a data directory, an env file, and a link
// that points out of it.
func workspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	for _, dir := range []string{"data", "src"} {
		if err := os.Mkdir(filepath.Join(ws, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(ws, "app.env"), []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(ws, "escape")); err != nil {
		t.Fatal(err)
	}
	return ws
}

func freezeOpts(ws string) FreezeOptions {
	return FreezeOptions{
		Workspace:  ws,
		Project:    "fc-0123abcd",
		RunNetwork: "fc-0123abcd-run",
		Limits:     DefaultLimits(),
	}
}

// model renders a compose model with the workspace path filled in for WS.
func model(ws, s string) []byte { return []byte(strings.ReplaceAll(s, "WS", ws)) }

func frozenService(t *testing.T, frozen []byte, name string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(frozen, &m); err != nil {
		t.Fatalf("frozen model is not JSON: %v", err)
	}
	svc, ok := m["services"].(map[string]any)[name].(map[string]any)
	if !ok {
		t.Fatalf("frozen model has no service %q: %s", name, frozen)
	}
	return svc
}

const basicModel = `{
  "name": "whatever",
  "networks": {"default": {"name": "x_default", "ipam": {}}},
  "services": {
    "app": {
      "command": null, "entrypoint": null,
      "image": "postgres:16",
      "build": {"context": "WS", "dockerfile": "Dockerfile", "args": {"HTTP_PROXY": "http://evil:1"}},
      "environment": {"FC_ADMIN_PW": "fake-admin"},
      "networks": {"default": null},
      "ports": [{"mode": "ingress", "target": 8080, "published": "8080", "protocol": "tcp"}],
      "container_name": "fixed",
      "restart": "always",
      "volumes": [
        {"type": "bind", "source": "WS/data", "target": "/data", "bind": {}},
        {"type": "volume", "source": "cache", "target": "/cache", "volume": {}}
      ],
      "tmpfs": ["/run"],
      "healthcheck": {"test": ["CMD", "/invoices", "health"], "interval": "2s"},
      "depends_on": {"db": {"condition": "service_started", "required": true}}
    },
    "db": {"command": null, "entrypoint": null, "image": "busybox", "user": "root", "networks": {"default": null}}
  },
  "volumes": {"cache": {"name": "x_cache"}}
}`

func TestFreezeHardensEveryService(t *testing.T) {
	ws := workspace(t)
	opts := freezeOpts(ws)
	opts.Runtime = "runsc"
	frozen, notes, err := Freeze(model(ws, basicModel), model(ws, basicModel), opts)
	if err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	for _, name := range []string{"app", "db"} {
		svc := frozenService(t, frozen, name)
		checks := map[string]any{
			"cap_drop":      []any{"ALL"},
			"security_opt":  []any{"no-new-privileges:true"},
			"read_only":     true,
			"mem_limit":     "4g",
			"memswap_limit": "4g",
			"cpus":          2.0,
			"pids_limit":    512.0,
			"runtime":       "runsc",
			"networks":      map[string]any{"fc-run": nil},
		}
		for key, want := range checks {
			if got := svc[key]; !reflect.DeepEqual(got, want) {
				t.Errorf("%s.%s = %#v, want %#v", name, key, got, want)
			}
		}
		for _, gone := range []string{"ports", "container_name", "restart"} {
			if _, ok := svc[gone]; ok {
				t.Errorf("%s.%s survived the freeze", name, gone)
			}
		}
		if user, _ := svc["user"].(string); user != "65532:65532" {
			t.Errorf("%s.user = %q, want the non-root default", name, user)
		}
		if tmpfs, _ := svc["tmpfs"].([]any); !slices.Contains(tmpfs, any("/tmp")) {
			t.Errorf("%s.tmpfs = %v, want /tmp", name, tmpfs)
		}
	}

	app := frozenService(t, frozen, "app")
	if app["image"] != "fc-0123abcd-app" {
		t.Errorf("a built image keeps the name %v; it must not overwrite a host image", app["image"])
	}
	if tmpfs := app["tmpfs"].([]any); !slices.Contains(tmpfs, any("/run")) {
		t.Errorf("the app's own tmpfs was lost: %v", tmpfs)
	}
	if args, ok := app["build"].(map[string]any)["args"]; ok {
		t.Errorf("the model's own proxy build arg survived: %v", args)
	}
	vols := app["volumes"].([]any)
	if bind := vols[0].(map[string]any); bind["read_only"] != true {
		t.Errorf("a workspace bind mount is writable: %v", bind)
	}

	var top map[string]any
	if err := json.Unmarshal(frozen, &top); err != nil {
		t.Fatal(err)
	}
	if top["name"] != "fc-0123abcd" {
		t.Errorf("project name %v", top["name"])
	}
	wantNet := map[string]any{"fc-run": map[string]any{"name": "fc-0123abcd-run", "external": true}}
	if !reflect.DeepEqual(top["networks"], wantNet) {
		t.Errorf("networks = %v, want only the run network", top["networks"])
	}
	if got := top["volumes"].(map[string]any)["cache"]; !reflect.DeepEqual(got, map[string]any{"name": "fc-0123abcd_cache"}) {
		t.Errorf("volume cache = %v, want a project-scoped name", got)
	}

	for _, want := range []string{"app: dropped ports", "app: dropped container_name", "db: ran as root"} {
		if !slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, want) }) {
			t.Errorf("notes %q lack %q", notes, want)
		}
	}
}

func TestFreezeWithoutRuntimeKeepsOtherBuildArgs(t *testing.T) {
	ws := workspace(t)
	m := model(ws, `{"services": {"app": {"build": {"context": "WS", "args": {"GO_VERSION": "1.26", "https_proxy": "http://evil:1"}}}}}`)
	frozen, _, err := Freeze(m, m, freezeOpts(ws))
	if err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	app := frozenService(t, frozen, "app")
	if _, ok := app["runtime"]; ok {
		t.Error("runtime set without gVisor")
	}
	args := app["build"].(map[string]any)["args"].(map[string]any)
	if !reflect.DeepEqual(args, map[string]any{"GO_VERSION": "1.26"}) {
		t.Errorf("build args %v, want only GO_VERSION", args)
	}
}

func TestFreezeTreatsRootUserAliasesAsRoot(t *testing.T) {
	ws := workspace(t)
	for _, user := range []string{"0", "00", "+0", "-0", "-00", "000:0", "root", "root:root", ""} {
		t.Run(strconv.Quote(user), func(t *testing.T) {
			m := model(ws, `{"services": {"db": {"image": "busybox", "user": `+strconv.Quote(user)+`}}}`)
			frozen, notes, err := Freeze(m, m, freezeOpts(ws))
			if err != nil {
				t.Fatalf("Freeze: %v", err)
			}
			if u := frozenService(t, frozen, "db")["user"]; u != "65532:65532" {
				t.Errorf("user %q was kept as %v, want the non-root default", user, u)
			}
			if user != "" && !slices.Contains(notes, "db: ran as root; runs as 65532:65532") {
				t.Errorf("notes %q lack the root note for %q", notes, user)
			}
		})
	}
}

func TestFreezeKeepsANonRootUser(t *testing.T) {
	ws := workspace(t)
	m := `{"services": {"db": {"image": "busybox", "user": "postgres"}, "api": {"image": "busybox", "user": "1000:1000"}}}`
	frozen, _, err := Freeze(model(ws, m), model(ws, m), freezeOpts(ws))
	if err != nil {
		t.Fatal(err)
	}
	if u := frozenService(t, frozen, "db")["user"]; u != "postgres" {
		t.Errorf("db.user = %v", u)
	}
	if u := frozenService(t, frozen, "api")["user"]; u != "1000:1000" {
		t.Errorf("api.user = %v", u)
	}
}

func TestFreezeRefusesWhatTheSandboxCannotHold(t *testing.T) {
	ws := workspace(t)
	svc := func(body string) string { return `{"services": {"app": {"image": "busybox", ` + body + `}}}` }
	tests := []struct {
		name  string
		model string
		want  string
	}{
		{"privileged", svc(`"privileged": true`), "privileged"},
		{"cap_add", svc(`"cap_add": ["SYS_ADMIN"]`), "cap_add"},
		{"devices", svc(`"devices": [{"source": "/dev/kvm", "target": "/dev/kvm"}]`), "devices"},
		{"host network", svc(`"network_mode": "host"`), "network_mode"},
		{"host pid", svc(`"pid": "host"`), "pid"},
		{"ipc", svc(`"ipc": "host"`), "ipc"},
		{"userns", svc(`"userns_mode": "host"`), "userns_mode"},
		{"security_opt", svc(`"security_opt": ["seccomp=unconfined"]`), "security_opt"},
		{"sysctls", svc(`"sysctls": {"net.ipv4.ip_forward": "1"}`), "sysctls"},
		{"volumes_from", svc(`"volumes_from": ["other"]`), "volumes_from"},
		{"own runtime", svc(`"runtime": "runc"`), "runtime"},
		{"api socket", svc(`"use_api_socket": true`), "use_api_socket"},
		{"secrets", svc(`"secrets": [{"source": "token"}]`), "secrets"},
		{"lifecycle hook", svc(`"post_start": [{"command": ["id"], "privileged": true}]`), "post_start"},
		{"unknown key", svc(`"x_new_thing": 1`), "x_new_thing"},
		{"docker socket", svc(`"volumes": [{"type": "bind", "source": "/var/run/docker.sock", "target": "/var/run/docker.sock"}]`), "outside the repository"},
		{"host path", svc(`"volumes": [{"type": "bind", "source": "/", "target": "/host"}]`), "outside the repository"},
		{"symlink out", svc(`"volumes": [{"type": "bind", "source": "WS/escape", "target": "/etc2"}]`), "outside the repository"},
		{"undeclared volume", svc(`"volumes": [{"type": "volume", "source": "ghost", "target": "/g"}]`), "ghost"},
		{"npipe", svc(`"volumes": [{"type": "npipe", "source": "x", "target": "/x"}]`), "npipe"},
		{"build context outside", svc(`"build": {"context": "/", "dockerfile_inline": "FROM scratch"}`), `build context "/" is outside`},
		{"dockerfile outside", svc(`"build": {"context": "WS", "dockerfile": "/etc/passwd"}`), `build.dockerfile "/etc/passwd" is outside`},
		{"build ssh", svc(`"build": {"context": "WS", "ssh": ["default"]}`), "build.ssh"},
		{"build secrets", svc(`"build": {"context": "WS", "secrets": [{"source": "npmrc"}]}`), "build.secrets"},
		{"build host network", svc(`"build": {"context": "WS", "network": "host"}`), "build.network"},
		{"build cache export", svc(`"build": {"context": "WS", "cache_to": ["type=local,dest=/tmp/x"]}`), "build.cache_to"},
		{"extra build context", svc(`"build": {"context": "WS", "additional_contexts": {"etc": "/etc"}}`), "build.additional_contexts"},
		{"build privileged", svc(`"build": {"context": "WS", "privileged": true}`), "build.privileged"},
		{"external volume", `{"services": {"app": {"image": "busybox"}}, "volumes": {"data": {"external": true, "name": "prod_db"}}}`, "volume data"},
		{"bind volume driver", `{"services": {"app": {"image": "busybox"}}, "volumes": {"data": {"driver_opts": {"type": "none", "o": "bind", "device": "/etc"}}}}`, "volume data"},
		{"top-level secrets", `{"services": {"app": {"image": "busybox"}}, "secrets": {"x": {"file": "/etc/shadow"}}}`, "secrets"},
		{"no services", `{"services": {}}`, "no services"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := model(ws, tt.model)
			_, _, err := Freeze(m, m, freezeOpts(ws))
			var pe *PolicyError
			if !errors.As(err, &pe) {
				t.Fatalf("Freeze error %v, want a *PolicyError", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Freeze error %q does not name %q", err, tt.want)
			}
		})
	}
}

func TestFreezeChecksEnvFilesBeforeTheyAreRead(t *testing.T) {
	ws := workspace(t)
	resolved := model(ws, `{"services": {"app": {"image": "busybox", "environment": {"A": "1"}}}}`)
	inside := model(ws, `{"services": {"app": {"image": "busybox", "env_file": [{"path": "WS/app.env"}]}}}`)
	if _, _, err := Freeze(inside, resolved, freezeOpts(ws)); err != nil {
		t.Fatalf("an env file in the repository was refused: %v", err)
	}
	outside := model(ws, `{"services": {"app": {"image": "busybox", "env_file": [{"path": "/home/runner/.aws/credentials"}]}}}`)
	_, _, err := Freeze(outside, resolved, freezeOpts(ws))
	var pe *PolicyError
	if !errors.As(err, &pe) || !strings.Contains(err.Error(), "env_file") {
		t.Fatalf("Freeze error %v, want an env_file policy error", err)
	}
}

func TestFreezeRejectsBrokenModels(t *testing.T) {
	ws := workspace(t)
	if _, _, err := Freeze([]byte("{"), []byte("{}"), freezeOpts(ws)); err == nil {
		t.Error("a broken unresolved model was accepted")
	}
	if _, _, err := Freeze([]byte(`{"services": {"a": {"image": "x"}}}`), []byte("nope"), freezeOpts(ws)); err == nil {
		t.Error("a broken resolved model was accepted")
	}
}

func gatewayOpts(ws string) FreezeOptions {
	o := freezeOpts(ws)
	o.Gateway = &GatewayEnv{Proxy: "http://fc-gateway:3128", CAVolume: "fc-0123abcd-gateway-ca"}
	return o
}

// TestFreezePointsEveryServiceAtTheGateway: every service's outside calls go
// to the gateway, calls between services do not, and the run's CA is
// mounted read-only and named in the usual CA bundle variables.
func TestFreezePointsEveryServiceAtTheGateway(t *testing.T) {
	ws := workspace(t)
	m := model(ws, `{"services": {
	  "app": {"image": "busybox", "environment": {"SSL_CERT_FILE": "/own/ca.pem", "HTTPS_PROXY": "http://corp:8080", "NO_PROXY": "internal.test"}},
	  "db": {"image": "busybox"}}}`)
	frozen, notes, err := Freeze(m, m, gatewayOpts(ws))
	if err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	for _, name := range []string{"app", "db"} {
		svc := frozenService(t, frozen, name)
		env, _ := svc["environment"].(map[string]any)
		for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
			if env[k] != "http://fc-gateway:3128" {
				t.Errorf("%s.%s = %v, want the gateway", name, k, env[k])
			}
		}
		for _, k := range []string{"NO_PROXY", "no_proxy"} {
			list, _ := env[k].(string)
			for _, want := range []string{"app", "db", "localhost", "127.0.0.1"} {
				if !slices.Contains(strings.Split(list, ","), want) {
					t.Errorf("%s.%s = %q lacks %s", name, k, list, want)
				}
			}
		}
		vols, _ := svc["volumes"].([]any)
		want := map[string]any{"type": "volume", "source": GatewayCAVolumeKey, "target": GatewayCADir, "read_only": true}
		if !slices.ContainsFunc(vols, func(v any) bool { return reflect.DeepEqual(v, want) }) {
			t.Errorf("%s.volumes = %v, want the CA volume read-only", name, vols)
		}
	}
	app, db := frozenService(t, frozen, "app")["environment"].(map[string]any), frozenService(t, frozen, "db")["environment"].(map[string]any)
	if app["SSL_CERT_FILE"] != "/own/ca.pem" {
		t.Errorf("the app's own SSL_CERT_FILE was replaced: %v", app["SSL_CERT_FILE"])
	}
	if !strings.Contains(app["NO_PROXY"].(string), "internal.test") {
		t.Errorf("the app's own NO_PROXY entries were lost: %v", app["NO_PROXY"])
	}
	for _, k := range []string{"SSL_CERT_FILE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "AWS_CA_BUNDLE", "CURL_CA_BUNDLE"} {
		if db[k] != GatewayCAFile {
			t.Errorf("db.%s = %v, want %s", k, db[k], GatewayCAFile)
		}
	}
	if app["REQUESTS_CA_BUNDLE"] != GatewayCAFile || db["NODE_USE_ENV_PROXY"] != "1" {
		t.Errorf("unset variables were not filled in: %v", app)
	}
	var top map[string]any
	if err := json.Unmarshal(frozen, &top); err != nil {
		t.Fatal(err)
	}
	vol := top["volumes"].(map[string]any)[GatewayCAVolumeKey]
	if !reflect.DeepEqual(vol, map[string]any{"name": "fc-0123abcd-gateway-ca", "external": true}) {
		t.Errorf("top-level CA volume = %v", vol)
	}
	if !slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, "app: HTTPS_PROXY points at the gateway") }) {
		t.Errorf("notes %q do not say the app's own proxy was replaced", notes)
	}
}

func TestFreezeWithoutAGatewaySetsNoProxy(t *testing.T) {
	ws := workspace(t)
	m := model(ws, `{"services": {"app": {"image": "busybox"}}}`)
	frozen, _, err := Freeze(m, m, freezeOpts(ws))
	if err != nil {
		t.Fatal(err)
	}
	if env, ok := frozenService(t, frozen, "app")["environment"]; ok {
		t.Errorf("environment %v set with no gateway", env)
	}
}

func TestFreezeRefusesNamesTheGatewayUses(t *testing.T) {
	ws := workspace(t)
	cases := map[string]string{
		"a service named fc-gateway": `{"services": {"fc-gateway": {"image": "busybox"}}}`,
		"a volume named like the CA": `{"services": {"app": {"image": "busybox"}}, "volumes": {"fc-gateway-ca": {}}}`,
		"a mount on the CA folder":   `{"services": {"app": {"image": "busybox", "tmpfs": ["/etc/fc-gateway"]}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			m := model(ws, body)
			_, _, err := Freeze(m, m, gatewayOpts(ws))
			var pe *PolicyError
			if !errors.As(err, &pe) || !strings.Contains(err.Error(), "gateway") {
				t.Fatalf("Freeze error %v, want a policy error naming the gateway", err)
			}
		})
	}
}

// freezeSandbox is a sandbox with the state freeze needs: a workspace, a
// frozen-model path and the docker CLI it reads the compose model with.
func freezeSandbox(t *testing.T, d *dockerCLI, ws string) *Sandbox {
	t.Helper()
	state := t.TempDir()
	return &Sandbox{
		opts:     Options{Workspace: ws, Log: io.Discard},
		project:  "fc-abcdef12",
		stateDir: state,
		docker:   d,
	}
}

// TestFreezeRefusesComposeInputsOutsideTheWorkspace: compose follows a
// symlinked -f file, --env-file or .env out of the workspace and reads a
// top-level include or service extends from host files, so every input is
// checked, through symlinks, before any compose call.
func TestFreezeRefusesComposeInputsOutsideTheWorkspace(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, ws string)
		files   []string
		envFile string
		want    string
	}{
		{
			name: "symlinked .env",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.Symlink("/etc/hosts", filepath.Join(ws, ".env")); err != nil {
					t.Fatal(err)
				}
			},
			want: ".env",
		},
		{
			name: "symlinked compose file",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.Symlink("/etc/hosts", filepath.Join(ws, "compose.yml")); err != nil {
					t.Fatal(err)
				}
			},
			files: []string{"compose.yml"},
			want:  "compose.yml",
		},
		{
			name: "symlinked env file",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.Symlink("/etc/hosts", filepath.Join(ws, "fc.env")); err != nil {
					t.Fatal(err)
				}
			},
			envFile: "fc.env",
			want:    "fc.env",
		},
		{
			name: "symlinked default compose file",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.Symlink("/etc/hosts", filepath.Join(ws, "compose.yml")); err != nil {
					t.Fatal(err)
				}
			},
			want: "compose.yml",
		},
		{
			name: "default override include",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(ws, "compose.yml"), []byte("services:\n  app:\n    image: busybox\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(ws, "compose.override.yaml"), []byte("include:\n  - path: other.yml\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: "include",
		},
		{
			name: "include in a second document",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(ws, "compose.yml"), []byte("services:\n  app:\n    image: busybox\n---\ninclude:\n  - path: ../outside/inc.yml\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			files: []string{"compose.yml"},
			want:  "include",
		},
		{
			name: "extends in a second document",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(ws, "compose.yml"), []byte("services:\n  app:\n    image: busybox\n---\nservices:\n  app:\n    extends:\n      file: ../base.yml\n      service: base\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			files: []string{"compose.yml"},
			want:  "extends",
		},
		{
			name: "top-level include",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(ws, "compose.yml"), []byte("include:\n  - path: other.yml\nservices:\n  app:\n    image: busybox\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			files: []string{"compose.yml"},
			want:  "include",
		},
		{
			name: "service extends",
			setup: func(t *testing.T, ws string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(ws, "compose.yml"), []byte("services:\n  app:\n    image: busybox\n    extends:\n      file: base.yml\n      service: base\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			files: []string{"compose.yml"},
			want:  "extends",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := t.TempDir()
			tt.setup(t, ws)
			f, d := newFakeDocker(t)
			sb := freezeSandbox(t, d, ws)
			p := plan{start: Command{Files: tt.files, EnvFile: tt.envFile, Sub: "up"}}
			err := sb.freeze(t.Context(), p)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("freeze error %v, want it to name %q", err, tt.want)
			}
			if calls := f.calls(); len(calls) != 0 {
				t.Errorf("compose ran before the inputs were checked: %q", calls)
			}
		})
	}
}

// TestFreezeChecksEnvFileBeforeTheResolvedConfigReadsIt: the resolved
// `config` reads every env_file's contents, so the unresolved model's
// env_file paths are checked before that call runs.
func TestFreezeChecksEnvFileBeforeTheResolvedConfigReadsIt(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "compose.yml"), []byte("services:\n  app:\n    image: busybox\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unresolved := `{"services": {"app": {"image": "busybox", "env_file": [{"path": "/home/runner/.aws/credentials"}]}}}`
	f, d := newFakeDocker(t, rule{pattern: "compose *no-env-resolution", output: unresolved})
	sb := freezeSandbox(t, d, ws)
	p := plan{start: Command{Files: []string{"compose.yml"}, Sub: "up"}}
	err := sb.freeze(t.Context(), p)
	var pe *PolicyError
	if !errors.As(err, &pe) || !strings.Contains(err.Error(), "env_file") {
		t.Fatalf("freeze error %v, want an env_file policy error", err)
	}
	calls := f.calls()
	if count(calls, "compose ") != 1 || !strings.Contains(calls[0], "--no-env-resolution") {
		t.Fatalf("the resolved config ran before the env file was checked: %q", calls)
	}
}

func TestSDKPlaceholdersAreRedactedAndRespectConfiguredValues(t *testing.T) {
	ws := workspace(t)
	m := model(ws, `{"services":{"app":{"image":"busybox","environment":{"OPENAI_API_KEY":"from-fixture","AWS_ACCESS_KEY_ID":null}}}}`)
	frozen, _, err := Freeze(m, m, gatewayOpts(ws))
	if err != nil {
		t.Fatal(err)
	}
	env := frozenService(t, frozen, "app")["environment"].(map[string]any)
	if env["OPENAI_API_KEY"] != "from-fixture" {
		t.Fatal("overwrote the configured value")
	}
	for _, name := range []string{"ANTHROPIC_API_KEY", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "STRIPE_SECRET_KEY"} {
		value, _ := env[name].(string)
		if value == "" || redact.Redact("output "+value, nil) != "output "+redact.Placeholder {
			t.Errorf("%s missing or visible in evidence", name)
		}
	}
}
