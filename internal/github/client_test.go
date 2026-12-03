package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testToken = "ghp_test_token_should_never_appear"

func testClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := NewClient(testToken, WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client, server
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func repositoryPayload(name, owner string) map[string]any {
	return map[string]any{
		"id":               1,
		"name":             name,
		"full_name":        owner + "/" + name,
		"owner":            map[string]any{"login": owner},
		"description":      "description for " + name,
		"private":          false,
		"visibility":       "public",
		"html_url":         "https://github.com/" + owner + "/" + name,
		"archived":         false,
		"fork":             false,
		"created_at":       "2020-01-02T03:04:05Z",
		"updated_at":       "2024-05-06T07:08:09Z",
		"pushed_at":        "2024-05-07T07:08:09Z",
		"size":             123,
		"language":         "Go",
		"default_branch":   "main",
		"stargazers_count": 5,
	}
}

func TestNewClientRejectsEmptyToken(t *testing.T) {
	if _, err := NewClient("   "); err == nil {
		t.Fatal("expected error for empty token")
	}
}

func TestAuthenticatedUser(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/user" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("X-GitHub-Api-Version"); got != "2022-11-28" {
			t.Errorf("API version header = %q", got)
		}
		if got := r.Header.Get("User-Agent"); got == "" {
			t.Error("missing User-Agent")
		}
		writeJSON(t, w, http.StatusOK, map[string]string{"login": "Falasefemi2"})
	})

	login, err := client.AuthenticatedUser(context.Background())
	if err != nil {
		t.Fatalf("AuthenticatedUser: %v", err)
	}
	if login != "Falasefemi2" {
		t.Fatalf("login = %q", login)
	}
}

func TestAuthenticatedUserErrors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       any
		wantErr    error
		wantInText string
	}{
		{
			name:       "unauthorized",
			status:     http.StatusUnauthorized,
			body:       map[string]string{"message": "Bad credentials"},
			wantErr:    ErrUnauthorized,
			wantInText: "Bad credentials",
		},
		{
			name:       "server error",
			status:     http.StatusInternalServerError,
			body:       map[string]string{"message": "boom"},
			wantInText: "500",
		},
		{
			name:       "empty login",
			status:     http.StatusOK,
			body:       map[string]string{"login": ""},
			wantInText: "empty login",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, tt.status, tt.body)
			})

			_, err := client.AuthenticatedUser(context.Background())
			if err == nil {
				t.Fatal("expected error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want errors.Is(%v)", err, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantInText) {
				t.Fatalf("error %q does not contain %q", err, tt.wantInText)
			}
			if strings.Contains(err.Error(), testToken) {
				t.Fatalf("error leaked the token: %v", err)
			}
		})
	}
}

func TestListRepositoriesFollowsLinkHeader(t *testing.T) {
	var pages []string
	var srv *httptest.Server

	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/repos" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("affiliation"); got != "owner" {
			t.Errorf("affiliation = %q", got)
		}
		if got := r.URL.Query().Get("per_page"); got != "100" {
			t.Errorf("per_page = %q", got)
		}

		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		w.Header().Set("Content-Type", "application/json")

		switch page {
		case "1":
			// Deliberately short: the Link header, not page size, drives pagination.
			w.Header().
				Set("Link", fmt.Sprintf(`<%s/user/repos?page=2&per_page=100>; rel="next", <%s/user/repos?page=3&per_page=100>; rel="last"`, srv.URL, srv.URL))
			writeJSON(t, w, http.StatusOK, []any{
				repositoryPayload("alpha", "Falasefemi2"),
				repositoryPayload("beta", "Falasefemi2"),
			})
		case "2":
			w.Header().
				Set("Link", fmt.Sprintf(`<%s/user/repos?page=3&per_page=100>; rel="next"`, srv.URL))
			writeJSON(t, w, http.StatusOK, []any{
				repositoryPayload("gamma", "Falasefemi2"),
				repositoryPayload("not-mine", "someone-else"),
			})
		case "3":
			writeJSON(t, w, http.StatusOK, []any{
				repositoryPayload("delta", "Falasefemi2"),
			})
		default:
			t.Errorf("unexpected page %q", page)
			writeJSON(t, w, http.StatusOK, []any{})
		}
	}

	client, server := testClient(t, handler)
	srv = server

	repos, err := client.ListRepositories(context.Background(), "Falasefemi2")
	if err != nil {
		t.Fatalf("ListRepositories: %v", err)
	}
	if got, want := len(repos), 4; got != want {
		t.Fatalf("len(repos) = %d, want %d (%v)", got, want, repoNames(repos))
	}
	if got, want := strings.Join(pages, ","), "1,2,3"; got != want {
		t.Fatalf("pages = %s, want %s", got, want)
	}
	for _, repo := range repos {
		if repo.Owner.Login != "Falasefemi2" {
			t.Fatalf("foreign repository was not filtered: %s", repo.FullName)
		}
	}
}

