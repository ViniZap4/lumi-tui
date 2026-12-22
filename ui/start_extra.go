package ui

// Início keyboard pass (owner 2026-12-03, "controle só com o keyboard";
// SPEC-KEYMAP Início): hint mode (`f` / `F` label every row: typing a
// label opens it, `F` beside), the row menu (`m`, one letter per action),
// the status picker of a Hoje task or card (`g S`), and the reschedule
// writes the menu and the calendar share (date.set on the field the item
// is filed under).

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// hintAlphabet labels hint targets (SPEC-NAVEGACAO §3.4: 14 letters, home
// row first, none a navigation key a person would type by mistake).
const hintAlphabet = "sadfjklewcmpgh"

// hintMax is the most targets one hint layer labels (14 + 13·14).
const hintMax = 196

// hintLabels returns n prefix-free labels as short as possible (the
// algorithm of SPEC-NAVEGACAO §3.4, vectors in spec/vectors/hints): up to
// 14 targets get single letters; past that the last p letters of the
// alphabet become two-letter prefixes and the first 14-p stay single.
func hintLabels(n int) []string {
	a := []rune(hintAlphabet)
	n = min(n, hintMax)
	out := make([]string, 0, max(n, 0))
	if n <= len(a) {
		for i := 0; i < n; i++ {
			out = append(out, string(a[i]))
		}
		return out
	}
	p := (n - len(a) + len(a) - 2) / (len(a) - 1) // ceil((n-14)/13)
	for i := 0; i < len(a)-p; i++ {
		out = append(out, string(a[i]))
	}
	for i := len(a) - p; i < len(a) && len(out) < n; i++ {
		for j := 0; j < len(a) && len(out) < n; j++ {
			out = append(out, string(a[i])+string(a[j]))
		}
	}
	return out
}

// startHintAction is the hint target "section" of the book actions.
const startHintAction = -2

// startHintTargets is every row of Início in screen order.
func (m Model) startHintTargets() [][2]int {
	var out [][2]int
	counts := m.startCounts()
	for sec := 0; sec < secCount; sec++ {
		for i := 0; i < counts[sec]; i++ {
			out = append(out, [2]int{sec, i})
		}
	}
	// the book actions under the list (a · u · s), never hidden by the
	// filter
	for i := range bookActions {
		out = append(out, [2]int{startHintAction, i})
	}
	if m.topRows() > 0 && m.bookMgr != nil {
		// the book chip, last (it is books.open: the open book's row)
		out = append(out, [2]int{-1, 0})
	}
	return out
}

// startChipHintLabel is the chip's label in Início's hint mode ("" off).
func (m Model) startChipHintLabel() string {
	if m.viewMode != ViewStart || m.start == nil || !m.start.hints {
		return ""
	}
	lab := m.startHintLabel(-1, 0)
	if lab == "" {
		return ""
	}
	if !strings.HasPrefix(lab, m.start.hintKeys) {
		return strings.Repeat(" ", len(lab))
	}
	t := theme.Current
	return lipgloss.NewStyle().Foreground(t.On(t.Warning)).Background(t.Warning).Reverse(mono).Bold(true).Render(lab)
}

// startHintLabel is row (sec, i)'s label while hint mode is on ("" off).
func (m Model) startHintLabel(sec, i int) string {
	if m.start == nil || !m.start.hints {
		return ""
	}
	ts := m.startHintTargets()
	labels := hintLabels(len(ts))
	for k, t := range ts {
		if t[0] == sec && t[1] == i {
			return labels[k]
		}
	}
	return ""
}

// updateStartHints: typed letters pick a label; Esc cancels.
func (m Model) updateStartHints(key string) (tea.Model, tea.Cmd) {
	s := m.start
	if key == "esc" || key == "ctrl+c" {
		s.hints, s.hintKeys = false, ""
		return m, nil
	}
	if key == "backspace" {
		if s.hintKeys != "" {
			s.hintKeys = s.hintKeys[:len(s.hintKeys)-1]
		}
		return m, nil
	}
	if len(key) != 1 || !strings.Contains(hintAlphabet, key) {
		return m, nil
	}
	typed := s.hintKeys + key
	ts := m.startHintTargets()
	labels := hintLabels(len(ts))
	prefix := false
	for k, l := range labels {
		if l == typed {
			s.hints, s.hintKeys = false, ""
			switch ts[k][0] {
			case startHintAction:
				return m.runBookAction(bookActions[ts[k][1]].id)
			case -1:
				m.startToOpenBook()
				return m, nil
			}
			s.sec, s.cur[ts[k][0]] = ts[k][0], ts[k][1]
			if s.hintSplit {
				return m.startOpenSplit()
			}
			return m.startOpen()
		}
		if strings.HasPrefix(l, typed) {
			prefix = true
		}
	}
	if prefix {
		s.hintKeys = typed
	}
	return m, nil
}

