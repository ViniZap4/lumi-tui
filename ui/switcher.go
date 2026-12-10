package ui

import (
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"os"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/bookclone"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/theme"
)

// The book switcher (owner 2026-12-04; the web and the Mac ship the same
// design, docs/SPEC-PARTE2.md §2 "Books"):
//
//   - The book chip is the screen's first row: the open book's name, its
//     account dimmed (`user@server`, "este aparelho" for a local book)
//     and the sync dot. With no book it says "Livros". It is one line,
//     never a sidebar; it hides only in zen.
//   - gb, a click on the chip, the palette "Livros" and h at the
//     explorer's book root drop the switcher under it (drawn at once):
//     a filter input (focused, empty), the books grouped under account
//     headers, and three footer actions (Novo livro, Ligar livro de um
//     servidor, Contas e servidores) the cursor reaches too.
//   - Keys (the web's choices, 2026-12-04): typing filters by book or
//     account (case and accents folded); ⏎ opens the row under the
//     cursor; arrows and ⌃n ⌃p always move; while the filter is empty
//     j k, g1–g9, gg and [ ] work in it (g then a letter types both).
//     Tab leaves the input for the list, where j k l G gg n N ⌃d ⌃u
//     counts, q (close), a (Novo livro), f F (hints: every row and the
//     chip) and J K (order) work; h does nothing (no level above); any
//     other letter goes back to the filter and types itself, as do / and
//     ⇧Tab. Esc clears the filter, then closes. A click opens.
//
// The explorer has no books level any more: it navigates notes inside
// the book. The switcher draws from state gathered when it opens (the
// device's recents and account sessions) and note counts that arrive
// from a background walk, so a frame never touches the disk.

// booksLevel is the open switcher (Model.bk; nil when closed).
type booksLevel struct {
	// cursor is the selectable index: the filtered books in list order,
	// then the footer actions.
	cursor int
	prefix string // pending g chord
	count  string // pending count (3j)
	query  string
	// typing: the keys go to the filter input (it is focused when the
	// switcher opens; ⏎ / Tab leave it, / returns).
	typing bool
	// hints: f / F label the chip and every row; hintKeys is what was
	// typed of a label.
	hints    bool
	hintKeys string
	// gathered when the switcher opens (no disk I/O in View)
	recent []recents.Entry
	states map[string]acctState
	counts map[string]int // book id → note count (switcherCountsMsg)
}

// switcherCountsMsg carries the note count of every book with a folder
// here, walked off the event loop.
type switcherCountsMsg map[string]int

// swAction is a footer action of the switcher.
type swAction struct {
	glyph string
	label i18n.Key // translated at display time
	id    string
}

var switcherActions = []swAction{
	{"+", i18n.SwNewBook, "new"},
	{"⇄", i18n.SwLinkFromServer, "link"},
	{"⌂", i18n.SwAccounts, "accounts"},
}

// takeCount consumes the pending count (1 without one).
func (bk *booksLevel) takeCount() int {
	n := 0
	for _, c := range bk.count {
		n = n*10 + int(c-'0')
	}
	bk.count = ""
	return max(1, min(n, 9999))
}

// bkGroups is the switcher's list: grouped by account, filtered.
func (m Model) bkGroups() []shelfGroup {
	reg := m.shelfRegistry()
	g := shelfGroups(reg)
	if m.bk != nil {
		g = filterGroups(g, reg, m.bk.query)
	}
	return g
}

