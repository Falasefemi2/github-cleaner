package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

// RepositoryAPI is the subset of the GitHub client used by the application.
// Keeping it as an interface makes command logic testable without network
// calls.
type RepositoryAPI interface {
	AuthenticatedUser(ctx context.Context) (string, error)
	ListRepositories(ctx context.Context, owner string) ([]github.Repository, error)
	GetRepository(ctx context.Context, owner, name string) (github.Repository, error)
	DeleteRepository(ctx context.Context, owner, name string) error
}

// AccountMismatchError is returned when the token belongs to a different
// account than the configured owner.
type AccountMismatchError struct {
	Authenticated string
	Configured    string
}

func (e *AccountMismatchError) Error() string {
	return fmt.Sprintf(
		"authenticated as %q but configured owner is %q; refusing to operate on another account (set GITHUB_OWNER=%q only if intentional)",
		e.Authenticated,
		e.Configured,
		e.Authenticated,
	)
}

// Service coordinates GitHub access for the CLI.
type Service struct {
	Client RepositoryAPI
	Owner  string
}

// NewService creates a service for owner.
func NewService(client RepositoryAPI, owner string) *Service {
	return &Service{Client: client, Owner: owner}
}

// VerifyAccount ensures the token belongs to the configured owner. This is the
// primary guard against deleting repositories from the wrong account.
func (s *Service) VerifyAccount(ctx context.Context) error {
	login, err := s.Client.AuthenticatedUser(ctx)
	if err != nil {
		return fmt.Errorf("verify GitHub account: %w", err)
	}
	if !strings.EqualFold(login, s.Owner) {
		return &AccountMismatchError{Authenticated: login, Configured: s.Owner}
	}
	return nil
}

// Repositories returns every repository owned by the configured account,
// sorted by name.
func (s *Service) Repositories(ctx context.Context) ([]github.Repository, error) {
	repos, err := s.Client.ListRepositories(ctx, s.Owner)
	if err != nil {
		return nil, fmt.Errorf("fetch repositories for %s: %w", s.Owner, err)
	}
	sort.SliceStable(repos, func(i, j int) bool {
		return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
	})
	return repos, nil
}
