package tui

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
)

var colorEnabled = os.Getenv("NO_COLOR") == ""

// View implements tea.Model.
func (m Model) View() tea.View {
	var content string
	switch m.mode {
	case modeDetails:
		content = m.renderDetails()
	case modeConfirm:
		content = m.renderConfirm()
	case modeDeleting:
		content = m.renderDeleting()
	case modeResults:
		content = m.renderResults()
	default:
		content = m.renderList()
	}
	if m.help {
		content = m.renderHelp()
	}

	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m Model) renderList() string {
	var b strings.Builder

	modeLabel := paint(ansiYellow, "DRY RUN")
	if !m.opts.DryRun {
		modeLabel = paint(ansiRed, "LIVE")
	}
	fmt.Fprintf(
		&b,
		"%s  %s\n",
		paint(
			ansiBold,
			fmt.Sprintf("github-cleaner | %s | %d repositories", m.opts.Owner, len(m.all)),
		),
		modeLabel,
	)
	fmt.Fprintf(&b, "%s\n", paint(ansiDim, fmt.Sprintf("%d selected", len(m.selected))))

	switch {
	case m.mode == modeSearch:
		fmt.Fprintf(&b, "%s%s%s\n",
			paint(ansiCyan, "Search: "),
			m.query,
			paint(ansiCyan, "_"),
		)
	case m.query != "":
		fmt.Fprintf(&b, "%s\n", paint(ansiDim, fmt.Sprintf("Filter: %q (esc clears)", m.query)))
	default:
		fmt.Fprintln(
			&b,
			paint(ansiDim, "Press / to search, space to select, enter for details, d to delete."),
		)
	}

	rows := m.pageSize()
	if len(m.all) == 0 {
		fmt.Fprintf(
			&b,
			"\n%s\n",
			paint(ansiYellow, fmt.Sprintf("No repositories found for %s.", m.opts.Owner)),
		)
		b.WriteString(m.renderFooter())
		return b.String()
	}
	if len(m.visible) == 0 {
		fmt.Fprintf(
			&b,
			"\n%s\n",
			paint(ansiYellow, fmt.Sprintf("No repositories match %q.", m.query)),
		)
		b.WriteString(m.renderFooter())
		return b.String()
	}

	start, end := m.window(rows)
	fmt.Fprintln(
		&b,
		paint(
			ansiDim,
			fmt.Sprintf(
				"  [ ] %-*s %-7s %-10s %-2s %s",
				m.nameWidth(),
				"NAME",
				"VIS",
				"UPDATED",
				"AF",
				"DESCRIPTION",
			),
		),
	)
	for i := start; i < end; i++ {
		b.WriteString(m.renderRow(m.visible[i], i == m.cursor))
		b.WriteByte('\n')
	}
	if start > 0 || end < len(m.visible) {
		fmt.Fprintf(
			&b,
			"%s\n",
			paint(ansiDim, fmt.Sprintf("  showing %d-%d of %d", start+1, end, len(m.visible))),
		)
	}

	b.WriteString(m.renderFooter())
	return b.String()
}

func (m Model) renderRow(repo github.Repository, cursor bool) string {
	selected := m.selected[selectionKey(repo)]

	marker := "  "
	if cursor {
		marker = paint(ansiCyan+ansiBold, "> ")
	}
	check := paint(ansiDim, "[ ] ")
	if selected {
		check = paint(ansiGreen, "[x] ")
	}

	name := padRight(clip(repo.Name, m.nameWidth()), m.nameWidth())
	switch {
	case cursor && selected:
		name = paint(ansiGreen+ansiBold, name)
	case cursor:
		name = paint(ansiBold+ansiCyan, name)
	case selected:
		name = paint(ansiGreen, name)
	}

	visibility := padRight(clip(repo.VisibilityLabel(), 7), 7)
	updated := repo.LastActivity().Format("2006-01-02")
	if repo.LastActivity().IsZero() {
		updated = "unknown   "
	}

	flags := "--"
	if repo.Archived && repo.Fork {
		flags = "AF"
	} else if repo.Archived {
		flags = "A-"
	} else if repo.Fork {
		flags = "-F"
	}
	if flags != "--" {
		flags = paint(ansiYellow, flags)
	} else {
		flags = paint(ansiDim, flags)
	}

	prefixWidth := m.nameWidth() + 29
	remaining := m.width - prefixWidth - 1
	description := ""
	if remaining >= 8 {
		description = paint(ansiDim, clip(oneLine(repo.Description), remaining))
	}

	return marker + check + name + " " + visibility + " " + updated + " " + flags + " " + description
}

