package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL     = "https://api.github.com"
	defaultUserAgent   = "github-cleaner"
	perPage            = 100
	maxPages           = 1000
	maxResponseBytes   = 10 << 20 // 10 MiB
	defaultHTTPTimeout = 30 * time.Second
)

// Client is a small GitHub REST API client.
type Client struct {
	http    *http.Client
	baseURL string
	token   string
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL points the client at a different API root. It is primarily
// useful for tests.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(baseURL, "/")
	}
}

// WithHTTPClient replaces the underlying HTTP client.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client != nil {
			c.http = client
		}
	}
}

// NewClient creates a GitHub API client. The token is kept in memory only and
// is never included in returned errors or logs.
func NewClient(token string, opts ...Option) (*Client, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errors.New("github token is empty")
	}
	if strings.ContainsAny(token, " \t\r\n") {
		return nil, errors.New("github token contains whitespace or multiple lines")
	}
	c := &Client{
		http: &http.Client{
			Timeout: defaultHTTPTimeout,
		},
		baseURL: defaultBaseURL,
		token:   token,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.baseURL == "" {
		return nil, errors.New("github API base URL is empty")
	}
	return c, nil
}

// AuthenticatedUser returns the login of the account the token belongs to.
func (c *Client) AuthenticatedUser(ctx context.Context) (string, error) {
	var user struct {
		Login string `json:"login"`
	}
	if _, err := c.do(ctx, http.MethodGet, "/user", nil, &user); err != nil {
		return "", fmt.Errorf("get authenticated user: %w", err)
	}
	if user.Login == "" {
		return "", errors.New("get authenticated user: GitHub returned an empty login")
	}
	return user.Login, nil
}

// ListRepositories fetches every repository owned by owner. It follows the
// API's Link header and falls back to incrementing the page parameter when the
// header is absent. Repositories not owned by owner are filtered out as a
// defence-in-depth measure.
func (c *Client) ListRepositories(ctx context.Context, owner string) ([]Repository, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}

	query := url.Values{
		"affiliation": {"owner"},
		"per_page":    {strconv.Itoa(perPage)},
		"sort":        {"full_name"},
		"direction":   {"asc"},
	}

	page := 1
	var all []Repository
	for {
		query.Set("page", strconv.Itoa(page))

		var batch []Repository
		resp, err := c.do(ctx, http.MethodGet, "/user/repos", query, &batch)
		if err != nil {
			return nil, fmt.Errorf("list repositories (page %d): %w", page, err)
		}

		all = append(all, batch...)

		if next, ok := nextPageFromLink(resp.Header.Get("Link")); ok {
			if next <= page {
				return nil, fmt.Errorf(
					"list repositories: pagination did not advance from page %d to page %d",
					page,
					next,
				)
			}
			page = next
			if page > maxPages {
				return nil, fmt.Errorf(
					"list repositories: exceeded safety limit of %d pages",
					maxPages,
				)
			}
			continue
		}

		// No Link header: stop on a short page, otherwise ask for the next one.
		if len(batch) < perPage {
			break
		}
		page++
		if page > maxPages {
			return nil, fmt.Errorf("list repositories: exceeded safety limit of %d pages", maxPages)
		}
	}

	owned := make([]Repository, 0, len(all))
	for _, repo := range all {
		if strings.EqualFold(repo.Owner.Login, owner) {
			owned = append(owned, repo)
		}
	}
	return owned, nil
}

// GetRepository fetches a single repository.
func (c *Client) GetRepository(ctx context.Context, owner, name string) (Repository, error) {
	if err := validateRepoRef(owner, name); err != nil {
		return Repository{}, err
	}
	var repo Repository
	if _, err := c.do(ctx, http.MethodGet, repoPath(owner, name), nil, &repo); err != nil {
		return Repository{}, fmt.Errorf("get repository %s/%s: %w", owner, name, err)
	}
	return repo, nil
}

// DeleteRepository permanently deletes a repository. The caller is responsible
// for obtaining explicit confirmation.
func (c *Client) DeleteRepository(ctx context.Context, owner, name string) error {
	if err := validateRepoRef(owner, name); err != nil {
		return err
	}
	if _, err := c.do(ctx, http.MethodDelete, repoPath(owner, name), nil, nil); err != nil {
		if errors.Is(err, ErrForbidden) {
			return fmt.Errorf(
				"delete repository %s/%s: %w (classic tokens need the delete_repo scope; fine-grained tokens need Administration: read and write)",
				owner,
				name,
				err,
			)
		}
		return fmt.Errorf("delete repository %s/%s: %w", owner, name, err)
	}
	return nil
}

