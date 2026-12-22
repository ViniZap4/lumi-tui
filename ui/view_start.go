package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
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
// Somente leitura is the seal's to say (startBookAccess).
func (m Model) startBookBadge(b books.Book) string {
	if st := m.stateOf(b); st != books.StateUpToDate && st != books.StateLocal && st != books.StateReadOnly {
		return st.Label()
	}
	if b.ID != "" && b.ID == m.activeBookID {
		return i18n.T(i18n.StartBadgeOpen)
	}
	return ""
}

// startBookAccess is the row's seal and access word (SPEC-PARTE2 §2.2):
// "🔒 espelho", "🔒 comentários", "🔒", "edição" or "" (full access, a
// local book, or not known yet).
func (m Model) startBookAccess(b books.Book) string {
	lvl, _ := m.bookAccess(b)
	var parts []string
	if lvl.readOnly() {
		parts = append(parts, sealGlyph())
	}
	if w := lvl.word(); w != "" {
		parts = append(parts, w)
	}
	// Enterprise (SPEC-ENTERPRISE §5.5): "via grupo engenharia" when a
	// group or the organization gave the access.
	if m.bookMgr != nil && b.IsBound() {
		if v, ok := m.bookMgr.View(b.ID); ok {
			if via := v.Ent.ViaText(); via != "" {
				parts = append(parts, truncate(via, 28))
			}
		}
	}
	return strings.Join(parts, " ")
}

// startTasksToday is the count of today + overdue tasks, not done.
func (m Model) startTasksToday() int {
	if m.start == nil {
		return 0
	}
	_, n := startToday(m.start.items, dayStr(startNow()), startTodayMax)
	return n
}

// startHit is what a screen line of Início is, for the mouse: a row
// (sec, i), the book actions line (acts) or nothing (sec -1).
type startHit struct {
	sec, i int
	acts   bool
}

// renderStart paints Início (HOME3): the quiet book backdrop's look: a
// big title, one status line, one list (the books in manual order;
// notes only under the `/` filter) and the ways out.
func (m Model) renderStart() string {
	out, _ := m.startScreen()
	return strings.Join(out, "\n")
}