// startCurrentToday is the Hoje item under the cursor.
func (m Model) startCurrentToday() (StartItem, bool) {
	s := m.start
	if s == nil || s.sec != secToday {
		return StartItem{}, false
	}
	today, _ := m.startTodayItems()
	if s.cur[secToday] >= len(today) {
		return StartItem{}, false
	}
	return today[s.cur[secToday]], true
}

// startStatusPick is `g S` on a Hoje task or card: the status picker.
func (m Model) startStatusPick() (tea.Model, tea.Cmd) {
	it, ok := m.startCurrentToday()
	if !ok || (it.Kind != "task" && it.Kind != "card") {
		return m, m.showToast(i18n.T(i18n.StartStatusOnlyTasks), ToastInfo, 2*time.Second)
	}
	m.openPopup(itemStatusPopup(it))
	return m, nil
}

// itemStatusPopup is the status picker of an agenda item (one
// task.setStatus / card.setStatus through the item's book).
func itemStatusPopup(it StartItem) *popup {
	cur := it.Marker
	if cur == "" {
		cur = " "
		if it.Done {
			cur = "x"
		}
	}
	return statusPopup(i18n.T(i18n.StartStatusTitle, truncate(it.Title, 30)), cur, func(m Model, sym, mod string) (tea.Model, tea.Cmd) {
		op, key := "task.setStatus", "task"
		if it.Kind == "card" {
			op, key = "card.setStatus", "card"
		}
		return m, m.itemOpCmd(it, op, map[string]any{key: it.Addr, "symbol": sym, "modifier": mod}, i18n.T(i18n.StartStatusSet, statusSet.Of(sym).Name))
	})
}

// itemOpMsg reports an agenda item write (status, reschedule, quick add).
type itemOpMsg struct {
	ok  string
	err error
}

// itemOpCmd runs one op on an item's note off the UI thread.
func (m Model) itemOpCmd(it StartItem, op string, args map[string]any, ok string) tea.Cmd {
	if Services.ItemOp == nil {
		return m.showToast(i18n.T(i18n.StartUnavailable), ToastInfo, 2*time.Second)
	}
	fn := Services.ItemOp
	return func() tea.Msg {
		return itemOpMsg{ok: ok, err: fn(it, op, args)}
	}
}

func (m Model) onItemOp(msg itemOpMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.showToast(i18n.T(i18n.StartOpErr, msg.err.Error()), ToastError, 4*time.Second)
	}
	m.localEdit()
	var reload tea.Cmd
	if m.start != nil {
		reload = m.loadStartAgenda(0)
	}
	return m, tea.Batch(m.showToast(msg.ok, ToastSuccess, 2*time.Second), reload, m.reloadCalendars())
}

// rescheduleArgs is date.set moving it to date (the field it is filed
// under: due, else scheduled, start, a note's date or its reminder); ""
// op when the item cannot move (a daily note).
func rescheduleArgs(it StartItem, date string) (string, map[string]any) {
	if it.Kind == "daily" {
		return "", nil
	}
	target := it.Addr
	if it.Kind == "note" || target == nil {
		target = map[string]any{"note": true}
	}
	field := "due"
	value := date
	if it.Due == "" {
		switch {
		case it.Scheduled != "":
			field = "scheduled"
		case it.Start != "":
			field = "start"
		case it.Kind == "note" && it.Date != "" && it.Remind == "":
			field = "date"
		case it.Remind != "":
			field = "remind"
			if len(it.Remind) >= 16 {
				value = date + it.Remind[10:]
			}
		}
	}
	if it.Kind == "note" && it.Time != "" && field == "due" {
		value = date + "T" + it.Time
	}
	return "date.set", map[string]any{"target": target, "field": field, "value": value}
}

// rescheduleCmd moves it to date (date.set).
func (m Model) rescheduleCmd(it StartItem, date string) tea.Cmd {
	op, args := rescheduleArgs(it, date)
	if op == "" {
		return m.showToast(i18n.T(i18n.StartDailyStays), ToastInfo, 2*time.Second)
	}
	return m.itemOpCmd(it, op, args, i18n.T(i18n.StartRescheduled, shortDayMonth(date)))
}

