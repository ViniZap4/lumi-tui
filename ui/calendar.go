package ui

// The Calendário / Agenda pane (docs/SPEC-KEYMAP.md §4.5, SPEC-DATES;
// owner 2026-12-03 calendar redesign): `Space d c` / `:calendario` and
// `Space d a` / `:agenda` show it in the current pane (the pane keeps its
// note: `q` shows it again), or on its own when no note is open. Month,
// week and day grids plus the agenda list, over agenda.read of this book
// (`b`: every book on this device, like Início's Hoje).
//
//	h l (3l)  day          j k   week (month) / hour (week, day) / item (agenda)
//	H L       month / week / day      t today      m w d   month · week · day
//	Tab ⇧Tab  the cursor day's items  ⏎ o   open (here / beside); no item:
//	          the day (month, week) or its daily note (day)
//	a         new task on the cursor day (and hour)   x  done
//	> <       ±1 day (× count)        + -   ±15 min
//	/ filter  z 24 h   b every book   q close    Esc drops the item, the filter
//
// Writes go through the item's book like Início's (task / card toggles,
// date.set, task.add in the day's daily note): the executor for bound
// books, the planners for local ones.

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

const (
	calMonth  = "month"
	calWeek   = "week"
	calDay    = "day"
	calAgenda = "agenda"
)

// calView is one calendar / agenda pane view (shared by Model copies).
type calView struct {
	mode     string
	anchor   time.Time // the cursor day (local midnight)
	hour     int       // week / day: the cursor hour
	sel      int       // the focused item of the cursor day (-1 none)
	agCur    int       // agenda: the cursor row
	allBooks bool
	fullDay  bool
	filter   string
	count    string
	hints    paneHints // f / F: hint mode

	items        []StartItem
	from, to     string // the window read
	loading      bool
	loaded       bool
	err          string
	gen          int
	root, bookID string // this book
	book         string
}

// calAgendaMsg carries a calendar's agenda read.
type calAgendaMsg struct {
	cv    *calView
	gen   int
	items []StartItem
	err   error
}

// calDailyMsg reports daily.open for a day of the calendar.
type calDailyMsg struct {
	cv    *calView
	root  string
	path  string
	split bool
	err   error
}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

func parseDayLocal(s string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	return t, err == nil
}

// --- opening and closing -----------------------------------------------------

// openCalendar shows Calendário ("calendar") or Agenda ("agenda") in the
// focused pane (split: a vsplit beside it), or on its own without one.
func (m Model) openCalendar(id string, split bool) (Model, tea.Cmd) {
	mode := calMonth
	if id == "agenda" {
		mode = calAgenda
	}
	if m.floatExp {
		m.closeOverlay()
	}
	m.showPalette, m.showHelp, m.showSearch = false, false, false
	if Services.Agenda == nil {
		return m, m.showToast(i18n.T(i18n.CalUnavailable), ToastInfo, 2*time.Second)
	}
	if m.viewMode == ViewSolo && m.solo != nil {
		m.solo.mode = mode
		return m, nil
	}
	cv := &calView{mode: mode, anchor: dayOf(startNow()), hour: 9, sel: -1,
		root: m.rootDir, bookID: m.activeBookID, book: m.bookName()}
	if !m.hasBook() || m.viewMode == ViewStart {
		cv.allBooks = true // Início's agenda is every book's, like Hoje
	}
	if m.viewMode == ViewFullNote && m.ws != nil && m.ws.focus != nil {
		p := m.ws.focus
		if p.cal != nil && !split {
			p.cal.mode = mode
			return m, nil
		}
		m.syncFocusOut()
		if split {
			cmd := m.splitWith(p.buf.note, "vsplit")
			m.ws.focus.cal, m.ws.focus.proj, m.ws.focus.p2 = cv, nil, nil
			return m, tea.Batch(cmd, m.loadCal(cv), m.shapeCmd())
		}
		p.cal, p.proj, p.p2 = cv, nil, nil
		return m, tea.Batch(m.loadCal(cv), m.shapeCmd())
	}
	m.soloBack = m.viewMode
	m.solo = cv
	m.viewMode = ViewSolo
	return m, tea.Batch(m.loadCal(cv), m.shapeCmd())
}

// closeCal is `q`: the pane shows its note again (on its own: back to
// where the calendar was opened from).
func (m Model) closeCal(cv *calView) (Model, tea.Cmd) {
	if m.solo == cv {
		m.solo = nil
		back := m.soloBack
		switch {
		case back == ViewStart:
			m.enterStart()
			return m, m.loadStartAgenda(0)
		case m.ws != nil && m.ws.root != nil:
			m.viewMode = ViewFullNote
		default:
			m.viewMode = ViewHome
		}
		return m, m.shapeCmd()
	}
	if p := m.calPane(cv); p != nil {
		p.cal = nil
		m.statusMsg = i18n.T(i18n.CalViewIs, p.modeLabel())
	}
	return m, m.shapeCmd()
}

