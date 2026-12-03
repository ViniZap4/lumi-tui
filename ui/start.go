package ui

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/recents"
)

// Início (HOME.md, owner 2026-12-03): what `lumi` with no arguments
// opens (config `on_launch: home`, the default). Calm and keyboard
// first: a greeting with today's date and the accounts' state, Hoje
// (today + overdue across every book on this device), Recentes (notes
// opened in this terminal), Livros (grouped by account) and a row of
// quick actions.
//
// Keys: j/k move inside a section, Tab / Shift-Tab change section, ⏎ / l
// open, x checks a Hoje item, gb the books level, g1–g9 a book, - the
// explorer, / search, Space the palette (`Space g h` from anywhere comes
// back here, also `:inicio` and the palette's "Início"), Esc back to the
// open book, q quit.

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
}

// Services is set once by main before the program starts.
var Services HomeServices

// startNow is Início's clock (tests pin it).
var startNow = time.Now

// Início sections, in Tab order.
const (
	secToday = iota
	secRecent
	secBooks
	secActions
	secCount
)

// startTodayMax is how many Hoje items show.
const startTodayMax = 8

// startAction is one quick action.
type startAction struct {
	id, label, keys string
}

var startActions = []startAction{
	{"new", "Nova nota", "a"},
	{"agenda", "Agenda", "␣da"},
	{"calendar", "Calendário", "␣dc"},
	{"daily", "Hoje", "␣dh"},
	{"palette", "Paleta", "␣␣"},
	{"search", "Buscar", "/"},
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

	// agendaDays > 0: the agenda list (Agenda 7 days, Calendário 30).
	agendaDays int
	agItems    []StartItem
	agCur      int
	agLoading  bool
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
		return "Bom dia"
	case h >= 12 && h < 18:
		return "Boa tarde"
	}
	return "Boa noite"
}

var weekdaysPT = []string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"}
var monthsPT = []string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}

// longDatePT is "quarta-feira, 2 de dezembro de 2026".
func longDatePT(t time.Time) string {
	return weekdaysPT[t.Weekday()] + ", " + itoa(t.Day()) + " de " + monthsPT[t.Month()-1] + " de " + itoa(t.Year())
}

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

