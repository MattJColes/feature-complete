package sandbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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

	if err := browserContext(t.TempDir(), driver, "mcr.example/playwright:v1.65.0-noble", nil, false); err == nil || !strings.Contains(err.Error(), "1.64.1") {
		t.Errorf("a base image for another Playwright version was accepted: %v", err)
	}
}
