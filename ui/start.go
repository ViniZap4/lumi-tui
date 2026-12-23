package ui

import (
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/transclude"
)

// Início (HOME.md, owner 2026-12-03): what `lumi` with no arguments
// opens (config `on_launch: home`, the default). Calm and keyboard
// first: a greeting with today's date and the accounts' state, Hoje
// (today + overdue across every book on this device), Recentes (notes
// opened in this terminal), Livros (grouped by account) and a row of
// quick actions.
//
// Keys (HOME2, owner 2026-12-03; SPEC-KEYMAP context home): j/k (with
// counts) move across ONE list spanning Hoje → Recentes → Livros →
// Ações, gg / G first / last item, ⌃d / ⌃u half a screen, Tab /
// Shift-Tab change section, ⏎ / l open, h drops the Recentes book
// filter, f sets / cycles it, / filters every section (n / N next /
// previous item, Esc clears), x checks a Hoje item, gb the Livros section,
// g1–g9 a book, - the explorer, Space the palette (`Space g h` from
// anywhere comes back here, also `:inicio` and the palette's "Início"),
// Esc back to the open book, q quit.

// StartItem is one agenda item on Início (agenda.read across books).
type StartItem struct {
	BookID  string
	Book    string
	Root    string // the book's folder on this device ("" when none)
	Note    string // path inside the book, slash-separated
	NoteID  string
	Kind    string // task|card|canvas|note|daily
	Title   string
	Date    string
	Time    string
	Lane    string
	Done    bool
	Overdue bool
	Addr    any // the op address (task.toggle / card.toggle)
	// Marker is the item's status marker when it is not plain GFM
	// (`[/]`, `[-]`, `[x!]`; docs/SPEC-PROJECTS.md §2), else "".
	Marker     string
	InProgress bool // IN_PROGRESS: "em andamento"
	// The dates the item is filed under (date.set picks the field to
	// move: due, else scheduled, start, a note's date) and its people.
	Due, Scheduled, Start, End, Remind string
	Tags, Assignees                    []string
	// LinkedNote is the note a promoted task or card stands for
	// (agenda.read's linked_note, SPEC-DATES §3.2): "abrir nota" opens it.
	LinkedNote string
}

// HomeServices are the agenda calls Início needs; main wires them to the
// ops layer (agenda.read, task/card.toggle, daily.open) so the UI never
// talks to the executor itself. Nil functions turn the feature off.
type HomeServices struct {
	// Agenda reads [from, to] (plus overdue) across every book.
	Agenda func(from, to string) ([]StartItem, error)
	// Toggle checks / unchecks one item.
	Toggle func(it StartItem, checked bool) error
	// Daily opens (creates) today's daily note of the book at root and
	// returns its absolute path.
	Daily func(root string) (string, error)
	// ItemOp runs one op on an item's note (date.set, task.setStatus,
	// card.setStatus).
	ItemOp func(it StartItem, op string, args map[string]any) error
	// DailyAt opens (creates) the daily note of date in the book at root
	// and returns its book path.
	DailyAt func(root, date string) (string, error)
	// AddTask adds a task line to date's daily note (task.add).
	AddTask func(root, date, text string) error
	// BookOp runs one registry op on a book (by id, else by its folder
	// root) and returns the op's result: the executor for bound books,
	// the planners for local ones. note is the note a note-scope op
	// edits ("" for multi-note ops, which name their notes in args).
	BookOp func(bookID, root, note, op string, args map[string]any) (any, error)
	// ProjectOp runs one op of the projects v2 screen (issue.list,
	// issue.move, issue.set, issue.create, project.list, roadmap.read) on
	// a book and returns the result and the changeset id it made ("" for
	// reads). Nil turns the v2 screen off.
	ProjectOp func(bookID, root, op string, args map[string]any) (any, string, error)
	// ProjectsInfo is the book's projects.model (1 or 2) and its issue
	// status and type registries (nil: the defaults).
	ProjectsInfo func(bookID, root string) (int, []ops.IssueStatus, []ops.IssueType)
	// FlowPolicy is the book's issues.flow_policy (SPEC-QUADRO-VIVO §4.1:
	// free, confirm or block; "" = free). Nil = free.
	FlowPolicy func(bookID, root string) string
	// CommentsHeading is the book's comments.heading ("" = the default,
	// SPEC-QUADRO-VIVO §10.1): the section readers hide. Nil = default.
	CommentsHeading func(bookID, root string) string
	// CommentAuthor is the name local comments are signed with
	// (comments.author, else the login name; SPEC-QUADRO-VIVO §10.2).
	CommentAuthor func() string
	// ProjectFolders are the root folders the explorer hides in a model 2
	// book unless books.explorer.show-project-folders (nil = none).
	ProjectFolders func(bookID, root string) []string
	// Undo reverts a changeset and returns the id that redoes it.
	Undo func(bookID, root, changeset string) (string, error)
}

