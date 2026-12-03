package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

type fakeAPI struct {
	repos         []github.Repository
	deleted       []string
	getErr        error
	deleteErr     map[string]error
	ownerOverride string
	getCalls      int
}

func (f *fakeAPI) GetRepository(_ context.Context, owner, name string) (github.Repository, error) {
	f.getCalls++
	if f.getErr != nil {
		return github.Repository{}, f.getErr
	}
	for _, repo := range f.repos {
		if strings.EqualFold(repo.Name, name) {
			if f.ownerOverride != "" {
				repo.Owner.Login = f.ownerOverride
			}
			return repo, nil
		}
	}
	return github.Repository{}, github.ErrNotFound
}

func (f *fakeAPI) DeleteRepository(_ context.Context, _ string, name string) error {
	f.deleted = append(f.deleted, name)
	if f.deleteErr != nil {
		return f.deleteErr[name]
	}
	return nil
}

func testRepo(name string) github.Repository {
	return github.Repository{
		Name:        name,
		FullName:    "Falasefemi2/" + name,
		Owner:       github.Owner{Login: "Falasefemi2"},
		Description: "description for " + name,
		Visibility:  "public",
		HTMLURL:     "https://github.com/Falasefemi2/" + name,
	}
}

func newTestModel(t *testing.T, opts Options) Model {
	t.Helper()
	if opts.Owner == "" {
		opts.Owner = "Falasefemi2"
	}
	if opts.Context == nil {
		opts.Context = context.Background()
	}
	m, err := NewModel(opts)
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return updated.(Model)
}

func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func keySpecial(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func keySpace() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
}

func press(t *testing.T, m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(msg)
	next, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update returned %T", updated)
	}
	return next, cmd
}

func TestNewModelValidation(t *testing.T) {
	if _, err := NewModel(Options{}); err == nil {
		t.Fatal("expected owner validation error")
	}
	if _, err := NewModel(Options{Owner: "Falasefemi2", DryRun: false}); err == nil {
		t.Fatal("expected live mode client validation error")
	}
	if _, err := NewModel(Options{Owner: "Falasefemi2", DryRun: true}); err != nil {
		t.Fatalf("dry run without client should work: %v", err)
	}
}

func TestSearchAndSelection(t *testing.T) {
	m := newTestModel(t, Options{
		Repositories: []github.Repository{
			testRepo("alpha"),
			testRepo("beta"),
			testRepo("frontend-app"),
		},
		DryRun: true,
	})

	m, _ = press(t, m, keyRune('/'))
	if m.mode != modeSearch {
		t.Fatalf("mode = %v, want search", m.mode)
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyExtended, Text: "front"})
	if m.query != "front" {
		t.Fatalf("query = %q", m.query)
	}
	if len(m.visible) != 1 || m.visible[0].Name != "frontend-app" {
		t.Fatalf("visible = %v", m.visible)
	}

	m, _ = press(t, m, keySpecial(tea.KeyEnter))
	if m.mode != modeList {
		t.Fatalf("mode = %v, want list", m.mode)
	}
	m, _ = press(t, m, keySpace())
	if !m.selected["frontend-app"] {
		t.Fatal("space did not select current repository")
	}

	m, _ = press(t, m, keyRune('a'))
	if len(m.selected) != 1 {
		t.Fatalf("selected = %v", m.selected)
	}
	m, _ = press(t, m, keyRune('c'))
	if len(m.selected) != 0 {
		t.Fatalf("selected = %v", m.selected)
	}

	m, _ = press(t, m, keySpecial(tea.KeyEsc))
	if m.query != "" || len(m.visible) != 3 {
		t.Fatalf("escape did not clear search: query=%q visible=%d", m.query, len(m.visible))
	}
}

func TestSearchBackspace(t *testing.T) {
	m := newTestModel(t, Options{
		Repositories: []github.Repository{testRepo("alpha")},
		DryRun:       true,
	})
	m, _ = press(t, m, keyRune('/'))
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyExtended, Text: "front"})
	m, _ = press(t, m, keySpecial(tea.KeyBackspace))
	if m.query != "fron" {
		t.Fatalf("query = %q", m.query)
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if m.query != "" {
		t.Fatalf("query = %q", m.query)
	}
}

