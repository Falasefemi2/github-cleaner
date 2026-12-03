// Package tui implements the Bubble Tea interactive repository browser.
package tui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

// API is the GitHub operations the interactive model needs.
type API interface {
	GetRepository(ctx context.Context, owner, name string) (github.Repository, error)
	DeleteRepository(ctx context.Context, owner, name string) error
}

// Options configures a Model.
type Options struct {
	Repositories []github.Repository
	Client       API
	Owner        string
	DryRun       bool
	Concurrency  int
	Context      context.Context
}

// Result is one deletion outcome.
type Result struct {
	Name   string
	DryRun bool
	Err    error
}

type mode int

const (
	modeList mode = iota
	modeSearch
	modeDetails
	modeConfirm
	modeDeleting
	modeResults
)

// Model is the Bubble Tea model.
type Model struct {
	opts Options
	ctx  context.Context

	all      []github.Repository
	visible  []github.Repository
	cursor   int
	query    string
	selected map[string]bool

	mode    mode
	help    bool
	details *github.Repository
	confirm []github.Repository
	results []Result

	width  int
	height int

	status    string
	statusErr bool
}

type deleteFinishedMsg struct {
	results []Result
}

// NewModel validates options and returns an interactive model.
func NewModel(opts Options) (Model, error) {
	if strings.TrimSpace(opts.Owner) == "" {
		return Model{}, errors.New("tui: owner is required")
	}
	if !opts.DryRun && opts.Client == nil {
		return Model{}, errors.New("tui: live mode requires a GitHub client")
	}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	repos := append([]github.Repository(nil), opts.Repositories...)
	sort.SliceStable(repos, func(i, j int) bool {
		return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
	})

	m := Model{
		opts:     opts,
		ctx:      ctx,
		all:      repos,
		selected: make(map[string]bool),
		width:    100,
		height:   30,
	}
	m.recompute()
	return m, nil
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if msg.Width > 0 {
			m.width = msg.Width
		}
		if msg.Height > 0 {
			m.height = msg.Height
		}
		return m, nil

	case deleteFinishedMsg:
		m.deletingDone(msg.results)
		return m, nil

	case tea.PasteMsg:
		if m.mode == modeSearch {
			m.query += printable(msg.Content)
			m.recompute()
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.help {
		switch key {
		case "?", "esc", "q", "enter":
			m.help = false
		}
		return m, nil
	}

	if key == "q" && m.mode != modeSearch && m.mode != modeConfirm && m.mode != modeDeleting {
		return m, tea.Quit
	}

	switch m.mode {
	case modeSearch:
		return m.handleSearchKey(msg, key)
	case modeDetails:
		return m.handleDetailsKey(msg, key)
	case modeConfirm:
		return m.handleConfirmKey(key)
	case modeDeleting:
		return m, nil
	case modeResults:
		return m.handleResultsKey(key)
	default:
		return m.handleListKey(msg, key)
	}
}

func (m Model) handleListKey(_ tea.KeyPressMsg, key string) (Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup", "ctrl+b":
		m.moveCursor(-m.pageSize())
	case "pgdown", "ctrl+f":
		m.moveCursor(m.pageSize())
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		if len(m.visible) > 0 {
			m.cursor = len(m.visible) - 1
		}
	case " ", "space":
		m.toggleCurrent()
	case "a":
		for _, repo := range m.visible {
			m.selected[selectionKey(repo)] = true
		}
		m.setStatus(fmt.Sprintf("Selected %d repositories.", len(m.selected)), false)
	case "c":
		m.selected = make(map[string]bool)
		m.setStatus("Selection cleared.", false)
	case "/":
		m.mode = modeSearch
		m.status = ""
	case "esc":
		if m.query != "" {
			m.query = ""
			m.recompute()
			m.setStatus("Search cleared.", false)
		}
	case "enter":
		if repo, ok := m.current(); ok {
			copied := repo
			m.details = &copied
			m.mode = modeDetails
		}
	case "d":
		selected := m.selectedRepositories()
		if len(selected) == 0 {
			m.setStatus("Select repositories with space before deleting.", true)
			return m, nil
		}
		m.confirm = selected
		m.mode = modeConfirm
		m.status = ""
	case "?":
		m.help = true
	}
	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyPressMsg, key string) (Model, tea.Cmd) {
	switch key {
	case "esc", "enter":
		m.mode = modeList
		return m, nil
	case "up", "ctrl+p":
		m.moveCursor(-1)
		return m, nil
	case "down", "ctrl+n":
		m.moveCursor(1)
		return m, nil
	case "backspace", "ctrl+h":
		if m.query != "" {
			runes := []rune(m.query)
			m.query = string(runes[:len(runes)-1])
			m.recompute()
		}
		return m, nil
	case "ctrl+u":
		m.query = ""
		m.recompute()
		return m, nil
	}

	if text := printable(msg.Text); text != "" {
		m.query += text
		m.recompute()
	}
	return m, nil
}