// NoteArg names the note of a note-scope op sent through ProjectOp
// (comment.*, task.setStatus on an issue note): a book-relative path the
// host strips before the op runs.
const NoteArg = "@note"

// Services is set once by main before the program starts.
var Services HomeServices

// startNow is Início's clock (tests pin it).
var startNow = time.Now

// Início sections, in Tab order.
const (
	secToday = iota // HOME3: no Hoje list (the count lives in the status line); always empty
	secBooks
	secRecent  // only under the `/` filter
	secActions // HOME3: no quick actions; always empty
	secCount
)

// startTodayMax is how many Hoje items show.
const startTodayMax = 8

// startAction is one quick action.
type startAction struct {
	id    string
	label i18n.Key // translated at display time
	keys  string
}

var startActions = []startAction{
	{"new", i18n.StartActNewNote, "a"},
	{"agenda", i18n.StartActAgenda, "␣da"},
	{"calendar", i18n.StartActCalendar, "␣dc"},
	{"daily", i18n.StartActToday, "␣dh"},
	{"palette", i18n.StartActPalette, "␣␣"},
	{"search", i18n.StartActSearch, ""},
}

// startState is Início's state (shared by Model copies).
type startState struct {
	sec    int
	cur    [secCount]int
	prefix string

	items   []StartItem // the agenda read for Hoje
	loaded  bool
	loading bool
	err     string
	gen     int

	recent []recents.Entry

	// query is the `/` filter (typing: the input line has the keys).
	query  string
	typing bool
	// count is a pending count prefix (5j).
	count string

	// hints: f / F label every row (hint mode; F opens beside); hintKeys
	// is what was typed of a label.
	hints     bool
	hintSplit bool
	hintKeys  string
	// beforeConfig: settings were opened from Início (Esc comes back).
	beforeConfig bool
}

// startCache keeps the last agenda read across model restarts (a book
// switch restarts the program): Início paints it at once, then refreshes.
var startCache struct {
	sync.Mutex
	today string
	items []StartItem
	ok    bool
}

// startAgendaMsg carries an agenda read (days 0 = Hoje).
type startAgendaMsg struct {
	items []StartItem
	err   error
	gen   int
	days  int
}

// startToggledMsg reports a Hoje toggle.
type startToggledMsg struct {
	title string
	done  bool
	err   error
}

// startDailyMsg reports daily.open.
type startDailyMsg struct {
	path string
	err  error
}

func dayStr(t time.Time) string { return t.Format("2006-01-02") }

// greeting is the header's salutation by time of day.
func greeting(t time.Time) string {
	switch h := t.Hour(); {
	case h >= 5 && h < 12:
		return i18n.T(i18n.StartGoodMorning)
	case h >= 12 && h < 18:
		return i18n.T(i18n.StartGoodAfternoon)
	}
	return i18n.T(i18n.StartGoodEvening)
}

