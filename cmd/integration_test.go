package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

type fakeGitHub struct {
	mu sync.Mutex

	login        string
	repos        []github.Repository
	deleted      []string
	deleteFail   string
	rateLimited  bool
	listRequests int
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
		f.writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
		return
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/user":
		f.writeJSON(w, http.StatusOK, map[string]string{"login": f.login})

	case r.Method == http.MethodGet && r.URL.Path == "/user/repos":
		f.mu.Lock()
		f.listRequests++
		rateLimited := f.rateLimited
		f.mu.Unlock()

		if rateLimited {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(time.Hour).Unix()))
			f.writeJSON(
				w,
				http.StatusForbidden,
				map[string]string{"message": "API rate limit exceeded"},
			)
			return
		}

		page := r.URL.Query().Get("page")
		switch page {
		case "1":
			w.Header().
				Set("Link", fmt.Sprintf(`<%s/user/repos?page=2&per_page=100>; rel="next"`, "http://"+r.Host))
			f.writeJSON(w, http.StatusOK, f.repos[:2])
		case "2":
			f.writeJSON(w, http.StatusOK, f.repos[2:])
		default:
			f.writeJSON(w, http.StatusOK, []github.Repository{})
		}

	case strings.HasPrefix(r.URL.Path, "/repos/"):
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/repos/"), "/")
		if len(parts) != 2 {
			f.writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		owner, name := parts[0], parts[1]
		if owner != "Falasefemi2" {
			f.writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}

		var repo *github.Repository
		for i := range f.repos {
			if strings.EqualFold(f.repos[i].Name, name) {
				repo = &f.repos[i]
				break
			}
		}
		if repo == nil {
			f.writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}

		switch r.Method {
		case http.MethodGet:
			f.writeJSON(w, http.StatusOK, repo)
		case http.MethodDelete:
			if f.deleteFail == name {
				f.writeJSON(
					w,
					http.StatusForbidden,
					map[string]string{"message": "Must have admin rights to Repository."},
				)
				return
			}
			f.mu.Lock()
			f.deleted = append(f.deleted, name)
			f.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			f.writeJSON(
				w,
				http.StatusMethodNotAllowed,
				map[string]string{"message": "Method not allowed"},
			)
		}

	default:
		f.writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
	}
}

func (f *fakeGitHub) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (f *fakeGitHub) deletedNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...)
}

func (f *fakeGitHub) listCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listRequests
}

func cliRepo(name string, mutate ...func(*github.Repository)) github.Repository {
	repo := github.Repository{
		Name:          name,
		FullName:      "Falasefemi2/" + name,
		Owner:         github.Owner{Login: "Falasefemi2"},
		Description:   "description for " + name,
		Visibility:    "public",
		HTMLURL:       "https://github.com/Falasefemi2/" + name,
		DefaultBranch: "main",
		Size:          1,
		CreatedAt:     time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	if len(mutate) > 0 && mutate[0] != nil {
		mutate[0](&repo)
	}
	return repo
}

func newCLIHarness(t *testing.T) (*fakeGitHub, func(input string, args ...string) (string, error)) {
	t.Helper()

	fake := &fakeGitHub{
		login: "Falasefemi2",
		repos: []github.Repository{
			cliRepo("old-project"),
			cliRepo(
				"frontend-app",
				func(r *github.Repository) { r.Description = "React frontend" },
			),
			cliRepo("archived-repo", func(r *github.Repository) {
				r.Archived = true
				r.Visibility = "private"
				r.Private = true
			}),
		},
	}

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	t.Setenv("GITHUB_TOKEN", "test-token")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_OWNER", "Falasefemi2")
	t.Setenv("GITHUB_API_URL", server.URL)

	run := func(input string, args ...string) (string, error) {
		root := NewRootCmd()
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetIn(strings.NewReader(input))
		root.SetArgs(args)
		err := root.ExecuteContext(context.Background())
		return out.String(), err
	}
	return fake, run
}

func TestCLIListFetchesAllPages(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("", "list")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	for _, name := range []string{"old-project", "frontend-app", "archived-repo"} {
		if !strings.Contains(out, name) {
			t.Errorf("list output missing %q:\n%s", name, out)
		}
	}
	if !strings.Contains(out, "3 of 3 repositories") {
		t.Errorf("missing count:\n%s", out)
	}
	if fake.listCount() != 2 {
		t.Errorf("list requests = %d, want 2 pages", fake.listCount())
	}
}

func TestCLIListFilters(t *testing.T) {
	_, run := newCLIHarness(t)

	out, err := run("", "list", "--archived")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "archived-repo") || strings.Contains(out, "frontend-app") {
		t.Fatalf("archived filter failed:\n%s", out)
	}

	out, err = run("", "list", "--visibility", "private")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "archived-repo") || strings.Contains(out, "old-project") {
		t.Fatalf("visibility filter failed:\n%s", out)
	}
}

