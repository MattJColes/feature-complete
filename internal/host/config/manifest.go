package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// ManifestFile is the manifest's path at the repo root.
const ManifestFile = ".feature-complete.yml"

// Where a manifest was read from.
const (
	SourceBase = "base"
	SourceHead = "head"
)

var (
	// ErrNoManifest means the base branch has no manifest. The run is
	// not_runnable with reason no_manifest.
	ErrNoManifest = errors.New("no " + ManifestFile + " on the base branch")
	// ErrHeadManifestInCI refuses --use-head-manifest in CI: a pull request
	// must not choose its own boot commands.
	ErrHeadManifestInCI = errors.New("--use-head-manifest is local only; CI always reads the manifest from the base branch")
)

// InvalidError is a manifest that is not valid YAML or fails the schema. The
// run is not_runnable with reason manifest_invalid, listing each problem.
type InvalidError struct {
	Problems []string
}

func (e *InvalidError) Error() string {
	return ManifestFile + " is invalid:\n  " + strings.Join(e.Problems, "\n  ")
}

// RunReason maps a LoadManifest error to the run result's reason, or "" for
// an error that is a failure of the tool rather than of the change.
func RunReason(err error) string {
	var invalid *InvalidError
	switch {
	case errors.Is(err, ErrNoManifest):
		return "no_manifest"
	case errors.As(err, &invalid):
		return "manifest_invalid"
	}
	return ""
}

// LoadOptions changes where LoadManifest reads from.
type LoadOptions struct {
	// UseHead reads the working tree's manifest instead of the base's. It is
	// refused when CI is set.
	UseHead bool
	// CI is set in every CI entrypoint (CI=true in the environment).
	CI bool
}

// Loaded is a manifest, where it came from and whether the change edits it.
type Loaded struct {
	Manifest *contract.Manifest
	Source   string
	// ConfigChanged is true when the working tree's manifest differs from
	// the base's. The report warns config_changed.
	ConfigChanged bool
}

// LoadManifest reads the manifest from the base commit with git show, so a
// change cannot alter how it is booted. The working tree is the head.
func LoadManifest(ctx context.Context, repoDir, baseSHA string, opts LoadOptions) (*Loaded, error) {
	if opts.UseHead && opts.CI {
		return nil, ErrHeadManifestInCI
	}
	base, err := manifestAt(ctx, repoDir, baseSHA)
	if err != nil {
		return nil, err
	}
	head, err := os.ReadFile(filepath.Join(repoDir, ManifestFile)) //nolint:gosec // the repo the caller chose; only read, never run
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read the head %s: %w", ManifestFile, err)
	}
	changed := !bytes.Equal(base, head)

	data, source := base, SourceBase
	if opts.UseHead {
		if head == nil {
			return nil, fmt.Errorf("--use-head-manifest: %w", os.ErrNotExist)
		}
		data, source = head, SourceHead
	} else if base == nil {
		return nil, ErrNoManifest
	}
	m, err := ParseManifest(data)
	if err != nil {
		return nil, err
	}
	return &Loaded{Manifest: m, Source: source, ConfigChanged: changed}, nil
}

// manifestAt returns the manifest at baseSHA, or nil when it has none.
func manifestAt(ctx context.Context, repoDir, baseSHA string) ([]byte, error) {
	listed, err := git(ctx, repoDir, "ls-tree", "--name-only", baseSHA, "--", ManifestFile)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(listed)) == "" {
		return nil, nil
	}
	return git(ctx, repoDir, "show", baseSHA+":"+ManifestFile)
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...) //nolint:gosec // fixed binary; args are git plumbing built here, no shell
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// ParseManifest reads manifest YAML and checks it against the schema.
func ParseManifest(data []byte) (*contract.Manifest, error) {
	doc, err := yamlToJSON(data)
	if err != nil {
		return nil, &InvalidError{Problems: []string{err.Error()}}
	}
	v, err := contract.NewValidator()
	if err != nil {
		return nil, fmt.Errorf("load the manifest schema: %w", err)
	}
	if err := v.Validate(contract.KindManifest, doc); err != nil {
		return nil, &InvalidError{Problems: contract.Problems(err)}
	}
	var m contract.Manifest
	if err := json.Unmarshal(doc, &m); err != nil {
		return nil, &InvalidError{Problems: []string{err.Error()}}
	}
	return &m, nil
}

// yamlToJSON converts YAML to JSON, refusing mapping keys that are not
// strings.
func yamlToJSON(data []byte) ([]byte, error) {
	var v any
	if err := yaml.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("YAML: %w", err)
	}
	v, err := jsonable(v, "")
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("YAML: %w", err)
	}
	return out, nil
}

func jsonable(v any, at string) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			c, err := jsonable(e, at+"/"+k)
			if err != nil {
				return nil, err
			}
			t[k] = c
		}
		return t, nil
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			ks, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("YAML: at %q: key %v is not a string", at, k)
			}
			c, err := jsonable(e, at+"/"+ks)
			if err != nil {
				return nil, err
			}
			out[ks] = c
		}
		return out, nil
	case []any:
		for i, e := range t {
			c, err := jsonable(e, fmt.Sprintf("%s/%d", at, i))
			if err != nil {
				return nil, err
			}
			t[i] = c
		}
		return t, nil
	}
	return v, nil
}