func TestListRepositoriesFallsBackToPageNumbersWithoutLink(t *testing.T) {
	var pages []string

	handler := func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		pages = append(pages, page)

		switch page {
		case "1":
			repos := make([]any, 0, 100)
			for i := 0; i < 100; i++ {
				repos = append(repos, repositoryPayload(fmt.Sprintf("repo-%03d", i), "Falasefemi2"))
			}
			writeJSON(t, w, http.StatusOK, repos)
		case "2":
			writeJSON(t, w, http.StatusOK, []any{
				repositoryPayload("last-a", "Falasefemi2"),
				repositoryPayload("last-b", "Falasefemi2"),
			})
		default:
			t.Errorf("unexpected page %q", page)
			writeJSON(t, w, http.StatusOK, []any{})
		}
	}

	client, _ := testClient(t, handler)
	repos, err := client.ListRepositories(context.Background(), "Falasefemi2")
	if err != nil {
		t.Fatalf("ListRepositories: %v", err)
	}
	if got, want := len(repos), 102; got != want {
		t.Fatalf("len(repos) = %d, want %d", got, want)
	}
	if got, want := strings.Join(pages, ","), "1,2"; got != want {
		t.Fatalf("pages = %s, want %s", got, want)
	}
}

func TestListRepositoriesRateLimit(t *testing.T) {
	reset := time.Now().Add(30 * time.Minute).Truncate(time.Second)

	tests := []struct {
		name      string
		status    int
		headers   map[string]string
		body      map[string]string
		wantRetry time.Duration
		wantReset time.Time
	}{
		{
			name:   "primary limit 403",
			status: http.StatusForbidden,
			headers: map[string]string{
				"X-RateLimit-Limit":     "5000",
				"X-RateLimit-Remaining": "0",
				"X-RateLimit-Reset":     fmt.Sprintf("%d", reset.Unix()),
			},
			body:      map[string]string{"message": "API rate limit exceeded"},
			wantReset: reset,
		},
		{
			name:   "secondary limit 429",
			status: http.StatusTooManyRequests,
			headers: map[string]string{
				"Retry-After": "120",
			},
			body:      map[string]string{"message": "You have exceeded a secondary rate limit"},
			wantRetry: 120 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				for key, value := range tt.headers {
					w.Header().Set(key, value)
				}
				writeJSON(t, w, tt.status, tt.body)
			})

			_, err := client.ListRepositories(context.Background(), "Falasefemi2")
			if err == nil {
				t.Fatal("expected rate limit error")
			}

			var rateErr *RateLimitError
			if !errors.As(err, &rateErr) {
				t.Fatalf("error type = %T, want *RateLimitError: %v", err, err)
			}
			if rateErr.RetryAfter != tt.wantRetry {
				t.Errorf("RetryAfter = %v, want %v", rateErr.RetryAfter, tt.wantRetry)
			}
			if !tt.wantReset.IsZero() && !rateErr.Reset.Equal(tt.wantReset) {
				t.Errorf("Reset = %v, want %v", rateErr.Reset, tt.wantReset)
			}
			if !strings.Contains(err.Error(), "rate limit") {
				t.Errorf("error = %q, want rate limit wording", err)
			}
			if strings.Contains(err.Error(), testToken) {
				t.Fatalf("error leaked token: %v", err)
			}
		})
	}
}

func TestGetRepository(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/repos/Falasefemi2/old-project" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		payload := repositoryPayload("old-project", "Falasefemi2")
		payload["archived"] = true
		payload["fork"] = true
		payload["private"] = true
		payload["visibility"] = "private"
		payload["size"] = 0
		writeJSON(t, w, http.StatusOK, payload)
	})

	repo, err := client.GetRepository(context.Background(), "Falasefemi2", "old-project")
	if err != nil {
		t.Fatalf("GetRepository: %v", err)
	}
	if repo.Name != "old-project" || repo.Owner.Login != "Falasefemi2" {
		t.Fatalf("unexpected repo: %+v", repo)
	}
	if !repo.Archived || !repo.Fork || !repo.Private || !repo.IsEmpty() {
		t.Fatalf("flags not decoded: %+v", repo)
	}
	if repo.VisibilityLabel() != "private" {
		t.Fatalf("visibility = %q", repo.VisibilityLabel())
	}
}