// calPane is the pane showing cv (nil: none).
func (m Model) calPane(cv *calView) *notePane {
	if m.ws == nil {
		return nil
	}
	for _, p := range m.ws.leaves() {
		if p.cal == cv {
			return p
		}
	}
	return nil
}

// --- data --------------------------------------------------------------------------

// loadCal reads the window around the cursor day.
func (m Model) loadCal(cv *calView) tea.Cmd {
	if Services.Agenda == nil || cv == nil {
		return nil
	}
	cv.gen++
	gen := cv.gen
	cv.from, cv.to = dayStr(cv.anchor.AddDate(0, 0, -42)), dayStr(cv.anchor.AddDate(0, 0, 62))
	cv.loading = true
	fn, from, to := Services.Agenda, cv.from, cv.to
	return func() tea.Msg {
		items, err := fn(from, to)
		return calAgendaMsg{cv: cv, gen: gen, items: items, err: err}
	}
}

func (m Model) onCalAgenda(msg calAgendaMsg) (tea.Model, tea.Cmd) {
	cv := msg.cv
	if cv == nil || msg.gen != cv.gen {
		return m, nil
	}
	cv.loading = false
	cv.err = ""
	if msg.err != nil {
		cv.err = msg.err.Error()
		return m, nil
	}
	cv.items, cv.loaded = msg.items, true
	sortAgenda(cv.items)
	cv.clamp()
	return m, nil
}

// reloadCalendars re-reads every open calendar (after a write).
func (m Model) reloadCalendars() tea.Cmd {
	var cmds []tea.Cmd
	if m.solo != nil {
		cmds = append(cmds, m.loadCal(m.solo))
	}
	if m.ws != nil {
		for _, p := range m.ws.leaves() {
			if p.cal != nil {
				cmds = append(cmds, m.loadCal(p.cal))
			}
		}
	}
	return tea.Batch(cmds...)
}

// ensureWindow re-reads when the cursor day nears the window's edges.
func (m Model) ensureWindow(cv *calView) tea.Cmd {
	d := dayStr(cv.anchor)
	lo, _ := parseDayLocal(cv.from)
	hi, _ := parseDayLocal(cv.to)
	if cv.from == "" || d < dayStr(lo.AddDate(0, 0, 10)) || d > dayStr(hi.AddDate(0, 0, -10)) {
		return m.loadCal(cv)
	}
	return nil
}

// visible is what the view shows: this book's items (every book's with
// b), the filter applied, daily notes left to the day dots.
func (cv *calView) visible() []StartItem {
	var out []StartItem
	for _, it := range cv.items {
		if !cv.allBooks && !sameRoot(it.Root, cv.root) && (cv.bookID == "" || it.BookID != cv.bookID) {
			continue
		}
		if cv.filter != "" && !startMatch(cv.filter, it.Title, it.Book, it.Kind, strings.Join(it.Tags, " "), strings.Join(it.Assignees, " ")) {
			continue
		}
		out = append(out, it)
	}
	return out
}

// onDay: the item falls on day d (its date, or a span running over it).
func onDay(it StartItem, d string) bool {
	if it.Date == d {
		return true
	}
	return it.End != "" && it.Date != "" && it.Date <= d && d <= it.End
}

// dayItems are day d's items (daily notes out), untimed first, then by time.
func (cv *calView) dayItems(d string) []StartItem {
	var out []StartItem
	for _, it := range cv.visible() {
		if it.Kind != "daily" && onDay(it, d) {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Time == "") != (out[j].Time == "") {
			return out[i].Time == ""
		}
		return out[i].Time < out[j].Time
	})
	return out
}

// hasDaily: day d has a daily note (the month grid's dot).
func (cv *calView) hasDaily(d string) bool {
	for _, it := range cv.visible() {
		if it.Kind == "daily" && it.Date == d {
			return true
		}
	}
	return false
}

// agendaRows is the agenda list from the cursor day: overdue first, then
// every dated item up to the window's end.
func (cv *calView) agendaRows() []StartItem {
	from := dayStr(cv.anchor)
	today := dayStr(startNow())
	var over, rest []StartItem
	for _, it := range cv.visible() {
		switch {
		case it.Kind == "daily" || it.Date == "":
		case it.Overdue && !it.Done && from <= today:
			over = append(over, it)
		case it.Date >= from:
			rest = append(rest, it)
		}
	}
	return append(over, rest...)
}

func (cv *calView) clamp() {
	if cv.mode == calAgenda {
		cv.agCur = clamp(cv.agCur, 0, max(0, len(cv.agendaRows())-1))
		return
	}
	if n := len(cv.dayItems(dayStr(cv.anchor))); cv.sel >= n {
		cv.sel = n - 1
	}
}

