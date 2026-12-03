package cmd

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Falasefemi2/github-cleaner/internal/app"
)

func TestTypedConfirmation(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "exact word", input: "delete\n", want: true},
		{name: "case insensitive", input: "DELETE\n", want: true},
		{name: "surrounding whitespace", input: "  delete  \n", want: true},
		{name: "wrong word", input: "yes\n", want: false},
		{name: "extra words", input: "delete now\n", want: false},
		{name: "empty line", input: "\n", want: false},
		{name: "eof", input: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			confirm := typedConfirmation(strings.NewReader(tt.input), &out)
			got, err := confirm(context.Background(), app.DeletePlan{})
			if err != nil {
				t.Fatalf("confirm: %v", err)
			}
			if got != tt.want {
				t.Fatalf("confirm = %v, want %v", got, tt.want)
			}
			if !strings.Contains(out.String(), "delete") {
				t.Fatalf("prompt = %q", out.String())
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failure")
}

func TestTypedConfirmationReadError(t *testing.T) {
	confirm := typedConfirmation(failingReader{}, &bytes.Buffer{})
	if _, err := confirm(context.Background(), app.DeletePlan{}); err == nil {
		t.Fatal("expected read error")
	}
}

func TestRootCommandTree(t *testing.T) {
	root := NewRootCmd()
	for _, name := range []string{"auth", "list", "search", "delete", "export", "interactive", "insights"} {
		if _, _, err := root.Find([]string{name}); err != nil {
			t.Errorf("command %q not found: %v", name, err)
		}
	}
}

func TestDeleteCommandFlags(t *testing.T) {
	root := NewRootCmd()
	deleteCmd, _, err := root.Find([]string{"delete"})
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"file", "execute", "dry-run", "yes", "concurrency"} {
		if deleteCmd.Flags().Lookup(flag) == nil {
			t.Errorf("missing --%s flag", flag)
		}
	}
}

func TestDeleteFlagValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "execute and dry run",
			args: []string{"repo", "--execute", "--dry-run"},
			want: "cannot be combined",
		},
		{
			name: "yes without execute",
			args: []string{"repo", "--yes"},
			want: "--yes requires --execute",
		},
		{name: "no names", args: nil, want: "no repository names supplied"},
		{
			name: "invalid concurrency",
			args: []string{"repo", "--concurrency", "0"},
			want: "--concurrency must be at least 1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := NewRootCmd()
			root.SetArgs(append([]string{"delete"}, tt.args...))
			err := root.ExecuteContext(context.Background())
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