func TestGetRepositoryNotFound(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusNotFound, map[string]string{"message": "Not Found"})
	})

	_, err := client.GetRepository(context.Background(), "Falasefemi2", "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestRepositoryReferenceValidation(t *testing.T) {
	client, err := NewClient(testToken, WithBaseURL("http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		call func() error
	}{
		{
			"empty name",
			func() error { _, err := client.GetRepository(context.Background(), "Falasefemi2", ""); return err },
		},
		{
			"slash in name",
			func() error { _, err := client.GetRepository(context.Background(), "Falasefemi2", "a/b"); return err },
		},
		{
			"empty owner",
			func() error { _, err := client.GetRepository(context.Background(), "", "repo"); return err },
		},
		{
			"slash in owner",
			func() error { _, err := client.GetRepository(context.Background(), "a/b", "repo"); return err },
		},
		{
			"delete slash",
			func() error { return client.DeleteRepository(context.Background(), "Falasefemi2", "a/b") },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestDeleteRepository(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/repos/Falasefemi2/old-project" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if err := client.DeleteRepository(
		context.Background(),
		"Falasefemi2",
		"old-project",
	); err != nil {
		t.Fatalf("DeleteRepository: %v", err)
	}
}

func TestDeleteRepositoryErrors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       map[string]string
		wantErr    error
		wantInText string
	}{
		{
			name:       "missing permission",
			status:     http.StatusForbidden,
			body:       map[string]string{"message": "Must have admin rights to Repository."},
			wantErr:    ErrForbidden,
			wantInText: "delete_repo",
		},
		{
			name:       "authentication failure",
			status:     http.StatusUnauthorized,
			body:       map[string]string{"message": "Bad credentials"},
			wantErr:    ErrUnauthorized,
			wantInText: "Bad credentials",
		},
		{
			name:       "not found",
			status:     http.StatusNotFound,
			body:       map[string]string{"message": "Not Found"},
			wantErr:    ErrNotFound,
			wantInText: "old-project",
		},
		{
			name:       "validation failure",
			status:     http.StatusUnprocessableEntity,
			body:       map[string]string{"message": "Repository name is invalid"},
			wantErr:    ErrValidation,
			wantInText: "Repository name is invalid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, tt.status, tt.body)
			})

			err := client.DeleteRepository(context.Background(), "Falasefemi2", "old-project")
			if err == nil {
				t.Fatal("expected error")
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want errors.Is(%v)", err, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantInText) {
				t.Fatalf("error %q does not contain %q", err, tt.wantInText)
			}
			if strings.Contains(err.Error(), testToken) {
				t.Fatalf("error leaked token: %v", err)
			}
		})
	}
}

func TestDeleteRepositoryDoesNotFollowRedirects(t *testing.T) {
	var requests int32
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.Header().Set("Location", "/repos/someone-else/old-project")
		w.WriteHeader(http.StatusMovedPermanently)
	})

	err := client.DeleteRepository(context.Background(), "Falasefemi2", "old-project")
	if err == nil {
		t.Fatal("expected redirect to be rejected")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("error = %v, want APIError 301", err)
	}
	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Fatalf("requests = %d, want 1 (redirect must not be followed)", got)
	}
	if !strings.Contains(err.Error(), "renamed or transferred") {
		t.Fatalf("error = %q, want rename/transfer hint", err)
	}
}

func TestContextCancellation(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, []any{})
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.ListRepositories(ctx, "Falasefemi2")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestListRepositoriesRejectsInvalidOwner(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("HTTP call should not be made for an invalid owner")
	})
	if _, err := client.ListRepositories(context.Background(), "bad/owner"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRepositoryHelpers(t *testing.T) {
	pushed := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	updated := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)

	repo := Repository{UpdatedAt: updated, PushedAt: &pushed, Size: 0}
	if !repo.IsEmpty() {
		t.Error("expected empty repository")
	}
	if !repo.LastActivity().Equal(pushed) {
		t.Errorf("LastActivity = %v, want %v", repo.LastActivity(), pushed)
	}
	if repo.VisibilityLabel() != "public" {
		t.Errorf("visibility = %q", repo.VisibilityLabel())
	}

	private := Repository{Private: true}
	if private.VisibilityLabel() != "private" {
		t.Errorf("visibility = %q", private.VisibilityLabel())
	}
}

func repoNames(repos []Repository) []string {
	names := make([]string, len(repos))
	for i, repo := range repos {
		names[i] = repo.Name
	}
	return names
}