// longDate is "quarta-feira, 2 de dezembro de 2026" /
// "Wednesday, December 2, 2026".
func longDate(t time.Time) string { return i18n.LongDate(t) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// startToday picks Hoje's items: undone, due today or overdue, overdue
// first (oldest first), then today's by time. It returns at most limit
// items and how many matched in all.
func startToday(items []StartItem, today string, limit int) ([]StartItem, int) {
	var out []StartItem
	for _, it := range items {
		if it.Done || it.Date == "" || it.Kind == "daily" {
			continue
		}
		if it.Date == today || it.Overdue || it.Date < today {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ao, bo := a.Date < today, b.Date < today
		if ao != bo {
			return ao
		}
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if (a.Time == "") != (b.Time == "") {
			return a.Time != ""
		}
		return a.Time < b.Time
	})
	n := len(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, n
}

// agendaSectionOf files an item under the agenda's sections.
func agendaSectionOf(it StartItem, today string) string {
	switch {
	case it.Date == "":
		return i18n.T(i18n.StartSecNoDate)
	case it.Overdue || (it.Date < today && !it.Done):
		return i18n.T(i18n.StartSecOverdue)
	case it.Date == today:
		return i18n.T(i18n.StartSecToday)
	}
	t, _ := time.Parse("2006-01-02", today)
	if it.Date == dayStr(t.AddDate(0, 0, 1)) {
		return i18n.T(i18n.StartSecTomorrow)
	}
	if it.Date <= dayStr(t.AddDate(0, 0, 7)) {
		return i18n.T(i18n.StartSecNext7)
	}
	return i18n.T(i18n.StartSecLater)
}

// --- the model side ------------------------------------------------------

// NewStartModel builds the model at Início for the book at rootDir
// (the active book, or the current folder without one).
func NewStartModel(rootDir string) Model {
	m := newBaseModel(rootDir)
	m.enterStart()
	return m
}

// SwitchNote is the note to open after SwitchTarget ("" for the book's
// last note).
func (m Model) SwitchNote() string { return m.switchNote }

// enterStart shows Início (no command: Init / goStart load the data).
func (m *Model) enterStart() {
	if m.start == nil {
		m.start = &startState{}
	}
	m.viewMode = ViewStart
	m.floatExp = false
	m.hover = nil
	m.start.recent = recents.Load()
	startCache.Lock()
	if startCache.ok && startCache.today == dayStr(startNow()) {
		m.start.items, m.start.loaded = startCache.items, true
	}
	startCache.Unlock()
	m.clampStart()
}

// goStart: `Space g h`, `:inicio`, the palette's "Início".
func (m Model) goStart() (Model, tea.Cmd) {
	m.syncFocusOut()
	if m.floatExp {
		m.closeOverlay()
	}
	m.showPalette, m.showHelp, m.showSearch = false, false, false
	m.enterStart()
	return m, tea.Batch(m.loadStartAgenda(0), m.shapeCmd())
}

// loadStartAgenda reads Hoje's agenda off the UI thread (days is always
// 0 here; the calendar pane reads its own window, calendar.go).
func (m *Model) loadStartAgenda(days int) tea.Cmd {
	if Services.Agenda == nil || m.start == nil {
		return nil
	}
	m.start.gen++
	gen := m.start.gen
	now := startNow()
	from, to := dayStr(now), dayStr(now)
	m.start.loading = true
	fn := Services.Agenda
	return func() tea.Msg {
		items, err := fn(from, to)
		return startAgendaMsg{items: items, err: err, gen: gen, days: days}
	}
}

func (m Model) onStartAgenda(msg startAgendaMsg) (tea.Model, tea.Cmd) {
	s := m.start
	if s == nil || msg.gen != s.gen {
		return m, nil
	}
	s.loading = false
	s.err = ""
	if msg.err != nil {
		s.err = msg.err.Error()
	} else {
		s.items, s.loaded = msg.items, true
		startCache.Lock()
		startCache.today, startCache.items, startCache.ok = dayStr(startNow()), msg.items, true
		startCache.Unlock()
	}
	m.clampStart()
	return m, nil
}

func sortAgenda(items []StartItem) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if (a.Date == "") != (b.Date == "") {
			return a.Date != ""
		}
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Time != b.Time {
			return a.Time < b.Time
		}
		return a.Book < b.Book
	})
}

// startMatch: the `/` filter matches text (case- and accent-insensitive
// substring; an empty filter matches everything).
func startMatch(query string, text ...string) bool {
	q := strings.TrimSpace(transclude.Fold(query))
	if q == "" {
		return true
	}
	return strings.Contains(transclude.Fold(strings.Join(text, " ")), q)
}

func (m Model) startQuery() string {
	if m.start == nil {
		return ""
	}
	return m.start.query
}

// startTodayItems is Hoje's list now (filtered), and how many matched.
func (m Model) startTodayItems() ([]StartItem, int) {
	if m.start == nil {
		return nil, 0
	}
	items := m.start.items
	if q := m.start.query; q != "" {
		items = nil
		for _, it := range m.start.items {
			if startMatch(q, it.Title, it.Book) {
				items = append(items, it)
			}
		}
	}
	return startToday(items, dayStr(startNow()), startTodayMax)
}

// startGroup is one header's books on Início (SPEC-PARTE2 §2.1 item 3,
// §2.2): an account ("user@host", or "Este aparelho" for local books).
type startGroup struct {
	key   string // bookGroup: "local" or "user@host"
	label string
	idx   []int // registry indexes, manual order
}

// startGrouped: Início draws account headers (more than one account on
// this device, local books counting as one).
func (m Model) startGrouped() bool {
	seen := map[string]bool{}
	for _, b := range m.shelfRegistry() {
		seen[bookGroup(b)] = true
	}
	return len(seen) > 1
}

// startGroups is Início's list: the books in the device's manual order
// (books.yaml, registry indexes), grouped by account when there is more
// than one (groups in the order of their first book, manual order
// inside; LUMI-292), filtered by the `/` query (a
// match on a header keeps its whole group). Without grouping it is one
// group with no label.
func (m Model) startGroups() []startGroup {
	reg := m.shelfRegistry()
	all := m.startBooksAll()
	grouped := m.startGrouped()
	var out []startGroup
	at := map[string]int{}
	for _, ix := range all {
		k := ""
		if grouped {
			k = bookGroup(reg[ix])
		}
		g, ok := at[k]
		if !ok {
			g = len(out)
			at[k] = g
			label := ""
			if grouped {
				label = i18n.T(i18n.SwThisDevice)
				if reg[ix].IsBound() {
					label = k
				}
			}
			out = append(out, startGroup{key: k, label: label})
		}
		out[g].idx = append(out[g].idx, ix)
	}
	q := m.startQuery()
	if q == "" {
		return out
	}
	var kept []startGroup
	for _, g := range out {
		if g.label != "" && startMatch(q, g.label) {
			kept = append(kept, g)
			continue
		}
		ng := startGroup{key: g.key, label: g.label}
		for _, ix := range g.idx {
			if startMatch(q, reg[ix].Name) {
				ng.idx = append(ng.idx, ix)
			}
		}
		if len(ng.idx) > 0 {
			kept = append(kept, ng)
		}
	}
	return kept
}

