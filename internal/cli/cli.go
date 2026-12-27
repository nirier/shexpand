package cli

import (
	"fmt"
	"github.com/spf13/cobra"
	"shexpand/internal/parser"
)

func New() *cobra.Command {
	var level int
	run := func(c *cobra.Command, args []string) error {
		if level != 0 {
			return fmt.Errorf("only level 0 available")
		}
		for _, path := range args {
			f, err := parser.Load(c.Context(), path, c.InOrStdin())
			if err != nil {
				return err
			}
			if _, err = fmt.Fprint(c.OutOrStdout(), f.Text); err != nil {
				return err
			}
		}
		return nil
	}
	root := &cobra.Command{Use: "shexpand FILE...", Short: "Statically expand Bash without executing commands", Version: "0.1.0", Args: cobra.MinimumNArgs(1), RunE: run, SilenceUsage: true}
	root.PersistentFlags().IntVar(&level, "level", 0, "Expansion level")
	root.AddCommand(&cobra.Command{Use: "expand FILE...", Aliases: []string{"analyze"}, Short: "Expand Bash files or - for stdin", Args: root.Args, RunE: run})
	return root
}
