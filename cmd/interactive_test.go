package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestRequireTerminalRejectsPipes(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdin pipe: %v", err)
	}
	defer inR.Close()
	defer inW.Close()

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdout pipe: %v", err)
	}
	defer outR.Close()
	defer outW.Close()

	err = requireTerminal(inR, outW)
	if err == nil {
		t.Fatal("expected an error for piped stdin and stdout")
	}
	msg := err.Error()
	for _, want := range []string{"real terminal", "stdin and stdout are", "list, search, export, or delete"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
}

func TestRequireTerminalRejectsNonFiles(t *testing.T) {
	err := requireTerminal(strings.NewReader("q"), &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected an error for non-file streams")
	}
	if !strings.Contains(err.Error(), "stdin and stdout are") {
		t.Errorf("error = %q, want both streams named", err)
	}
}

func TestRequireTerminalAcceptsRealTTY(t *testing.T) {
	in, out, err := tea.OpenTTY()
	if err != nil {
		t.Skipf("no terminal available: %v", err)
	}
	defer in.Close()
	defer out.Close()

	if err := requireTerminal(in, out); err != nil {
		t.Fatalf("requireTerminal rejected a real terminal: %v", err)
	}
}
