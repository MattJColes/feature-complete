package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// treeFile is the committed dump of the Cobra tree that
// docs/generate_reference.py renders into docs/reference/cli.md.
func treeFile() string { return filepath.Join("..", "..", "..", "docs", "cli-tree.json") }

// TestCLITreeIsCurrent keeps docs/cli-tree.json in step with the commands.
// FC_UPDATE_GOLDEN=1 rewrites it; then run docs/generate_reference.py.
func TestCLITreeIsCurrent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/nowhere") // the dump must not see this machine
	got, err := cliTree(newRoot(io.Discard, io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("FC_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(treeFile(), got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(treeFile())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("docs/cli-tree.json is stale: run FC_UPDATE_GOLDEN=1 go test ./internal/host/cli -run TestCLITreeIsCurrent, " +
			"then uv run python docs/generate_reference.py")
	}
	if bytes.Contains(got, []byte("/nowhere")) {
		t.Error("a default from this machine reached the dump")
	}
}

func TestCLITreeShowsWhatAUserCanRun(t *testing.T) {
	root := newRoot(io.Discard, io.Discard)
	// Cobra adds --help and the help command when it runs; add them now so
	// the dump is seen to leave them out.
	root.InitDefaultHelpCmd()
	for _, c := range root.Commands() {
		c.InitDefaultHelpFlag()
	}
	raw, err := cliTree(root)
	if err != nil {
		t.Fatal(err)
	}
	var doc treeDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, c := range doc.Commands {
		names = append(names, c.Name)
	}
	for _, want := range []string{"fcx drive", "fcx verify", "fcx report", "fcx criteria", "fcx config set", "fcx map lint", "fcx version"} {
		if !slices.Contains(names, want) {
			t.Errorf("the tree lacks %s: %v", want, names)
		}
	}
	for _, gone := range []string{"fcx", "fcx config", "fcx map", "fcx help", "fcx completion"} {
		if slices.Contains(names, gone) {
			t.Errorf("the tree lists %s, which a user cannot run or should not see", gone)
		}
	}
	if !slices.IsSortedFunc(doc.Commands, func(a, b treeCommand) int { return strings.Compare(a.Name, b.Name) }) {
		t.Errorf("commands are not in name order: %v", names)
	}

	globals := map[string]treeFlag{}
	for _, f := range doc.GlobalFlags {
		globals[f.Name] = f
	}
	if c := globals["--config"]; c.Default != "~/.config/feature-complete/config.yml" || c.Type != "path" {
		t.Errorf("--config is %+v, want the documented path default", c)
	}
	if q := globals["--quiet"]; q.Type != "bool" || q.Default != "false" || q.Description == "" {
		t.Errorf("--quiet is %+v", q)
	}

	verify := doc.Commands[slices.Index(names, "fcx verify")]
	if verify.Usage != "fcx verify [flags]" || verify.Summary == "" || verify.Description == "" {
		t.Errorf("fcx verify is %+v", verify)
	}
	flags := map[string]treeFlag{}
	for _, f := range verify.Flags {
		flags[f.Name] = f
	}
	if _, ok := flags["--help"]; ok {
		t.Error("the tree lists --help")
	}
	if _, ok := flags["--config"]; ok {
		t.Error("fcx verify repeats a global flag")
	}
	if b := flags["--base"]; b.Type != "ref" {
		t.Errorf("--base is %+v, want type ref", b)
	}
	if f := flags["--format"]; f.Default != "human" || f.Type != "string" {
		t.Errorf("--format is %+v", f)
	}
	// Flags for features that are not built yet stay hidden, from --help
	// and from the reference, until they are.
	for _, name := range []string{"--pr", "--post", "--leads"} {
		if _, ok := flags[name]; !ok {
			t.Errorf("missing %s", name)
		}
	}
	criteria := doc.Commands[slices.Index(names, "fcx criteria")]
	for cmd, unbuilt := range map[*treeCommand][]string{&criteria: {"--pr"}} {
		for _, f := range cmd.Flags {
			if slices.Contains(unbuilt, f.Name) {
				t.Errorf("%s lists %s, which is not built", cmd.Name, f.Name)
			}
		}
	}
}

// planned is the part of docs/cli-planned.yml this test reads.
type planned struct {
	Commands []struct {
		Name string `yaml:"name"`
	} `yaml:"commands"`
}

// A command moves from docs/cli-planned.yml to the tree when it is built;
// it must not be in both, or the reference documents it twice.
func TestPlannedCommandsAreNotBuilt(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "cli-planned.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc planned
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	root := newRoot(io.Discard, io.Discard)
	for _, c := range doc.Commands {
		path := strings.Fields(strings.TrimPrefix(c.Name, "fcx "))
		cmd, rest, err := root.Find(path)
		if err == nil && len(rest) == 0 && cmd != root && cmd.Runnable() && !cmd.Hidden {
			t.Errorf("%s is built; delete it from docs/cli-planned.yml and refresh docs/cli-tree.json", c.Name)
		}
	}
}