// selItem is the item the verbs act on.
func (cv *calView) selItem() (StartItem, bool) {
	if cv.mode == calAgenda {
		rows := cv.agendaRows()
		if cv.agCur < len(rows) {
			return rows[cv.agCur], true
		}
		return StartItem{}, false
	}
	list := cv.dayItems(dayStr(cv.anchor))
	if cv.sel >= 0 && cv.sel < len(list) {
		return list[cv.sel], true
	}
	return StartItem{}, false
}

// hourRange is the week / day grid's hours: 07–22 widened to the items
// (z: the whole day).
func (cv *calView) hourRange(days []string) (int, int) {
	if cv.fullDay {
		return 0, 24
	}
	lo, hi := 7, 23
	for _, d := range days {
		for _, it := range cv.dayItems(d) {
			if h, ok := hourOf(it.Time); ok {
				lo, hi = min(lo, h), max(hi, h+1)
			}
		}
	}
	return lo, hi
}

func hourOf(t string) (int, bool) {
	if len(t) < 2 {
		return 0, false
	}
	h, err := strconv.Atoi(t[:2])
	return h, err == nil && h >= 0 && h < 24
}

func minutesOf(t string) (int, bool) {
	if len(t) < 5 || t[2] != ':' {
		return 0, false
	}
	h, e1 := strconv.Atoi(t[:2])
	mm, e2 := strconv.Atoi(t[3:5])
	if e1 != nil || e2 != nil {
		return 0, false
	}
	return h*60 + mm, true
}

func hhmm(min int) string { return fmt.Sprintf("%02d:%02d", min/60, min%60) }

// weekStart is the Sunday on or before t.
func weekStart(t time.Time) time.Time { return t.AddDate(0, 0, -int(t.Weekday())) }

// --- keys ----------------------------------------------------------------------------

// updateCalPane routes a key to the focused pane's calendar.
func (m Model) updateCalPane(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.notePrefix != "" {
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
	}
	mm, cmd, ok := m.calKey(m.ws.focus.cal, key)
	if ok {
		return mm, cmd
	}
	switch key {
	case "ctrl+w", "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l", "g", "ctrl+c":
		if mm, cmd, ok := m.commonNoteKey(key); ok {
			return mm, cmd
		}
	}
	if mm, cmd, ok := m.globalKey(key); ok {
		return mm, cmd
	}
	return m, nil
}

// updateSolo: the calendar on its own.
func (m Model) updateSolo(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.solo == nil {
		m.viewMode = ViewHome
		return m, nil
	}
	key := msg.String()
	if m.notePrefix != "" {
		pre := m.notePrefix
		m.notePrefix = ""
		switch pre + key {
		case "gb":
			mm, cmd, _ := m.chord("gb")
			return mm, cmd
		case "gs":
			m.showBookDetails = m.bookMgr != nil && m.activeBookID != ""
			return m, nil
		}
	}
	if mm, cmd, ok := m.calKey(m.solo, key); ok {
		return mm, cmd
	}
	switch key {
	case "g":
		m.notePrefix = "g"
		return m, nil
	}
	if mm, cmd, ok := m.globalKey(key); ok {
		return mm, cmd
	}
	return m, nil
}

