package config

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func envFunc(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(context.Background(), envFunc(map[string]string{
		"GITHUB_TOKEN": "token-from-env",
	}), nil)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Owner != DefaultOwner {
		t.Errorf("Owner = %q, want %q", cfg.Owner, DefaultOwner)
	}
	if cfg.Token != "token-from-env" {
		t.Errorf("Token = %q", cfg.Token)
	}
	if cfg.TokenSource != TokenEnv {
		t.Errorf("TokenSource = %q, want %q", cfg.TokenSource, TokenEnv)
	}
}

func TestLoadCustomOwner(t *testing.T) {
	cfg, err := load(context.Background(), envFunc(map[string]string{
		"GITHUB_OWNER": "someone",
		"GITHUB_TOKEN": "token",
	}), nil)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Owner != "someone" {
		t.Errorf("Owner = %q", cfg.Owner)
	}
}

func TestLoadInvalidOwner(t *testing.T) {
	for _, owner := range []string{"bad/owner", "has space", "-leading", ""} {
		t.Run(owner, func(t *testing.T) {
			values := map[string]string{"GITHUB_TOKEN": "token"}
			if owner != "" {
				values["GITHUB_OWNER"] = owner
			}
			_, err := load(context.Background(), envFunc(values), nil)
			if owner == "" {
				// Empty owner falls back to the default, which is valid.
				if err != nil {
					t.Fatalf("empty owner should use default: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected invalid owner error")
			}
			if strings.Contains(err.Error(), "token") {
				t.Fatalf("owner error leaked token wording: %v", err)
			}
		})
	}
}

func TestLoadCustomAPIURL(t *testing.T) {
	cfg, err := load(context.Background(), envFunc(map[string]string{
		"GITHUB_TOKEN":   "token",
		"GITHUB_API_URL": "http://127.0.0.1:8080/",
	}), nil)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.APIURL != "http://127.0.0.1:8080" {
		t.Fatalf("APIURL = %q", cfg.APIURL)
	}
}

func TestLoadInvalidAPIURL(t *testing.T) {
	for _, value := range []string{"not a url", "ftp://example.com", "https://"} {
		t.Run(value, func(t *testing.T) {
			_, err := load(context.Background(), envFunc(map[string]string{
				"GITHUB_TOKEN":   "token",
				"GITHUB_API_URL": value,
			}), nil)
			if err == nil {
				t.Fatal("expected invalid API URL error")
			}
		})
	}
}

func TestTokenPrecedence(t *testing.T) {
	ghCalled := false
	gh := func(context.Context) (string, error) {
		ghCalled = true
		return "gh-token", nil
	}

	token, source, err := ResolveToken(context.Background(), envFunc(map[string]string{
		"GITHUB_TOKEN": "first",
	}), gh)
	if err != nil {
		t.Fatalf("ResolveToken: %v", err)
	}
	if token != "first" || source != "GITHUB_TOKEN" {
		t.Fatalf("token/source = %q/%q", token, source)
	}
	if ghCalled {
		t.Fatal("gh should not be called when an environment token exists")
	}

	token, source, err = ResolveToken(context.Background(), envFunc(map[string]string{
		"GH_TOKEN": "second",
	}), gh)
	if err != nil {
		t.Fatalf("ResolveToken: %v", err)
	}
	if token != "second" || source != "GH_TOKEN" {
		t.Fatalf("token/source = %q/%q", token, source)
	}
}

func TestResolveTokenRejectsConflictingEnvironmentTokens(t *testing.T) {
	_, _, err := ResolveToken(context.Background(), envFunc(map[string]string{
		"GITHUB_TOKEN": "first-token",
		"GH_TOKEN":     "second-token",
	}), nil)
	if err == nil {
		t.Fatal("expected conflicting token error")
	}
	if !strings.Contains(err.Error(), "different tokens") {
		t.Fatalf("error = %q, want conflict guidance", err)
	}
	if strings.Contains(err.Error(), "first-token") ||
		strings.Contains(err.Error(), "second-token") {
		t.Fatalf("error leaked a token: %q", err)
	}
}

func TestTokenFromGitHubCLI(t *testing.T) {
	token, source, err := ResolveToken(
		context.Background(),
		envFunc(nil),
		func(context.Context) (string, error) {
			return "  gh-token\n", nil
		},
	)
	if err != nil {
		t.Fatalf("ResolveToken: %v", err)
	}
	if token != "gh-token" {
		t.Errorf("token = %q", token)
	}
	if source != "gh auth token" {
		t.Errorf("source = %q", source)
	}
}

func TestNoTokenAvailable(t *testing.T) {
	_, _, err := ResolveToken(
		context.Background(),
		envFunc(nil),
		func(context.Context) (string, error) {
			return "", ErrGHNotFound
		},
	)
	if !errors.Is(err, ErrNoToken) {
		t.Fatalf("error = %v, want ErrNoToken", err)
	}
	if !strings.Contains(err.Error(), "GITHUB_TOKEN") ||
		!strings.Contains(err.Error(), "gh auth login") {
		t.Fatalf("error = %q, want setup instructions", err)
	}
}

func TestGitHubCLIFailureIsReported(t *testing.T) {
	_, _, err := ResolveToken(
		context.Background(),
		envFunc(nil),
		func(context.Context) (string, error) {
			return "", errors.New("not logged in")
		},
	)
	if !errors.Is(err, ErrNoToken) {
		t.Fatalf("error = %v, want ErrNoToken", err)
	}
	if !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("error = %q, want gh failure reason", err)
	}
}

func TestTokenValidation(t *testing.T) {
	tests := []struct {
		name    string
		token   string
		wantErr bool
	}{
		{"normal", "ghp_abc123", false},
		{"empty", "", true},
		{"space", "abc def", true},
		{"newline", "abc\ndef", true},
		{"tab", "abc\tdef", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateToken(tt.token)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateToken(%q) error = %v, wantErr %v", tt.token, err, tt.wantErr)
			}
		})
	}
}

func TestEnvironmentTokenWithWhitespaceIsRejected(t *testing.T) {
	_, _, err := ResolveToken(context.Background(), envFunc(map[string]string{
		"GITHUB_TOKEN": "a b",
	}), nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "GITHUB_TOKEN") {
		t.Fatalf("error = %q, want env var name", err)
	}
}
