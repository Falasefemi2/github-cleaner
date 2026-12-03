package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Falasefemi2/github-cleaner/internal/app"
	"github.com/Falasefemi2/github-cleaner/internal/cleanup"
)

func newDeleteCmd() *cobra.Command {
	var (
		fileName    string
		execute     bool
		dryRun      bool
		assumeYes   bool
		concurrency int
	)

	cmd := &cobra.Command{
		Use:   "delete [repository...]",
		Short: "Delete repositories (dry-run by default)",
		Long: `Delete one or more repositories owned by the configured account.

Deletion is a DRY RUN unless --execute is supplied. Even with --execute, a
typed confirmation is required unless --yes is also supplied. Names are matched
exactly (case-insensitive); partial matches are never deleted.

Examples:
  github-cleaner delete old-project
  github-cleaner delete old-project --execute
  github-cleaner delete repo-one repo-two repo-three --execute
  github-cleaner delete --file repos-to-delete.txt --execute
  github-cleaner delete --file repos-to-delete.txt --execute --yes`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if execute && dryRun {
				return errors.New("--execute and --dry-run cannot be combined")
			}
			if assumeYes && !execute {
				return errors.New("--yes requires --execute; dry runs never prompt")
			}
			if len(args) == 0 && fileName == "" {
				return errors.New("no repository names supplied; pass names or use --file")
			}

			names := append([]string(nil), args...)
			if fileName != "" {
				file, err := os.Open(fileName)
				if err != nil {
					return fmt.Errorf("open repository list: %w", err)
				}
				fromFile, readErr := cleanup.ReadNames(file)
				closeErr := file.Close()
				if readErr != nil {
					return readErr
				}
				if closeErr != nil {
					return fmt.Errorf("close repository list: %w", closeErr)
				}
				names = append(names, fromFile...)
			}
			if len(names) == 0 {
				return errors.New("repository list is empty")
			}

			ctx := cmd.Context()
			rt, err := loadRuntime(ctx)
			if err != nil {
				return err
			}

			confirm := app.ConfirmFunc(func(context.Context, app.DeletePlan) (bool, error) {
				return true, nil
			})
			if !assumeYes {
				confirm = typedConfirmation(cmd.InOrStdin(), cmd.OutOrStdout())
			}

			runner := &app.DeleteRunner{
				Client:      rt.client,
				Owner:       rt.cfg.Owner,
				Out:         cmd.OutOrStdout(),
				DryRun:      !execute || dryRun,
				Confirm:     confirm,
				Concurrency: concurrency,
			}

			report, err := runner.Run(ctx, names)
			if err != nil {
				return err
			}
			if report.Aborted {
				return nil
			}
			if len(report.Failed) > 0 {
				return fmt.Errorf(
					"%d of %d deletion(s) failed",
					len(report.Failed),
					len(report.Plan.Targets),
				)
			}
			return nil
		},
	}

	cmd.Flags().
		StringVar(&fileName, "file", "", "read repository names from a file (one per line; # comments allowed)")
	cmd.Flags().
		BoolVar(&execute, "execute", false, "actually delete repositories (default is dry run)")
	cmd.Flags().
		BoolVar(&dryRun, "dry-run", false, "force preview mode; cannot be combined with --execute")
	cmd.Flags().BoolVar(&assumeYes, "yes", false, "skip the typed confirmation; requires --execute")
	cmd.Flags().
		IntVar(&concurrency, "concurrency", 4, "maximum repositories to delete concurrently")
	cmd.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if concurrency < 1 {
			return errors.New("--concurrency must be at least 1")
		}
		return nil
	}
	return cmd
}

// typedConfirmation requires the literal word "delete". Anything else,
// including EOF, aborts.
func typedConfirmation(in io.Reader, out io.Writer) app.ConfirmFunc {
	return func(_ context.Context, plan app.DeletePlan) (bool, error) {
		fmt.Fprintf(
			out,
			"\nType \"delete\" to confirm deletion of %d repository(ies): ",
			len(plan.Targets),
		)
		reader := bufio.NewReader(in)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return false, fmt.Errorf("read confirmation: %w", err)
		}
		return strings.EqualFold(strings.TrimSpace(line), "delete"), nil
	}
}