// openBooksLevel drops the switcher under the chip, the open book under
// the cursor. The returned command counts the notes of every book.
func (m *Model) openBooksLevel() tea.Cmd {
	if m.bookMgr == nil {
		return m.showToast(i18n.T(i18n.SwNoBooks), ToastInfo, 3*time.Second)
	}
	bk := &booksLevel{typing: true, recent: recents.Load(), states: shelfAccountStates()}
	reg := m.shelfRegistry()
	for i, ix := range shelfFlat(shelfGroups(reg)) {
		if reg[ix].ID == m.activeBookID {
			bk.cursor = i
		}
	}
	m.bk = bk
	m.filterTyping = false
	type bookDir struct{ id, dir string }
	var dirs []bookDir
	for _, b := range reg {
		if b.Path != "" {
			dirs = append(dirs, bookDir{b.ID, b.AbsPath()})
		}
	}
	return func() tea.Msg {
		out := switcherCountsMsg{}
		for _, d := range dirs {
			if n := bookNoteCount(d.dir); n >= 0 {
				out[d.id] = n
			}
		}
		return out
	}
}

// closeSwitcher closes the switcher (the explorer, when it was open
// under it, stays).
func (m *Model) closeSwitcher() { m.bk = nil }

// shelfBook is the registry index under the cursor (-1 for none or an
// action).
func (m Model) shelfBook() int {
	if m.bk == nil {
		return -1
	}
	flat := shelfFlat(m.bkGroups())
	if m.bk.cursor < 0 || m.bk.cursor >= len(flat) {
		return -1
	}
	return flat[m.bk.cursor]
}

// swAction is the footer action under the cursor (-1 for none).
func (m Model) swActionAt() int {
	if m.bk == nil {
		return -1
	}
	i := m.bk.cursor - len(shelfFlat(m.bkGroups()))
	if i < 0 || i >= len(switcherActions) {
		return -1
	}
	return i
}

// swPageRows is half the list's height (⌃d / ⌃u).
func (m Model) swPageRows() int { return max(1, m.switcherListRows()/2) }

func (m Model) updateBooksLevel(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	bk := m.bk
	key := msg.String()
	flat := shelfFlat(m.bkGroups())
	last := len(flat) + len(switcherActions) - 1
	if bk.hints {
		return m.switcherHintKey(key)
	}
	// keys that work everywhere, in the filter or the list
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "down", "ctrl+n":
		bk.cursor = clamp(bk.cursor+1, 0, last)
		return m, nil
	case "up", "ctrl+p":
		bk.cursor = clamp(bk.cursor-1, 0, last)
		return m, nil
	case "esc":
		bk.prefix, bk.count = "", ""
		if bk.query != "" {
			bk.query, bk.typing = "", true
			bk.cursor = m.activeIndex()
			return m, nil
		}
		m.closeSwitcher()
		return m, nil
	case "enter":
		bk.prefix, bk.count = "", ""
		return m.switcherOpen()
	}
	if bk.typing {
		return m.switcherFilterKey(msg)
	}
	return m.switcherListKey(msg)
}

// switcherFilterKey is a key while the filter input has the focus: it
// types, except Tab (to the list) and, while the filter is empty, j k,
// g1–g9, gg and [ ] (a g then a letter types both).
func (m Model) switcherFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	bk := m.bk
	key := msg.String()
	last := len(shelfFlat(m.bkGroups())) + len(switcherActions) - 1
	if key == "tab" {
		bk.typing = false
		return m, nil
	}
	if bk.query == "" {
		if bk.prefix == "g" {
			bk.prefix = ""
			switch {
			case key == "g":
				bk.cursor = 0
				return m, nil
			case len(key) == 1 && key[0] >= '1' && key[0] <= '9':
				m.closeSwitcher()
				return m.switchToBook(int(key[0] - '1'))
			}
			if v, ok := editLine("g", msg); ok {
				bk.query, bk.cursor = v, 0
			}
			return m, nil
		}
		switch key {
		case "j":
			bk.cursor = clamp(bk.cursor+1, 0, last)
			return m, nil
		case "k":
			bk.cursor = clamp(bk.cursor-1, 0, last)
			return m, nil
		case "g":
			bk.prefix = "g"
			return m, nil
		case "[", "]":
			mm, cmd, _ := m.globalKey(key)
			return mm, cmd
		}
	}
	if v, ok := editLine(bk.query, msg); ok {
		bk.query, bk.cursor = v, 0
	}
	return m, nil
}