// startBooks is the book rows in cursor order (the groups flattened).
func (m Model) startBooks() []int {
	var out []int
	for _, g := range m.startGroups() {
		out = append(out, g.idx...)
	}
	return out
}

// startCursorBook is the book under Início's cursor.
func (m Model) startCursorBook() (books.Book, bool) {
	s := m.start
	if s == nil || s.sec != secBooks {
		return books.Book{}, false
	}
	flat := m.startBooks()
	if s.cur[secBooks] >= len(flat) {
		return books.Book{}, false
	}
	return m.shelfRegistry()[flat[s.cur[secBooks]]], true
}

// startReorder (J / K on a book row, books.move): the book trades places
// with its neighbour of the same account group in the registry order
// (books.yaml), which is also the order Início lists (SPEC-PARTE2 §2.1,
// LUMI-292). Off while the filter is active; last_opened_at is never
// touched.
func (m Model) startReorder(d int) (tea.Model, tea.Cmd) {
	b, ok := m.startCursorBook()
	if !ok || m.bookMgr == nil {
		return m, nil
	}
	if m.startQuery() != "" {
		return m, m.showToast(i18n.T(i18n.StartReorderFiltering), ToastInfo, 2*time.Second)
	}
	if homeMoveOrder(m.shelfRegistry(), b.ID, d, false) == nil {
		return m, nil
	}
	err := m.bookMgr.UpdateRegistry(func(r *books.Registry) bool {
		next := homeMoveOrder(r.Books, b.ID, d, false)
		if next == nil {
			return false
		}
		r.Books = next
		return true
	})
	if err != nil {
		return m, m.showToast(i18n.T(i18n.BookToastErr, err.Error()), ToastError, 4*time.Second)
	}
	m.startFollowBook(b.ID)
	return m, nil
}

// homeManualOrder is a copy of reg in the manual order: sort, then id.
func homeManualOrder(reg []books.Book) []books.Book {
	ord := append([]books.Book(nil), reg...)
	sort.SliceStable(ord, func(i, j int) bool {
		if ord[i].Sort != ord[j].Sort {
			return ord[i].Sort < ord[j].Sort
		}
		return ord[i].ID < ord[j].ID
	})
	return ord
}