func TestDetailsAndToggle(t *testing.T) {
	m := newTestModel(t, Options{
		Repositories: []github.Repository{testRepo("alpha"), testRepo("beta")},
		DryRun:       true,
	})

	m, _ = press(t, m, keySpecial(tea.KeyEnter))
	if m.mode != modeDetails || m.details == nil || m.details.Name != "alpha" {
		t.Fatalf("details mode not opened: %+v", m.details)
	}
	content := m.View().Content
	for _, want := range []string{"alpha", "https://github.com/Falasefemi2/alpha", "Visibility"} {
		if !strings.Contains(content, want) {
			t.Errorf("details view missing %q", want)
		}
	}

	m, _ = press(t, m, keySpace())
	if !m.selected["alpha"] {
		t.Fatal("space in details did not select")
	}
	m, _ = press(t, m, keySpecial(tea.KeyEsc))
	if m.mode != modeList {
		t.Fatalf("mode = %v, want list", m.mode)
	}
}

func TestDryRunConfirmationNeverCallsAPI(t *testing.T) {
	m := newTestModel(t, Options{
		Repositories: []github.Repository{testRepo("alpha"), testRepo("beta")},
		DryRun:       true,
	})

	m, _ = press(t, m, keyRune('a'))
	m, _ = press(t, m, keyRune('d'))
	if m.mode != modeConfirm || len(m.confirm) != 2 {
		t.Fatalf("confirm mode not opened: mode=%v confirm=%d", m.mode, len(m.confirm))
	}
	if !strings.Contains(m.View().Content, "DRY RUN: No repository will be deleted.") {
		t.Fatal("confirm view does not state dry run")
	}

	m, cmd := press(t, m, keyRune('y'))
	if cmd != nil {
		t.Fatal("dry run must not schedule a delete command")
	}
	if m.mode != modeResults {
		t.Fatalf("mode = %v, want results", m.mode)
	}
	if len(m.results) != 2 || !m.results[0].DryRun {
		t.Fatalf("results = %+v", m.results)
	}
	if len(m.all) != 2 {
		t.Fatalf("dry run removed repositories: %d", len(m.all))
	}
}

func TestConfirmCancel(t *testing.T) {
	m := newTestModel(t, Options{
		Repositories: []github.Repository{testRepo("alpha")},
		DryRun:       true,
	})
	m, _ = press(t, m, keySpace())
	m, _ = press(t, m, keyRune('d'))
	m, _ = press(t, m, keyRune('n'))
	if m.mode != modeList {
		t.Fatalf("mode = %v", m.mode)
	}
	if !strings.Contains(m.status, "cancelled") {
		t.Fatalf("status = %q", m.status)
	}
	if len(m.all) != 1 {
		t.Fatal("cancel changed repositories")
	}
}

func TestLiveDeletion(t *testing.T) {
	client := &fakeAPI{
		repos: []github.Repository{testRepo("alpha"), testRepo("beta"), testRepo("gamma")},
	}
	m := newTestModel(t, Options{
		Repositories: client.repos,
		Client:       client,
		DryRun:       false,
	})

	m, _ = press(t, m, keySpace())
	m, _ = press(t, m, keySpecial(tea.KeyDown))
	m, _ = press(t, m, keySpace())
	m, _ = press(t, m, keyRune('d'))
	if len(m.confirm) != 2 {
		t.Fatalf("confirm = %d, want 2", len(m.confirm))
	}

	m, cmd := press(t, m, keyRune('y'))
	if cmd == nil {
		t.Fatal("expected delete command")
	}
	if m.mode != modeDeleting {
		t.Fatalf("mode = %v, want deleting", m.mode)
	}

	msg := cmd()
	m, _ = pressMsg(t, m, msg)
	if m.mode != modeResults {
		t.Fatalf("mode = %v, want results", m.mode)
	}
	if got := strings.Join(client.deleted, ","); got != "alpha,beta" {
		t.Fatalf("deleted = %s", got)
	}
	if len(m.all) != 1 || m.all[0].Name != "gamma" {
		t.Fatalf("all = %+v", m.all)
	}
	if len(m.selected) != 0 {
		t.Fatalf("selection = %v", m.selected)
	}
	if !strings.Contains(m.View().Content, "DELETED") {
		t.Fatal("results view missing DELETED")
	}
}