// calKey runs one calendar key; ok=false lets the host handle it.
func (m Model) calKey(cv *calView, key string) (Model, tea.Cmd, bool) {
	if cv.hints.on {
		mm, cmd := m.calHintKey(cv, key)
		return mm, cmd, true
	}
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' && (key[0] != '0' || cv.count != "") {
		if len(cv.count) < 3 {
			cv.count += key
		}
		return m, nil, true
	}
	n := 1
	if cv.count != "" {
		n, _ = strconv.Atoi(cv.count)
		n = max(1, n)
	}
	cv.count = ""
	move := func(days int) (Model, tea.Cmd, bool) {
		cv.anchor = cv.anchor.AddDate(0, 0, days)
		cv.sel = -1
		if cv.mode == calAgenda {
			cv.agCur = 0
		}
		return m, m.ensureWindow(cv), true
	}
	switch key {
	case "h", "left":
		return move(-n)
	case "l", "right":
		return move(n)
	case "j", "down", "k", "up":
		d := n
		if key == "k" || key == "up" {
			d = -n
		}
		switch cv.mode {
		case calMonth:
			return move(7 * d)
		case calAgenda:
			cv.agCur = clamp(cv.agCur+d, 0, max(0, len(cv.agendaRows())-1))
		default:
			cv.hour = clamp(cv.hour+d, 0, 23)
		}
		return m, nil, true
	case "H", "L":
		d := n
		if key == "H" {
			d = -n
		}
		switch cv.mode {
		case calMonth:
			a := cv.anchor
			first := time.Date(a.Year(), a.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, d, 0)
			cv.anchor = first.AddDate(0, 0, min(a.Day(), 28)-1)
			cv.sel = -1
			return m, m.ensureWindow(cv), true
		case calWeek, calAgenda:
			return move(7 * d)
		}
		return move(d)
	case "t":
		cv.anchor, cv.sel, cv.agCur = dayOf(startNow()), -1, 0
		return m, m.ensureWindow(cv), true
	case "m":
		cv.mode, cv.sel = calMonth, -1
		return m, nil, true
	case "w":
		cv.mode, cv.sel = calWeek, -1
		return m, nil, true
	case "d":
		cv.mode, cv.sel = calDay, -1
		return m, nil, true
	case "z":
		cv.fullDay = !cv.fullDay
		if cv.fullDay {
			m.statusMsg = "24 h"
		} else {
			m.statusMsg = "07–22 h"
		}
		return m, nil, true
	case "b":
		cv.allBooks = !cv.allBooks
		cv.sel, cv.agCur = -1, 0
		if cv.allBooks {
			m.statusMsg = i18n.T(i18n.CalAllBooks)
		} else {
			m.statusMsg = i18n.T(i18n.CalOnlyBook, cv.book)
		}
		return m, nil, true
	case "tab", "shift+tab":
		if cv.mode == calAgenda {
			d := 1
			if key == "shift+tab" {
				d = -1
			}
			if rows := cv.agendaRows(); len(rows) > 0 {
				cv.agCur = (cv.agCur + d + len(rows)) % len(rows)
			}
			return m, nil, true
		}
		list := cv.dayItems(dayStr(cv.anchor))
		if len(list) == 0 {
			m.statusMsg = i18n.T(i18n.CalNoItemDay)
			return m, nil, true
		}
		if key == "tab" {
			cv.sel = (cv.sel + 1) % len(list)
		} else {
			cv.sel = (max(cv.sel, 0) - 1 + len(list)) % len(list)
		}
		if h, ok := hourOf(list[cv.sel].Time); ok && cv.mode != calMonth {
			cv.hour = h
		}
		return m, nil, true
	case "enter", "o":
		split := key == "o"
		if it, ok := cv.selItem(); ok {
			mm, cmd := m.calOpenItem(cv, it, split)
			return mm, cmd, true
		}
		if !split && cv.mode != calDay {
			cv.mode = calDay
			return m, nil, true
		}
		return m, m.calDaily(cv, split), true
	case "a":
		if Services.AddTask == nil {
			return m, m.showToast(i18n.T(i18n.CalUnavailableTerminal), ToastInfo, 2*time.Second), true
		}
		m.showInput, m.inputMode, m.inputValue = true, "caladd", ""
		return m, nil, true
	case "x":
		if it, ok := cv.selItem(); ok {
			return m, m.toggleCmd(it), true
		}
		m.statusMsg = i18n.T(i18n.CalTabPicks)
		return m, nil, true
	case ">", "<":
		it, ok := cv.selItem()
		if !ok {
			m.statusMsg = i18n.T(i18n.CalTabPicks)
			return m, nil, true
		}
		if it.End != "" || it.Date == "" {
			m.statusMsg = i18n.T(i18n.CalMultiDayInNote)
			return m, nil, true
		}
		d := n
		if key == "<" {
			d = -n
		}
		t, _ := parseDayLocal(it.Date)
		to := t.AddDate(0, 0, d)
		if cv.mode != calAgenda {
			cv.anchor = to
		}
		return m, tea.Batch(m.rescheduleCmd(it, dayStr(to)), m.ensureWindow(cv)), true
	case "+", "=", "-":
		it, ok := cv.selItem()
		if !ok {
			m.statusMsg = i18n.T(i18n.CalTabPicks)
			return m, nil, true
		}
		if it.Kind == "note" || it.Kind == "daily" {
			m.statusMsg = i18n.T(i18n.CalNoteTimeInNote)
			return m, nil, true
		}
		m0, ok := minutesOf(it.Time)
		if !ok {
			m0 = cv.hour * 60
		}
		step := 15 * n
		if key == "-" {
			step = -step
		}
		v := clamp(m0+step, 0, 24*60-15)
		target := it.Addr
		return m, m.itemOpCmd(it, "date.set", map[string]any{"target": target, "field": "time", "value": hhmm(v)}, i18n.T(i18n.CalTimeSet, hhmm(v))), true
	case "/":
		m.showInput, m.inputMode, m.inputValue = true, "calfilter", cv.filter
		return m, nil, true
	case "esc":
		switch {
		case cv.sel >= 0:
			cv.sel = -1
		case cv.filter != "":
			cv.filter = ""
		}
		return m, nil, true
	case "q":
		mm, cmd := m.closeCal(cv)
		return mm, cmd, true
	case "f", "F":
		if len(cv.hintTargets()) == 0 {
			m.statusMsg = i18n.T(i18n.CalNothingToOpen)
			return m, nil, true
		}
		cv.hints.start(key == "F")
		return m, nil, true
	case "R", "r":
		return m, m.loadCal(cv), true
	}
	return m, nil, false
}

