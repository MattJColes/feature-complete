package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/redact"
	"github.com/MattJColes/feature-complete/schemas"
)

// Layer is where a setting's value came from. Later layers win.
type Layer string

// The layers, earliest first.
const (
	LayerDefault  Layer = "default"
	LayerUser     Layer = "user file"
	LayerManifest Layer = "manifest"
	LayerFlag     Layer = "flag"
)

// Settings are resolved settings, keyed by dotted path such as model.model.
type Settings struct {
	values map[string]setting
}

type setting struct {
	value string
	layer Layer
}

// Get returns a setting's value, as text, and the layer that set it.
func (s *Settings) Get(key string) (string, Layer, bool) {
	v, ok := s.values[key]
	return v.value, v.layer, ok
}

// Keys returns every set key, sorted.
func (s *Settings) Keys() []string {
	keys := make([]string, 0, len(s.values))
	for k := range s.values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Resolve layers the schema's defaults, the user file (YAML), the manifest
// and flags, the later winning. A user file that holds a secret, or a key
// the manifest does not have, is refused.
func Resolve(userFile []byte, m *contract.Manifest, flags map[string]string) (*Settings, error) {
	s := &Settings{values: map[string]setting{}}
	defaults, err := schemaDefaults()
	if err != nil {
		return nil, err
	}
	s.layer(defaults, LayerDefault)

	if len(userFile) > 0 {
		var doc any
		if err := yaml.Unmarshal(userFile, &doc); err != nil {
			return nil, fmt.Errorf("user config: YAML: %w", err)
		}
		doc, err := jsonable(doc, "")
		if err != nil {
			return nil, fmt.Errorf("user config: %w", err)
		}
		if doc != nil {
			if _, ok := doc.(map[string]any); !ok {
				return nil, fmt.Errorf("user config: not a mapping")
			}
		}
		flat := map[string]any{}
		flatten("", doc, flat)
		for key := range flat {
			if err := checkKey(key); err != nil {
				return nil, fmt.Errorf("user config: %w", err)
			}
		}
		s.layer(flat, LayerUser)
	}

	if m != nil {
		raw, err := json.Marshal(m)
		if err != nil {
			return nil, fmt.Errorf("encode the manifest: %w", err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("decode the manifest: %w", err)
		}
		flat := map[string]any{}
		flatten("", doc, flat)
		s.layer(flat, LayerManifest)
	}

	for key, value := range flags {
		s.values[key] = setting{value: value, layer: LayerFlag}
	}
	return s, nil
}

func (s *Settings) layer(flat map[string]any, layer Layer) {
	for key, v := range flat {
		s.values[key] = setting{value: text(v), layer: layer}
	}
}

// text renders a value the way fcx config get prints it. A value the YAML
// left empty is empty, not the word null.
func text(v any) string {
	if v == nil {
		return ""
	}
	if str, ok := v.(string); ok {
		return str
	}
	out, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(out)
}

// flatten turns nested objects into dotted keys. Arrays stay whole values.
func flatten(prefix string, v any, out map[string]any) {
	obj, ok := v.(map[string]any)
	if !ok {
		if prefix != "" {
			out[prefix] = v
		}
		return
	}
	for k, e := range obj {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		flatten(key, e, out)
	}
}

// secretKey matches a key segment that names a secret. password_env is the
// name of an environment variable, not a password, so it is allowed.
var secretKey = regexp.MustCompile(`(?i)(api_?key|token|secret|passw(or)?d|credential|private_key|access_key)`)

// checkKey refuses a key that names a secret, then one the manifest schema
// does not define as a value.
func checkKey(key string) error {
	for _, seg := range strings.Split(key, ".") {
		if secretKey.MatchString(seg) && !strings.HasSuffix(seg, "_env") {
			return fmt.Errorf("%s looks like a secret; secrets are never stored in config, set them in the environment instead", key)
		}
	}
	leaves, err := schemaLeaves()
	if err != nil {
		return err
	}
	if !slices.Contains(leaves, key) {
		return fmt.Errorf("unknown setting %s", key)
	}
	return nil
}

// Set writes key = value to the user config file at path, keeping its other
// keys. It refuses a secret by key name or by shape, and a value the manifest
// schema refuses; on refusal the file is left as it was.
func Set(ctx context.Context, path, key, value string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	if err := checkKey(key); err != nil {
		return err
	}
	if redact.Redact(value, nil) != value {
		return fmt.Errorf("the value for %s looks like a secret; secrets are never stored in config, set them in the environment instead", key)
	}
	var parsed any
	if err := yaml.Unmarshal([]byte(value), &parsed); err != nil || parsed == nil {
		parsed = value
	}
	if err := checkValue(key, parsed); err != nil {
		return err
	}

	doc := map[string]any{}
	existing, err := os.ReadFile(path) //nolint:gosec // the user's own config file, from --config
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("read %s: %w", path, err)
	default:
		var v any
		if err := yaml.Unmarshal(existing, &v); err != nil {
			return fmt.Errorf("read %s: YAML: %w", path, err)
		}
		if v != nil {
			j, err := jsonable(v, "")
			if err != nil {
				return fmt.Errorf("read %s: %w", path, err)
			}
			obj, ok := j.(map[string]any)
			if !ok {
				return fmt.Errorf("read %s: not a mapping", path)
			}
			doc = obj
		}
	}
	setPath(doc, strings.Split(key, "."), parsed)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	return writeFile(path, out)
}

func setPath(doc map[string]any, keys []string, v any) {
	for _, k := range keys[:len(keys)-1] {
		next, ok := doc[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			doc[k] = next
		}
		doc = next
	}
	doc[keys[len(keys)-1]] = v
}

// writeFile replaces path atomically, readable by its owner only.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.yml")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// checkValue validates one value by placing it in a minimal valid manifest
// and keeping only the schema problems at that key.
func checkValue(key string, v any) error {
	doc := map[string]any{
		"version": 1,
		"app":     map[string]any{"start": "docker compose up", "health": "http://app/h", "base_url": "http://app"},
	}
	setPath(doc, strings.Split(key, "."), v)
	raw, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("encode %s: %w", key, err)
	}
	val, err := contract.NewValidator()
	if err != nil {
		return fmt.Errorf("load the manifest schema: %w", err)
	}
	err = val.Validate(contract.KindManifest, raw)
	if err == nil {
		return nil
	}
	at := "/" + strings.ReplaceAll(key, ".", "/")
	var mine []string
	for _, p := range contract.Problems(err) {
		// A problem with no location cannot be blamed on another key, so it
		// refuses the value rather than letting it through.
		if strings.HasPrefix(p, "at "+at+":") || strings.HasPrefix(p, "at "+at+"/") || !strings.HasPrefix(p, "at /") {
			mine = append(mine, p)
		}
	}
	if len(mine) > 0 {
		return fmt.Errorf("invalid value for %s: %s", key, strings.Join(mine, "; "))
	}
	return nil
}

