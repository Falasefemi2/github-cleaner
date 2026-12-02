package github

import (
	"strings"
	"time"
)

// Owner is the account a repository belongs to.
type Owner struct {
	Login string `json:"login"`
}

// Repository is the subset of the GitHub repository payload used by this tool.
type Repository struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	FullName        string     `json:"full_name"`
	Owner           Owner      `json:"owner"`
	Description     string     `json:"description"`
	Private         bool       `json:"private"`
	Visibility      string     `json:"visibility"`
	HTMLURL         string     `json:"html_url"`
	Archived        bool       `json:"archived"`
	Disabled        bool       `json:"disabled"`
	Fork            bool       `json:"fork"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	PushedAt        *time.Time `json:"pushed_at"`
	Size            int        `json:"size"`
	Language        string     `json:"language"`
	DefaultBranch   string     `json:"default_branch"`
	StargazersCount int        `json:"stargazers_count"`
	ForksCount      int        `json:"forks_count"`
	OpenIssuesCount int        `json:"open_issues_count"`
	Topics          []string   `json:"topics"`
}

// VisibilityLabel returns a normalized visibility string. The REST API exposes
// both a boolean and a visibility field depending on the endpoint/version, so
// fall back to the boolean when necessary.
func (r Repository) VisibilityLabel() string {
	if v := strings.ToLower(strings.TrimSpace(r.Visibility)); v != "" {
		return v
	}
	if r.Private {
		return "private"
	}
	return "public"
}

// IsEmpty reports whether GitHub considers the repository empty (size 0 KB).
// This is a heuristic: a repository containing only an empty commit can also
// report size 0.
func (r Repository) IsEmpty() bool {
	return r.Size == 0
}

// LastActivity is the most recent of the repository's update and push times.
func (r Repository) LastActivity() time.Time {
	last := r.UpdatedAt
	if r.PushedAt != nil && r.PushedAt.After(last) {
		last = *r.PushedAt
	}
	return last
}