// homeMoveOrder is books.move, pure (spec/vectors/home): reg in the manual
// order (sort, then id), the book id swapped with the next (d > 0) or
// previous book of its account group, sort renumbered in steps of 10.
// Nil when nothing moves (group edge, unknown id, filtering).
func homeMoveOrder(reg []books.Book, id string, d int, filtering bool) []books.Book {
	if filtering || d == 0 {
		return nil
	}
	ord := homeManualOrder(reg)
	at := -1
	for i := range ord {
		if ord[i].ID == id {
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	if d > 0 {
		d = 1
	} else {
		d = -1
	}
	for j := at + d; j >= 0 && j < len(ord); j += d {
		if bookGroup(ord[j]) != bookGroup(ord[at]) {
			continue
		}
		ord[at], ord[j] = ord[j], ord[at]
		for i := range ord {
			ord[i].Sort = (i + 1) * books.SortStep
		}
		return ord
	}
	return nil
}

// startFollowBook puts the cursor back on book id (after a reorder).
func (m *Model) startFollowBook(id string) {
	reg := m.shelfRegistry()
	for i, ix := range m.startBooks() {
		if reg[ix].ID == id {
			m.start.sec, m.start.cur[secBooks] = secBooks, i
		}
	}
}

// startToOpenBook puts the cursor on the open book's row with the filter
// cleared (books.open: gb, the chip, h at the explorer's book root).
func (m *Model) startToOpenBook() {
	s := m.start
	if s == nil {
		return
	}
	s.query, s.typing, s.prefix, s.count = "", false, "", ""
	s.hints, s.hintKeys = false, ""
	reg := m.shelfRegistry()
	for i, ix := range m.startBooks() {
		if reg[ix].ID == m.activeBookID && m.activeBookID != "" {
			s.sec, s.cur[secBooks] = secBooks, i
			return
		}
	}
	m.clampStart()
}

// startBooksSwitcher is every book in the switcher's stable order: what
// g1–g9 mean everywhere (Início lists this same manual order).
func (m Model) startBooksSwitcher() []int {
	return shelfFlat(shelfGroups(m.shelfRegistry()))
}

// startBooksAll is every book in the device's manual order (books.yaml),
// grouped by account; never by last opened (SPEC-PARTE2 §2.1, LUMI-292).
func (m Model) startBooksAll() []int {
	return shelfFlat(shelfGroups(m.shelfRegistry()))
}

// startRecents is the last notes opened on this device that match the
// `/` filter; without a filter Início shows none (HOME3).
func (m Model) startRecents() []recents.Entry {
	if m.start == nil || m.start.query == "" {
		return nil
	}
	var out []recents.Entry
	for _, e := range m.start.recent {
		if startMatch(m.start.query, recentTitle(e), e.Book) {
			out = append(out, e)
			if len(out) == recents.Show {
				break
			}
		}
	}
	return out
}

// recentTitle is a recent note's title (its file name without one).
func recentTitle(e recents.Entry) string {
	if e.Title != "" {
		return termsafe.Name(e.Title)
	}
	return termsafe.Name(strings.TrimSuffix(e.Path[strings.LastIndex(e.Path, "/")+1:], ".md"))
}

// startCounts is how many rows each section has (Ações hide while a
// filter is active).
func (m Model) startCounts() [secCount]int {
	return [secCount]int{0, len(m.startBooks()), len(m.startRecents()), 0}
}

// startFlat is the cursor as an index into the one list across the
// sections.
func startFlat(s *startState, counts [secCount]int) int {
	n := 0
	for i := 0; i < s.sec; i++ {
		n += counts[i]
	}
	return n + s.cur[s.sec]
}

// startSetFlat puts the cursor on item f of the one list (clamped).
func startSetFlat(s *startState, counts [secCount]int, f int) {
	total := 0
	for _, c := range counts {
		total += c
	}
	if total == 0 {
		return
	}
	f = clamp(f, 0, total-1)
	for i := 0; i < secCount; i++ {
		if f < counts[i] {
			s.sec, s.cur[i] = i, f
			return
		}
		f -= counts[i]
	}
}

// startMove moves the cursor d items across the sections (clamped at
// both ends, no wrap).
func startMove(s *startState, counts [secCount]int, d int) {
	startSetFlat(s, counts, startFlat(s, counts)+d)
}

// startCycle moves d items with wrap (n / N while filtering).
func startCycle(s *startState, counts [secCount]int, d int) {
	total := 0
	for _, c := range counts {
		total += c
	}
	if total == 0 {
		return
	}
	startSetFlat(s, counts, ((startFlat(s, counts)+d)%total+total)%total)
}

// takeCount consumes the pending count (1 without one).
func (s *startState) takeCount() int {
	n := 0
	for _, c := range s.count {
		n = n*10 + int(c-'0')
	}
	s.count = ""
	return max(1, min(n, 9999))
}

// clampStart keeps the section and cursors valid after a reload.
func (m *Model) clampStart() {
	s := m.start
	if s == nil {
		return
	}
	counts := m.startCounts()
	for i := range s.cur {
		s.cur[i] = clamp(s.cur[i], 0, max(0, counts[i]-1))
	}
	if counts[s.sec] == 0 {
		// first non-empty section from the top
		s.sec = secActions
		for i := 0; i < secCount; i++ {
			if counts[i] > 0 {
				s.sec = i
				break
			}
		}
	}
}

// updateStart handles keys on Início; the cursor stays on something
// that exists afterwards (Recentes follows the Livros row).
func (m Model) updateStart(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	tm, cmd := m.updateStartKey(msg)
	if mm, ok := tm.(Model); ok && mm.viewMode == ViewStart {
		mm.clampStart()
		return mm, cmd
	}
	return tm, cmd
}

func (m Model) updateStartKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.start
	if s == nil {
		m.enterStart()
		s = m.start
	}
	key := msg.String()
	if s.hints {
		return m.updateStartHints(key)
	}
	if s.typing {
		return m.updateStartFilter(msg)
	}
	counts := m.startCounts()
	if s.prefix != "" {
		pre := s.prefix
		s.prefix = ""
		switch pre + key {
		case "gg":
			s.count = ""
			startSetFlat(s, counts, 0)
			return m, nil
		case "gb":
			// books.open from Início (LUMI-144): the filter clears and the
			// cursor goes back to the open book's row.
			m.startToOpenBook()
			return m, nil
		case "ga":
			m.openAccounts()
			return m, nil
		case "gs":
			m.showBookDetails = m.bookMgr != nil && m.activeBookID != ""
			return m, nil
		}
		if pre == "g" && len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			if all, n := m.startBooksSwitcher(), int(key[0]-'1'); n < len(all) {
				return m.startOpenBook(all[n])
			}
			return m, nil
		}
		if key == "esc" {
			return m, nil
		}
	}
	// a count prefix: 1–9 start it, 0 extends it
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' && (key[0] != '0' || s.count != "") {
		if len(s.count) < 4 {
			s.count += key
		}
		return m, nil
	}
	switch key {
	case "j", "down", "ctrl+n":
		startMove(s, counts, s.takeCount())
		return m, nil
	case "k", "up", "ctrl+p":
		startMove(s, counts, -s.takeCount())
		return m, nil
	}
	s.count = ""
	switch key {
	case "ctrl+c":
		return m.quit()
	case "ctrl+d", "ctrl+u":
		d := max(1, m.contentHeight()/2)
		if key == "ctrl+u" {
			d = -d
		}
		startMove(s, counts, d)
	case "l", "right", "enter", "e", "i":
		return m.startOpen()
	case "h", "left":
		m.startBack()
	case "f", "F":
		s.hints, s.hintSplit, s.hintKeys = true, key == "F", ""
	case "m", "shift+f10":
		return m.startMenu()
	case "o":
		return m.startOpenSplit()
	case "G":
		startSetFlat(s, counts, 1<<30)
	case "/":
		s.typing = true
	case "n", "N":
		if s.query != "" {
			d := 1
			if key == "N" {
				d = -1
			}
			startCycle(s, counts, d)
		}
	case "g":
		s.prefix = "g"
	case "r", "R":
		s.recent = recents.Load()
		m.clampStart()
		return m, m.loadStartAgenda(0)
	case "t":
		return m.openCalendar("agenda", false)
	case "a":
		return m.runBookAction("new")
	case "J", "K":
		// reorder: the book swaps places with its neighbour of the same
		// account in the stable order (its g<n> number)
		d := 1
		if key == "K" {
			d = -1
		}
		return m.startReorder(d)
	case "c", "L":
		// a server book without a folder here: clone it in place / link
		// a folder (the accounts screen's keys; the row says them)
		if b, ok := m.startCursorBook(); ok && b.IsBound() && b.Path == "" {
			kind := cloneKindClone
			if key == "L" {
				kind = cloneKindLink
			}
			return m.beginBookFlow(b, kind)
		}
	case "u":
		return m.runBookAction("link")
	case "s":
		return m.runBookAction("accounts")
	case "-":
		if m.ws != nil && m.ws.root != nil {
			m.viewMode = ViewFullNote
		} else {
			m.viewMode = ViewHome
		}
		return m.openFloatExplorer()
	case "esc":
		if m.startBack() {
			return m, nil
		}
		return m.leaveStart()
	case "q":
		// Início is the top of the TUI: q climbs note → explorer → book →
		// Início, and here, with nothing left to clear, it quits (Esc
		// still goes back to the book). SPEC-KEYMAP: TUI exception.
		if m.startBack() {
			return m, nil
		}
		return m.quit()
	default:
		if mm, cmd, ok := m.globalKey(key); ok {
			return mm, cmd
		}
	}
	return m, nil
}