// manifestSchema decodes the embedded manifest schema.
func manifestSchema() (map[string]any, error) {
	raw, err := schemas.FS.ReadFile("manifest.schema.json")
	if err != nil {
		return nil, fmt.Errorf("read the manifest schema: %w", err)
	}
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("decode the manifest schema: %w", err)
	}
	return s, nil
}

// schemaDefaults returns the schema's default for every value that has one.
func schemaDefaults() (map[string]any, error) {
	s, err := manifestSchema()
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	walkSchema("", s, func(key string, node map[string]any) {
		if d, ok := node["default"]; ok {
			flatten(key, d, out)
		}
	})
	return out, nil
}

// schemaLeaves returns every key the schema defines as a value rather than
// an object of further settings.
func schemaLeaves() ([]string, error) {
	s, err := manifestSchema()
	if err != nil {
		return nil, err
	}
	var out []string
	walkSchema("", s, func(key string, node map[string]any) {
		if _, nested := node["properties"]; !nested {
			out = append(out, key)
		}
	})
	return out, nil
}

// walkSchema visits each named property under node's properties.
func walkSchema(prefix string, node map[string]any, visit func(string, map[string]any)) {
	props, _ := node["properties"].(map[string]any)
	for name, p := range props {
		child, ok := p.(map[string]any)
		if !ok {
			continue
		}
		key := name
		if prefix != "" {
			key = prefix + "." + name
		}
		visit(key, child)
		walkSchema(key, child, visit)
	}
}
