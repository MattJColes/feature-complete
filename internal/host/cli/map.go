package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/core/featuremap"
)

// newMapCmd builds the map group. The crawl behind map init runs on the
// fc-runner side as "fc-runner map init".
//
// TODO(task-20): add "fc map init" here once the host can build a run
// request (manifest from the base, workspace) and launch fc-runner, as
// fc verify will. Until then the crawl is reached through fc-runner.
func newMapCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Work with the Feature Map",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "lint [path]",
		Short: "Check a Feature Map against the feature entry contract",
		Long: "lint prints one feature_map_invalid warning per break of the feature entry contract, as a run " +
			"would, and exits 1 when there is any. path defaults to " + contract.DefaultFeatureMap + ".",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := contract.DefaultFeatureMap
			if len(args) == 1 {
				path = args[0]
			}
			raw, err := os.ReadFile(path)
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("no Feature Map at %s; draft one with fc map init", path)
			}
			if err != nil {
				return fmt.Errorf("read the Feature Map: %w", err)
			}
			problems := featuremap.Lint(string(raw))
			out := cmd.OutOrStdout()
			for _, p := range problems {
				w := p.Warning()
				if _, err := fmt.Fprintf(out, "warning %s: %s\n", w.Code, w.Message); err != nil {
					return fmt.Errorf("write: %w", err)
				}
			}
			if len(problems) == 0 {
				_, err = fmt.Fprintf(out, "%s: no problems.\n", path)
			} else {
				noun := "problems"
				if len(problems) == 1 {
					noun = "problem"
				}
				_, err = fmt.Fprintf(out, "%s: %d %s.\n", path, len(problems), noun)
			}
			if err != nil {
				return fmt.Errorf("write: %w", err)
			}
			if len(problems) > 0 {
				return &exitError{code: 1}
			}
			return nil
		},
	})
	return cmd
}
