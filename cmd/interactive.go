package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/Falasefemi2/github-cleaner/internal/tui"
)

func newInteractiveCmd() *cobra.Command {
	var (
		execute     bool
		dryRun      bool
		concurrency int
	)

	cmd := &cobra.Command{
		Use:   "interactive",
		Short: "Browse, search, and select repositories in a terminal UI",
		Long: `Open an interactive repository browser.

The interface supports searching, multi-select, details, review, and confirmed
deletion. It runs in DRY RUN mode unless --execute is supplied; even then,
pressing y on the confirmation screen is required.

Examples:
  github-cleaner interactive
  github-cleaner interactive --execute`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if execute && dryRun {
				return errors.New("--execute and --dry-run cannot be combined")
			}
			if err := requireTerminal(cmd.InOrStdin(), cmd.OutOrStdout()); err != nil {
				return err
			}

			ctx := cmd.Context()
			rt, err := loadRuntime(ctx)
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.ErrOrStderr(), "Fetching repositories for %s...\n", rt.cfg.Owner)
			repos, err := rt.svc.Repositories(ctx)
			if err != nil {
				return err
			}

			model, err := tui.NewModel(tui.Options{
				Repositories: repos,
				Client:       rt.client,
				Owner:        rt.cfg.Owner,
				DryRun:       !execute || dryRun,
				Concurrency:  concurrency,
				Context:      ctx,
			})
			if err != nil {
				return err
			}

			program := tea.NewProgram(
				model,
				tea.WithContext(ctx),
				tea.WithInput(cmd.InOrStdin()),
				tea.WithOutput(cmd.OutOrStdout()),
			)
			if _, err := program.Run(); err != nil {
				if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) {
					return nil
				}
				return fmt.Errorf("interactive interface: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&execute, "execute", false, "enable live deletion after confirmation (default is dry run)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "force dry-run mode; cannot be combined with --execute")
	cmd.Flags().IntVar(&concurrency, "concurrency", 4, "maximum repositories to delete concurrently")
	cmd.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if concurrency < 1 {
			return errors.New("--concurrency must be at least 1")
		}
		return nil
	}
	return cmd
}

// requireTerminal rejects non-interactive streams before Bubble Tea starts, so
// piping input or redirecting output fails with guidance instead of hanging.
func requireTerminal(in io.Reader, out io.Writer) error {
	var missing []string
	if !isTerminal(in) {
		missing = append(missing, "stdin")
	}
	if !isTerminal(out) {
		missing = append(missing, "stdout")
	}
	if len(missing) == 0 {
		return nil
	}

	joined := strings.Join(missing, " and ")
	verb, noun := "is", "a terminal"
	if len(missing) > 1 {
		verb, noun = "are", "terminals"
	}
	return fmt.Errorf("interactive mode needs a real terminal, but %s %s not %s\nRun it directly in Windows Terminal, PowerShell, or another terminal emulator. For non-interactive use, try list, search, export, or delete", joined, verb, noun)
}

func isTerminal(v any) bool {
	f, ok := v.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	return term.IsTerminal(f.Fd())
}