// agendaSectionOf files an item under the agenda's pt-BR sections.
func agendaSectionOf(it StartItem, today string) string {
	switch {
	case it.Date == "":
		return "Sem data"
	case it.Overdue || (it.Date < today && !it.Done):
		return "Atrasadas"
	case it.Date == today:
		return "Hoje"
	}
	t, _ := time.Parse("2006-01-02", today)
	if it.Date == dayStr(t.AddDate(0, 0, 1)) {
		return "Amanhã"
	}
	if it.Date <= dayStr(t.AddDate(0, 0, 7)) {
		return "Próximos 7 dias"
	}
	return "Mais tarde"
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
	m.bk = nil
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

// loadStartAgenda reads the agenda off the UI thread: Hoje (days 0) or
// the agenda list (7 / 30 days).
func (m *Model) loadStartAgenda(days int) tea.Cmd {
	if Services.Agenda == nil || m.start == nil {
		return nil
	}
	m.start.gen++
	gen := m.start.gen
	now := startNow()
	from, to := dayStr(now), dayStr(now)
	if days > 0 {
		to = dayStr(now.AddDate(0, 0, days-1))
		m.start.agLoading = true
	} else {
		m.start.loading = true
	}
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
	if msg.days > 0 {
		s.agLoading = false
		if msg.err == nil {
			s.agItems = msg.items
			sortAgenda(s.agItems)
		}
		s.agCur = clamp(s.agCur, 0, max(0, len(s.agItems)-1))
	} else {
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

// startToday is Hoje's list now.
func (m Model) startTodayItems() ([]StartItem, int) {
	if m.start == nil {
		return nil, 0
	}
	return startToday(m.start.items, dayStr(startNow()), startTodayMax)
}

// startBooks is every book in shelf order (registry indexes).
func (m Model) startBooks() []int {
	return shelfFlat(shelfGroups(m.shelfRegistry()))
}

// startCounts is how many rows each section has.
func (m Model) startCounts() [secCount]int {
	today, _ := m.startTodayItems()
	var rc int
	if m.start != nil {
		rc = len(m.start.recent)
	}
	return [secCount]int{len(today), rc, len(m.startBooks()), len(startActions)}
}

// startMove moves the cursor inside the section (clamped).
func startMove(s *startState, counts [secCount]int, d int) {
	n := counts[s.sec]
	s.cur[s.sec] = clamp(s.cur[s.sec]+d, 0, max(0, n-1))
}

// startTab changes section, skipping empty ones (the actions are never
// empty).
func startTab(s *startState, counts [secCount]int, d int) {
	for i := 1; i <= secCount; i++ {
		next := ((s.sec+d*i)%secCount + secCount) % secCount
		if counts[next] > 0 {
			s.sec = next
			return
		}
	}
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
	// Hoje keeps the cursor while its first read is on the way.
	if counts[s.sec] == 0 && (s.sec != secToday || s.loaded || Services.Agenda == nil) {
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

// updateStart handles keys on Início.
func (m Model) updateStart(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.start
	if s == nil {
		m.enterStart()
		s = m.start
	}
	key := msg.String()
	if s.agendaDays > 0 {
		return m.updateStartAgenda(key)
	}
	counts := m.startCounts()
	if s.prefix != "" {
		pre := s.prefix
		s.prefix = ""
		switch pre + key {
		case "gg":
			s.cur[s.sec] = 0
			return m, nil
		case "gb":
			m.openBooksLevel()
			return m, nil
		case "ga":
			m.openAccounts()
			return m, nil
		case "gs":
			m.showBookDetails = m.bookMgr != nil && m.activeBookID != ""
			return m, nil
		}
		if pre == "g" && len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			return m.startOpenBook(int(key[0] - '1'))
		}
		if key == "esc" {
			return m, nil
		}
	}
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "j", "down":
		startMove(s, counts, 1)
	case "k", "up":
		startMove(s, counts, -1)
	case "l", "right":
		if s.sec == secActions {
			startMove(s, counts, 1)
			return m, nil
		}
		return m.startOpen()
	case "h", "left":
		if s.sec == secActions {
			startMove(s, counts, -1)
		}
	case "G":
		s.cur[s.sec] = max(0, counts[s.sec]-1)
	case "tab":
		startTab(s, counts, 1)
	case "shift+tab":
		startTab(s, counts, -1)
	case "enter":
		return m.startOpen()
	case "x":
		return m.startToggle()
	case "g":
		s.prefix = "g"
	case "R":
		s.recent = recents.Load()
		return m, m.loadStartAgenda(0)
	case "a":
		return m.startAction("new")
	case "/":
		return m.startAction("search")
	case "-":
		if m.ws != nil && m.ws.root != nil {
			m.viewMode = ViewFullNote
		} else {
			m.viewMode = ViewHome
		}
		return m.openFloatExplorer()
	case "esc":
		return m.leaveStart()
	default:
		if mm, cmd, ok := m.globalKey(key); ok {
			return mm, cmd
		}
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
	return m, m.loadRecent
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
		if s.cur[secRecent] < len(s.recent) {
			e := s.recent[s.cur[secRecent]]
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
		return m, m.showToast("este livro não tem pasta neste terminal (gb → clonar)", ToastInfo, 3*time.Second)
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
			return m, m.showToast("nota não encontrada: "+rel, ToastError, 3*time.Second)
		}
		m.currentDir = filepath.Dir(abs)
		m.pendingSelect = abs
		m.openNote(note)
		m.viewMode = ViewFullNote
		return m, tea.Batch(m.loadItems, m.shapeCmd())
	}
	if m.bookMgr != nil && bookID != "" {
		_ = m.bookMgr.SetActive(bookID)
	}
	m.switchTo, m.switchNote = root, abs
	return m, tea.Quit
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
	return m, tea.Batch(m.loadItems, m.loadRecent, m.shapeCmd())
}

// startAction runs a quick action.
func (m Model) startAction(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "new":
		if !m.hasBook() {
			return m, m.showToast("abra um livro primeiro (gb)", ToastInfo, 3*time.Second)
		}
		m.viewMode = ViewHome
		if m.ws != nil && m.ws.root != nil {
			m.viewMode = ViewFullNote
		}
		return m.runCommand("create")
	case "agenda", "calendar":
		return m.openStartAgenda(map[string]int{"agenda": 7, "calendar": 30}[id])
	case "daily":
		return m.startDaily()
	case "palette":
		m.openPalette("")
	case "search":
		if !m.hasBook() {
			return m, m.showToast("abra um livro primeiro (gb)", ToastInfo, 3*time.Second)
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

// openStartAgenda shows the agenda list (Agenda: 7 days; Calendário:
// the next 30 days — the TUI has no month grid).
func (m Model) openStartAgenda(days int) (Model, tea.Cmd) {
	if m.viewMode != ViewStart {
		mm, _ := m.goStart()
		m = mm
	}
	if Services.Agenda == nil {
		return m, m.showToast("agenda indisponível", ToastInfo, 2*time.Second)
	}
	m.start.agendaDays, m.start.agCur, m.start.agItems = days, 0, nil
	return m, m.loadStartAgenda(days)
}

func (m Model) updateStartAgenda(key string) (tea.Model, tea.Cmd) {
	s := m.start
	switch key {
	case "esc", "q", "h", "left":
		s.agendaDays = 0
		return m, m.loadStartAgenda(0)
	case "ctrl+c":
		return m, tea.Quit
	case "j", "down":
		s.agCur = clamp(s.agCur+1, 0, max(0, len(s.agItems)-1))
	case "k", "up":
		s.agCur = clamp(s.agCur-1, 0, max(0, len(s.agItems)-1))
	case "G":
		s.agCur = max(0, len(s.agItems)-1)
	case "enter", "l":
		if s.agCur < len(s.agItems) {
			it := s.agItems[s.agCur]
			return m.startOpenNote(it.BookID, it.Root, it.Note)
		}
	case "x":
		if s.agCur < len(s.agItems) {
			return m, m.toggleCmd(s.agItems[s.agCur])
		}
	case "R":
		return m, m.loadStartAgenda(s.agendaDays)
	default:
		if mm, cmd, ok := m.globalKey(key); ok {
			return mm, cmd
		}
	}
	return m, nil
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
		return m.showToast("só tarefas e cartões se marcam", ToastInfo, 2*time.Second)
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
		return m, m.showToast("não foi possível marcar: "+msg.err.Error(), ToastError, 4*time.Second)
	}
	label := "Concluída: "
	if !msg.done {
		label = "Reaberta: "
	}
	reload := m.loadStartAgenda(0)
	if m.start != nil && m.start.agendaDays > 0 {
		reload = m.loadStartAgenda(m.start.agendaDays)
	}
	return m, tea.Batch(m.showToast(label+truncate(msg.title, 40), ToastSuccess, 2*time.Second), reload)
}

// startDaily opens today's daily note of this book (daily.open).
func (m Model) startDaily() (tea.Model, tea.Cmd) {
	if !m.hasBook() {
		return m, m.showToast("abra um livro primeiro (gb)", ToastInfo, 3*time.Second)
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
		e := "nota do dia indisponível"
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
}
