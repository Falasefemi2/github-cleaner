package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const (
	// DefaultOwner is the GitHub account this tool is configured for.
	DefaultOwner = "Falasefemi2"

	// OwnerEnv overrides the account name.
	OwnerEnv = "GITHUB_OWNER"
	// TokenEnv is checked first for a personal access token.
	TokenEnv = "GITHUB_TOKEN"
	// GHTokenEnv is checked second.
	GHTokenEnv = "GH_TOKEN"
	// APIURLEnv overrides the API root (GitHub Enterprise or local testing).
	APIURLEnv = "GITHUB_API_URL"
)

var (
	// ErrGHNotFound means the GitHub CLI is not installed or not on PATH.
	ErrGHNotFound = errors.New("GitHub CLI (gh) not found on PATH")
	// ErrNoToken means no credential source was available.
	ErrNoToken = errors.New("no GitHub token found")
)

var ownerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

// Config holds the resolved runtime configuration.
type Config struct {
	Owner       string
	Token       string
	TokenSource string
	APIURL      string
}

// Load resolves configuration from the environment, falling back to the
// GitHub CLI. It never prints or logs the token.
func Load(ctx context.Context) (Config, error) {
	return load(ctx, os.Getenv, GhAuthToken)
}

func load(
	ctx context.Context,
	getenv func(string) string,
	ghToken func(context.Context) (string, error),
) (Config, error) {
	owner := strings.TrimSpace(getenv(OwnerEnv))
	if owner == "" {
		owner = DefaultOwner
	}
	if !ownerPattern.MatchString(owner) {
		return Config{}, fmt.Errorf(
			"invalid %s value %q: expected a GitHub username",
			OwnerEnv,
			owner,
		)
	}

	token, source, err := ResolveToken(ctx, getenv, ghToken)
	if err != nil {
		return Config{}, err
	}

	apiURL := strings.TrimRight(strings.TrimSpace(getenv(APIURLEnv)), "/")
	if apiURL != "" {
		parsed, err := url.Parse(apiURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Host == "" {
			return Config{}, fmt.Errorf(
				"invalid %s value %q: expected an http(s) URL",
				APIURLEnv,
				apiURL,
			)
		}
	}

	return Config{Owner: owner, Token: token, TokenSource: source, APIURL: apiURL}, nil
}

// ResolveToken returns the first available credential. The precedence is
// GITHUB_TOKEN, then GH_TOKEN, then `gh auth token`.
func ResolveToken(
	ctx context.Context,
	getenv func(string) string,
	ghToken func(context.Context) (string, error),
) (string, string, error) {
	githubToken := strings.TrimSpace(getenv(TokenEnv))
	ghTokenEnv := strings.TrimSpace(getenv(GHTokenEnv))
	if githubToken != "" && ghTokenEnv != "" && githubToken != ghTokenEnv {
		return "", "", fmt.Errorf(
			"both %s and %s are set to different tokens; unset one to avoid using the wrong credential",
			TokenEnv,
			GHTokenEnv,
		)
	}
	for _, credential := range []struct {
		key   string
		token string
	}{{TokenEnv, githubToken}, {GHTokenEnv, ghTokenEnv}} {
		if credential.token == "" {
			continue
		}
		if err := validateToken(credential.token); err != nil {
			return "", "", fmt.Errorf("%s is set but %w", credential.key, err)
		}
		return credential.token, credential.key, nil
	}

	if ghToken != nil {
		token, err := ghToken(ctx)
		if err == nil {
			token = strings.TrimSpace(token)
			if err := validateToken(token); err != nil {
				return "", "", fmt.Errorf("`gh auth token` returned an invalid value: %w", err)
			}
			return token, "gh auth token", nil
		}
		if !errors.Is(err, ErrGHNotFound) && !errors.Is(err, context.Canceled) {
			return "", "", fmt.Errorf(
				"%w. Set GITHUB_TOKEN (or GH_TOKEN) or run `gh auth login` (gh: %v)",
				ErrNoToken,
				err,
			)
		}
	}

	return "", "", fmt.Errorf(
		"%w. Set GITHUB_TOKEN or GH_TOKEN, or install the GitHub CLI and run `gh auth login`",
		ErrNoToken,
	)
}

// GhAuthToken asks the GitHub CLI for its token. The token is returned to the
// caller and is never written to stderr or logs.
func GhAuthToken(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "gh", "auth", "token")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", ErrGHNotFound
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		// Do not echo arbitrary gh output: it should never contain a token, but
		// keeping errors generic removes any chance of credential leakage.
		return "", errors.New("`gh auth token` failed; run `gh auth login` and try again")
	}

	token := strings.TrimSpace(stdout.String())
	if err := validateToken(token); err != nil {
		return "", err
	}
	return token, nil
}

func validateToken(token string) error {
	if token == "" {
		return errors.New("token is empty")
	}
	if strings.ContainsAny(token, " \t\r\n") {
		return errors.New("token contains whitespace or multiple lines")
	}
	return nil
}