// updateStartFilter: the `/` input line has the keys. Live filter; ⏎
// keeps it (cursor on the first match), Esc clears it.
func (m Model) updateStartFilter(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.start
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "esc":
		s.query, s.typing = "", false
		m.clampStart()
		return m, nil
	case "enter":
		s.typing = false
		startSetFlat(s, m.startCounts(), 0)
		return m, nil
	case "down", "ctrl+n":
		startMove(s, m.startCounts(), 1)
		return m, nil
	case "up", "ctrl+p":
		startMove(s, m.startCounts(), -1)
		return m, nil
	}
	if v, ok := editLine(s.query, msg); ok {
		s.query = v
		startSetFlat(s, m.startCounts(), 0)
	}
	return m, nil
}

// leaveStart goes back to the open book: its panes, else its home.
func (m Model) leaveStart() (Model, tea.Cmd) {
	if m.ws != nil && m.ws.root != nil {
		m.viewMode = ViewFullNote
		return m, m.shapeCmd()
	}
	if m.activeBookID == "" && m.bookMgr != nil {
		return m, nil // a loose folder: Início stays the home
	}
	m.viewMode = ViewHome
	return m, nil
}

// startBack (h, Esc) clears the filter, then the Recentes book. False
// when there was nothing to clear (Esc then leaves Início).
func (m *Model) startBack() bool {
	s := m.start
	switch {
	case s.query != "":
		s.query = ""
	default:
		return false
	}
	m.clampStart()
	return true
}