func (m Model) renderFooter() string {
	var b strings.Builder
	b.WriteByte('\n')
	if m.status != "" {
		color := ansiGreen
		if m.statusErr {
			color = ansiRed
		}
		fmt.Fprintf(&b, "%s\n", paint(color, m.status))
	} else {
		b.WriteByte('\n')
	}

	keys := "/ search  space select  a all  c clear  enter details  d delete  ? help  q quit"
	if len(m.selected) > 0 {
		keys = fmt.Sprintf("d delete (%d selected)  ", len(m.selected)) + keys
	}
	if m.mode == modeSearch {
		keys = "type to filter  enter apply  esc back  ctrl+u clear"
	}
	fmt.Fprintln(&b, paint(ansiDim, clip(keys, m.width)))
	return b.String()
}

func (m Model) renderDetails() string {
	repo := m.details
	if repo == nil {
		return "No repository selected.\n"
	}
	selected := m.selected[selectionKey(*repo)]

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", paint(ansiBold, "Repository details"))
	fmt.Fprintf(&b, "  Name:          %s\n", repo.Name)
	fmt.Fprintf(&b, "  Owner:         %s\n", repo.Owner.Login)
	fmt.Fprintf(&b, "  URL:           %s\n", repo.HTMLURL)
	fmt.Fprintf(&b, "  Visibility:    %s\n", repo.VisibilityLabel())
	fmt.Fprintf(&b, "  Archived:      %t\n", repo.Archived)
	fmt.Fprintf(&b, "  Fork:          %t\n", repo.Fork)
	fmt.Fprintf(&b, "  Empty:         %t (size %d KB)\n", repo.IsEmpty(), repo.Size)
	fmt.Fprintf(&b, "  Language:      %s\n", valueOrDash(repo.Language))
	fmt.Fprintf(&b, "  Default branch: %s\n", valueOrDash(repo.DefaultBranch))
	fmt.Fprintf(&b, "  Stars:         %d\n", repo.StargazersCount)
	fmt.Fprintf(&b, "  Created:       %s\n", formatTime(repo.CreatedAt))
	fmt.Fprintf(&b, "  Updated:       %s\n", formatTime(repo.UpdatedAt))
	fmt.Fprintf(&b, "  Last activity: %s\n", formatTime(repo.LastActivity()))
	fmt.Fprintf(&b, "  Selected:      %t\n", selected)
	fmt.Fprintf(&b, "\n  Description:\n    %s\n", clip(oneLine(repo.Description), m.width*3))
	b.WriteString("\n")
	b.WriteString(paint(ansiDim, "space toggle selection  |  esc/enter back"))
	return b.String()
}

func (m Model) renderConfirm() string {
	var b strings.Builder
	if m.opts.DryRun {
		fmt.Fprintf(&b, "%s\n\n", paint(ansiYellow+ansiBold, "Confirm deletion (DRY RUN)"))
		fmt.Fprintln(&b, paint(ansiGreen, "DRY RUN: No repository will be deleted."))
	} else {
		fmt.Fprintf(&b, "%s\n\n", paint(ansiRed+ansiBold, "Confirm deletion (LIVE)"))
		fmt.Fprintln(
			&b,
			paint(
				ansiRed,
				"These repositories will be permanently deleted. This cannot be undone.",
			),
		)
	}
	fmt.Fprintf(&b, "\n%d selected repository(ies):\n\n", len(m.confirm))

	limit := m.height - 12
	if limit < 3 {
		limit = 3
	}
	for i, repo := range m.confirm {
		if i >= limit {
			fmt.Fprintf(&b, "  ... and %d more\n", len(m.confirm)-i)
			break
		}
		fmt.Fprintf(
			&b,
			"  - %-40s %-7s %s\n",
			clip(repo.Name, 40),
			repo.VisibilityLabel(),
			clip(repo.HTMLURL, max(10, m.width-60)),
		)
	}

	if hidden := m.hiddenSelected(); hidden > 0 {
		fmt.Fprintf(
			&b,
			"\n%s\n",
			paint(
				ansiYellow,
				fmt.Sprintf(
					"Note: %d selected repository(ies) are hidden by the current search filter.",
					hidden,
				),
			),
		)
	}

	b.WriteString("\n")
	if m.opts.DryRun {
		b.WriteString(paint(ansiBold, "Press y to acknowledge the dry run, or n/esc to cancel."))
	} else {
		b.WriteString(paint(ansiBold, "Press y to DELETE these repositories, or n/esc to cancel."))
	}
	return b.String()
}

