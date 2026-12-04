package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/theme"
)

// renderStart paints Início: one calm centred column, the sections
// stacked, scrolled so the cursor row stays on screen.
func (m Model) renderStart() string {
	t := theme.Current
	h := m.contentHeight()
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
	lines = append(lines, head.Render(greeting(now))+dim.Render(" · "+longDate(now)))
	lines = append(lines, m.startAccountsLine(w))
	// the `/` filter line (blank without one)
	switch {
	case s.typing:
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("/ ")+text.Render(s.query)+
			lipgloss.NewStyle().Foreground(t.Accent).Render("▏"))
	case s.query != "":
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Accent).Render("/ "+s.query)+dim.Render(i18n.T(i18n.StartFilterHint)))
	}
	lines = append(lines, "")

	// rowW paints one item row w columns wide; active marks the cursor.
	hintSt := lipgloss.NewStyle().Foreground(t.Background).Background(t.Warning).Reverse(mono).Bold(true)
	rowW := func(sec, i int, left, right string, w int) (string, bool) {
		active := s.sec == sec && s.cur[sec] == i
		if lab := m.startHintLabel(sec, i); lab != "" {
			if strings.HasPrefix(lab, s.hintKeys) {
				return hintSt.Render(lab) + " " + text.Render(truncate(left, max(4, w-len(lab)-2))), false
			}
			return strings.Repeat(" ", len(lab)+1) + lipgloss.NewStyle().Foreground(t.TextDim).Render(truncate(left, max(4, w-len(lab)-2))), false
		}
		rw := lipgloss.Width(right)
		left = truncate(left, max(4, w-rw-3))
		pad := max(1, w-lipgloss.Width(left)-rw-2)
		if active {
			return lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).
				Render(padRight(" "+left+strings.Repeat(" ", pad)+right+" ", w)), true
		}
		return " " + text.Render(left) + strings.Repeat(" ", pad) + dim.Render(right), false
	}
	row := func(sec, i int, left, right string) string {
		r, on := rowW(sec, i, left, right, w)
		if on {
			cursorLine = len(lines)
		}
		return r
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
		hint = i18n.T(i18n.StartLoading)
	} else if total > len(today) {
		hint = i18n.T(i18n.StartMoreInAgenda, total-len(today))
	}
	lines = append(lines, title(secToday, i18n.T(i18n.StartSecToday), hint))
	switch {
	case s.err != "" && len(today) == 0:
		lines = append(lines, warn.Render(i18n.T(i18n.StartAgendaErr, truncate(s.err, w-24))))
	case len(today) == 0 && s.query != "":
		lines = append(lines, dim.Render(i18n.T(i18n.StartNoMatch)))
	case len(today) == 0 && s.loaded:
		lines = append(lines, dim.Render(i18n.T(i18n.StartNothingToday)))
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
			when = i18n.T(i18n.StartOverdueOn, shortDayMonth(it.Date))
		}
		left := box + " " + it.Title
		if when != "" {
			left = box + " " + when + "  " + it.Title
		}
		if it.LinkedNote != "" {
			left += " ↗"
		}
		lines = append(lines, row(secToday, i, left, it.Book))
	}
	lines = append(lines, "")

	// Recentes: every book's, or one book's (f; the Livros row under the
	// cursor previews its own)
	reg := m.shelfRegistry()
	scope := i18n.T(i18n.StartAllBooks)
	rb := m.startRecentBook()
	if rb >= 0 {
		scope = reg[rb].Name
	}
	lines = append(lines, title(secRecent, i18n.T(i18n.StartRecent), " · "+scope)+dim.Render(i18n.T(i18n.StartRecentKey)))
	rec := m.startRecents()
	if len(rec) == 0 {
		switch {
		case s.query != "":
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoMatch)))
		case rb >= 0:
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoRecentBook)))
		default:
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoRecent)))
		}
	}
	for i, e := range rec {
		right := recents.Relative(e.At, time.Now())
		if rb < 0 {
			right = e.Book + " · " + right
		} else if d := e.Path[:max(0, strings.LastIndex(e.Path, "/"))]; d != "" {
			right = d + "  " + padLeftVisual(right, 9)
		}
		lines = append(lines, row(secRecent, i, kindOf(e.Abs()).glyph()+" "+recentTitle(e), right))
	}
	lines = append(lines, "")

	// Livros: the focused book's title column beside a dense list (wide),
	// the list alone (narrow)
	lines = append(lines, title(secBooks, i18n.T(i18n.StartBooks), ""))
	flat := m.startBooks()
	if len(flat) == 0 {
		if s.query != "" {
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoBookMatch)))
		} else {
			lines = append(lines, dim.Render(i18n.T(i18n.StartNoBooks)))
		}
	}
	heroW := 0
	if m.width >= 90 && len(flat) > 0 {
		heroW = 24
	}
	listW := w
	if heroW > 0 {
		listW = w - heroW - 2
	}
	var list []string
	listCursor := -1
	group := ""
	for i, ix := range flat {
		b := reg[ix]
		if g := bookGroup(b); g != group {
			group = g
			name, host := groupTitle(shelfGroup{key: g, server: b.ServerURL, account: b.Account})
			list = append(list, dim.Render("  "+name+" · "+host))
		}
		left := m.stateOf(b).Glyph() + " " + b.Name
		if b.Path == "" {
			left += i18n.T(i18n.StartNoFolderSuffix)
		}
		r, on := rowW(secBooks, i, left, denseRight(bookBadge(b), bookWhen(b, s.recent)), listW)
		if on {
			listCursor = len(list)
		}
		list = append(list, r)
	}
	base := len(lines)
	if heroW > 0 {
		focus := flat[0]
		if s.sec == secBooks && s.cur[secBooks] < len(flat) {
			focus = flat[s.cur[secBooks]]
		}
		hero := m.bookHero(reg[focus], heroW)
		hero = append(hero, "", dim.Render(i18n.T(i18n.StartHeroKeys)))
		for i := 0; i < max(len(hero), len(list)); i++ {
			l, r := "", ""
			if i < len(hero) {
				l = hero[i]
			}
			if i < len(list) {
				r = list[i]
			}
			lines = append(lines, padVisual(cutVisual(l, 0, heroW), heroW)+"  "+r)
		}
	} else {
		lines = append(lines, list...)
	}
	if listCursor >= 0 {
		cursorLine = base + listCursor
	}
	lines = append(lines, "")

	// quick actions: one row (hidden while filtering)
	if s.query == "" {
		var acts []string
		for i, a := range startActions {
			label := strings.TrimSpace(i18n.T(a.label) + " " + a.keys)
			if lab := m.startHintLabel(secActions, i); lab != "" {
				acts = append(acts, hintSt.Render(lab)+text.Render(" "+i18n.T(a.label)+" "))
				continue
			}
			if s.sec == secActions && s.cur[secActions] == i {
				cursorLine = len(lines) + 1
				acts = append(acts, lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(" "+label+" "))
			} else {
				acts = append(acts, text.Render(" "+i18n.T(a.label))+dim.Render(" "+a.keys+" "))
			}
		}
		lines = append(lines, title(secActions, i18n.T(i18n.StartActions), ""))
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
		return dim.Render(i18n.T(i18n.StartOnlyThisDevice))
	}
	return truncateToVisualWidth(strings.Join(parts, dim.Render("   ")), w)
}