func TestLiveDeletionFailureKeepsRepository(t *testing.T) {
	client := &fakeAPI{
		repos:     []github.Repository{testRepo("alpha"), testRepo("beta")},
		deleteErr: map[string]error{"beta": errors.New("permission denied")},
	}
	m := newTestModel(t, Options{
		Repositories: client.repos,
		Client:       client,
		DryRun:       false,
	})

	m, _ = press(t, m, keyRune('a'))
	m, _ = press(t, m, keyRune('d'))
	m, cmd := press(t, m, keyRune('y'))
	m, _ = pressMsg(t, m, cmd())

	if len(m.all) != 1 || m.all[0].Name != "beta" {
		t.Fatalf("failed deletion removed repository: %+v", m.all)
	}
	if !strings.Contains(m.View().Content, "permission denied") {
		t.Fatal("results view missing error")
	}
}

func TestOwnershipChangeBlocksDeletion(t *testing.T) {
	client := &fakeAPI{
		repos:         []github.Repository{testRepo("alpha")},
		ownerOverride: "someone-else",
	}
	m := newTestModel(t, Options{
		Repositories: client.repos,
		Client:       client,
		DryRun:       false,
	})

	m, _ = press(t, m, keySpace())
	m, _ = press(t, m, keyRune('d'))
	m, cmd := press(t, m, keyRune('y'))
	m, _ = pressMsg(t, m, cmd())

	if len(client.deleted) != 0 {
		t.Fatalf("deleted after ownership change: %v", client.deleted)
	}
	if len(m.results) != 1 || m.results[0].Err == nil ||
		!strings.Contains(m.results[0].Err.Error(), "now owned by") {
		t.Fatalf("results = %+v", m.results)
	}
}

func TestHiddenSelectionIsReported(t *testing.T) {
	m := newTestModel(t, Options{
		Repositories: []github.Repository{testRepo("alpha"), testRepo("beta")},
		DryRun:       true,
	})

	m, _ = press(t, m, keySpace()) // select alpha
	m, _ = press(t, m, keyRune('/'))
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyExtended, Text: "beta"})
	m, _ = press(t, m, keySpecial(tea.KeyEnter))
	m, _ = press(t, m, keyRune('d'))

	if len(m.confirm) != 1 || m.confirm[0].Name != "alpha" {
		t.Fatalf("confirm = %+v", m.confirm)
	}
	if hidden := m.hiddenSelected(); hidden != 1 {
		t.Fatalf("hidden = %d", hidden)
	}
	if !strings.Contains(m.View().Content, "hidden by the current search filter") {
		t.Fatal("confirm view does not warn about hidden selection")
	}
}

func TestHelpToggle(t *testing.T) {
	m := newTestModel(
		t,
		Options{Repositories: []github.Repository{testRepo("alpha")}, DryRun: true},
	)
	m, _ = press(t, m, keyRune('?'))
	if !m.help {
		t.Fatal("help not shown")
	}
	if !strings.Contains(m.View().Content, "interactive help") {
		t.Fatal("help content missing")
	}
	m, _ = press(t, m, keyRune('?'))
	if m.help {
		t.Fatal("help not closed")
	}
}

func TestNavigationBounds(t *testing.T) {
	repos := make([]github.Repository, 50)
	for i := range repos {
		repos[i] = testRepo(fmt.Sprintf("repo-%02d", i))
	}
	m := newTestModel(t, Options{Repositories: repos, DryRun: true})
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
	m = updated.(Model)

	m, _ = press(t, m, keySpecial(tea.KeyUp))
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", m.cursor)
	}
	m, _ = press(t, m, keySpecial(tea.KeyEnd))
	if m.cursor != len(m.visible)-1 {
		t.Fatalf("cursor = %d, want %d", m.cursor, len(m.visible)-1)
	}
	m, _ = press(t, m, keySpecial(tea.KeyDown))
	if m.cursor != len(m.visible)-1 {
		t.Fatalf("cursor moved past end: %d", m.cursor)
	}
	m, _ = press(t, m, keySpecial(tea.KeyHome))
	if m.cursor != 0 {
		t.Fatalf("cursor = %d", m.cursor)
	}
}

func pressMsg(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(msg)
	next, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update returned %T", updated)
	}
	return next, cmd
}