// focusedCal is the calendar taking keys (solo or the focused pane's).
func (m Model) focusedCal() *calView {
	if m.viewMode == ViewSolo {
		return m.solo
	}
	if m.viewMode == ViewFullNote && m.ws != nil && m.ws.focus != nil {
		return m.ws.focus.cal
	}
	return nil
}

// calSubmit handles the calendar's prompts (quick add, filter).
func (m Model) calSubmit(mode, value string) (tea.Model, tea.Cmd) {
	cv := m.focusedCal()
	if cv == nil {
		return m, nil
	}
	if mode == "calfilter" {
		cv.filter = strings.TrimSpace(value)
		cv.sel, cv.agCur = -1, 0
		return m, nil
	}
	title := strings.Join(strings.Fields(value), " ")
	if title == "" {
		return m, nil
	}
	date := dayStr(cv.anchor)
	text := title + " 📅 " + date
	if cv.mode == calWeek || cv.mode == calDay {
		text += " (@" + date + " " + hhmm(cv.hour*60) + ")"
	}
	fn, root := Services.AddTask, cv.root
	if fn == nil || root == "" {
		return m, m.showToast(i18n.T(i18n.CalOpenBookFirst), ToastInfo, 2*time.Second)
	}
	return m, func() tea.Msg {
		return itemOpMsg{ok: i18n.T(i18n.CalTaskCreated), err: fn(root, date, text)}
	}
}

// calOpenItem opens an item's note: here (the calendar gives way) or
// beside it.
func (m Model) calOpenItem(cv *calView, it StartItem, split bool) (Model, tea.Cmd) {
	return m.calOpenNote(cv, it.BookID, it.Root, it.Note, split)
}

func (m Model) calOpenNote(cv *calView, bookID, root, rel string, split bool) (Model, tea.Cmd) {
	if split && sameRoot(root, m.rootDir) && m.calPane(cv) != nil {
		m.viewMode = ViewFullNote
		return m.openRelSplit(root, rel)
	}
	if p := m.calPane(cv); p != nil && sameRoot(root, m.rootDir) {
		p.cal = nil
	}
	if m.solo == cv && sameRoot(root, m.rootDir) {
		m.solo = nil
	}
	tm, cmd := m.startOpenNote(bookID, root, rel)
	return tm.(Model), cmd
}

// openRelSplit opens a note of this book (book path rel) in a vsplit of
// the focused pane.
func (m Model) openRelSplit(root, rel string) (Model, tea.Cmd) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if !pathIsInsideVault(root, abs) {
		return m, nil
	}
	note, err := filesystem.ReadNote(abs)
	if err != nil || note == nil {
		return m, m.showToast(i18n.T(i18n.CalNoteNotFound, rel), ToastError, 3*time.Second)
	}
	m.syncFocusOut()
	var cmd tea.Cmd
	if m.ws != nil && m.ws.root != nil {
		cmd = m.splitWith(note, "vsplit")
	} else {
		m.openNote(note)
	}
	m.viewMode = ViewFullNote
	return m, tea.Batch(cmd, m.shapeCmd())
}

// calDaily opens the cursor day's daily note (daily.open).
func (m Model) calDaily(cv *calView, split bool) tea.Cmd {
	if Services.DailyAt == nil || cv.root == "" {
		return m.showToast(i18n.T(i18n.CalDailyUnavailable), ToastInfo, 2*time.Second)
	}
	fn, root, date := Services.DailyAt, cv.root, dayStr(cv.anchor)
	return func() tea.Msg {
		p, err := fn(root, date)
		return calDailyMsg{cv: cv, root: root, path: p, split: split, err: err}
	}
}

func (m Model) onCalDaily(msg calDailyMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.showToast(msg.err.Error(), ToastError, 4*time.Second)
	}
	m.localEdit()
	mm, cmd := m.calOpenNote(msg.cv, m.activeBookID, msg.root, msg.path, msg.split)
	return mm, tea.Batch(cmd, m.reloadCalendars())
}

// --- render ---------------------------------------------------------------------------

// renderSolo is the calendar with no note pane.
func (m Model) renderSolo() string {
	if m.solo == nil {
		return ""
	}
	return strings.Join(m.renderCal(m.solo, m.width, m.contentHeight(), true), "\n")
}