func TestCLISearch(t *testing.T) {
	_, run := newCLIHarness(t)

	out, err := run("", "search", "frontend")
	if err != nil {
		t.Fatalf("search: %v\n%s", err, out)
	}
	if !strings.Contains(out, "frontend-app") {
		t.Fatalf("search output missing match:\n%s", out)
	}
	if strings.Contains(out, "archived-repo") {
		t.Fatalf("search output contains non-match:\n%s", out)
	}
}

func TestCLIDeleteIsDryRunByDefault(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("", "delete", "old-project")
	if err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if deleted := fake.deletedNames(); len(deleted) != 0 {
		t.Fatalf("dry run deleted %v", deleted)
	}
	for _, want := range []string{
		"old-project",
		"https://github.com/Falasefemi2/old-project",
		"Visibility: public",
		"DRY RUN: No repository has been deleted.",
		"--execute",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestCLIDeleteExecuteRequiresTypedConfirmation(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("no\n", "delete", "old-project", "--execute")
	if err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if deleted := fake.deletedNames(); len(deleted) != 0 {
		t.Fatalf("refused deletion still deleted %v", deleted)
	}
	if !strings.Contains(out, "Aborted. No repositories were deleted.") {
		t.Fatalf("missing abort message:\n%s", out)
	}
}

func TestCLIDeleteExecuteWithConfirmation(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("delete\n", "delete", "old-project", "--execute")
	if err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if got := fake.deletedNames(); len(got) != 1 || got[0] != "old-project" {
		t.Fatalf("deleted = %v", got)
	}
	if !strings.Contains(out, "DELETED  old-project") {
		t.Fatalf("missing success line:\n%s", out)
	}
}

func TestCLIDeleteExecuteYes(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("", "delete", "old-project", "--execute", "--yes")
	if err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if got := fake.deletedNames(); len(got) != 1 {
		t.Fatalf("deleted = %v", got)
	}
}

func TestCLIDeleteReportsNotFound(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("", "delete", "missing", "old-project")
	if err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Not found in Falasefemi2's repositories") ||
		!strings.Contains(out, "missing") {
		t.Fatalf("missing not-found report:\n%s", out)
	}
	if deleted := fake.deletedNames(); len(deleted) != 0 {
		t.Fatalf("dry run deleted %v", deleted)
	}
}

func TestCLIDeleteFromFile(t *testing.T) {
	fake, run := newCLIHarness(t)

	path := filepath.Join(t.TempDir(), "repos.txt")
	content := "# names to delete\nold-project\n\nfrontend-app\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := run("", "delete", "--file", path, "--execute", "--yes")
	if err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if got := strings.Join(fake.deletedNames(), ","); got != "old-project,frontend-app" {
		t.Fatalf("deleted = %s", got)
	}
}

func TestCLIDeleteFailureIsReported(t *testing.T) {
	fake, run := newCLIHarness(t)
	fake.deleteFail = "old-project"

	out, err := run("", "delete", "old-project", "--execute", "--yes")
	if err == nil || !strings.Contains(err.Error(), "1 of 1 deletion(s) failed") {
		t.Fatalf("error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "FAILED   old-project") {
		t.Fatalf("output missing failure:\n%s", out)
	}
	if deleted := fake.deletedNames(); len(deleted) != 0 {
		t.Fatalf("failed deletion recorded as deleted: %v", deleted)
	}
}

func TestCLIAccountMismatchBlocksEverything(t *testing.T) {
	fake, run := newCLIHarness(t)
	fake.login = "someone-else"

	out, err := run("", "list")
	if err == nil || !strings.Contains(err.Error(), "refusing to operate on another account") {
		t.Fatalf("error = %v\n%s", err, out)
	}
	if fake.listCount() != 0 {
		t.Fatalf("list was fetched despite account mismatch")
	}
}

func TestCLIRateLimitIsReported(t *testing.T) {
	fake, run := newCLIHarness(t)
	fake.rateLimited = true

	out, err := run("", "list")
	if err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("error = %v\n%s", err, out)
	}
}

func TestCLIExportJSONToStdout(t *testing.T) {
	_, run := newCLIHarness(t)

	out, err := run("", "export", "--format", "json", "--output", "-")
	if err != nil {
		t.Fatalf("export: %v\n%s", err, out)
	}

	var records []map[string]any
	if err := json.Unmarshal([]byte(out), &records); err != nil {
		t.Fatalf("parse export JSON: %v\n%s", err, out)
	}
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3", len(records))
	}
}

func TestCLIExportCSVFile(t *testing.T) {
	_, run := newCLIHarness(t)
	path := filepath.Join(t.TempDir(), "repos.csv")

	out, err := run("", "export", "--format", "csv", "--output", path)
	if err != nil {
		t.Fatalf("export: %v\n%s", err, out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "name,full_name,description") {
		t.Fatalf("unexpected CSV:\n%s", data)
	}
	if !strings.Contains(out, "Exported 3 repositories") {
		t.Fatalf("output = %s", out)
	}
}

func TestCLIInsightsNeverDeletes(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("", "insights")
	if err != nil {
		t.Fatalf("insights: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Nothing was deleted.") {
		t.Fatalf("missing safety note:\n%s", out)
	}
	if !strings.Contains(out, "Archived") {
		t.Fatalf("missing archived section:\n%s", out)
	}
	if deleted := fake.deletedNames(); len(deleted) != 0 {
		t.Fatalf("insights deleted repositories: %v", deleted)
	}
}

func TestCLIAuthShowsSourceWithoutToken(t *testing.T) {
	_, run := newCLIHarness(t)

	out, err := run("", "auth")
	if err != nil {
		t.Fatalf("auth: %v\n%s", err, out)
	}
	if !strings.Contains(out, "GITHUB_TOKEN") ||
		!strings.Contains(out, "Authenticated as:  Falasefemi2") {
		t.Fatalf("auth output:\n%s", out)
	}
	if strings.Contains(out, "test-token") {
		t.Fatalf("auth leaked token:\n%s", out)
	}
}

func TestCLIInteractiveRejectsNonTerminalBeforeFetching(t *testing.T) {
	fake, run := newCLIHarness(t)

	out, err := run("q", "interactive")
	if err == nil {
		t.Fatalf("interactive with piped streams should fail:\n%s", out)
	}
	if !strings.Contains(err.Error(), "real terminal") {
		t.Fatalf("error = %v, want terminal guidance", err)
	}
	if fake.listCount() != 0 {
		t.Fatalf(
			"interactive fetched repositories before checking the terminal: %d requests",
			fake.listCount(),
		)
	}
	if deleted := fake.deletedNames(); len(deleted) != 0 {
		t.Fatalf("interactive deleted repositories: %v", deleted)
	}
}
