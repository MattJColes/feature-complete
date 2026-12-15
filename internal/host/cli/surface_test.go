package cli

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"
)

// surface is the part of docs/cli-surface.yml this test reads.
type surface struct {
	GlobalFlags []surfaceFlag `yaml:"global_flags"`
	Commands    []struct {
		Name  string        `yaml:"name"`
		Flags []surfaceFlag `yaml:"flags"`
	} `yaml:"commands"`
}

type surfaceFlag struct {
	Name string `yaml:"name"`
}

// The CLI reference is generated from docs/cli-surface.yml until every MVP
// command is in the Cobra tree. Until then the built commands must have the
// flags the reference documents: no more and no fewer.
func TestBuiltCommandsMatchTheDocumentedSurface(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "cli-surface.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc surface
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	names := func(fs []surfaceFlag) []string {
		out := []string{}
		for _, f := range fs {
			out = append(out, f.Name)
		}
		slices.Sort(out)
		return out
	}
	flags := func(set *pflag.FlagSet) []string {
		out := []string{}
		set.VisitAll(func(f *pflag.Flag) { out = append(out, "--"+f.Name) })
		slices.Sort(out)
		return out
	}

	root := newRoot(io.Discard, io.Discard)
	if got, want := flags(root.PersistentFlags()), names(doc.GlobalFlags); !slices.Equal(got, want) {
		t.Errorf("global flags %v, the reference documents %v", got, want)
	}
	built := 0
	for _, c := range doc.Commands {
		cmd, _, err := root.Find(strings.Fields(strings.TrimPrefix(c.Name, "fc ")))
		if err != nil || cmd.CommandPath() != c.Name {
			continue // not built yet
		}
		built++
		if got, want := flags(cmd.LocalFlags()), names(c.Flags); !slices.Equal(got, want) {
			t.Errorf("%s flags %v, the reference documents %v", c.Name, got, want)
		}
	}
	if built < 5 {
		t.Errorf("checked %d built commands, want at least verify, init, doctor and map init and lint", built)
	}
}