// calTitle is the header's period.
func (cv *calView) calTitle() string {
	a := cv.anchor
	switch cv.mode {
	case calMonth:
		return i18n.T(i18n.CalTitleMonth, i18n.MonthYear(a))
	case calWeek:
		f := weekStart(a)
		l := f.AddDate(0, 0, 6)
		return i18n.T(i18n.CalTitleWeek, i18n.DayMonth(f), i18n.DayMonthYear(l))
	case calDay:
		return i18n.T(i18n.CalTitleDay, i18n.WeekdayDayMonth(a))
	}
	return i18n.T(i18n.CalTitleAgenda, i18n.NumericDayMonth(a))
}

// renderCal paints cv in w×h.
func (m Model) renderCal(cv *calView, w, h int, focused bool) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	head := lipgloss.NewStyle().Foreground(primaryColor).Bold(true)
	scope := i18n.T(i18n.CalScopeBook, cv.book)
	if cv.allBooks || cv.book == "" {
		scope = i18n.T(i18n.CalAllBooks)
	}
	right := scope
	if cv.filter != "" {
		right = "/ " + cv.filter + " · " + right
	}
	if cv.fullDay && (cv.mode == calWeek || cv.mode == calDay) {
		right = "24 h · " + right
	}
	if cv.loading && !cv.loaded {
		right = i18n.T(i18n.CalLoading) + " · " + right
	}
	left := head.Render(" " + cv.calTitle())
	gap := max(1, w-lipgloss.Width(left)-lipgloss.Width(right)-1)
	lines := []string{left + strings.Repeat(" ", gap) + dim.Render(truncate(right, max(4, w-lipgloss.Width(left)-2)))}
	if cv.err != "" {
		lines = append(lines, lipgloss.NewStyle().Foreground(t.Warning).Render(" "+i18n.T(i18n.CalUnavailableErr, truncate(cv.err, w-24))))
	}
	body := h - len(lines)
	switch cv.mode {
	case calMonth:
		lines = append(lines, m.renderCalMonth(cv, w, body)...)
	case calWeek:
		lines = append(lines, m.renderCalWeek(cv, w, body)...)
	case calDay:
		lines = append(lines, m.renderCalDay(cv, w, body)...)
	default:
		lines = append(lines, m.renderCalAgenda(cv, w, body)...)
	}
	return fitBlock(lines, w, h)
}

// itemGlyph is an item's box / kind mark.
func itemGlyph(it StartItem) string {
	switch {
	case it.Marker != "":
		g, _ := statusGlyph(it.Marker[:1], it.Marker[1:])
		return g
	case it.Kind == "task" || it.Kind == "card":
		if it.Done {
			return "☑"
		}
		return "☐"
	case it.Kind == "canvas":
		return kindCanvas.glyph()
	}
	return "·"
}

// itemStyle colours an item (overdue: warning; done: dim).
func itemStyle(it StartItem) lipgloss.Style {
	t := theme.Current
	switch {
	case it.Overdue && !it.Done:
		return lipgloss.NewStyle().Foreground(t.Error)
	case it.Done:
		return lipgloss.NewStyle().Foreground(t.TextDim)
	case it.Kind == "card":
		return lipgloss.NewStyle().Foreground(t.Secondary)
	}
	return lipgloss.NewStyle().Foreground(t.Text)
}

// dayList is the cursor day's item list under the grids (the Tab focus).
func (m Model) dayList(cv *calView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	d := dayStr(cv.anchor)
	list := cv.dayItems(d)
	out := []string{dim.Render(" " + i18n.WeekdayLong(cv.anchor.Weekday()) + ", " + i18n.NumericDayMonth(cv.anchor) + " · " + itemsLabel(len(list)) + i18n.T(i18n.CalDayListKeys))}
	for i, it := range list {
		if len(out) >= h {
			break
		}
		out = append(out, m.calItemLine(cv, it, i == cv.sel, w, true, cv.hintTag(d, i)))
	}
	return out
}

func itemsLabel(n int) string {
	if n == 0 {
		return i18n.T(i18n.CalNothing)
	}
	return i18n.N(i18n.CalItemsN, n)
}

// calItemLine is one item row ("  ☐ 10:00 Título   Livro").
func (m Model) calItemLine(cv *calView, it StartItem, on bool, w int, withTime bool, tag string) string {
	t := theme.Current
	left := " " + itemGlyph(it) + " "
	tagW := lipgloss.Width(tag)
	if tag != "" {
		on = false
		left = itemGlyph(it) + " "
	}
	if withTime && it.Time != "" {
		left += it.Time + " "
	}
	left += it.Title
	if it.LinkedNote != "" {
		left += " ↗"
	}
	right := ""
	if cv.allBooks || !sameRoot(it.Root, cv.root) {
		right = it.Book
	}
	if it.Lane != "" {
		right = strings.TrimSpace(it.Lane + "  " + right)
	}
	left = truncate(left, max(4, w-lipgloss.Width(right)-2-tagW))
	pad := max(1, w-lipgloss.Width(left)-tagW-lipgloss.Width(right)-1)
	if on {
		return lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true).
			Render(padRight(left+strings.Repeat(" ", pad)+right, w))
	}
	if tag != "" {
		return " " + tag + itemStyle(it).Render(left) + strings.Repeat(" ", max(0, pad-1)) + lipgloss.NewStyle().Foreground(t.TextDim).Render(right)
	}
	return itemStyle(it).Render(left) + strings.Repeat(" ", pad) + lipgloss.NewStyle().Foreground(t.TextDim).Render(right)
}