func (m Model) handleDetailsKey(_ tea.KeyPressMsg, key string) (Model, tea.Cmd) {
	switch key {
	case "esc", "enter":
		m.mode = modeList
		m.details = nil
	case " ", "space":
		if repo, ok := m.current(); ok {
			m.selected[selectionKey(repo)] = !m.selected[selectionKey(repo)]
			if m.selected[selectionKey(repo)] {
				m.setStatus(fmt.Sprintf("Selected %s.", repo.Name), false)
			} else {
				m.setStatus(fmt.Sprintf("Removed %s from selection.", repo.Name), false)
			}
		}
	}
	return m, nil
}

func (m Model) handleConfirmKey(key string) (Model, tea.Cmd) {
	switch key {
	case "y":
		if m.opts.DryRun {
			results := make([]Result, 0, len(m.confirm))
			for _, repo := range m.confirm {
				results = append(results, Result{Name: repo.Name, DryRun: true})
			}
			m.deletingDone(results)
			return m, nil
		}
		m.mode = modeDeleting
		return m, m.deleteCmd(m.confirm)
	case "n", "esc", "q":
		m.mode = modeList
		m.confirm = nil
		m.setStatus("Deletion cancelled. Nothing was deleted.", false)
	}
	return m, nil
}

func (m Model) handleResultsKey(key string) (Model, tea.Cmd) {
	switch key {
	case "enter", "esc":
		m.mode = modeList
		m.results = nil
	}
	return m, nil
}

func (m *Model) deletingDone(results []Result) {
	m.results = results
	m.mode = modeResults
	m.status = ""

	deleted := make(map[string]bool)
	for _, result := range results {
		if result.Err == nil && !result.DryRun {
			deleted[strings.ToLower(result.Name)] = true
		}
	}
	if len(deleted) > 0 {
		kept := make([]github.Repository, 0, len(m.all))
		for _, repo := range m.all {
			if !deleted[strings.ToLower(repo.Name)] {
				kept = append(kept, repo)
			}
		}
		m.all = kept
		for key := range deleted {
			delete(m.selected, key)
		}
	}
	m.confirm = nil
	m.recompute()
}

func (m Model) deleteCmd(targets []github.Repository) tea.Cmd {
	client := m.opts.Client
	owner := m.opts.Owner
	ctx := m.ctx

	return func() tea.Msg {
		results := make([]Result, 0, len(targets))
		resultsByIndex := make([]Result, len(targets))
		workers := m.opts.Concurrency
		if workers <= 0 {
			workers = 1
		}
		if workers > len(targets) {
			workers = len(targets)
		}
		jobs := make(chan int)
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for index := range jobs {
					target := targets[index]
					resultsByIndex[index] = Result{Name: target.Name}
					if err := ctx.Err(); err != nil {
						resultsByIndex[index].Err = err
						continue
					}

					fresh, err := client.GetRepository(ctx, owner, target.Name)
					if err != nil {
						resultsByIndex[index].Err = fmt.Errorf("ownership check failed: %w", err)
						continue
					}
					if !strings.EqualFold(fresh.Owner.Login, owner) {
						resultsByIndex[index].Err = fmt.Errorf(
							"refusing to delete: repository is now owned by %q",
							fresh.Owner.Login,
						)
						continue
					}
					if !strings.EqualFold(fresh.Name, target.Name) {
						resultsByIndex[index].Err = fmt.Errorf(
							"refusing to delete: repository name changed to %q",
							fresh.Name,
						)
						continue
					}
					resultsByIndex[index].Err = client.DeleteRepository(ctx, owner, fresh.Name)
				}
			}()
		}
		for index := range targets {
			jobs <- index
		}
		close(jobs)
		wg.Wait()
		results = append(results, resultsByIndex...)
		return deleteFinishedMsg{results: results}
	}
}

func (m *Model) recompute() {
	query := strings.ToLower(strings.TrimSpace(m.query))
	m.visible = make([]github.Repository, 0, len(m.all))
	for _, repo := range m.all {
		if query != "" {
			if !strings.Contains(strings.ToLower(repo.Name), query) &&
				!strings.Contains(strings.ToLower(repo.Description), query) {
				continue
			}
		}
		m.visible = append(m.visible, repo)
	}
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *Model) moveCursor(delta int) {
	if len(m.visible) == 0 {
		m.cursor = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
}

func (m Model) current() (github.Repository, bool) {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return github.Repository{}, false
	}
	return m.visible[m.cursor], true
}

func (m *Model) toggleCurrent() {
	repo, ok := m.current()
	if !ok {
		return
	}
	key := selectionKey(repo)
	m.selected[key] = !m.selected[key]
	if m.selected[key] {
		m.setStatus(fmt.Sprintf("Selected %s.", repo.Name), false)
	} else {
		m.setStatus(fmt.Sprintf("Removed %s from selection.", repo.Name), false)
	}
}

func (m *Model) setStatus(message string, isError bool) {
	m.status = message
	m.statusErr = isError
}

func (m Model) selectedRepositories() []github.Repository {
	selected := make([]github.Repository, 0, len(m.selected))
	for _, repo := range m.all {
		if m.selected[selectionKey(repo)] {
			selected = append(selected, repo)
		}
	}
	return selected
}

func (m Model) pageSize() int {
	rows := m.height - 9
	if rows < 3 {
		rows = 3
	}
	return rows
}

func selectionKey(repo github.Repository) string {
	return strings.ToLower(repo.Name)
}

func printable(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if r >= 32 && r != 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}
