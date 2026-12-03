package cleanup

import (
	"strings"
	"testing"
	"time"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

func repo(name string, mutate func(*github.Repository)) github.Repository {
	r := github.Repository{
		Name:        name,
		FullName:    "Falasefemi2/" + name,
		Owner:       github.Owner{Login: "Falasefemi2"},
		Description: "description for " + name,
		Visibility:  "public",
		HTMLURL:     "https://github.com/Falasefemi2/" + name,
		Size:        1,
		CreatedAt:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	if mutate != nil {
		mutate(&r)
	}
	return r
}

func names(repos []github.Repository) string {
	out := make([]string, len(repos))
	for i, r := range repos {
		out[i] = r.Name
	}
	return strings.Join(out, ",")
}

func TestFilterRepositories(t *testing.T) {
	repos := []github.Repository{
		repo("frontend-app", func(r *github.Repository) { r.Description = "React UI" }),
		repo("frontend-old", func(r *github.Repository) {
			r.Description = "Legacy app"
			r.Private = true
			r.Visibility = "private"
			r.Archived = true
		}),
		repo("ecommerce-api", func(r *github.Repository) {
			r.Description = "frontend for the shop"
			r.Fork = true
		}),
		repo("empty", func(r *github.Repository) {
			r.Description = ""
			r.Size = 0
		}),
	}

	tests := []struct {
		name string
		f    Filter
		want string
	}{
		{name: "no filter", f: Filter{}, want: "frontend-app,frontend-old,ecommerce-api,empty"},
		{name: "visibility private", f: Filter{Visibility: "private"}, want: "frontend-old"},
		{
			name: "visibility public",
			f:    Filter{Visibility: "public"},
			want: "frontend-app,ecommerce-api,empty",
		},
		{name: "archived yes", f: Filter{Archived: "yes"}, want: "frontend-old"},
		{name: "archived no", f: Filter{Archived: "no"}, want: "frontend-app,ecommerce-api,empty"},
		{name: "fork yes", f: Filter{Fork: "yes"}, want: "ecommerce-api"},
		{name: "fork no", f: Filter{Fork: "no"}, want: "frontend-app,frontend-old,empty"},
		{
			name: "query name and description",
			f:    Filter{Query: "frontend"},
			want: "frontend-app,frontend-old,ecommerce-api",
		},
		{
			name: "query name only",
			f:    Filter{Query: "frontend", NameOnly: true},
			want: "frontend-app,frontend-old",
		},
		{name: "query case insensitive", f: Filter{Query: "REACT"}, want: "frontend-app"},
		{
			name: "combined",
			f:    Filter{Query: "frontend", Fork: "no", Archived: "no"},
			want: "frontend-app",
		},
		{name: "no matches", f: Filter{Query: "does-not-exist"}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FilterRepositories(repos, tt.f)
			if err != nil {
				t.Fatalf("FilterRepositories: %v", err)
			}
			if names(got) != tt.want {
				t.Fatalf("names = %q, want %q", names(got), tt.want)
			}
		})
	}
}

func TestFilterRepositoriesValidation(t *testing.T) {
	tests := []Filter{
		{Visibility: "secret"},
		{Archived: "maybe"},
		{Fork: "perhaps"},
	}
	for _, filter := range tests {
		if _, err := FilterRepositories(nil, filter); err == nil {
			t.Fatalf("expected validation error for %+v", filter)
		}
	}
}

func TestSortRepositories(t *testing.T) {
	repos := []github.Repository{
		repo("charlie", func(r *github.Repository) {
			r.UpdatedAt = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
			r.CreatedAt = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		}),
		repo("alpha", func(r *github.Repository) {
			r.UpdatedAt = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
			r.CreatedAt = time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
		}),
		repo("bravo", func(r *github.Repository) {
			r.UpdatedAt = time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
			r.CreatedAt = time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
		}),
	}

	tests := []struct {
		by   string
		want string
	}{
		{by: "name", want: "alpha,bravo,charlie"},
		{by: "updated", want: "alpha,charlie,bravo"},
		{by: "created", want: "alpha,bravo,charlie"},
	}
	for _, tt := range tests {
		t.Run(tt.by, func(t *testing.T) {
			copied := append([]github.Repository(nil), repos...)
			if err := SortRepositories(copied, tt.by); err != nil {
				t.Fatalf("SortRepositories: %v", err)
			}
			if names(copied) != tt.want {
				t.Fatalf("names = %q, want %q", names(copied), tt.want)
			}
		})
	}

	if err := SortRepositories(nil, "size"); err == nil {
		t.Fatal("expected invalid sort error")
	}
}

func TestReadNames(t *testing.T) {
	input := "# comment\n\n  alpha  \r\nbeta\n# another comment\ngamma\n"
	got, err := ReadNames(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ReadNames: %v", err)
	}
	want := "alpha,beta,gamma"
	if strings.Join(got, ",") != want {
		t.Fatalf("names = %v, want %s", got, want)
	}
}

func TestBuildInsights(t *testing.T) {
	now := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	repos := []github.Repository{
		repo("stale-old", func(r *github.Repository) {
			r.UpdatedAt = time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
		}),
		repo("active", func(r *github.Repository) {
			r.UpdatedAt = time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
			pushed := time.Date(2025, 5, 30, 0, 0, 0, 0, time.UTC)
			r.PushedAt = &pushed
		}),
		repo("archived", func(r *github.Repository) {
			r.Archived = true
			r.UpdatedAt = time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
		}),
		repo("forked", func(r *github.Repository) {
			r.Fork = true
			r.UpdatedAt = time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
		}),
		repo("empty", func(r *github.Repository) {
			r.Size = 0
			r.UpdatedAt = time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
		}),
		repo("my-app", nil),
		repo("my_app", nil),
		repo("frontend-api", nil),
		repo("frontend-web", nil),
		repo("backend-api", nil),
	}
	for i := range repos {
		if repos[i].Name != "stale-old" && repos[i].Name != "empty" {
			repos[i].UpdatedAt = time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
		}
	}

	insights := BuildInsights(repos, now, 365*24*time.Hour)

	if names(insights.Stale) != "stale-old" {
		t.Errorf("stale = %s", names(insights.Stale))
	}
	if names(insights.Archived) != "archived" {
		t.Errorf("archived = %s", names(insights.Archived))
	}
	if names(insights.Forks) != "forked" {
		t.Errorf("forks = %s", names(insights.Forks))
	}
	if names(insights.Empty) != "empty" {
		t.Errorf("empty = %s", names(insights.Empty))
	}

	groupNames := make([]string, len(insights.Similar))
	for i, group := range insights.Similar {
		groupNames[i] = group.Key
	}
	if strings.Join(groupNames, ",") != "frontend,myapp" {
		t.Errorf("similar groups = %v", groupNames)
	}
}

func TestInsightsUsesPushedAtForStaleness(t *testing.T) {
	now := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	pushed := time.Date(2025, 5, 20, 0, 0, 0, 0, time.UTC)
	repos := []github.Repository{
		repo("recent-push", func(r *github.Repository) {
			r.UpdatedAt = time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
			r.PushedAt = &pushed
		}),
	}

	insights := BuildInsights(repos, now, 365*24*time.Hour)
	if len(insights.Stale) != 0 {
		t.Fatalf("stale = %s, want none", names(insights.Stale))
	}
}

func TestInsightsDefaultStaleWindow(t *testing.T) {
	now := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	repos := []github.Repository{
		repo("old", func(r *github.Repository) {
			r.UpdatedAt = time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
		}),
	}
	insights := BuildInsights(repos, now, 0)
	if len(insights.Stale) != 1 {
		t.Fatalf("expected default stale window to catch old repo")
	}
}