// switcherListKey is a key in the list (after Tab): the list keys, and
// any other letter goes back to the filter and types itself.
func (m Model) switcherListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	bk := m.bk
	key := msg.String()
	reg := m.shelfRegistry()
	groups := m.bkGroups()
	flat := shelfFlat(groups)
	last := len(flat) + len(switcherActions) - 1
	if bk.prefix == "" && len(key) == 1 && key[0] >= '0' && key[0] <= '9' && (key[0] != '0' || bk.count != "") {
		if len(bk.count) < 4 {
			bk.count += key
		}
		return m, nil
	}
	if bk.prefix != "" {
		pre := bk.prefix
		bk.prefix = ""
		switch pre + key {
		case "gg":
			bk.cursor = 0
		case "gs":
			m.closeSwitcher()
			m.showBookDetails = true
		case "ga":
			m.closeSwitcher()
			m.openAccounts()
		default:
			if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
				m.closeSwitcher()
				return m.switchToBook(int(key[0] - '1'))
			}
		}
		return m, nil
	}
	n := 1
	if key == "j" || key == "k" {
		n = bk.takeCount()
	}
	bk.count = ""
	switch key {
	case "q":
		m.closeSwitcher()
	case "/", "shift+tab":
		bk.typing = true
	case "h", "left":
		// nothing above: the accounts are the group headers
	case "tab":
		if len(groups) == 0 {
			return m, nil
		}
		g := 0
		if bk.cursor < len(flat) {
			g = (groupOf(groups, bk.cursor) + 1) % len(groups)
		}
		bk.cursor = firstOf(groups, g)
	case "n", "N":
		if bk.query != "" && len(flat) > 0 {
			d := 1
			if key == "N" {
				d = -1
			}
			bk.cursor = ((min(bk.cursor, len(flat)-1)+d)%len(flat) + len(flat)) % len(flat)
		}
	case "ctrl+d", "ctrl+u":
		d := m.swPageRows()
		if key == "ctrl+u" {
			d = -d
		}
		bk.cursor = clamp(bk.cursor+d, 0, last)
	case "g":
		bk.prefix = "g"
	case "j", "k":
		d := n
		if key == "k" {
			d = -n
		}
		bk.cursor = clamp(bk.cursor+d, 0, last)
	case "G":
		bk.cursor = max(0, len(flat)-1)
	case "f", "F":
		bk.hints, bk.hintKeys = true, ""
	case "l", "right":
		return m.switcherOpen()
	case "a":
		return m.switcherAction("new")
	case "c", "L":
		// a server book without a folder here: clone it in place / link
		// a folder (any other row: the letter filters)
		if ix := m.shelfBook(); ix >= 0 && reg[ix].IsBound() && reg[ix].Path == "" {
			kind := cloneKindClone
			if key == "L" {
				kind = cloneKindLink
			}
			m.closeSwitcher()
			return m.beginBookFlow(reg[ix], kind)
		}
		bk.typing = true
		bk.query, bk.cursor = bk.query+key, 0
	case "J", "K":
		if bk.cursor < len(flat) {
			id := reg[flat[bk.cursor]].ID
			d := 1
			if key == "K" {
				d = -1
			}
			if err := m.bookMgr.Move(id, d); err != nil {
				return m, m.showToast(i18n.T(i18n.BookToastErr, err.Error()), ToastError, 4*time.Second)
			}
			// the cursor follows the book
			reg = m.shelfRegistry()
			for i, ix := range shelfFlat(filterGroups(shelfGroups(reg), reg, bk.query)) {
				if reg[ix].ID == id {
					bk.cursor = i
				}
			}
		}
	default:
		if r := []rune(key); len(r) == 1 && unicode.IsLetter(r[0]) {
			// back to the filter, typing the letter
			bk.typing = true
			bk.query, bk.cursor = bk.query+key, 0
			return m, nil
		}
		if mm, cmd, ok := m.globalKey(key); ok {
			return mm, cmd
		}
	}
	return m, nil
}