// startMenu is `m`: the cursor row's actions, one letter each.
func (m Model) startMenu() (tea.Model, tea.Cmd) {
	s := m.start
	counts := m.startCounts()
	if counts[s.sec] == 0 {
		return m, nil
	}
	p := &popup{}
	switch s.sec {
	case secToday:
		it, ok := m.startCurrentToday()
		if !ok {
			return m, nil
		}
		p.title = truncate(it.Title, 36)
		p.items = []popItem{{key: "enter", label: i18n.T(i18n.StartMenuOpen), value: "open"}, {key: "o", label: i18n.T(i18n.StartMenuBeside), value: "split"}}
		if it.LinkedNote != "" {
			p.items = append(p.items, popItem{key: "n", label: i18n.T(i18n.StartMenuOpenNote), value: "linked"})
		}
		if it.Kind == "task" || it.Kind == "card" {
			done := i18n.T(i18n.StartMenuComplete)
			if it.Done {
				done = i18n.T(i18n.StartMenuReopen)
			}
			p.items = append(p.items, popItem{key: "x", label: done, value: "toggle"}, popItem{key: "s", label: i18n.T(i18n.StartMenuStatus), value: "status"})
		}
		if it.Kind != "daily" {
			today := dayStr(startNow())
			if it.Date < today {
				p.items = append(p.items, popItem{key: "h", label: i18n.T(i18n.StartMenuToday), value: "d0"})
			}
			p.items = append(p.items, popItem{key: "a", label: i18n.T(i18n.StartMenuTomorrow), value: "d1"}, popItem{key: "w", label: i18n.T(i18n.StartMenuNextWeek), value: "d7"})
		}
		if (it.Kind == "task" || it.Kind == "card") && it.LinkedNote == "" {
			p.items = append(p.items, popItem{key: "t", label: i18n.T(i18n.StartMenuPromote), value: "promote"})
		}
	case secRecent:
		p.title = i18n.T(i18n.StartRecent)
		p.items = []popItem{{key: "enter", label: i18n.T(i18n.StartMenuOpen), value: "open"}, {key: "o", label: i18n.T(i18n.StartMenuBeside), value: "split"}}
	case secBooks:
		p.title = i18n.T(i18n.StartBooks)
		if flat := m.startBooks(); s.cur[secBooks] < len(flat) {
			b := m.shelfRegistry()[flat[s.cur[secBooks]]]
			// the access level and the role's own name, read-only
			// (SPEC-PARTE2 §2.2 "Keys")
			p.title, p.note = truncate(b.Name, 36), m.accessMenuLine(b)
		}
		p.items = []popItem{{key: "enter", label: i18n.T(i18n.StartMenuOpen), value: "open"}, {key: "o", label: i18n.T(i18n.StartMenuBeside), value: "split"}}
	case secActions:
		a := startActions[s.cur[secActions]]
		p.title = i18n.T(a.label)
		p.items = []popItem{{key: "enter", label: i18n.T(i18n.StartMenuRun), value: "open"}}
	}
	p.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) {
		switch it.value {
		case "open":
			return m.startOpen()
		case "split":
			return m.startOpenSplit()
		case "toggle":
			return m.startToggle()
		case "status":
			return m.startStatusPick()
		case "linked", "promote":
			cur, ok := m.startCurrentToday()
			if !ok {
				return m, nil
			}
			if it.value == "linked" {
				return m.startOpenNote(cur.BookID, cur.Root, cur.LinkedNote)
			}
			return m, m.promoteCmd(cur)
		case "d0", "d1", "d7":
			cur, ok := m.startCurrentToday()
			if !ok {
				return m, nil
			}
			n := map[string]int{"d0": 0, "d1": 1, "d7": 7}[it.value]
			return m, m.rescheduleCmd(cur, dayStr(startNow().AddDate(0, 0, n)))
		}
		return m, nil
	}
	m.openPopup(p)
	return m, nil
}

// --- Transformar em nota (SPEC-TEMPLATES §4.5, §6.2) -------------------------

// promoteArgs is the op that turns an agenda item into a note: a task
// through task.promote, a card through card.promote ("" for anything
// else).
func promoteArgs(it StartItem) (string, map[string]any) {
	switch it.Kind {
	case "task":
		return "task.promote", map[string]any{"note": it.Note, "task": it.Addr}
	case "card":
		return "card.promote", map[string]any{"board": it.Note, "card": it.Addr}
	}
	return "", nil
}

// promotedMsg reports a task / card that became a note.
type promotedMsg struct {
	path string
	err  error
}

// promoteCmd runs task.promote / card.promote on the item's book (the
// executor for bound books, the planners for local ones).
func (m Model) promoteCmd(it StartItem) tea.Cmd {
	op, args := promoteArgs(it)
	if op == "" {
		return m.showToast(i18n.T(i18n.StartOnlyTasksPromote), ToastInfo, 2*time.Second)
	}
	if Services.BookOp == nil {
		return m.showToast(i18n.T(i18n.StartUnavailable), ToastInfo, 2*time.Second)
	}
	fn := Services.BookOp
	return func() tea.Msg {
		res, err := fn(it.BookID, it.Root, "", op, args)
		return promotedMsg{path: promotedPath(res), err: err}
	}
}

// promotedPath is the new note's book path in a promote result.
func promotedPath(res any) string {
	r, _ := res.(map[string]any)
	for _, k := range []string{"note", "path"} {
		if s, ok := r[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func (m Model) onPromoted(msg promotedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.showToast(i18n.T(i18n.StartPromoteErr, msg.err.Error()), ToastError, 4*time.Second)
	}
	m.localEdit()
	var reload tea.Cmd
	if m.start != nil {
		reload = m.loadStartAgenda(0)
	}
	label := i18n.T(i18n.StartPromoted)
	if msg.path != "" {
		label = i18n.T(i18n.StartPromotedTo, msg.path)
	}
	return m, tea.Batch(m.showToast(label, ToastSuccess, 3*time.Second), reload, m.reloadCalendars())
}