// startOpenSplit (o) opens the Hoje / Recentes note under the cursor in
// a vertical split beside the open panes; with nothing open, a note of
// another book, or a book row, it opens like Enter.
func (m Model) startOpenSplit() (tea.Model, tea.Cmd) {
	s := m.start
	var bookRoot, rel string
	switch s.sec {
	case secToday:
		if today, _ := m.startTodayItems(); s.cur[secToday] < len(today) {
			bookRoot, rel = today[s.cur[secToday]].Root, today[s.cur[secToday]].Note
		}
	case secRecent:
		if list := m.startRecents(); s.cur[secRecent] < len(list) {
			bookRoot, rel = list[s.cur[secRecent]].Root, list[s.cur[secRecent]].Path
		}
	case secBooks:
		// o on a book row: that book's last note
		if flat := m.startBooks(); s.cur[secBooks] < len(flat) {
			b := m.shelfRegistry()[flat[s.cur[secBooks]]]
			if last := lastNoteFor(b.AbsPath()); last != "" {
				if r, err := filepath.Rel(b.AbsPath(), last); err == nil {
					bookRoot, rel = b.AbsPath(), filepath.ToSlash(r)
				}
			}
		}
	}
	if rel == "" || m.ws == nil || m.ws.root == nil || !sameRoot(bookRoot, m.rootDir) {
		return m.startOpen()
	}
	abs := filepath.Join(bookRoot, filepath.FromSlash(rel))
	if !pathIsInsideVault(bookRoot, abs) {
		return m, nil
	}
	note, err := filesystem.ReadNote(abs)
	if err != nil || note == nil {
		return m.startOpen()
	}
	m.syncFocusOut()
	cmd := m.splitWith(note, "vsplit")
	m.viewMode = ViewFullNote
	return m, tea.Batch(cmd, m.shapeCmd())
}

// startOpen opens what is under the cursor.
func (m Model) startOpen() (tea.Model, tea.Cmd) {
	s := m.start
	switch s.sec {
	case secToday:
		today, _ := m.startTodayItems()
		if s.cur[secToday] < len(today) {
			it := today[s.cur[secToday]]
			return m.startOpenNote(it.BookID, it.Root, it.Note)
		}
	case secRecent:
		if list := m.startRecents(); s.cur[secRecent] < len(list) {
			e := list[s.cur[secRecent]]
			return m.startOpenNote(e.BookID, e.Root, e.Path)
		}
	case secBooks:
		flat := m.startBooks()
		if s.cur[secBooks] < len(flat) {
			return m.startOpenBook(flat[s.cur[secBooks]])
		}
	case secActions:
		return m.startAction(startActions[s.cur[secActions]].id)
	}
	return m, nil
}

// sameRoot: two book folders are the same.
func sameRoot(a, b string) bool {
	return a != "" && b != "" && filepath.Clean(a) == filepath.Clean(b)
}

// startOpenNote opens a note of any book: in place when it is this
// model's book, else the program restarts on that book with the note.
func (m Model) startOpenNote(bookID, root, rel string) (tea.Model, tea.Cmd) {
	if root == "" {
		return m, m.showToast(i18n.T(i18n.StartNoFolder), ToastInfo, 3*time.Second)
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if !pathIsInsideVault(root, abs) {
		return m, nil
	}
	if sameRoot(root, m.rootDir) {
		note, err := filesystem.ReadNote(abs)
		if err != nil || note == nil {
			_ = recents.Forget(root, rel)
			if m.start != nil {
				m.start.recent = recents.Load()
				m.clampStart()
			}
			return m, m.showToast(i18n.T(i18n.StartNoteNotFound, rel), ToastError, 3*time.Second)
		}
		m.currentDir = filepath.Dir(abs)
		m.pendingSelect = abs
		m.openNote(note)
		m.viewMode = ViewFullNote
		return m, tea.Batch(m.loadItems, m.shapeCmd())
	}
	return m.leave(func(m Model) (Model, tea.Cmd) {
		if m.bookMgr != nil && bookID != "" {
			_ = m.bookMgr.SetActive(bookID)
		}
		m.switchTo, m.switchNote = root, abs
		return m, tea.Quit
	})
}

// startOpenBook opens registry book idx (this book: in place).
func (m Model) startOpenBook(idx int) (tea.Model, tea.Cmd) {
	reg := m.shelfRegistry()
	if idx < 0 || idx >= len(reg) {
		return m, nil
	}
	b := reg[idx]
	if b.ID == m.activeBookID || sameRoot(b.AbsPath(), m.rootDir) {
		return m.openThisBook()
	}
	return m.switchToBook(idx)
}

// openThisBook leaves Início for this model's book: its panes when open,
// else its last note or the empty home with the explorer.
func (m Model) openThisBook() (Model, tea.Cmd) {
	if m.floatExp {
		m.closeOverlay()
	}
	if m.ws != nil && m.ws.root != nil {
		m.viewMode = ViewFullNote
		return m, m.shapeCmd()
	}
	m.openBook()
	return m, tea.Batch(m.loadItems, m.shapeCmd())
}

// startAction runs a quick action.
func (m Model) startAction(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "new":
		if !m.hasBook() {
			return m, m.showToast(i18n.T(i18n.StartOpenBookFirst), ToastInfo, 3*time.Second)
		}
		m.viewMode = ViewHome
		if m.ws != nil && m.ws.root != nil {
			m.viewMode = ViewFullNote
		}
		return m.runCommand("create")
	case "agenda", "calendar":
		return m.openCalendar(id, false)
	case "daily":
		return m.startDaily()
	case "palette":
		m.openPalette("")
	case "search":
		if !m.hasBook() {
			return m, m.showToast(i18n.T(i18n.StartOpenBookFirst), ToastInfo, 3*time.Second)
		}
		m.showSearch, m.searchQuery, m.searchType, m.searchCursor = true, "", "content", 0
		return m, m.dispatchSearch()
	}
	return m, nil
}

