package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Falasefemi2/github-cleaner/internal/export"
)

func newExportCmd() *cobra.Command {
	var format string
	var output string

	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export repository information to CSV or JSON",
		Long: `Export every repository owned by the configured account.

Examples:
  github-cleaner export --format csv
  github-cleaner export --format json
  github-cleaner export --format csv --output repos.csv
  github-cleaner export --format json --output -`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format = strings.ToLower(strings.TrimSpace(format))
			if format != "csv" && format != "json" {
				return fmt.Errorf("unsupported export format %q: expected csv or json", format)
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

			if output == "" {
				output = "repositories." + format
			}
			if output == "-" {
				return export.Write(cmd.OutOrStdout(), format, repos)
			}

			file, err := os.Create(output)
			if err != nil {
				return fmt.Errorf("create export file: %w", err)
			}
			writeErr := export.Write(file, format, repos)
			closeErr := file.Close()
			if writeErr != nil {
				return fmt.Errorf("export repositories: %w", writeErr)
			}
			if closeErr != nil {
				return fmt.Errorf("close export file: %w", closeErr)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Exported %d repositories to %s\n", len(repos), output)
			return nil
		},
	}

	cmd.Flags().StringVar(&format, "format", "csv", "export format: csv or json")
	cmd.Flags().
		StringVarP(&output, "output", "o", "", "output file (default repositories.<format>; use - for stdout)")
	return cmd
}
