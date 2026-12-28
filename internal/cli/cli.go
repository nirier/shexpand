package cli

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"shexpand/internal/analyzer"
	"shexpand/internal/output"
	"shexpand/internal/parser"
	"shexpand/internal/tui"
	"shexpand/pkg/model"
)

type config struct {
	opts    analyzer.Options
	print   output.Options
	timeout time.Duration
}

func (cfg config) run(c *cobra.Command, args []string) error {
	if !slices.Contains([]string{"terminal", "plain", "json", "diff", "bash"}, cfg.print.Format) {
		return fmt.Errorf("unknown format %q", cfg.print.Format)
	}
	if cfg.opts.Level < 0 || cfg.opts.Level > 5 {
		return fmt.Errorf("level must be 0..5")
	}
	if len(args) > 128 {
		return fmt.Errorf("too many entry files")
	}
	if c.Name() == "tui" && slices.Contains(args, "-") {
		return fmt.Errorf("tui needs a file path to refresh")
	}
	if cfg.timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	cfg.opts.Flags = map[string]bool{}
	for name := range analyzer.Levels {
		if c.Flags().Changed(name) {
			cfg.opts.Flags[name], _ = c.Flags().GetBool(name)
		}
	}
	if c.Name() == "scan" {
		return cfg.scan(c, args[0])
	}
	analyze := func(ctx context.Context, opts analyzer.Options, paths []string) (*model.Report, error) {
		ctx, cancel := context.WithTimeout(ctx, cfg.timeout)
		defer cancel()
		var files []*parser.File
		size := 0
		for _, path := range paths {
			f, err := parser.LoadRoot(ctx, path, opts.Root, c.InOrStdin())
			if err != nil {
				return nil, err
			}
			size += len(f.Text)
			if size > 8<<20 {
				return nil, fmt.Errorf("entry file budget exceeded")
			}
			files = append(files, f)
		}
		return analyzer.Analyze(ctx, opts, files...)
	}
	if c.Name() == "tui" && len(args) == 1 {
		dir := args[0]
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if cfg.opts.Root == "" {
				if cfg.opts.Flags["expand-glob"] {
					return fmt.Errorf("--expand-glob requires --root")
				}
				cfg.opts.Root = dir
			}
			return tui.RunDirectory(c.Context(), cfg.opts, dir, cfg.timeout, func(ctx context.Context, opts analyzer.Options, path string) (*model.Report, error) {
				return analyze(ctx, opts, []string{path})
			})
		}
	}
	load := func(ctx context.Context, opts analyzer.Options) (*model.Report, error) {
		return analyze(ctx, opts, args)
	}
	r, err := load(c.Context(), cfg.opts)
	if err != nil {
		return err
	}
	if c.Name() == "tui" {
		return tui.Run(c.Context(), r, cfg.opts, load)
	}
	return output.Write(c.Context(), output.Terminal(c.OutOrStdout()), output.Terminal(c.ErrOrStderr()), r, c.Name(), cfg.print)
}
func New() *cobra.Command {
	var cfg config
	opts := &cfg.opts
	run := func(c *cobra.Command, args []string) error { return cfg.run(c, args) }
	root := &cobra.Command{Use: "shexpand FILE...", Short: "Statically expand Bash without executing commands", Version: "0.4.0", Args: cobra.MinimumNArgs(1), RunE: run, SilenceUsage: true}
	f := root.PersistentFlags()
	f.IntVar(&opts.Level, "level", 4, "Expansion level (0..5)")
	f.StringVar(&opts.Root, "root", "", "Constrain entry files, sources and globs to DIR")
	f.BoolVar(&opts.AllowSourceOutsideRoot, "allow-source-outside-root", false, "Allow source and . to read files from any directory (trusted scripts only)")
	f.StringArrayVar(&opts.SourceMaps, "source-map", nil, "Remap source path prefix FROM=TO (repeatable)")
	f.StringArrayVar(&opts.SourceDirs, "source-dir", nil, "Search DIR for missing sources (repeatable)")
	_ = root.MarkPersistentFlagDirname("source-dir")
	f.StringArrayVar(&opts.SourceGroups, "source-group", nil, "Load saved source group NAME (repeatable)")
	_ = root.RegisterFlagCompletionFunc("source-group", completeGroup)
	root.AddCommand(groupCommand(opts), scanCommand(run))
	f.StringVar(&cfg.print.Format, "format", "terminal", "terminal, plain, json, diff or bash")
	f.DurationVar(&cfg.timeout, "timeout", 5*time.Second, "Analysis time budget")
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
	sub := func(name, help string) *cobra.Command {
		cmd := &cobra.Command{Use: name + " FILE...", Short: help, Args: root.Args, RunE: run}
		root.AddCommand(cmd)
		return cmd
	}
	sub("expand", "Expand Bash files or - for stdin").Aliases = []string{"analyze"}
	vars := sub("vars", "Inspect variable origins and references")
	vars.Flags().BoolVar(&cfg.print.History, "history", false, "List assignment history")
	vars.Flags().BoolVar(&cfg.print.Dependencies, "dependencies", false, "Show direct dependencies")
	sub("sources", "Show the source dependency tree")
	browser := sub("tui", "Browse files or pick a script from a directory")
	browser.Use = "tui FILE... | DIR"
	browser.Example = "  shexpand tui build.sh\n  shexpand tui --no-host-env ."
	browser.Long = "Browse files or scan a single directory. In the file list use / to filter, Enter to analyze, and r to rescan. Press f in the report to return to the list."
	return root
}