func (m Model) renderDeleting() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", paint(ansiBold, "Deleting repositories..."))
	fmt.Fprintf(&b, "  %d repository(ies) queued.\n\n", len(m.confirm))
	b.WriteString(paint(ansiDim, "Please wait. Do not close the terminal."))
	return b.String()
}

func (m Model) renderResults() string {
	var b strings.Builder
	dryRun := false
	succeeded, failed := 0, 0
	for _, result := range m.results {
		if result.DryRun {
			dryRun = true
		}
		if result.Err != nil {
			failed++
		} else if !result.DryRun {
			succeeded++
		}
	}

	fmt.Fprintf(&b, "%s\n\n", paint(ansiBold, "Deletion results"))
	if dryRun {
		fmt.Fprintln(&b, paint(ansiYellow, "DRY RUN: No repositories were deleted."))
	} else {
		fmt.Fprintf(&b, "Deleted: %s    Failed: %s\n",
			paint(ansiGreen, fmt.Sprintf("%d", succeeded)),
			paint(ansiRed, fmt.Sprintf("%d", failed)),
		)
	}
	b.WriteByte('\n')

	limit := m.height - 10
	if limit < 3 {
		limit = 3
	}
	for i, result := range m.results {
		if i >= limit {
			fmt.Fprintf(&b, "  ... and %d more\n", len(m.results)-i)
			break
		}
		switch {
		case result.DryRun:
			fmt.Fprintf(&b, "  DRY RUN  %s\n", result.Name)
		case result.Err != nil:
			fmt.Fprintf(
				&b,
				"  %s  %s: %s\n",
				paint(ansiRed, "FAILED "),
				result.Name,
				clip(oneLine(result.Err.Error()), max(20, m.width-30)),
			)
		default:
			fmt.Fprintf(&b, "  %s  %s\n", paint(ansiGreen, "DELETED"), result.Name)
		}
	}

	b.WriteString("\n")
	b.WriteString(paint(ansiDim, "enter/esc return to the list  |  q quit"))
	return b.String()
}

func (m Model) renderHelp() string {
	lines := []string{
		paint(ansiBold, "github-cleaner interactive help"),
		"",
		"  up/down, j/k        move",
		"  pgup/pgdown         move a page",
		"  g/G, home/end       jump to start/end",
		"  /                   search names and descriptions",
		"  space               select/deselect current repository",
		"  a / c               select all visible / clear selection",
		"  enter               view repository details",
		"  d                   review and delete selected repositories",
		"  esc                 clear search / cancel",
		"  ?                   toggle this help",
		"  q                   quit",
		"",
		"  Archived (A) and forked (F) repositories are marked in the list.",
		"",
		paint(ansiYellow, "Deletion is permanent. Live mode is only enabled with --execute."),
		"",
		paint(ansiDim, "press ? or esc to close"),
	}
	return strings.Join(lines, "\n")
}

func (m Model) nameWidth() int {
	width := m.width - 45
	if width < 10 {
		width = 10
	}
	if width > 34 {
		width = 34
	}
	return width
}

func (m Model) window(rows int) (int, int) {
	if len(m.visible) == 0 {
		return 0, 0
	}
	start := m.cursor - rows/2
	if start < 0 {
		start = 0
	}
	if start+rows > len(m.visible) {
		start = len(m.visible) - rows
	}
	if start < 0 {
		start = 0
	}
	end := start + rows
	if end > len(m.visible) {
		end = len(m.visible)
	}
	return start, end
}

func (m Model) hiddenSelected() int {
	if m.query == "" {
		return 0
	}
	visible := make(map[string]bool, len(m.visible))
	for _, repo := range m.visible {
		visible[selectionKey(repo)] = true
	}
	hidden := 0
	for _, repo := range m.selectedRepositories() {
		if !visible[selectionKey(repo)] {
			hidden++
		}
	}
	return hidden
}

func paint(code, text string) string {
	if !colorEnabled || text == "" {
		return text
	}
	return code + text + ansiReset
}

func clip(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if utf8.RuneCountInString(text) <= width {
		return text
	}
	runes := []rune(text)
	if width <= 3 {
		return string(runes[:width])
	}
	return string(runes[:width-3]) + "..."
}

func padRight(text string, width int) string {
	length := utf8.RuneCountInString(text)
	if length >= width {
		return clip(text, width)
	}
	return text + strings.Repeat(" ", width-length)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return "unknown"
	}
	return value.Format(time.RFC3339)
}

func valueOrDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}
