package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/host/config"
)

// defaultConfigPath is ~/.config/feature-complete/config.yml, or under
// $XDG_CONFIG_HOME when it is set.
func defaultConfigPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return filepath.Join(".config", "feature-complete", "config.yml")
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "feature-complete", "config.yml")
}

func newConfigCmd(configPath *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read and write the user config file",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a value in the user config file",
		Long: "Set a value in the user config file. Refuses any key that holds an API key or " +
			"token, and exits 3. Secrets come from the environment or the credential chain only. " +
			"Also exits 3 for a setting the manifest does not have, or a value its schema does " +
			"not allow, and names the values it allows.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return config.Set(cmd.Context(), *configPath, args[0], args[1])
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "get <key>",
		Short: "Print the resolved value of a setting and where it came from",
		Long: "Print the resolved value of a setting and the layer that set it: default, user " +
			"file, or the manifest in the current directory.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			user, err := os.ReadFile(*configPath)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("read %s: %w", *configPath, err)
			}
			var m *contract.Manifest
			if data, err := os.ReadFile(config.ManifestFile); err == nil {
				if m, err = config.ParseManifest(data); err != nil {
					return err
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("read %s: %w", config.ManifestFile, err)
			}
			s, err := config.Resolve(user, m, nil)
			if err != nil {
				return err
			}
			value, layer, ok := s.Get(args[0])
			if !ok {
				return fmt.Errorf("%s is not set", args[0])
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t(%s)\n", value, layer); err != nil {
				return fmt.Errorf("write: %w", err)
			}
			return nil
		},
	})
	return cmd
}
