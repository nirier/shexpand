package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"shexpand/internal/analyzer"
	"shexpand/internal/output"
)

func scanCommand(run func(*cobra.Command, []string) error) *cobra.Command {
	return &cobra.Command{
		Use: "scan DIR", Short: "Recursively find shell scripts, source fragments and references",
		Long:    "Scan DIR without executing scripts. Show files and source references (terminal), paths only (plain), or a JSON inventory (json). DIR is the default source root.",
		Example: "  shexpand scan .\n  shexpand scan --format plain scripts\n  shexpand scan --no-host-env --format json .",
		Args:    cobra.ExactArgs(1), RunE: run,
		ValidArgsFunction: cobra.FixedCompletions(nil, cobra.ShellCompDirectiveFilterDirs),
	}
}

func (cfg config) scan(c *cobra.Command, dir string) error {
	format := cfg.print.Format
	if format != "terminal" && format != "plain" && format != "json" {
		return fmt.Errorf("scan supports --format terminal, plain or json")
	}
	ctx, cancel := context.WithTimeout(c.Context(), cfg.timeout)
	defer cancel()
	result, err := analyzer.Scan(ctx, cfg.opts, dir)
	if err != nil {
		return err
	}
	out := output.Terminal(c.OutOrStdout())
	if format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}
	diag := output.Terminal(c.ErrOrStderr())
	for _, warning := range result.Warnings {
		if _, err := fmt.Fprintln(diag, "Warning:", warning); err != nil {
			return err
		}
	}
	var b strings.Builder
	for _, f := range result.Files {
		if format == "plain" {
			fmt.Fprintln(&b, f.Path)
			continue
		}
		kind := f.Kind
		if f.Sourced {
			kind += ", sourced"
		}
		fmt.Fprintf(&b, "%s  [%s]\n", f.Path, kind)
	}
	if format == "terminal" {
		for _, ref := range result.Sources {
			fmt.Fprintf(&b, "%s -> %s  [%s]", output.Position(ref.Location), ref.Path, ref.Status)
			if ref.Reason != "" {
				fmt.Fprint(&b, " ", ref.Reason)
			}
			b.WriteByte('\n')
		}
	}
	_, err = fmt.Fprint(out, b.String())
	return err
}
