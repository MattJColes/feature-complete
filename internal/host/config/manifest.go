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
	// BaseFile reads trusted configuration if CI has only a shallow head checkout.
	BaseFile func(context.Context, string, string) ([]byte, error)
	// HeadRepo holds the head objects when CI uses two separate clones.
	HeadRepo string
	// UseHead reads the head's manifest instead of the base's. It is
	// refused when CI is set.
	UseHead bool
	// CI is set in every CI entrypoint (CI=true in the environment).
	CI bool
	// Head is the head commit, read with git show. Empty reads the working
	// tree instead, as fcx verify --working does.
	Head string
}

// Loaded is a manifest, where it came from and whether the change edits it.
type Loaded struct {
	Manifest *contract.Manifest
	Source   string
	// Changed lists, by path, the config files whose head copy differs from
	// the base's: the manifest, the Feature Map, or both.
	Changed []string
	// ConfigChanged is true when Changed is not empty. The report warns
	// config_changed.
	ConfigChanged bool
}

// LoadManifest reads the manifest from the base commit with git show, so a
// change cannot alter how it is booted, or from the head with UseHead. It
// compares the head's manifest and Feature Map with the base's, both read
// with git show unless opts.Head is empty.
func LoadManifest(ctx context.Context, repoDir, baseSHA string, opts LoadOptions) (*Loaded, error) {
	if opts.UseHead && opts.CI {
		return nil, ErrHeadManifestInCI
	}
	readBase := func(name string) ([]byte, error) {
		if opts.BaseFile != nil {
			return opts.BaseFile(ctx, baseSHA, name)
		}
		return fileAt(ctx, repoDir, baseSHA, name)
	}
	base, err := readBase(ManifestFile)
	if err != nil {
		return nil, err
	}
	headRepo := opts.HeadRepo
	if headRepo == "" {
		headRepo = repoDir
	}
	head, err := headFile(ctx, headRepo, opts.Head, ManifestFile)
	if err != nil {
		return nil, err
	}

	data, source := base, SourceBase
	if opts.UseHead {
		if head == nil {
			where := "the head commit"
			if opts.Head == "" {
				where = "the working tree"
			}
			return nil, fmt.Errorf("--use-head-manifest: no %s in %s: %w", ManifestFile, where, os.ErrNotExist)
		}
		data, source = head, SourceHead
	} else if base == nil {
		return nil, ErrNoManifest
	}
	m, err := ParseManifest(data)
	if err != nil {
		return nil, err
	}

	var changed []string
	if !bytes.Equal(base, head) {
		changed = append(changed, ManifestFile)
	}
	// The map is where the manifest in use puts it. When the manifests
	// differ the change is already flagged.
	mapPath := m.FeatureMapPath()
	if !filepath.IsLocal(filepath.FromSlash(mapPath)) {
		return nil, fmt.Errorf("feature_map %q leaves the repo", mapPath)
	}
	baseMap, err := readBase(mapPath)
	if err != nil {
		return nil, err
	}
	headMap, err := headFile(ctx, headRepo, opts.Head, mapPath)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(baseMap, headMap) {
		changed = append(changed, mapPath)
	}
	return &Loaded{Manifest: m, Source: source, Changed: changed, ConfigChanged: len(changed) > 0}, nil
}

// fileAt returns rel, a slash path, at commit, or nil when it has none.
func fileAt(ctx context.Context, repoDir, commit, rel string) ([]byte, error) {
	listed, err := git(ctx, repoDir, "ls-tree", "--name-only", commit, "--", rel)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(listed)) == "" {
		return nil, nil
	}
	return git(ctx, repoDir, "show", commit+":"+rel)
}

// headFile returns rel, a slash path, at the head commit, or in the
// working tree when head is empty; nil when there is none.
func headFile(ctx context.Context, repoDir, head, rel string) ([]byte, error) {
	if head != "" {
		return fileAt(ctx, repoDir, head, rel)
	}
	data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(rel))) //nolint:gosec // a local path in the repo the caller chose; only read, never run
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the head %s: %w", rel, err)
	}
	return data, nil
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
