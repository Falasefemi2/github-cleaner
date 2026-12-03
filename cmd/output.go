package cmd

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/Falasefemi2/github-cleaner/internal/cleanup"
	"github.com/Falasefemi2/github-cleaner/internal/github"
)

func addFilterFlags(cmd *cobra.Command, filter *cleanup.Filter) {
	cmd.Flags().
		StringVar(&filter.Visibility, "visibility", "all", "filter by visibility: all, public, private, internal")
	cmd.Flags().
		StringVar(&filter.Archived, "archived", "any", "filter archived status: any, yes, no")
	cmd.Flags().StringVar(&filter.Fork, "fork", "any", "filter fork status: any, yes, no")

	// Allow the shorthand `--archived` / `--fork` to mean "yes".
	cmd.Flags().Lookup("archived").NoOptDefVal = "yes"
	cmd.Flags().Lookup("fork").NoOptDefVal = "yes"
}

func printRepositoryTable(w io.Writer, repos []github.Repository, total int) {
	if len(repos) == 0 {
		fmt.Fprintln(w, "No repositories matched.")
		return
	}

	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tVISIBILITY\tARCHIVED\tFORK\tLAST ACTIVITY\tDESCRIPTION")
	for _, repo := range repos {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			repo.Name,
			repo.VisibilityLabel(),
			yesNo(repo.Archived),
			yesNo(repo.Fork),
			formatDate(repo.LastActivity()),
			truncate(oneLine(repo.Description), 70),
		)
	}
	if err := tw.Flush(); err != nil {
		return
	}
	fmt.Fprintf(w, "\n%d of %d repositories\n", len(repos), total)
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "-"
}

func formatDate(value time.Time) string {
	if value.IsZero() {
		return "unknown"
	}
	return value.Format("2006-01-02")
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func truncate(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}