// activeIndex is the open book's selectable index (0 when not listed).
func (m Model) activeIndex() int {
	reg := m.shelfRegistry()
	for i, ix := range shelfFlat(m.bkGroups()) {
		if reg[ix].ID == m.activeBookID {
			return i
		}
	}
	return 0
}

// switcherOpen opens the row under the cursor: a book (following "Ao
// abrir um livro"), or a footer action.
func (m Model) switcherOpen() (tea.Model, tea.Cmd) {
	if a := m.swActionAt(); a >= 0 {
		return m.switcherAction(switcherActions[a].id)
	}
	ix := m.shelfBook()
	if ix < 0 {
		return m, nil
	}
	reg := m.shelfRegistry()
	if reg[ix].ID == m.activeBookID && m.viewMode != ViewStart {
		m.closeSwitcher()
		return m, nil
	}
	m.closeSwitcher()
	return m.switchToBook(ix)
}

// switcherAction runs a footer action.
func (m Model) switcherAction(id string) (tea.Model, tea.Cmd) {
	m.closeSwitcher()
	switch id {
	case "new":
		m.showInput, m.inputMode, m.inputValue = true, "newbook", ""
	case "link":
		// the account hierarchy lists every server book; c / L there
		// clone it or link a folder (the same card as a book without a
		// folder here)
		m.openAccounts()
		for i, r := range m.acct.rows {
			if r.kind == rowBook && r.book.Path == "" {
				m.acct.cursor = i
				break
			}
		}
	case "accounts":
		m.openAccounts()
	}
	return m, nil
}

// newBookSubmit creates a local book `<books_dir>/<slug>` named value and
// opens it.
func (m Model) newBookSubmit(value string) (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(value)
	if name == "" || m.bookMgr == nil {
		return m, nil
	}
	dest := bookclone.DefaultDest(m.noteCfg().BooksDir, name, m.shelfRegistry())
	abs := books.ExpandHome(dest)
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return m, m.showToast(i18n.T(i18n.SwNewBookErr, err.Error()), ToastError, 4*time.Second)
	}
	id := bookclone.NewID()
	err := m.bookMgr.UpdateRegistry(func(reg *books.Registry) bool {
		_, err := reg.Add(books.Book{ID: id, Name: name, Kind: books.KindLocal, Path: books.EncodeHome(abs)})
		return err == nil
	})
	if err != nil {
		return m, m.showToast(i18n.T(i18n.SwNewBookErr, err.Error()), ToastError, 4*time.Second)
	}
	for i, b := range m.shelfRegistry() {
		if b.ID == id {
			return m.switchToBook(i)
		}
	}
	return m, nil
}

// --- hint mode -----------------------------------------------------------

// switcherHintCount is how many targets hint mode labels: the chip,
// every book row, every action.
func (m Model) switcherHintCount() int {
	return 1 + len(shelfFlat(m.bkGroups())) + len(switcherActions)
}

// switcherHintLabel is target i's label while hint mode is on (i = -1:
// the chip), highlighted while it matches what was typed; "" off.
func (m Model) switcherHintLabel(i int) string {
	bk := m.bk
	if bk == nil || !bk.hints {
		return ""
	}
	n := m.switcherHintCount()
	labels := hintLabels(n)
	if i+1 < 0 || i+1 >= n {
		return ""
	}
	lab := labels[i+1]
	if !strings.HasPrefix(lab, bk.hintKeys) {
		return strings.Repeat(" ", len(lab))
	}
	t := theme.Current
	return lipgloss.NewStyle().Foreground(t.Background).Background(t.Warning).Reverse(mono).Bold(true).Render(lab)
}

