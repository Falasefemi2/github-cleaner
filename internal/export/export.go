package export

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

// Record is the stable export schema. It intentionally does not expose API
// fields that are irrelevant to cleanup decisions.
type Record struct {
	Name          string     `json:"name"`
	FullName      string     `json:"full_name"`
	Description   string     `json:"description"`
	Visibility    string     `json:"visibility"`
	URL           string     `json:"url"`
	Archived      bool       `json:"archived"`
	Fork          bool       `json:"fork"`
	Empty         bool       `json:"empty"`
	Language      string     `json:"language"`
	SizeKB        int        `json:"size_kb"`
	DefaultBranch string     `json:"default_branch"`
	Stars         int        `json:"stars"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	LastActivity  time.Time  `json:"last_activity"`
	PushedAt      *time.Time `json:"pushed_at,omitempty"`
}

// Records converts repositories into export records, preserving order.
func Records(repos []github.Repository) []Record {
	records := make([]Record, 0, len(repos))
	for _, repo := range repos {
		records = append(records, Record{
			Name:          repo.Name,
			FullName:      repo.FullName,
			Description:   repo.Description,
			Visibility:    repo.VisibilityLabel(),
			URL:           repo.HTMLURL,
			Archived:      repo.Archived,
			Fork:          repo.Fork,
			Empty:         repo.IsEmpty(),
			Language:      repo.Language,
			SizeKB:        repo.Size,
			DefaultBranch: repo.DefaultBranch,
			Stars:         repo.StargazersCount,
			CreatedAt:     repo.CreatedAt,
			UpdatedAt:     repo.UpdatedAt,
			LastActivity:  repo.LastActivity(),
			PushedAt:      repo.PushedAt,
		})
	}
	return records
}

// Write exports repositories as CSV or JSON.
func Write(w io.Writer, format string, repos []github.Repository) error {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "csv":
		return writeCSV(w, repos)
	case "json":
		return writeJSON(w, repos)
	default:
		return fmt.Errorf("unsupported export format %q: expected csv or json", format)
	}
}

func writeCSV(w io.Writer, repos []github.Repository) error {
	cw := csv.NewWriter(w)
	header := []string{
		"name", "full_name", "description", "visibility", "url", "archived",
		"fork", "empty", "language", "size_kb", "default_branch", "stars",
		"created_at", "updated_at", "last_activity", "pushed_at",
	}
	if err := cw.Write(header); err != nil {
		return fmt.Errorf("write CSV header: %w", err)
	}

	for _, repo := range repos {
		pushed := ""
		if repo.PushedAt != nil {
			pushed = repo.PushedAt.UTC().Format(time.RFC3339)
		}
		row := []string{
			repo.Name,
			repo.FullName,
			repo.Description,
			repo.VisibilityLabel(),
			repo.HTMLURL,
			strconv.FormatBool(repo.Archived),
			strconv.FormatBool(repo.Fork),
			strconv.FormatBool(repo.IsEmpty()),
			repo.Language,
			strconv.Itoa(repo.Size),
			repo.DefaultBranch,
			strconv.Itoa(repo.StargazersCount),
			repo.CreatedAt.UTC().Format(time.RFC3339),
			repo.UpdatedAt.UTC().Format(time.RFC3339),
			repo.LastActivity().UTC().Format(time.RFC3339),
			pushed,
		}
		if err := cw.Write(row); err != nil {
			return fmt.Errorf("write CSV row for %s: %w", repo.Name, err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("flush CSV: %w", err)
	}
	return nil
}

func writeJSON(w io.Writer, repos []github.Repository) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(Records(repos)); err != nil {
		return fmt.Errorf("write JSON: %w", err)
	}
	return nil
}
