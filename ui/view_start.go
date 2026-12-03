package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/theme"
)

// renderStart paints Início: one calm centred column, the sections
// stacked, scrolled so the cursor row stays on screen.
func (m Model) renderStart() string {
	t := theme.Current
	h := m.contentHeight()
	if m.start != nil && m.start.agendaDays > 0 {
		return m.renderStartAgenda(h)
	}
	s := m.start
	if s == nil {
		s = &startState{}
	}
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	text := lipgloss.NewStyle().Foreground(t.Text)
	head := lipgloss.NewStyle().Foreground(primaryColor).Bold(true)
	warn := lipgloss.NewStyle().Foreground(t.Warning)

	w := min(m.width-4, 76)
	now := startNow()
	var lines []string
	cursorLine := 0

	// header
	lines = append(lines, head.Render(greeting(now))+dim.Render(" · "+longDatePT(now)))
	lines = append(lines, m.startAccountsLine(w))
	lines = append(lines, "")

	row := func(sec, i int, left, right string) string {
		active := s.sec == sec && s.cur[sec] == i
		rw := lipgloss.Width(right)
		left = truncate(left, max(4, w-rw-3))
		pad := max(1, w-lipgloss.Width(left)-rw-2)
		if active {
			cursorLine = len(lines)
			return lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Bold(true).
				Render(padRight(" "+left+strings.Repeat(" ", pad)+right+" ", w))
		}
		return " " + text.Render(left) + strings.Repeat(" ", pad) + dim.Render(right)
	}
	title := func(sec int, label, hint string) string {
		st := dim
		if s.sec == sec {
			st = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
		}
		return st.Render(label) + dim.Render(hint)
	}

	// Hoje
	today, total := m.startTodayItems()
	hint := ""
	if s.loading && !s.loaded {
		hint = " · carregando…"
	} else if total > len(today) {
		hint = fmt.Sprintf(" · +%d na agenda (␣da)", total-len(today))
	}
	lines = append(lines, title(secToday, "Hoje", hint))
	switch {
	case s.err != "" && len(today) == 0:
		lines = append(lines, warn.Render("  agenda indisponível: "+truncate(s.err, w-24)))
	case len(today) == 0 && s.loaded:
		lines = append(lines, dim.Render("  nada para hoje"))
	case len(today) == 0:
		lines = append(lines, dim.Render("  …"))
	}
	todayStr := dayStr(now)
	for i, it := range today {
		box := "[ ]"
		if it.Kind != "task" && it.Kind != "card" {
			box = " · "
		}
		when := it.Time
		if it.Date < todayStr {
			when = "atrasada " + it.Date[8:10] + "/" + it.Date[5:7]
		}
		left := box + " " + it.Title
		if when != "" {
			left = box + " " + when + "  " + it.Title
		}
		lines = append(lines, row(secToday, i, left, it.Book))
	}
	lines = append(lines, "")

	// Recentes
	lines = append(lines, title(secRecent, "Recentes", ""))
	if len(s.recent) == 0 {
		lines = append(lines, dim.Render("  as notas que você abrir aparecem aqui"))
	}
	for i, e := range s.recent {
		name := e.Title
		if name == "" {
			name = strings.TrimSuffix(e.Path[strings.LastIndex(e.Path, "/")+1:], ".md")
		}
		lines = append(lines, row(secRecent, i, kindOf(e.Abs()).glyph()+" "+name, e.Book+" · "+recents.Relative(e.At, time.Now())))
	}
	lines = append(lines, "")

	// Livros
	lines = append(lines, title(secBooks, "Livros", ""))
	reg := m.shelfRegistry()
	flat := m.startBooks()
	if len(flat) == 0 {
		lines = append(lines, dim.Render("  nenhum livro ainda — lumi books link <pasta> ou gb"))
	}
	group := ""
	for i, ix := range flat {
		b := reg[ix]
		if g := bookGroup(b); g != group {
			group = g
			name, host := groupTitle(shelfGroup{key: g, server: b.ServerURL, account: b.Account})
			lines = append(lines, dim.Render("  "+name+" · "+host))
		}
		badge := "local"
		if b.IsBound() {
			badge = "servidor"
		}
		st := books.StateLocal
		if m.bookMgr != nil {
			if v, ok := m.bookMgr.View(b.ID); ok {
				st = v.Status.State
			}
		}
		right := badge + " · " + st.Label()
		if !b.LastOpenedAt.IsZero() {
			right += " · " + recents.Relative(b.LastOpenedAt, time.Now())
		}
		num := "  "
		if ix < 9 {
			num = fmt.Sprintf("%d ", ix+1)
		}
		left := num + st.Glyph() + " " + b.Name
		if b.Path == "" {
			left += " (sem pasta)"
		}
		lines = append(lines, row(secBooks, i, left, right))
	}
	lines = append(lines, "")

	// quick actions: one row
	var acts []string
	for i, a := range startActions {
		label := a.label + " " + a.keys
		if s.sec == secActions && s.cur[secActions] == i {
			cursorLine = len(lines)
			acts = append(acts, lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Bold(true).Render(" "+label+" "))
		} else {
			acts = append(acts, text.Render(" "+a.label)+dim.Render(" "+a.keys+" "))
		}
	}
	lines = append(lines, title(secActions, "Ações", ""))
	actRow := strings.Join(acts, " ")
	if lipgloss.Width(actRow) > w {
		// narrow: two rows
		half := (len(acts) + 1) / 2
		lines = append(lines, strings.Join(acts[:half], " "))
		if s.sec == secActions && s.cur[secActions] >= half {
			cursorLine = len(lines)
		}
		lines = append(lines, strings.Join(acts[half:], " "))
	} else {
		lines = append(lines, actRow)
	}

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
	for i := 0; i < topPad; i++ {
		out = append(out, "")
	}
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", left)+l)
	}
	return strings.Join(out, "\n")
}

