package config

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsResolveInLayers(t *testing.T) {
	user := []byte("model:\n  provider: openai\n  model: gpt-5\nbudget:\n  max_usd: 2\n")
	manifest, err := ParseManifest([]byte(baseManifest))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Resolve(user, manifest, map[string]string{"model.model": "claude-opus-5-5"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	cases := []struct {
		key   string
		value string
		layer Layer
	}{
		{"budget.max_minutes", "25", LayerDefault},
		{"budget.max_usd", "2", LayerUser},
		{"model.provider", "anthropic", LayerManifest},
		{"model.model", "claude-opus-5-5", LayerFlag},
		{"gate.partial", "fail", LayerDefault},
	}
	for _, c := range cases {
		v, layer, ok := s.Get(c.key)
		if !ok || v != c.value || layer != c.layer {
			t.Errorf("Get(%q) = %q from %s (found %v), want %q from %s", c.key, v, layer, ok, c.value, c.layer)
		}
	}
	if _, _, ok := s.Get("model.colour"); ok {
		t.Error("Get found a key nothing sets")
	}
}

func TestUserFileWithASecretIsRefused(t *testing.T) {
	if _, err := Resolve([]byte("model:\n  api_key: sk-ant-abc\n"), nil, nil); err == nil {
		t.Fatal("Resolve accepted a user file that stores an API key")
	}
}

// An empty value is empty, not the word null: a lookup on it fails cleanly.
func TestUserFileWithAnEmptyValueIsNotTheWordNull(t *testing.T) {
	s, err := Resolve([]byte("model:\n  provider:\n"), nil, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if v, layer, ok := s.Get("model.provider"); !ok || v != "" || layer != LayerUser {
		t.Errorf("Get(model.provider) = %q from %s (found %v), want %q from %s", v, layer, ok, "", LayerUser)
	}
}

func TestUserFileWithANonMappingRootIsRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"a list":    "- one\n- two\n",
		"a string":  "just a string\n",
		"a number":  "42\n",
		"a boolean": "true\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Resolve([]byte(doc), nil, nil); err == nil || !strings.Contains(err.Error(), "not a mapping") {
				t.Errorf("Resolve(%q) = %v, want a not-a-mapping refusal", doc, err)
			}
		})
	}
}

func TestSetRefusesSecrets(t *testing.T) {
	cases := map[string][2]string{
		"an api key":                   {"model.api_key", "x"},
		"a token":                      {"forge.token", "abc"},
		"a password":                   {"auth.password", "hunter22"},
		"a secret":                     {"store.secret_access_key", "abc"},
		"a key-shaped value elsewhere": {"model.model", "sk-ant-api03-abcdefghijklmnopqrstuvwxyz"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yml")
			before := []byte("model:\n  provider: anthropic\n")
			if err := os.WriteFile(path, before, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Set(context.Background(), path, c[0], c[1]); err == nil {
				t.Fatalf("Set(%q) stored a secret", c[0])
			}
			after, _ := os.ReadFile(path)
			if !bytes.Equal(before, after) {
				t.Errorf("the file changed:\n%s", after)
			}
		})
	}
}

func TestSetWritesAndKeepsOtherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.yml")
	if err := Set(context.Background(), path, "model.provider", "anthropic"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := Set(context.Background(), path, "budget.max_usd", "3"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Resolve(data, nil, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	for key, want := range map[string]string{"model.provider": "anthropic", "budget.max_usd": "3"} {
		if v, layer, _ := s.Get(key); v != want || layer != LayerUser {
			t.Errorf("%s = %q from %s", key, v, layer)
		}
	}
	if strings.Contains(string(data), "\t") {
		t.Errorf("the file has tabs:\n%s", data)
	}
	if err := Set(context.Background(), path, "budget.max_usd", "lots"); err == nil {
		t.Error("Set accepted a value the manifest schema refuses")
	}
}