// switcherHintKey: typed letters pick a label (the chip closes the
// switcher, a book opens, an action runs); Esc cancels.
func (m Model) switcherHintKey(key string) (tea.Model, tea.Cmd) {
	bk := m.bk
	switch key {
	case "esc", "ctrl+c":
		bk.hints, bk.hintKeys = false, ""
		return m, nil
	case "backspace":
		if bk.hintKeys != "" {
			bk.hintKeys = bk.hintKeys[:len(bk.hintKeys)-1]
		}
		return m, nil
	}
	if len(key) != 1 || !strings.Contains(hintAlphabet, key) {
		bk.hints, bk.hintKeys = false, ""
		return m, nil
	}
	typed := bk.hintKeys + key
	prefix := false
	for k, l := range hintLabels(m.switcherHintCount()) {
		if l == typed {
			bk.hints, bk.hintKeys = false, ""
			if k == 0 {
				m.closeSwitcher()
				return m, nil
			}
			bk.cursor = k - 1
			return m.switcherOpen()
		}
		if strings.HasPrefix(l, typed) {
			prefix = true
		}
	}
	if prefix {
		bk.hintKeys = typed
	} else {
		bk.hints, bk.hintKeys = false, ""
	}
	return m, nil
}

// --- the chip ------------------------------------------------------------

// topRows is how many rows the chip takes above the body (none in zen).
func (m Model) topRows() int {
	if m.zen || m.noChip {
		return 0
	}
	return 1
}

// chipParts are the chip's name, account and state ("Livros" with no
// book).
func (m Model) chipParts() (name, acct string, st books.State, ok bool) {
	if m.rootDir == "" {
		return i18n.T(i18n.SwChipBooks), "", books.StateLocal, false
	}
	name, acct, st = m.bookName(), i18n.T(i18n.BookThisDevice), books.StateLocal
	if m.bookMgr != nil {
		if v, found := m.bookMgr.View(m.activeBookID); found {
			acct, st = bookAccountLabel(v.Book), v.Status.State
		}
	}
	return name, acct, st, true
}

// chipLayout is the chip's text widths: the name and account as fitted
// to the row, and the chip's total width (the click target).
func (m Model) chipLayout() (name, acct string, width int) {
	n, a, _, ok := m.chipParts()
	avail := max(8, m.width-8)
	n = truncate(n, max(4, min(lipgloss.Width(n), avail*3/5)))
	if ok {
		a = truncate(a, max(0, avail-lipgloss.Width(n)-4))
	}
	// " ◫ name  acct ● ▾ "
	width = 3 + lipgloss.Width(n) + 1
	if a != "" {
		width += 1 + lipgloss.Width(a) + 1
	}
	if ok {
		width += 2
	}
	width += 2
	return n, a, width
}

// renderChipRow is the screen's first row.
func (m Model) renderChipRow() string {
	t := theme.Current
	name, acct, width := m.chipLayout()
	_, _, st, ok := m.chipParts()
	open := m.bk != nil
	nameSt := lipgloss.NewStyle().Foreground(t.Text).Bold(true)
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var line string
	if open {
		// the chip is pressed while its list is down: an accent slab
		plain := " ◫ " + name + " "
		if acct != "" {
			plain += " " + acct + " "
		}
		if ok {
			plain += m.syncGlyphPlain(st) + " "
		}
		plain += "▴ "
		line = lipgloss.NewStyle().Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(cutVisual(plain, 0, width))
	} else {
		line = lipgloss.NewStyle().Foreground(primaryColor).Render(" ◫ ") + nameSt.Render(name) + " "
		if acct != "" {
			line += " " + dim.Render(acct) + " "
		}
		if ok {
			line += m.syncGlyph(st) + " "
		}
		line += dim.Render("▾ ")
	}
	if lab := m.switcherHintLabel(-1); lab != "" {
		line = lab + cutVisual(line, lipgloss.Width(stripAnsi(lab)), m.width)
	} else if lab := m.startChipHintLabel(); lab != "" {
		line = lab + cutVisual(line, lipgloss.Width(stripAnsi(lab)), m.width)
	}
	return padVisual(cutVisual(line, 0, m.width), m.width)
}

