package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

func sampleRepo() github.Repository {
	pushed := time.Date(2024, 6, 2, 0, 0, 0, 0, time.UTC)
	return github.Repository{
		Name:            "my-app",
		FullName:        "Falasefemi2/my-app",
		Owner:           github.Owner{Login: "Falasefemi2"},
		Description:     "An app, with commas\nand a newline",
		Private:         true,
		Visibility:      "private",
		HTMLURL:         "https://github.com/Falasefemi2/my-app",
		Archived:        true,
		Fork:            true,
		Size:            0,
		Language:        "Go",
		DefaultBranch:   "main",
		StargazersCount: 7,
		CreatedAt:       time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC),
		UpdatedAt:       time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC),
		PushedAt:        &pushed,
	}
}

func TestWriteCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, "csv", []github.Repository{sampleRepo()}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if len(rows[0]) != 16 {
		t.Fatalf("header columns = %d, want 16", len(rows[0]))
	}

	header := strings.Join(rows[0], ",")
	for _, column := range []string{"name", "visibility", "url", "archived", "fork", "created_at", "updated_at"} {
		if !strings.Contains(header, column) {
			t.Errorf("header missing %q: %s", column, header)
		}
	}

	row := rows[1]
	got := map[string]string{}
	for i, column := range rows[0] {
		got[column] = row[i]
	}
	checks := map[string]string{
		"name":           "my-app",
		"full_name":      "Falasefemi2/my-app",
		"visibility":     "private",
		"archived":       "true",
		"fork":           "true",
		"empty":          "true",
		"size_kb":        "0",
		"stars":          "7",
		"default_branch": "main",
	}
	for key, want := range checks {
		if got[key] != want {
			t.Errorf("%s = %q, want %q", key, got[key], want)
		}
	}
	if got["description"] != sampleRepo().Description {
		t.Errorf("description = %q", got["description"])
	}
}

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, "json", []github.Repository{sampleRepo()}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	var records []Record
	if err := json.Unmarshal(buf.Bytes(), &records); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	record := records[0]
	if record.Name != "my-app" || record.Visibility != "private" {
		t.Fatalf("record = %+v", record)
	}
	if !record.Archived || !record.Fork || !record.Empty {
		t.Fatalf("flags = %+v", record)
	}
	if record.PushedAt == nil || !record.PushedAt.Equal(*sampleRepo().PushedAt) {
		t.Fatalf("PushedAt = %v", record.PushedAt)
	}
	if record.URL != "https://github.com/Falasefemi2/my-app" {
		t.Fatalf("URL = %q", record.URL)
	}
}

func TestWriteEmptyJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, "json", nil); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if strings.TrimSpace(buf.String()) != "[]" {
		t.Fatalf("output = %q, want []", buf.String())
	}
}

func TestWriteEmptyCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, "csv", nil); err != nil {
		t.Fatalf("Write: %v", err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want header only", len(rows))
	}
}

func TestWriteUnsupportedFormat(t *testing.T) {
	if err := Write(&bytes.Buffer{}, "yaml", nil); err == nil {
		t.Fatal("expected unsupported format error")
	}
}
