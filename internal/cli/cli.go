package cli

import (
	"context"
	"fmt"
	"github.com/spf13/cobra"
	"maps"
	"shexpand/internal/analyzer"
	"shexpand/internal/parser"
	"slices"
	"time"
)

func New() *cobra.Command {
	var opts analyzer.Options
	var timeout time.Duration
	run := func(c *cobra.Command, args []string) error {
		ctx, cancel := context.WithTimeout(c.Context(), timeout)
		defer cancel()
		opts.Flags = map[string]bool{}
		for name := range analyzer.Levels {
			if c.Flags().Changed(name) {
				opts.Flags[name], _ = c.Flags().GetBool(name)
			}
		}
		var files []*parser.File
		for _, path := range args {
			f, err := parser.Load(ctx, path, c.InOrStdin())
			if err != nil {
				return err
			}
			files = append(files, f)
		}
		r, err := analyzer.Analyze(ctx, opts, files...)
		if err != nil {
			return err
		}
		for _, f := range r.Files {
			if f.Entry {
				if _, err = fmt.Fprint(c.OutOrStdout(), f.Expanded); err != nil {
					return err
				}
			}
		}
		return nil
	}
	root := &cobra.Command{Use: "shexpand FILE...", Short: "Statically expand Bash without executing commands", Version: "0.1.0", Args: cobra.MinimumNArgs(1), RunE: run, SilenceUsage: true}
	f := root.PersistentFlags()
	f.IntVar(&opts.Level, "level", 3, "Expansion level (0..5)")
	f.StringVar(&opts.Root, "root", "", "Constrain source and glob access")
	f.DurationVar(&timeout, "timeout", 5*time.Second, "Analysis time budget")
	f.StringArrayVar(&opts.Inputs.Values, "env", nil, "Supply NAME=value (repeatable)")
	f.StringArrayVar(&opts.Inputs.Files, "env-file", nil, "Import literal NAME=value pairs")
	f.BoolVar(&opts.Inputs.NoHost, "no-host-env", false, "Ignore host environment")
	f.StringVar(&opts.Inputs.Prefix, "env-prefix", "", "Only import host names starting with this prefix")
	for _, name := range slices.Sorted(maps.Keys(analyzer.Levels)) {
		help := fmt.Sprintf("Override level default (on at level %d+)", analyzer.Levels[name])
		if name == "expand-glob" {
			help = "Expand globs inside explicit --root"
		}
		f.Bool(name, false, help)
	}
	root.AddCommand(&cobra.Command{Use: "expand FILE...", Aliases: []string{"analyze"}, Short: "Expand Bash files or - for stdin", Args: root.Args, RunE: run})
	return root
}