// --- the dropdown --------------------------------------------------------

// swRow is one line of the switcher list: an account header or a book.
type swRow struct {
	kind  byte // 'h' header, 'b' book
	group int
	sel   int // book: selectable index
}

func switcherRows(groups []shelfGroup) []swRow {
	var out []swRow
	n := 0
	for g, gr := range groups {
		out = append(out, swRow{kind: 'h', group: g})
		for range gr.idx {
			out = append(out, swRow{kind: 'b', group: g, sel: n})
			n++
		}
	}
	return out
}

// switcherRect is the dropdown (border included) in body coordinates:
// anchored at the chip, 48–60 columns, as tall as its rows (the body at
// most).
func (m Model) switcherRect() rect {
	w := min(m.width, clamp(m.width*2/3, 48, 60))
	rows := max(1, len(switcherRows(m.bkGroups())))
	h := min(m.contentHeight(), 2+2+rows+1+len(switcherActions))
	return rect{0, 0, w, max(3, h)}
}

// switcherListRows is how many list rows fit in the dropdown.
func (m Model) switcherListRows() int {
	r := m.switcherRect()
	return max(1, r.h-2-2-1-len(switcherActions))
}

// switcherTop is the first list row shown, so the cursor row stays in
// view (account headers scroll with their books).
func switcherTop(rows []swRow, cursor, h int) int {
	at := 0
	for i, r := range rows {
		if r.kind == 'b' && r.sel == cursor {
			at = i
		}
	}
	if at > 0 && rows[at-1].kind == 'h' {
		// keep the book's header in view with it when it fits
		if at-1 < h {
			return 0
		}
	}
	return max(0, at-h+1)
}

// renderSwitcher draws the dropdown over base (body coordinates).
func (m Model) renderSwitcher(base string) string {
	if m.bk == nil {
		return base
	}
	t := theme.Current
	bk := m.bk
	r := m.switcherRect()
	iw, ih := max(1, r.w-2), max(1, r.h-2)
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	faint := lipgloss.NewStyle().Foreground(t.Separator)
	reg := m.shelfRegistry()
	groups := m.bkGroups()
	nb := len(shelfFlat(groups))

	// the filter input
	stat := dim.Render(plural(len(reg), i18n.T(i18n.BookNounBook), i18n.T(i18n.BookNounBooks)) + " ")
	var input string
	switch {
	case bk.typing && bk.query != "":
		input = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render(" ⌕ ") +
			lipgloss.NewStyle().Foreground(t.Text).Render(bk.query) + lipgloss.NewStyle().Foreground(t.Accent).Render("▏")
		stat = dim.Render(fmt.Sprintf("%d/%d ", nb, len(reg)))
	case bk.typing:
		input = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render(" ⌕ ") +
			lipgloss.NewStyle().Foreground(t.Accent).Render("▏") + dim.Render(i18n.T(i18n.SwFilterPlaceholder))
	case bk.query != "":
		input = lipgloss.NewStyle().Foreground(t.Accent).Render(" ⌕ "+bk.query) + dim.Render(i18n.T(i18n.SwFilterEdit))
		stat = dim.Render(fmt.Sprintf("%d/%d ", nb, len(reg)))
	default:
		input = dim.Render(i18n.T(i18n.SwFilterIdle))
	}
	sw := lipgloss.Width(stat)
	lines := []string{padVisual(cutVisual(input, 0, iw-sw), iw-sw) + stat, faint.Render(strings.Repeat("─", iw))}

	lh := max(1, ih-2-1-len(switcherActions))
	rows := switcherRows(groups)
	var list []string
	if len(rows) == 0 {
		list = append(list, dim.Render(truncate(i18n.T(i18n.SwNoMatch, bk.query), iw)))
	}
	for i := switcherTop(rows, bk.cursor, lh); i < len(rows) && len(list) < lh; i++ {
		list = append(list, m.switcherLine(rows[i], groups, reg, iw))
	}
	lines = append(lines, fitBlock(list, iw, lh)...)
	lines = append(lines, faint.Render(strings.Repeat("─", iw)))
	for i, a := range switcherActions {
		sel := nb + i
		mark := "   "
		if lab := m.switcherHintLabel(sel); lab != "" {
			mark = " " + lab + strings.Repeat(" ", max(0, 2-lipgloss.Width(stripAnsi(lab))))
		}
		if sel == bk.cursor && !bk.hints {
			lines = append(lines, selectRow(" › "+a.glyph+" "+i18n.T(a.label), iw))
			continue
		}
		lines = append(lines, mark+lipgloss.NewStyle().Foreground(secondaryColor).Render(a.glyph)+" "+
			lipgloss.NewStyle().Foreground(t.Text).Render(truncate(i18n.T(a.label), max(4, iw-5))))
	}
	lines = fitBlock(lines, iw, ih)
	for i := range lines {
		lines[i] = padVisual(cutVisual(lines[i], 0, iw), iw)
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Accent).
		Background(surfaceBg).Render(strings.Join(lines, "\n"))
	return overlayBox(base, box, r.x, r.y, m.width)
}

