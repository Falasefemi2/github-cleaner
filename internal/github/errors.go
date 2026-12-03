package github

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrUnauthorized means GitHub rejected the supplied token.
	ErrUnauthorized = errors.New("github authentication failed")
	// ErrForbidden means the token is valid but lacks permission for the call.
	ErrForbidden = errors.New("github permission denied")
	// ErrNotFound means the repository or user does not exist.
	ErrNotFound = errors.New("github resource not found")
	// ErrValidation means GitHub rejected the request as invalid.
	ErrValidation = errors.New("github API request validation failed")
)

// APIError is a non-success response from the GitHub API.
type APIError struct {
	StatusCode       int
	Message          string
	DocumentationURL string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("GitHub API returned %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("GitHub API returned %d", e.StatusCode)
}

// RateLimitError describes a primary or secondary rate limit response.
type RateLimitError struct {
	StatusCode int
	Limit      int
	Remaining  int
	Reset      time.Time
	RetryAfter time.Duration
	Message    string
}

func (e *RateLimitError) Error() string {
	var b strings.Builder
	b.WriteString("GitHub API rate limit exceeded")
	if !e.Reset.IsZero() {
		fmt.Fprintf(&b, "; resets at %s", e.Reset.UTC().Format(time.RFC3339))
	}
	if e.RetryAfter > 0 {
		fmt.Fprintf(&b, "; retry after %s", e.RetryAfter.Round(time.Second))
	}
	if e.Message != "" && !strings.Contains(strings.ToLower(e.Message), "rate limit") {
		fmt.Fprintf(&b, " (%s)", e.Message)
	}
	return b.String()
}
