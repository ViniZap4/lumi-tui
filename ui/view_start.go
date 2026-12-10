package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// stateUrgency ranks a book state for the overall sync dot (higher is
// more urgent).
func stateUrgency(s books.State) int {
	switch s {
	case books.StateError:
		return 6
	case books.StateSignIn:
		return 5
	case books.StateOffline:
		return 4
	case books.StateSyncing:
		return 3
	case books.StateUpToDate:
		return 2
	case books.StateReadOnly:
		return 1
	}
	return 0
}

// startBookBadge is a book row's badge: only when it says something
// (aberto, or a state other than up to date; a local book is quiet).
func (m Model) startBookBadge(b books.Book) string {
	if st := m.stateOf(b); st != books.StateUpToDate && st != books.StateLocal {
		return st.Label()
	}
	if b.ID != "" && b.ID == m.activeBookID {
		return i18n.T(i18n.StartBadgeOpen)
	}
	return ""
}

// startTasksToday is the count of today + overdue tasks, not done.
func (m Model) startTasksToday() int {
	if m.start == nil {
		return 0
	}
	_, n := startToday(m.start.items, dayStr(startNow()), startTodayMax)
	return n
}

// renderStart paints Início (HOME3): the quiet book backdrop's look: a
// big title, one status line, one list (the books, last opened first;
// notes only under the `/` filter) and the ways out.
func (m Model) renderStart() string {
	t := theme.Current
	h := m.contentHeight()
	s := m.start
	if s == nil {
		s = &startState{}
	}
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	text := lipgloss.NewStyle().Foreground(t.Text)

	w := min(m.width-4, 76)
	var lines []string
	cursorLine := 0

	lines = append(lines, lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render(i18n.T(i18n.StartTitle)))

	// the status line: overall sync state · N livros · N tarefas hoje
	reg := m.shelfRegistry()
	all := m.startBooksAll()
	var parts []string
	if len(all) > 0 {
		worst := m.stateOf(reg[all[0]])
		for _, ix := range all {
			if st := m.stateOf(reg[ix]); stateUrgency(st) > stateUrgency(worst) {
				worst = st
			}
		}
		parts = append(parts, m.syncGlyph(worst)+" "+lipgloss.NewStyle().Foreground(stateColor(worst)).Render(worst.Label()))
	}
	parts = append(parts, dim.Render(i18n.N(i18n.StartNBooks, len(all))))
	if n := m.startTasksToday(); n > 0 {
		parts = append(parts, dim.Render(i18n.N(i18n.StartNTasksToday, n)))
	}
	lines = append(lines, strings.Join(parts, dim.Render(" · ")))

	// the `/` filter line (blank without one)
	switch {
	case s.typing:
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("/ ")+text.Render(s.query)+
			lipgloss.NewStyle().Foreground(t.Accent).Render("▏"))
	case s.query != "":
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Accent).Render("/ "+s.query)+dim.Render(i18n.T(i18n.StartFilterHint)))
	}
	lines = append(lines, "")

	hintSt := lipgloss.NewStyle().Foreground(t.Background).Background(t.Warning).Reverse(mono).Bold(true)
	row := func(sec, i int, left, right string) string {
		active := s.sec == sec && s.cur[sec] == i
		if lab := m.startHintLabel(sec, i); lab != "" {
			if strings.HasPrefix(lab, s.hintKeys) {
				return hintSt.Render(lab) + " " + text.Render(truncate(left, max(4, w-len(lab)-2)))
			}
			return strings.Repeat(" ", len(lab)+1) + dim.Render(truncate(left, max(4, w-len(lab)-2)))
		}
		rw := lipgloss.Width(right)
		left = truncate(left, max(4, w-rw-3))
		pad := max(1, w-lipgloss.Width(left)-rw-2)
		if active {
			cursorLine = len(lines)
			return lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).
				Render(padRight(" "+left+strings.Repeat(" ", pad)+right+" ", w))
		}
		return " " + text.Render(left) + strings.Repeat(" ", pad) + dim.Render(right)
	}

	// the books, with the account only when there is more than one
	accts := map[string]bool{}
	for _, b := range reg {
		accts[b.ServerURL+"\x00"+b.Account] = true
	}
	flat := m.startBooks()
	if len(flat) == 0 {
		if s.query != "" {
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoBookMatch)))
		} else {
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoBooksCreate)))
		}
	}
	for i, ix := range flat {
		b := reg[ix]
		left := b.Name
		if b.Path == "" {
			left += i18n.T(i18n.StartNoFolderSuffix)
		}
		if badge := m.startBookBadge(b); badge != "" {
			left += "  " + badge
		}
		right := padLeftVisual(bookWhen(b, s.recent), 9)
		if len(accts) > 1 && b.Account != "" {
			right = bookAccountLabel(b) + "  " + right
		}
		for n, a := range m.startBooksSwitcher() {
			if a == ix && n < 9 {
				right += "  g" + itoa(n+1)
			}
		}
		lines = append(lines, row(secBooks, i, left, right))
	}
	// recents: only under the filter, indented under the books
	for i, e := range m.startRecents() {
		lines = append(lines, row(secRecent, i, "  "+iconFor(styleOfPath(e.Abs(), false))+" "+recentTitle(e), e.Book))
	}
	if s.query != "" && len(flat) == 0 && len(m.startRecents()) == 0 {
		lines = append(lines, dim.Render(i18n.T(i18n.StartNoMatch)))
	}
	lines = append(lines, "")
	lines = append(lines, m.waysOut([]way{{"-", i18n.T(i18n.CoreWayExplorer)}, {"gb", i18n.T(i18n.CoreWayBooks)},
		{"Space", i18n.T(i18n.CoreWayCommands)}, {"/", i18n.T(i18n.StartWaySearch)}, {"?", i18n.T(i18n.CoreWayKeys)}})...)

	for i := range lines {
		lines[i] = padVisual(lines[i], w)
	}
	// scroll: keep the cursor row in view
	if len(lines) > h {
		top := clamp(cursorLine-h/2, 0, len(lines)-h)
		lines = lines[top : top+h]
	}
	left := max(0, (m.width-w)/2)
	topPad := 0
	if len(lines) < h {
		topPad = min(2, (h-len(lines))/2)
	}
	var out []string
	for i := 0; i < topPad; i++ {
		out = append(out, "")
	}
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", left)+l)
	}
	return strings.Join(out, "\n")
}