// switcherLine renders one list row.
func (m Model) switcherLine(r swRow, groups []shelfGroup, reg []books.Book, w int) string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	bk := m.bk
	g := groups[r.group]
	if r.kind == 'h' {
		label := i18n.T(i18n.SwThisDevice)
		if g.key != "local" {
			name, host := groupTitle(g)
			label = name + "@" + host
		}
		line := " " + lipgloss.NewStyle().Foreground(t.TextDim).Bold(true).Render(truncate(label, max(4, w-4)))
		switch st := groupState(g, bk.states); st {
		case acctNeedsLogin:
			glyph, label, c := acctDot(st)
			line += " " + lipgloss.NewStyle().Foreground(c).Render(glyph+" "+label)
		case acctOK:
			glyph, _, c := acctDot(st)
			line += " " + lipgloss.NewStyle().Foreground(c).Render(glyph)
		}
		return line
	}
	ix := g.idx[r.sel-firstOf(groups, r.group)]
	b := reg[ix]
	st := m.stateOf(b)
	// right side: badge (only when it says something), note count, when
	// it was last opened here, gN
	badge, openBadge := "", i18n.T(i18n.SwBadgeOpen)
	switch {
	case b.ID == m.activeBookID:
		badge = openBadge
	case b.IsBound() && b.Path == "" && r.sel == bk.cursor && !bk.typing:
		// the list keys for it (c / L) say themselves on the cursor row
		badge = i18n.T(i18n.SwBadgeNoFolderKeys)
	case b.IsBound() && b.Path == "":
		badge = i18n.T(i18n.SwBadgeNoFolder)
	case b.IsBound() && st != books.StateUpToDate:
		badge = st.Label()
	}
	count := ""
	if n, ok := bk.counts[b.ID]; ok {
		count = plural(n, i18n.T(i18n.BookNounNote), i18n.T(i18n.BookNounNotes))
	}
	when := bookWhen(b, bk.recent)
	key := ""
	if ix < 9 {
		key = fmt.Sprintf("g%d", ix+1)
	}
	right := func(withCount, withWhen bool) []string {
		var parts []string
		if badge != "" {
			parts = append(parts, badge+strings.Repeat(" ", max(0, 9-lipgloss.Width(badge))))
		}
		if withCount && count != "" {
			parts = append(parts, padLeftVisual(count, 9))
		}
		if withWhen {
			parts = append(parts, padLeftVisual(when, 9))
		}
		if key != "" {
			parts = append(parts, key)
		}
		return parts
	}
	parts := right(true, true)
	if w-lipgloss.Width(strings.Join(parts, "  "))-6 < 12 {
		parts = right(false, true)
	}
	if w-lipgloss.Width(strings.Join(parts, "  "))-6 < 12 {
		parts = right(false, false)
	}
	rs := strings.Join(parts, "  ") + " "
	rw := lipgloss.Width(rs)
	nameW := max(4, w-rw-6)
	if r.sel == bk.cursor && !bk.hints {
		label := b.Name
		if iconsExplicit() {
			label = bookIconCell(b) + label
		}
		plain := " › " + m.syncGlyphPlain(st) + " " + truncate(label, nameW)
		return selectRow(padVisual(cutVisual(plain, 0, w-rw), w-rw)+rs, w)
	}
	mark := "   "
	if lab := m.switcherHintLabel(r.sel); lab != "" {
		mark = " " + lab + strings.Repeat(" ", max(0, 2-lipgloss.Width(stripAnsi(lab))))
	}
	name := truncate(b.Name, nameW)
	if iconsExplicit() {
		// the book kind icon (SPEC-CORES-TIPOS §4/§6): books are ink
		name = truncate(bookIconCell(b)+b.Name, nameW)
	}
	left := mark + m.syncGlyph(st) + " " + lipgloss.NewStyle().Foreground(t.Text).Render(name)
	var styled []string
	for i, p := range parts {
		st := dim
		switch {
		case p == key && i == len(parts)-1:
			st = lipgloss.NewStyle().Foreground(secondaryColor)
		case badge == openBadge && strings.TrimSpace(p) == badge:
			st = lipgloss.NewStyle().Foreground(accentColor)
		case badge != "" && strings.TrimSpace(p) == badge:
			st = lipgloss.NewStyle().Foreground(t.Warning)
		}
		styled = append(styled, st.Render(p))
	}
	return padVisual(cutVisual(left, 0, w-rw), w-rw) + strings.Join(styled, "  ") + " "
}

