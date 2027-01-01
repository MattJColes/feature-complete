package sandbox

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// hardenedInspect is `docker inspect` for a container the way the frozen
// model makes one.
func hardenedInspect() map[string]any {
	return map[string]any{
		"Name":   "/fc-x-app-1",
		"Config": map[string]any{"User": "65532:65532"},
		"HostConfig": map[string]any{
			"Privileged":     false,
			"CapDrop":        []any{"ALL"},
			"ReadonlyRootfs": true,
			"SecurityOpt":    []any{"no-new-privileges:true"},
			"IpcMode":        "private",
			"Memory":         4 << 30,
			"NanoCpus":       2e9,
			"PidsLimit":      512,
		},
		"NetworkSettings": map[string]any{"Networks": map[string]any{"fc-x-run": map[string]any{}}},
	}
}

func TestCheckContainer(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(c, h map[string]any)
		wants string
	}{
		{"hardened", func(_, _ map[string]any) {}, ""},
		{"root", func(c, _ map[string]any) { c["Config"] = map[string]any{"User": "0"} }, "runs as root"},
		{"no user", func(c, _ map[string]any) { c["Config"] = map[string]any{"User": ""} }, "runs as root"},
		{"root user name", func(c, _ map[string]any) { c["Config"] = map[string]any{"User": "root:root"} }, "runs as root"},
		{"zero uid padded", func(c, _ map[string]any) { c["Config"] = map[string]any{"User": "00"} }, "runs as root"},
		{"zero uid plus", func(c, _ map[string]any) { c["Config"] = map[string]any{"User": "+0"} }, "runs as root"},
		{"zero uid group", func(c, _ map[string]any) { c["Config"] = map[string]any{"User": "000:0"} }, "runs as root"},
		{"privileged", func(_, h map[string]any) { h["Privileged"] = true }, "privileged"},
		{"cap add", func(_, h map[string]any) { h["CapAdd"] = []any{"NET_ADMIN"} }, "adds capabilities"},
		{"caps kept", func(_, h map[string]any) { h["CapDrop"] = []any{"NET_RAW"} }, "does not drop all capabilities"},
		{"writable root", func(_, h map[string]any) { h["ReadonlyRootfs"] = false }, "root filesystem is writable"},
		{"new privileges", func(_, h map[string]any) { h["SecurityOpt"] = []any{} }, "no-new-privileges is off"},
		{"host pid", func(_, h map[string]any) { h["PidMode"] = "host" }, "shares a host namespace"},
		{"host userns", func(_, h map[string]any) { h["UsernsMode"] = "host" }, "shares a host namespace"},
		{"host ipc", func(_, h map[string]any) { h["IpcMode"] = "host" }, "shares IPC"},
		{"devices", func(_, h map[string]any) { h["Devices"] = []any{map[string]any{"PathOnHost": "/dev/kvm"}} }, "has host devices"},
		{"ports", func(_, h map[string]any) { h["PortBindings"] = map[string]any{"8080/tcp": []any{}} }, "publishes ports"},
		{"no memory limit", func(_, h map[string]any) { h["Memory"] = 0 }, "has no resource limits"},
		{"no cpu limit", func(_, h map[string]any) { h["NanoCpus"] = 0 }, "has no resource limits"},
		{"no pid limit", func(_, h map[string]any) { h["PidsLimit"] = 0 }, "has no resource limits"},
		{"pid limit raised", func(_, h map[string]any) { h["PidsLimit"] = 100000 }, "has no resource limits"},
		{"another network", func(c, _ map[string]any) {
			c["NetworkSettings"] = map[string]any{"Networks": map[string]any{"fc-x-run": map[string]any{}, "bridge": map[string]any{}}}
		}, "joins a network other than the run network"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := hardenedInspect()
			tt.edit(c, c["HostConfig"].(map[string]any))
			raw, err := json.Marshal([]any{c})
			if err != nil {
				t.Fatal(err)
			}
			got := checkContainer(raw, "fc-x-run", DefaultLimits())
			if tt.wants == "" {
				if len(got) > 0 {
					t.Fatalf("a hardened container has problems: %v", got)
				}
				return
			}
			if !slices.Contains(got, tt.wants) {
				t.Fatalf("problems %v lack %q", got, tt.wants)
			}
		})
	}
	if got := checkContainer([]byte("[]"), "fc-x-run", DefaultLimits()); len(got) != 1 {
		t.Errorf("an empty inspect gave %v", got)
	}
}

func TestBuilderConfig(t *testing.T) {
	if got := builderConfig(nil, ""); got != "" {
		t.Errorf("no mirrors and no CA gave %q", got)
	}
	got := builderConfig([]string{"mirror.gcr.io"}, "/ca.pem")
	for _, want := range []string{
		"[registry.\"docker.io\"]\n  mirrors = [\"mirror.gcr.io\"]\n  ca = [\"/ca.pem\"]\n",
		"[registry.\"mirror.gcr.io\"]\n  ca = [\"/ca.pem\"]\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("config %q lacks %q", got, want)
		}
	}
	if got := builderConfig([]string{"m.example"}, ""); strings.Contains(got, "ca =") {
		t.Errorf("a CA line without a CA: %q", got)
	}
}

func TestCheckStatic(t *testing.T) {
	if err := checkStatic([]byte("not an executable")); err == nil {
		t.Error("a non-ELF file was accepted")
	}
	// /bin/sh on a Linux host is dynamically linked.
	sh, err := os.ReadFile("/bin/sh")
	if err != nil || len(sh) < 4 || string(sh[1:4]) != "ELF" {
		t.Skip("no ELF /bin/sh here")
	}
	if err := checkStatic(sh); !errors.Is(err, errDynamicHelper) {
		t.Errorf("a dynamic binary gave %v, want errDynamicHelper", err)
	}
}

func TestDetectRuntime(t *testing.T) {
	tests := []struct {
		runtimes string
		require  bool
		want     string
		fail     bool
	}{
		{`{"runc": {}, "io.containerd.runc.v2": {}}`, false, "", false},
		{`{"runc": {}, "runsc": {"path": "/usr/local/bin/runsc"}}`, false, "runsc", false},
		{`{"runc": {}, "runsc": {}}`, true, "runsc", false},
		{`{"runc": {}, "runsc-debug": {}}`, true, "", true},
		{`{"runc": {}}`, true, "", true},
		{`not json`, false, "", true},
	}
	for _, tt := range tests {
		got, err := detectRuntime(tt.runtimes, tt.require)
		if got != tt.want || (err != nil) != tt.fail {
			t.Errorf("detectRuntime(%s, %v) = %q, %v", tt.runtimes, tt.require, got, err)
		}
		var ue *UnavailableError
		if err != nil && (!errors.As(err, &ue) || ue.Reason() != "sandbox_unavailable") {
			t.Errorf("detectRuntime(%s) error %v is not sandbox_unavailable", tt.runtimes, err)
		}
	}
}