func (c *Client) do(
	ctx context.Context,
	method, path string,
	query url.Values,
	out any,
) (*http.Response, error) {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build GitHub request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", defaultUserAgent)

	// Do not follow redirects. A renamed or transferred repository can redirect
	// a DELETE to a different resource; treating that as success would be unsafe.
	httpClient := *c.http
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("GitHub request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return resp, fmt.Errorf("read GitHub response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return resp, fmt.Errorf("read GitHub response: body exceeds %d bytes", maxResponseBytes)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp, c.apiError(resp, body)
	}

	if out != nil && resp.StatusCode != http.StatusNoContent && len(body) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return resp, fmt.Errorf("decode GitHub response: %w", err)
		}
	}
	return resp, nil
}

func (c *Client) apiError(resp *http.Response, body []byte) error {
	var payload struct {
		Message          string `json:"message"`
		DocumentationURL string `json:"documentation_url"`
	}
	_ = json.Unmarshal(body, &payload)

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return &APIError{
			StatusCode: resp.StatusCode,
			Message:    "unexpected redirect; the repository may have been renamed or transferred",
		}
	}

	if isRateLimited(resp, payload.Message) {
		return rateLimitError(resp, payload.Message)
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return fmt.Errorf(
			"%w: %s",
			ErrUnauthorized,
			apiMessage(
				payload.Message,
				"the token was rejected; check that it is valid and has not expired",
			),
		)
	case http.StatusForbidden:
		if payload.Message == "" {
			return ErrForbidden
		}
		return fmt.Errorf("%w: %s", ErrForbidden, payload.Message)
	case http.StatusNotFound:
		if payload.Message == "" {
			return ErrNotFound
		}
		return fmt.Errorf("%w: %s", ErrNotFound, payload.Message)
	case http.StatusUnprocessableEntity:
		return fmt.Errorf(
			"%w: %s",
			ErrValidation,
			apiMessage(payload.Message, "GitHub rejected the request"),
		)
	default:
		return &APIError{
			StatusCode:       resp.StatusCode,
			Message:          payload.Message,
			DocumentationURL: payload.DocumentationURL,
		}
	}
}

func apiMessage(message, fallback string) string {
	if strings.TrimSpace(message) != "" {
		return message
	}
	return fallback
}

func isRateLimited(resp *http.Response, message string) bool {
	if resp.StatusCode == http.StatusTooManyRequests {
		return true
	}
	if resp.StatusCode != http.StatusForbidden {
		return false
	}
	if resp.Header.Get("Retry-After") != "" {
		return true
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		return true
	}
	lower := strings.ToLower(message)
	return strings.Contains(lower, "rate limit") || strings.Contains(lower, "abuse detection")
}

func rateLimitError(resp *http.Response, message string) *RateLimitError {
	limit, _ := strconv.Atoi(resp.Header.Get("X-RateLimit-Limit"))
	remaining, _ := strconv.Atoi(resp.Header.Get("X-RateLimit-Remaining"))

	var reset time.Time
	if raw := resp.Header.Get("X-RateLimit-Reset"); raw != "" {
		if unix, err := strconv.ParseInt(raw, 10, 64); err == nil {
			reset = time.Unix(unix, 0)
		}
	}

	var retryAfter time.Duration
	if raw := resp.Header.Get("Retry-After"); raw != "" {
		if seconds, err := strconv.Atoi(raw); err == nil {
			retryAfter = time.Duration(seconds) * time.Second
		} else if when, err := http.ParseTime(raw); err == nil {
			retryAfter = time.Until(when)
		}
	}

	return &RateLimitError{
		StatusCode: resp.StatusCode,
		Limit:      limit,
		Remaining:  remaining,
		Reset:      reset,
		RetryAfter: retryAfter,
		Message:    message,
	}
}

func repoPath(owner, name string) string {
	return "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
}

func validateOwner(owner string) error {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return errors.New("github owner is empty")
	}
	if strings.ContainsAny(owner, "/\\ ") {
		return fmt.Errorf("invalid GitHub owner %q", owner)
	}
	return nil
}

func validateRepoRef(owner, name string) error {
	if err := validateOwner(owner); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("repository name is empty")
	}
	if strings.ContainsAny(name, "/\\") {
		return fmt.Errorf("invalid repository name %q: use the bare repository name", name)
	}
	return nil
}