// startAccountsLine: one dot per account (connected / needs sign-in),
// "só este aparelho" without any.
func (m Model) startAccountsLine(w int) string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	states := shelfAccountStates()
	var parts []string
	seen := map[string]bool{}
	for _, g := range shelfGroups(m.shelfRegistry()) {
		if g.key == "local" || seen[g.key] {
			continue
		}
		seen[g.key] = true
		glyph, _, c := acctDot(groupState(g, states))
		parts = append(parts, lipgloss.NewStyle().Foreground(c).Render(glyph)+" "+dim.Render(g.key))
	}
	if len(parts) == 0 {
		return dim.Render("▫ só este aparelho")
	}
	return truncateToVisualWidth(strings.Join(parts, dim.Render("   ")), w)
}

// renderStartAgenda: the agenda list (Agenda 7 days, Calendário 30).
func (m Model) renderStartAgenda(h int) string {
	t := theme.Current
	s := m.start
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	text := lipgloss.NewStyle().Foreground(t.Text)
	head := lipgloss.NewStyle().Foreground(primaryColor).Bold(true)
	w := min(m.width-4, 76)
	title := "Agenda · próximos 7 dias"
	if s.agendaDays > 7 {
		title = "Calendário · próximos 30 dias"
	}
	lines := []string{head.Render(title), ""}
	if s.agLoading && len(s.agItems) == 0 {
		lines = append(lines, dim.Render("  carregando…"))
	} else if len(s.agItems) == 0 {
		lines = append(lines, dim.Render("  nada na agenda"))
	}
	today := dayStr(startNow())
	cursorLine, section := 0, ""
	for i, it := range s.agItems {
		if sec := agendaSectionOf(it, today); sec != section {
			section = sec
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, lipgloss.NewStyle().Foreground(t.Accent).Render(sec))
		}
		box := "[ ]"
		switch {
		case it.Marker != "":
			box = "[" + it.Marker + "]"
		case it.Done:
			box = "[x]"
		case it.Kind != "task" && it.Kind != "card":
			box = " · "
		}
		left := box + " "
		if section != "Hoje" && section != "Amanhã" && len(it.Date) == 10 {
			left += it.Date[8:10] + "/" + it.Date[5:7] + " "
		}
		if it.Time != "" {
			left += it.Time + " "
		}
		left += it.Title
		right := it.Book
		left = truncate(left, max(4, w-lipgloss.Width(right)-3))
		pad := max(1, w-lipgloss.Width(left)-lipgloss.Width(right)-2)
		if i == s.agCur {
			cursorLine = len(lines)
			lines = append(lines, lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Bold(true).
				Render(padRight(" "+left+strings.Repeat(" ", pad)+right+" ", w)))
			continue
		}
		lines = append(lines, " "+text.Render(left)+strings.Repeat(" ", pad)+dim.Render(right))
	}
	if len(lines) > h {
		top := clamp(cursorLine-h/2, 0, len(lines)-h)
		lines = lines[top : top+h]
	}
	left := max(0, (m.width-w)/2)
	for i := range lines {
		lines[i] = strings.Repeat(" ", left) + padVisual(lines[i], w)
	}
	return strings.Join(lines, "\n")
}
