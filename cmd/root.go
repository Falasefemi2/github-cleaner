package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/Falasefemi2/github-cleaner/internal/app"
	"github.com/Falasefemi2/github-cleaner/internal/config"
	"github.com/Falasefemi2/github-cleaner/internal/github"
	"github.com/Falasefemi2/github-cleaner/internal/version"
)

// Execute runs the CLI with a context cancelled by Ctrl+C or SIGTERM.
func Execute() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return NewRootCmd().ExecuteContext(ctx)
}

// NewRootCmd builds the command tree.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "github-cleaner",
		Short: "Safely audit and delete GitHub repositories",
		Long: `github-cleaner lists, searches, exports, and deletes repositories owned by
a single GitHub account. Destructive operations are dry-run by default and
always require an explicit confirmation.

Authentication uses GITHUB_TOKEN, GH_TOKEN, or the GitHub CLI's stored token.`,
		Version:       version.String(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.SetVersionTemplate("github-cleaner {{.Version}}\n")
	root.AddCommand(
		newAuthCmd(),
		newListCmd(),
		newSearchCmd(),
		newInsightsCmd(),
		newExportCmd(),
		newDeleteCmd(),
		newInteractiveCmd(),
	)
	return root
}

type runtime struct {
	cfg    config.Config
	client *github.Client
	svc    *app.Service
}

// loadRuntime resolves credentials and verifies that the token belongs to the
// configured owner before any repository data is fetched.
func loadRuntime(ctx context.Context) (*runtime, error) {
	cfg, err := config.Load(ctx)
	if err != nil {
		return nil, err
	}

	client, err := newGitHubClient(cfg)
	if err != nil {
		return nil, err
	}

	svc := app.NewService(client, cfg.Owner)
	if err := svc.VerifyAccount(ctx); err != nil {
		return nil, err
	}

	return &runtime{cfg: cfg, client: client, svc: svc}, nil
}

func newGitHubClient(cfg config.Config) (*github.Client, error) {
	var opts []github.Option
	if cfg.APIURL != "" {
		opts = append(opts, github.WithBaseURL(cfg.APIURL))
	}
	return github.NewClient(cfg.Token, opts...)
}

func newAuthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "auth",
		Short: "Show which GitHub account and credential source are in use",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()

			cfg, err := config.Load(ctx)
			if err != nil {
				return err
			}
			client, err := newGitHubClient(cfg)
			if err != nil {
				return err
			}
			login, err := client.AuthenticatedUser(ctx)
			if err != nil {
				return fmt.Errorf("verify credentials: %w", err)
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Credential source: %s\n", cfg.TokenSource)
			fmt.Fprintf(out, "Authenticated as:  %s\n", login)
			fmt.Fprintf(out, "Configured owner:  %s\n", cfg.Owner)
			if !strings.EqualFold(login, cfg.Owner) {
				fmt.Fprintln(
					out,
					"Status:            MISMATCH — commands that fetch or delete repositories will refuse to run",
				)
				return nil
			}
			fmt.Fprintln(out, "Status:            OK")
			return nil
		},
	}
}