// hasBook: this model shows a registered book (or, without a registry,
// a folder).
func (m Model) hasBook() bool {
	return m.bookMgr == nil || m.activeBookID != ""
}

// startToggle checks / unchecks the Hoje item under the cursor.
func (m Model) startToggle() (tea.Model, tea.Cmd) {
	s := m.start
	if s.sec != secToday {
		return m, nil
	}
	today, _ := m.startTodayItems()
	if s.cur[secToday] >= len(today) {
		return m, nil
	}
	return m, m.toggleCmd(today[s.cur[secToday]])
}

func (m Model) toggleCmd(it StartItem) tea.Cmd {
	if it.Kind != "task" && it.Kind != "card" {
		return m.showToast(i18n.T(i18n.StartOnlyTasks), ToastInfo, 2*time.Second)
	}
	if Services.Toggle == nil {
		return nil
	}
	fn := Services.Toggle
	return func() tea.Msg {
		err := fn(it, !it.Done)
		return startToggledMsg{title: it.Title, done: !it.Done, err: err}
	}
}

func (m Model) onStartToggled(msg startToggledMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m, m.showToast(i18n.T(i18n.StartToggleErr, msg.err.Error()), ToastError, 4*time.Second)
	}
	label := i18n.StartDone
	if !msg.done {
		label = i18n.StartReopened
	}
	reload := m.loadStartAgenda(0)
	return m, tea.Batch(m.showToast(i18n.T(label, truncate(msg.title, 40)), ToastSuccess, 2*time.Second), reload, m.reloadCalendars())
}

// startDaily opens today's daily note of this book (daily.open).
func (m Model) startDaily() (tea.Model, tea.Cmd) {
	if !m.hasBook() {
		return m, m.showToast(i18n.T(i18n.StartOpenBookFirst), ToastInfo, 3*time.Second)
	}
	if Services.Daily == nil {
		return m, nil
	}
	fn, root := Services.Daily, m.rootDir
	return m, func() tea.Msg {
		p, err := fn(root)
		return startDailyMsg{path: p, err: err}
	}
}

func (m Model) onStartDaily(msg startDailyMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil || msg.path == "" {
		e := i18n.T(i18n.StartDailyUnavailable)
		if msg.err != nil {
			e = msg.err.Error()
		}
		return m, m.showToast(e, ToastError, 4*time.Second)
	}
	rel, err := filepath.Rel(m.rootDir, msg.path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return m, nil
	}
	m.localEdit()
	return m.startOpenNote(m.activeBookID, m.rootDir, filepath.ToSlash(rel))
}

// rememberRecent records the focused note for Início's Recentes.
func (m *Model) rememberRecent(abs string) {
	rel, err := filepath.Rel(m.rootDir, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return
	}
	e := recents.Entry{Root: filepath.Clean(m.rootDir), Path: filepath.ToSlash(rel), Book: m.bookName(), At: time.Now()}
	if m.ws != nil && m.ws.focus != nil && m.ws.focus.buf.note != nil {
		e.Title = m.ws.focus.buf.note.Title
	}
	if m.bookMgr != nil {
		if v, ok := m.bookMgr.View(m.activeBookID); ok {
			e.BookID = v.Book.ID
			if v.Book.IsBound() {
				e.Account = bookGroup(v.Book)
			}
		}
	}
	_ = recents.Opened(e)
}

// ClearRecentsForAccount drops a signed-out account's notes from
// Recentes (LGPD: nothing of that account stays listed here).
func ClearRecentsForAccount(username, server string) {
	_ = recents.ClearAccount(username + "@" + books.Host(server))
	// the command bar's full-text cache goes too (SPEC-COMMAND-BAR §11)
	forgetBarDocs()
	// and the comment drafts and read markers (SPEC-QUADRO-VIVO §10.5)
	_ = notestate.WipeAccount(server, username)
}

// shortDayMonth is a YYYY-MM-DD date as "04/12" (pt-BR) / "12/04" (en);
// the input itself when it does not parse.
func shortDayMonth(date string) string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return i18n.NumericDayMonth(d)
}
