package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
)

func TestVersionPrintsReleaseAndContract(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, stderr.String())
	}
	want := regexp.MustCompile(`^fcx \S+\ncontract ` + regexp.QuoteMeta(contract.Version) + `\n$`)
	if !want.MatchString(stdout.String()) {
		t.Errorf("stdout %q does not match %s", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected stderr %q", stderr.String())
	}
}

func TestUnknownCommandExitsThree(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"nope"}, &stdout, &stderr)
	if code != 3 {
		t.Errorf("exit code %d, want 3", code)
	}
	if !strings.Contains(stderr.String(), `unknown command "nope"`) {
		t.Errorf("stderr %q does not name the unknown command", stderr.String())
	}
}

func TestConfigSetRefusesAnAPIKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	var stdout, stderr bytes.Buffer
	code := Execute(t.Context(), []string{"--config", path, "config", "set", "model.api_key", "x"}, &stdout, &stderr)
	if code != 3 {
		t.Fatalf("exit code %d, want 3", code)
	}
	if !strings.Contains(stderr.String(), "secret") {
		t.Errorf("stderr %q does not say why", stderr.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the config file was written: %v", err)
	}
}

func TestConfigSetRefusesAValueTheSchemaDoesNotAllow(t *testing.T) {
	for name, c := range map[string]struct{ key, value, want string }{
		"a provider the enum lacks": {"model.provider", "nope", "'anthropic', 'openai'"},
		"a gate the enum lacks":     {"gate.partial", "nope", "'fail', 'pass'"},
		"a string for an integer":   {"budget.max_minutes", "lots", "want integer"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yml")
			var stdout, stderr bytes.Buffer
			code := Execute(t.Context(), []string{"--config", path, "config", "set", c.key, c.value}, &stdout, &stderr)
			if code != 3 {
				t.Fatalf("exit code %d, want 3; stderr %q", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), "invalid value for "+c.key) || !strings.Contains(stderr.String(), c.want) {
				t.Errorf("stderr %q does not name %s and %s", stderr.String(), c.key, c.want)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("the config file was written: %v", err)
			}
		})
	}
}

func TestConfigSetThenGetNamesTheLayer(t *testing.T) {
	t.Chdir(t.TempDir())
	path := filepath.Join(t.TempDir(), "config.yml")
	var stdout, stderr bytes.Buffer
	if code := Execute(t.Context(), []string{"--config", path, "config", "set", "model.provider", "openai"}, &stdout, &stderr); code != 0 {
		t.Fatalf("set: exit %d, stderr %q", code, stderr.String())
	}
	for key, want := range map[string]string{
		"model.provider":     "openai\t(user file)\n",
		"budget.max_minutes": "25\t(default)\n",
	} {
		stdout.Reset()
		if code := Execute(t.Context(), []string{"--config", path, "config", "get", key}, &stdout, &stderr); code != 0 {
			t.Fatalf("get %s: exit %d, stderr %q", key, code, stderr.String())
		}
		if stdout.String() != want {
			t.Errorf("get %s = %q, want %q", key, stdout.String(), want)
		}
	}
	if code := Execute(t.Context(), []string{"--config", path, "config", "get", "model.colour"}, &stdout, &stderr); code != 3 {
		t.Errorf("get of an unknown key exited %d, want 3", code)
	}
}
