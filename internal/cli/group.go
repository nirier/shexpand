package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"shexpand/internal/analyzer"
	"shexpand/internal/sourcegroup"
)

func completeGroup(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	names, err := sourcegroup.List()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	var matches []string
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			matches = append(matches, name)
		}
	}
	return matches, cobra.ShellCompDirectiveNoFileComp
}

func groupCommand(opts *analyzer.Options) *cobra.Command {
	group := &cobra.Command{Use: "group", Short: "Manage saved source maps and search directories"}
	var force bool
	save := &cobra.Command{
		Use: "save NAME", Short: "Save --source-map, --source-dir and selected groups", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			rules, err := opts.SourceRules(c.Context())
			if err != nil {
				return err
			}
			err = sourcegroup.Save(args[0], rules, force)
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("source group %q already exists, use --force to replace it", args[0])
			}
			return err
		},
	}
	save.Flags().BoolVar(&force, "force", false, "Replace an existing group")
	group.AddCommand(save, &cobra.Command{
		Use: "list", Short: "List saved groups", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			names, err := sourcegroup.List()
			if err != nil {
				return err
			}
			for _, name := range names {
				fmt.Fprintln(c.OutOrStdout(), name)
			}
			return nil
		},
	}, &cobra.Command{
		Use: "show NAME", Short: "Show a group's paths as JSON", Args: cobra.ExactArgs(1), ValidArgsFunction: completeGroup,
		RunE: func(c *cobra.Command, args []string) error {
			rules, err := sourcegroup.Resolve(c.Context(), args, sourcegroup.Rules{})
			if err != nil {
				return err
			}
			enc := json.NewEncoder(c.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(rules)
		},
	}, &cobra.Command{
		Use: "delete NAME", Short: "Delete a saved source group", Args: cobra.ExactArgs(1), ValidArgsFunction: completeGroup,
		RunE: func(_ *cobra.Command, args []string) error {
			return sourcegroup.Delete(args[0])
		},
	})
	return group
}