// --- mouse ---------------------------------------------------------------

// switcherMouse handles a press or a wheel turn while the switcher is
// open (body coordinates). A click on a book or an action opens it, on
// the filter focuses it; a click outside closes the switcher.
func (m Model) switcherMouse(x, y int, wheel int, press bool) (tea.Model, tea.Cmd) {
	bk := m.bk
	r := m.switcherRect()
	inside := x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
	if wheel != 0 {
		if inside {
			last := len(shelfFlat(m.bkGroups())) + len(switcherActions) - 1
			bk.cursor = clamp(bk.cursor+wheel, 0, last)
		}
		return m, nil
	}
	if !press {
		return m, nil
	}
	if !inside {
		m.closeSwitcher()
		return m, nil
	}
	row := y - r.y - 1 // inner row
	if row == 0 {
		bk.typing = true
		return m, nil
	}
	groups := m.bkGroups()
	nb := len(shelfFlat(groups))
	ih := r.h - 2
	lh := max(1, ih-2-1-len(switcherActions))
	if a := row - (ih - len(switcherActions)); a >= 0 && a < len(switcherActions) {
		bk.cursor = nb + a
		return m.switcherOpen()
	}
	rows := switcherRows(groups)
	i := row - 2 + switcherTop(rows, bk.cursor, lh)
	if row < 2 || row-2 >= lh || i < 0 || i >= len(rows) || rows[i].kind != 'b' {
		return m, nil
	}
	bk.cursor = rows[i].sel
	return m.switcherOpen()
}

// bookIconCell is the 2-cell kind icon of a book (book / book.bound).
func bookIconCell(b books.Book) string {
	if b.IsBound() {
		return iconCells("book.bound")
	}
	return iconCells("book")
}