func (m Model) renderCalMonth(cv *calView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	a := cv.anchor
	first := time.Date(a.Year(), a.Month(), 1, 0, 0, 0, 0, time.Local)
	start := weekStart(first)
	weeks := 6
	if start.AddDate(0, 0, 35).Month() != a.Month() {
		weeks = 5
	}
	footer := min(6, max(2, h/4))
	cellH := max(2, (h-1-footer)/weeks)
	cellW := max(4, (w-1)/7)
	today := dayStr(startNow())
	var out []string
	hdr := ""
	for wd := time.Sunday; wd <= time.Saturday; wd++ {
		hdr += padRight(i18n.WeekdayShort(wd), cellW)
	}
	out = append(out, dim.Render(hdr))
	for wk := 0; wk < weeks; wk++ {
		rows := make([]string, cellH)
		for wd := 0; wd < 7; wd++ {
			day := start.AddDate(0, 0, wk*7+wd)
			ds := dayStr(day)
			items := cv.dayItems(ds)
			num := fmt.Sprintf("%2d", day.Day())
			if cv.hasDaily(ds) {
				num += "•"
			}
			ns := lipgloss.NewStyle().Foreground(t.Text)
			switch {
			case ds == dayStr(a):
				ns = lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true)
			case ds == today:
				ns = lipgloss.NewStyle().Foreground(primaryColor).Bold(true)
			case day.Month() != a.Month():
				ns = dim
			}
			cell := make([]string, cellH)
			cell[0] = ns.Render(num) + strings.Repeat(" ", max(0, cellW-lipgloss.Width(num)))
			for i := 1; i < cellH; i++ {
				k := i - 1
				switch {
				case k < len(items) && (i < cellH-1 || len(items) == cellH-1):
					it := items[k]
					txt := truncate(itemGlyph(it)+" "+it.Title, cellW-1)
					st := itemStyle(it)
					if ds == dayStr(a) && k == cv.sel {
						st = lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono)
					}
					if tag := cv.hintTag(ds, k); tag != "" {
						txt = truncate(itemGlyph(it)+" "+it.Title, max(1, cellW-1-lipgloss.Width(tag)))
						txt = tag + itemStyle(it).Render(txt)
						st = lipgloss.NewStyle()
					}
					cell[i] = st.Render(txt) + strings.Repeat(" ", max(0, cellW-lipgloss.Width(txt)))
				case k < len(items):
					more := fmt.Sprintf("+%d", len(items)-k)
					cell[i] = dim.Render(more) + strings.Repeat(" ", max(0, cellW-len(more)))
				default:
					cell[i] = strings.Repeat(" ", cellW)
				}
			}
			for i := range rows {
				rows[i] += cell[i]
			}
		}
		out = append(out, rows...)
	}
	for len(out) < h-footer {
		out = append(out, "")
	}
	return append(out, m.dayList(cv, w, footer)...)
}

