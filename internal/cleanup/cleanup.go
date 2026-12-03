package cleanup

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

// Filter narrows a repository list. Empty string means "no restriction".
type Filter struct {
	Query      string
	NameOnly   bool
	Visibility string // all, public, private, internal
	Archived   string // any, yes, no
	Fork       string // any, yes, no
}

// Validate checks the filter's enum values.
func (f Filter) Validate() error {
	switch strings.ToLower(strings.TrimSpace(f.Visibility)) {
	case "", "all", "public", "private", "internal":
	default:
		return fmt.Errorf(
			"invalid visibility %q: expected all, public, private, or internal",
			f.Visibility,
		)
	}
	if _, err := parseTriState(f.Archived); err != nil {
		return fmt.Errorf("invalid archived filter: %w", err)
	}
	if _, err := parseTriState(f.Fork); err != nil {
		return fmt.Errorf("invalid fork filter: %w", err)
	}
	return nil
}

// FilterRepositories applies a validated filter. Results keep their input order.
func FilterRepositories(repos []github.Repository, f Filter) ([]github.Repository, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}

	visibility := strings.ToLower(strings.TrimSpace(f.Visibility))
	archived, _ := parseTriState(f.Archived)
	fork, _ := parseTriState(f.Fork)
	query := strings.ToLower(strings.TrimSpace(f.Query))

	out := make([]github.Repository, 0, len(repos))
	for _, repo := range repos {
		if visibility != "" && visibility != "all" && repo.VisibilityLabel() != visibility {
			continue
		}
		if archived == triYes && !repo.Archived {
			continue
		}
		if archived == triNo && repo.Archived {
			continue
		}
		if fork == triYes && !repo.Fork {
			continue
		}
		if fork == triNo && repo.Fork {
			continue
		}
		if query != "" {
			name := strings.ToLower(repo.Name)
			if !strings.Contains(name, query) {
				if f.NameOnly || !strings.Contains(strings.ToLower(repo.Description), query) {
					continue
				}
			}
		}
		out = append(out, repo)
	}
	return out, nil
}

// SortRepositories sorts by name (ascending), updated, or created (newest
// first). Ties are broken by name.
func SortRepositories(repos []github.Repository, by string) error {
	switch strings.ToLower(strings.TrimSpace(by)) {
	case "", "name":
		sort.SliceStable(repos, func(i, j int) bool {
			return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
		})
	case "updated":
		sort.SliceStable(repos, func(i, j int) bool {
			a, b := repos[i].LastActivity(), repos[j].LastActivity()
			if a.Equal(b) {
				return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
			}
			return a.After(b)
		})
	case "created":
		sort.SliceStable(repos, func(i, j int) bool {
			if repos[i].CreatedAt.Equal(repos[j].CreatedAt) {
				return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
			}
			return repos[i].CreatedAt.After(repos[j].CreatedAt)
		})
	default:
		return fmt.Errorf("invalid sort %q: expected name, updated, or created", by)
	}
	return nil
}

// NameGroup is a set of repositories whose names look related.
type NameGroup struct {
	Key          string
	Repositories []github.Repository
}

// Insights are non-destructive cleanup suggestions. Nothing here should ever
// trigger an automatic deletion.
type Insights struct {
	Stale    []github.Repository
	Archived []github.Repository
	Forks    []github.Repository
	Empty    []github.Repository
	Similar  []NameGroup
}

// BuildInsights groups repositories by common review criteria.
func BuildInsights(repos []github.Repository, now time.Time, staleAfter time.Duration) Insights {
	if staleAfter <= 0 {
		staleAfter = 365 * 24 * time.Hour
	}
	cutoff := now.Add(-staleAfter)

	var insights Insights
	for _, repo := range repos {
		if repo.LastActivity().Before(cutoff) {
			insights.Stale = append(insights.Stale, repo)
		}
		if repo.Archived {
			insights.Archived = append(insights.Archived, repo)
		}
		if repo.Fork {
			insights.Forks = append(insights.Forks, repo)
		}
		if repo.IsEmpty() {
			insights.Empty = append(insights.Empty, repo)
		}
	}

	sortByOldest(insights.Stale)
	sortByName(insights.Archived)
	sortByName(insights.Forks)
	sortByName(insights.Empty)
	insights.Similar = similarNames(repos)
	return insights
}

func similarNames(repos []github.Repository) []NameGroup {
	groups := make(map[string][]github.Repository)

	for _, repo := range repos {
		normalized := normalizeName(repo.Name)
		if normalized == "" {
			continue
		}
		key := "normalized:" + normalized
		groups[key] = append(groups[key], repo)
	}

	for _, repo := range repos {
		prefix := namePrefix(repo.Name)
		if prefix == "" {
			continue
		}
		key := "prefix:" + prefix
		groups[key] = append(groups[key], repo)
	}

	out := make([]NameGroup, 0, len(groups))
	for key, group := range groups {
		if len(group) < 2 {
			continue
		}
		sortByName(group)
		out = append(
			out,
			NameGroup{
				Key:          strings.TrimPrefix(strings.TrimPrefix(key, "normalized:"), "prefix:"),
				Repositories: group,
			},
		)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func normalizeName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func namePrefix(name string) string {
	lower := strings.ToLower(name)
	index := strings.IndexAny(lower, "-_. ")
	if index < 0 {
		return ""
	}
	prefix := lower[:index]
	if len(prefix) < 4 {
		return ""
	}
	return prefix
}

func sortByName(repos []github.Repository) {
	sort.SliceStable(repos, func(i, j int) bool {
		return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
	})
}

func sortByOldest(repos []github.Repository) {
	sort.SliceStable(repos, func(i, j int) bool {
		a, b := repos[i].LastActivity(), repos[j].LastActivity()
		if a.Equal(b) {
			return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
		}
		return a.Before(b)
	})
}

type triState int

const (
	triAny triState = iota
	triYes
	triNo
)

func parseTriState(value string) (triState, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "any", "all":
		return triAny, nil
	case "yes", "true", "1", "only":
		return triYes, nil
	case "no", "false", "0":
		return triNo, nil
	default:
		return triAny, errors.New("expected any, yes, or no")
	}
}

// ReadNames reads repository names from a file, ignoring blank lines and lines
// beginning with '#'. Each remaining line is trimmed and returned in order.
func ReadNames(r io.Reader) ([]string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var names []string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		names = append(names, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read repository names: %w", err)
	}
	return names, nil
}
