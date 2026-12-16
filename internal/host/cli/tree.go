package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Flag annotations that tune how docs/reference/cli.md shows a flag. pflag
// knows only Go types; a reader wants to know a string is a path or a ref,
// and a default that depends on the machine reads better as the usual one.
const (
	docType    = "fc_doc_type"
	docDefault = "fc_doc_default"
)

// annotate sets a flag's documented type and, when def is not "", its
// documented default. It panics on a flag the set lacks: that is a typo in
// this package, found by every test that builds the tree.
func annotate(fs *pflag.FlagSet, name, typ, def string) {
	must := func(err error) {
		if err != nil {
			panic(fmt.Sprintf("annotate --%s: %v", name, err))
		}
	}
	must(fs.SetAnnotation(name, docType, []string{typ}))
	if def != "" {
		must(fs.SetAnnotation(name, docDefault, []string{def}))
	}
}

// hide keeps flags for features that are not built yet out of --help and
// the reference. They still parse, so using one says why it cannot run.
func hide(fs *pflag.FlagSet, names ...string) {
	for _, name := range names {
		if err := fs.MarkHidden(name); err != nil {
			panic(fmt.Sprintf("hide --%s: %v", name, err))
		}
	}
}

// treeDoc is docs/cli-tree.json: every command a user can run, read from
// the Cobra tree so the reference cannot drift from the binary.
type treeDoc struct {
	GlobalFlags []treeFlag    `json:"global_flags"`
	Commands    []treeCommand `json:"commands"`
}

type treeCommand struct {
	Name        string     `json:"name"`
	Summary     string     `json:"summary"`
	Usage       string     `json:"usage"`
	Description string     `json:"description"`
	Flags       []treeFlag `json:"flags"`
}

type treeFlag struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Default     string `json:"default"`
	Description string `json:"description"`
}

// cliTree dumps root's runnable, visible commands in name order, with their
// own flags, and root's persistent flags as the global ones.
func cliTree(root *cobra.Command) ([]byte, error) {
	doc := treeDoc{GlobalFlags: flagsOf(root.PersistentFlags()), Commands: []treeCommand{}}
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			// Hidden commands and help are not available.
			if !sub.IsAvailableCommand() && !sub.HasAvailableSubCommands() {
				continue
			}
			if sub.Runnable() {
				doc.Commands = append(doc.Commands, treeCommand{
					Name:        sub.CommandPath(),
					Summary:     sub.Short,
					Usage:       sub.UseLine(),
					Description: sub.Long,
					Flags:       flagsOf(sub.NonInheritedFlags()),
				})
			}
			walk(sub)
		}
	}
	// Cobra sorts each command's children, so the walk is in name order.
	walk(root)
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the command tree: %w", err)
	}
	return append(raw, '\n'), nil
}

// flagsOf lists a set's flags in name order, without --help, which every
// command has once Cobra runs.
func flagsOf(fs *pflag.FlagSet) []treeFlag {
	out := []treeFlag{}
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Name == "help" || f.Hidden {
			return
		}
		tf := treeFlag{Name: "--" + f.Name, Type: f.Value.Type(), Default: f.DefValue, Description: f.Usage}
		if v := f.Annotations[docType]; len(v) == 1 {
			tf.Type = v[0]
		}
		if v := f.Annotations[docDefault]; len(v) == 1 {
			tf.Default = v[0]
		}
		out = append(out, tf)
	})
	return out
}