func (m Model) renderCalWeek(cv *calView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	f := weekStart(cv.anchor)
	var days []string
	for i := 0; i < 7; i++ {
		days = append(days, dayStr(f.AddDate(0, 0, i)))
	}
	lo, hi := cv.hourRange(days)
	gut := 6
	colW := max(4, (w-gut)/7)
	footer := min(6, max(2, h/4))
	today := dayStr(startNow())
	cur := dayStr(cv.anchor)
	hdr := strings.Repeat(" ", gut)
	for i, d := range days {
		day := f.AddDate(0, 0, i)
		lab := padRight(fmt.Sprintf(" %s %d", i18n.WeekdayShort(day.Weekday()), day.Day()), colW)
		switch {
		case d == cur:
			lab = lipgloss.NewStyle().Foreground(t.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true).Render(lab)
		case d == today:
			lab = lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render(lab)
		default:
			lab = dim.Render(lab)
		}
		hdr += lab
	}
	out := []string{hdr}
	cellAt := func(d string, hour int) (string, lipgloss.Style, int, string) {
		var at []StartItem
		first := -1
		for i, it := range cv.dayItems(d) {
			hh, ok := hourOf(it.Time)
			if (hour < 0 && it.Time == "") || (ok && hh == hour) {
				if first < 0 {
					first = i
				}
				at = append(at, it)
			}
		}
		if len(at) == 0 {
			return "", lipgloss.NewStyle(), 0, ""
		}
		return itemGlyph(at[0]) + " " + at[0].Title, itemStyle(at[0]), len(at), cv.hintTag(d, first)
	}
	row := func(label string, hour int) string {
		line := dim.Render(padRight(label, gut))
		for _, d := range days {
			txt, st, n, tag := cellAt(d, hour)
			tw := lipgloss.Width(tag)
			if n > 1 {
				txt = truncate(txt, max(1, colW-4-tw)) + fmt.Sprintf("+%d", n-1)
			}
			txt = truncate(txt, max(1, colW-1-tw))
			cell := padRight(" "+txt, colW-tw)
			if tag != "" {
				cell = " " + tag + st.Render(padRight(txt, colW-1-tw))
				line += cell
				continue
			}
			if d == cur && hour == cv.hour {
				cell = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Render(cell)
			} else {
				cell = st.Render(cell)
			}
			line += cell
		}
		return line
	}
	out = append(out, row(" "+i18n.T(i18n.CalAllDay), -1))
	gridH := max(1, h-len(out)-footer)
	top := lo
	if cv.hour >= top+gridH {
		top = cv.hour - gridH + 1
	}
	if cv.hour < top {
		top = cv.hour
	}
	for hr := top; hr < hi && hr < top+gridH; hr++ {
		out = append(out, row(fmt.Sprintf(" %02d", hr), hr))
	}
	for len(out) < h-footer {
		out = append(out, "")
	}
	return append(out, m.dayList(cv, w, footer)...)
}

func (m Model) renderCalDay(cv *calView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	d := dayStr(cv.anchor)
	items := cv.dayItems(d)
	lo, hi := cv.hourRange([]string{d})
	var out []string
	cursorLine := 0
	untimed := 0
	for i, it := range items {
		if it.Time != "" {
			continue
		}
		untimed++
		if i == cv.sel {
			cursorLine = len(out)
		}
		out = append(out, dim.Render(" "+padRight(i18n.T(i18n.CalAllDay), 5))+m.calItemLine(cv, it, i == cv.sel, w-6, false, cv.hintTag(d, i)))
	}
	if untimed == 0 {
		out = append(out, dim.Render(" "+padRight(i18n.T(i18n.CalAllDay), 5)+" —"))
	}
	for hr := lo; hr < hi; hr++ {
		label := fmt.Sprintf(" %02d   ", hr)
		ls := dim
		if hr == cv.hour {
			ls = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
			if cv.sel < 0 {
				cursorLine = len(out)
			}
		}
		any := false
		for i, it := range items {
			if hh, ok := hourOf(it.Time); ok && hh == hr {
				if i == cv.sel {
					cursorLine = len(out)
				}
				out = append(out, ls.Render(label)+m.calItemLine(cv, it, i == cv.sel, w-6, true, cv.hintTag(d, i)))
				label = "      "
				any = true
			}
		}
		if !any {
			line := ls.Render(label) + dim.Render("·")
			if hr == cv.hour {
				line = ls.Render(label) + lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Render(padRight(" ", w-7))
			}
			out = append(out, line)
		}
	}
	if len(out) > h {
		top := clamp(cursorLine-h/2, 0, len(out)-h)
		out = out[top : top+h]
	}
	return out
}

func (m Model) renderCalAgenda(cv *calView, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	rows := cv.agendaRows()
	var out []string
	if len(rows) == 0 {
		if cv.loading {
			return []string{dim.Render("  " + i18n.T(i18n.CalLoading))}
		}
		return []string{dim.Render("  " + i18n.T(i18n.CalAgendaEmpty))}
	}
	today := dayStr(startNow())
	cursorLine, group := 0, ""
	for i, it := range rows {
		g := it.Date
		if it.Overdue && !it.Done && it.Date < today {
			g = i18n.T(i18n.CalOverdue)
		}
		if g != group {
			group = g
			label := g
			if dd, ok := parseDayLocal(g); ok {
				label = i18n.WeekdayLong(dd.Weekday()) + ", " + i18n.NumericDayMonth(dd)
				if g == today {
					label = i18n.T(i18n.CalTodayPrefix, label)
				}
			}
			if len(out) > 0 {
				out = append(out, "")
			}
			out = append(out, lipgloss.NewStyle().Foreground(t.Accent).Render(" "+label))
		}
		if i == cv.agCur {
			cursorLine = len(out)
		}
		out = append(out, m.calItemLine(cv, it, i == cv.agCur, w, true, cv.hintTag("", i)))
	}
	if len(out) > h {
		top := clamp(cursorLine-h/2, 0, len(out)-h)
		out = out[top : top+h]
	}
	return out
}