// startScreen is Início's body lines and what each line is.
func (m Model) startScreen() ([]string, []startHit) {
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
	hits := map[int]startHit{}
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

	hintSt := lipgloss.NewStyle().Foreground(t.On(t.Warning)).Background(t.Warning).Reverse(mono).Bold(true)
	row := func(sec, i int, left, right string) string {
		hits[len(lines)] = startHit{sec: sec, i: i}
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
			return lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true).
				Render(padRight(" "+left+strings.Repeat(" ", pad)+right+" ", w))
		}
		return " " + text.Render(left) + strings.Repeat(" ", pad) + dim.Render(right)
	}

	// the books, under account headers when there is more than one
	// (SPEC-PARTE2 §2.2; headers are not rows)
	groups := m.startGroups()
	flat := m.startBooks()
	if len(flat) == 0 {
		if s.query != "" {
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoBookMatch)))
		} else {
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoBooksCreate)))
		}
	}
	var states map[string]acctState
	i := 0
	for _, g := range groups {
		if g.label != "" {
			if states == nil {
				states = shelfAccountStates()
			}
			head := " " + lipgloss.NewStyle().Foreground(t.TextDim).Bold(true).Render(truncate(g.label, max(4, w-16)))
			if g.key != "local" {
				if st := groupState(shelfGroup{key: g.key}, states); st == acctNeedsLogin {
					glyph, label, c := acctDot(st)
					head += " " + lipgloss.NewStyle().Foreground(c).Render(glyph+" "+label)
				}
			}
			lines = append(lines, head)
		}
		for _, ix := range g.idx {
			b := reg[ix]
			left := b.Name
			if b.Path == "" {
				if s.sec == secBooks && s.cur[secBooks] == i && b.IsBound() {
					left += " (" + i18n.T(i18n.SwBadgeNoFolderKeys) + ")"
				} else {
					left += i18n.T(i18n.StartNoFolderSuffix)
				}
			}
			if acc := m.startBookAccess(b); acc != "" {
				left += "  " + acc
			}
			if badge := m.startBookBadge(b); badge != "" {
				left += "  " + badge
			}
			right := padLeftVisual(bookWhen(b, s.recent), 9)
			for n, a := range m.startBooksSwitcher() {
				if a == ix && n < 9 {
					right += "  g" + itoa(n+1)
				}
			}
			if g.label != "" {
				left = " " + left // under its header
			}
			lines = append(lines, row(secBooks, i, left, right))
			i++
		}
	}
	// recents: only under the filter, indented under the books
	for i, e := range m.startRecents() {
		lines = append(lines, row(secRecent, i, "  "+iconFor(styleOfPath(e.Abs(), false))+" "+recentTitle(e), e.Book))
	}
	if s.query != "" && len(flat) == 0 && len(m.startRecents()) == 0 {
		lines = append(lines, dim.Render(i18n.T(i18n.StartNoMatch)))
	}
	// the book actions (LUMI-144): not rows, never hidden by the filter;
	// hint mode labels them in place of their keys
	lines = append(lines, "")
	var acts []way
	for i, a := range bookActions {
		k := a.key
		if lab := m.startHintLabel(startHintAction, i); lab != "" {
			k = lab
			if strings.HasPrefix(lab, s.hintKeys) {
				k = hintSt.Render(lab)
			}
		}
		acts = append(acts, way{k, i18n.T(a.label)})
	}
	for _, l := range m.waysOut(acts) {
		hits[len(lines)] = startHit{sec: -1, acts: true}
		lines = append(lines, l)
	}
	lines = append(lines, "")
	lines = append(lines, m.waysOut([]way{{"-", i18n.T(i18n.CoreWayExplorer)},
		{"Space", i18n.T(i18n.CoreWayCommands)}, {"/", i18n.T(i18n.StartWaySearch)}, {"?", i18n.T(i18n.CoreWayKeys)}})...)

	for i := range lines {
		lines[i] = padVisual(lines[i], w)
	}
	// scroll: keep the cursor row in view
	top := 0
	if len(lines) > h {
		top = clamp(cursorLine-h/2, 0, len(lines)-h)
		lines = lines[top : top+h]
	}
	left := max(0, (m.width-w)/2)
	topPad := 0
	if len(lines) < h {
		topPad = min(2, (h-len(lines))/2)
	}
	var out []string
	var outHits []startHit
	for i := 0; i < topPad; i++ {
		out = append(out, "")
		outHits = append(outHits, startHit{sec: -1})
	}
	for i, l := range lines {
		out = append(out, strings.Repeat(" ", left)+l)
		hit, ok := hits[top+i]
		if !ok {
			hit = startHit{sec: -1}
		}
		outHits = append(outHits, hit)
	}
	return out, outHits
}

// startMouse is a click on Início (body coordinates): a row opens, a
// book action runs.
func (m Model) startMouse(x, y int) (tea.Model, tea.Cmd) {
	s := m.start
	if s == nil || s.hints {
		return m, nil
	}
	lines, hits := m.startScreen()
	if y < 0 || y >= len(hits) {
		return m, nil
	}
	hit := hits[y]
	if hit.acts {
		plain := stripAnsi(lines[y])
		for _, a := range bookActions {
			lab := a.key + " " + i18n.T(a.label)
			if i := strings.Index(plain, lab); i >= 0 {
				if c := lipgloss.Width(plain[:i]); x >= c && x < c+lipgloss.Width(lab) {
					return m.runBookAction(a.id)
				}
			}
		}
		return m, nil
	}
	if hit.sec < 0 {
		return m, nil
	}
	s.sec, s.cur[hit.sec] = hit.sec, hit.i
	return m.startOpen()
}
