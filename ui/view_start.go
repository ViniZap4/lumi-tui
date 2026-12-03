package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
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
	// the `/` filter line (blank without one)
	switch {
	case s.typing:
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("/ ")+text.Render(s.query)+
			lipgloss.NewStyle().Foreground(t.Accent).Render("▏"))
	case s.query != "":
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Accent).Render("/ "+s.query)+dim.Render("   n N próximo · Esc limpa"))
	}
	lines = append(lines, "")

	// rowW paints one item row w columns wide; active marks the cursor.
	rowW := func(sec, i int, left, right string, w int) (string, bool) {
		active := s.sec == sec && s.cur[sec] == i
		rw := lipgloss.Width(right)
		left = truncate(left, max(4, w-rw-3))
		pad := max(1, w-lipgloss.Width(left)-rw-2)
		if active {
			return lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Bold(true).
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
		hint = " · carregando…"
	} else if total > len(today) {
		hint = fmt.Sprintf(" · +%d na agenda (␣da)", total-len(today))
	}
	lines = append(lines, title(secToday, "Hoje", hint))
	switch {
	case s.err != "" && len(today) == 0:
		lines = append(lines, warn.Render("  agenda indisponível: "+truncate(s.err, w-24)))
	case len(today) == 0 && s.query != "":
		lines = append(lines, dim.Render("  nada corresponde ao filtro"))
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

	// Recentes: every book's, or one book's (f; the Livros row under the
	// cursor previews its own)
	reg := m.shelfRegistry()
	scope := "Todos os livros"
	rb := m.startRecentBook()
	if rb >= 0 {
		scope = reg[rb].Name
	}
	lines = append(lines, title(secRecent, "Recentes", " · "+scope)+dim.Render("   b livro"))
	rec := m.startRecents()
	if len(rec) == 0 {
		switch {
		case s.query != "":
			lines = append(lines, dim.Render("  nada corresponde ao filtro"))
		case rb >= 0:
			lines = append(lines, dim.Render("  nenhuma nota deste livro aberta aqui ainda"))
		default:
			lines = append(lines, dim.Render("  as notas que você abrir aparecem aqui"))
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
	lines = append(lines, title(secBooks, "Livros", ""))
	flat := m.startBooks()
	if len(flat) == 0 {
		if s.query != "" {
			lines = append(lines, dim.Render("  nenhum livro corresponde ao filtro"))
		} else {
			lines = append(lines, dim.Render("  nenhum livro ainda — lumi books link <pasta> ou gb"))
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
			left += " (sem pasta)"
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
		hero = append(hero, "", dim.Render("⏎ abrir · b recentes"))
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
			label := strings.TrimSpace(a.label + " " + a.keys)
			if s.sec == secActions && s.cur[secActions] == i {
				cursorLine = len(lines) + 1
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
