package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Falasefemi2/github-cleaner/internal/cleanup"
)

func newListCmd() *cobra.Command {
	var filter cleanup.Filter
	var sortBy string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all repositories owned by the configured account",
		Long: `List every repository owned by the configured GitHub account.

Examples:
  github-cleaner list
  github-cleaner list --visibility private
  github-cleaner list --archived
  github-cleaner list --fork=no --sort updated`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := filter.Validate(); err != nil {
				return err
			}
			if err := cleanup.SortRepositories(nil, sortBy); err != nil {
				return err
			}

			ctx := cmd.Context()
			rt, err := loadRuntime(ctx)
			if err != nil {
				return err
			}
			repos, err := rt.svc.Repositories(ctx)
			if err != nil {
				return err
			}

			filtered, err := cleanup.FilterRepositories(repos, filter)
			if err != nil {
				return err
			}
			if err := cleanup.SortRepositories(filtered, sortBy); err != nil {
				return err
			}

			printRepositoryTable(cmd.OutOrStdout(), filtered, len(repos))
			return nil
		},
	}

	addFilterFlags(cmd, &filter)
	cmd.Flags().StringVar(&sortBy, "sort", "name", "sort by: name, updated, created")
	return cmd
}

func newSearchCmd() *cobra.Command {
	var filter cleanup.Filter
	var sortBy string

	cmd := &cobra.Command{
		Use:   "search <term>",
		Short: "Search repositories by name or description",
		Long: `Search repository names and descriptions (case-insensitive substring).

Use --name-only to ignore descriptions. Matching here is intentionally partial;
deletion always uses exact repository names.

Examples:
  github-cleaner search frontend
  github-cleaner search ecommerce --visibility public
  github-cleaner search api --name-only --fork=no`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			filter.Query = strings.Join(args, " ")
			if err := filter.Validate(); err != nil {
				return err
			}
			if err := cleanup.SortRepositories(nil, sortBy); err != nil {
				return err
			}

			ctx := cmd.Context()
			rt, err := loadRuntime(ctx)
			if err != nil {
				return err
			}
			repos, err := rt.svc.Repositories(ctx)
			if err != nil {
				return err
			}

			filtered, err := cleanup.FilterRepositories(repos, filter)
			if err != nil {
				return err
			}
			if err := cleanup.SortRepositories(filtered, sortBy); err != nil {
				return err
			}

			fmt.Fprintf(
				cmd.OutOrStdout(),
				"Search %q: %d match(es) out of %d repositories\n\n",
				filter.Query,
				len(filtered),
				len(repos),
			)
			printRepositoryTable(cmd.OutOrStdout(), filtered, len(repos))
			return nil
		},
	}

	addFilterFlags(cmd, &filter)
	cmd.Flags().
		BoolVar(&filter.NameOnly, "name-only", false, "match only repository names, not descriptions")
	cmd.Flags().StringVar(&sortBy, "sort", "name", "sort by: name, updated, created")
	return cmd
}
