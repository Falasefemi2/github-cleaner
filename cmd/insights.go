package cmd

import (
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/Falasefemi2/github-cleaner/internal/cleanup"
	"github.com/Falasefemi2/github-cleaner/internal/github"
)

func newInsightsCmd() *cobra.Command {
	var staleDays int

	cmd := &cobra.Command{
		Use:   "insights",
		Short: "Suggest repositories worth reviewing (never deletes anything)",
		Long: `Show repositories that may be worth reviewing: stale, archived, forked,
empty, or with similar names.

These are suggestions only. This command never deletes a repository.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if staleDays <= 0 {
				return fmt.Errorf("--stale-days must be greater than zero")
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

			insights := cleanup.BuildInsights(
				repos,
				time.Now(),
				time.Duration(staleDays)*24*time.Hour,
			)
			w := cmd.OutOrStdout()

			fmt.Fprintf(
				w,
				"Cleanup insights for %s (%d repositories)\n\n",
				rt.cfg.Owner,
				len(repos),
			)
			printRepoSection(w, fmt.Sprintf("Not updated in %d+ days", staleDays), insights.Stale)
			printRepoSection(w, "Archived", insights.Archived)
			printRepoSection(w, "Forks", insights.Forks)
			printRepoSection(w, "Empty (size 0 KB; heuristic)", insights.Empty)
			printSimilarSection(w, insights.Similar)
			fmt.Fprintln(w, "\nThese are suggestions only. Nothing was deleted.")
			return nil
		},
	}

	cmd.Flags().
		IntVar(&staleDays, "stale-days", 365, "age in days before a repository is considered stale")
	return cmd
}

func printRepoSection(w io.Writer, title string, repos []github.Repository) {
	fmt.Fprintf(w, "%s — %d\n", title, len(repos))
	if len(repos) == 0 {
		fmt.Fprintln(w, "  none")
		fmt.Fprintln(w)
		return
	}
	for _, repo := range repos {
		fmt.Fprintf(
			w,
			"  %-45s %-10s %s\n",
			truncate(repo.Name, 45),
			formatDate(repo.LastActivity()),
			repo.HTMLURL,
		)
	}
	fmt.Fprintln(w)
}

func printSimilarSection(w io.Writer, groups []cleanup.NameGroup) {
	fmt.Fprintf(w, "Similar names — %d group(s)\n", len(groups))
	if len(groups) == 0 {
		fmt.Fprintln(w, "  none")
		return
	}
	for _, group := range groups {
		fmt.Fprintf(w, "  %s:\n", group.Key)
		for _, repo := range group.Repositories {
			fmt.Fprintf(w, "    - %s\n", repo.Name)
		}
	}
}
