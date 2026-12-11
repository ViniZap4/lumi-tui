package ui

import (
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/bookclone"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// The book chip and the book actions (docs/SPEC-PARTE2.md §2 "Books",
// §2.1; LUMI-144, owner 2026-12-07):
//
//   - The chip is the screen's first row: the open book's name, its
//     account dimmed (`user@server`, "este aparelho" for a local book),
//     the read-only seal when this account may not write (§2.2) and the
//     sync dot. With no book it says "Livros". It is one line, never a
//     sidebar; it hides only in zen.
//   - There is no book switcher any more: gb, a click on the chip, the
//     palette "Livros" and h at the explorer's book root open Início with
//     the cursor on the open book (openBooks). [ ] still cycle books from
//     anywhere and g1–g9 open one by its stable number.
//   - Início carries the three book actions (a Novo livro, u Ligar livro
//     de um servidor, s Contas e servidores), also in the palette.

// bookAction is one of Início's book actions.
type bookAction struct {
	key   string
	label i18n.Key // translated at display time
	id    string
}

var bookActions = []bookAction{
	{"a", i18n.SwNewBook, "new"},
	{"u", i18n.SwLinkFromServer, "link"},
	{"s", i18n.SwAccounts, "accounts"},
}

// openBooks is books.open (gb, the chip, the palette "Livros", h at the
// explorer's book root): Início with the filter empty and the cursor on
// the open book's row.
func (m *Model) openBooks() tea.Cmd {
	m.syncFocusOut()
	if m.floatExp {
		m.closeOverlay()
	}
	m.showPalette, m.showHelp, m.showSearch = false, false, false
	m.acct = nil
	m.enterStart()
	m.startToOpenBook()
	return tea.Batch(m.loadStartAgenda(0), m.shapeCmd())
}

// runBookAction runs a book action: new (a name prompt), link (the
// accounts screen on the first server book without a folder here, where
// c / L clone it or link a folder) or accounts (Contas e servidores).
func (m Model) runBookAction(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "new":
		m.showInput, m.inputMode, m.inputValue = true, "newbook", ""
	case "link":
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

// --- the chip ------------------------------------------------------------

// topRows is how many rows the chip takes above the body (none in zen).
func (m Model) topRows() int {
	if m.zen || m.noChip {
		return 0
	}
	return 1
}

// chipParts are the chip's name, account, state and seal ("Livros" with
// no book).
func (m Model) chipParts() (name, acct, seal string, st books.State, ok bool) {
	if m.rootDir == "" {
		return i18n.T(i18n.SwChipBooks), "", "", books.StateLocal, false
	}
	name, acct, st = m.bookName(), i18n.T(i18n.BookThisDevice), books.StateLocal
	if m.bookMgr != nil {
		if v, found := m.bookMgr.View(m.activeBookID); found {
			acct, st = bookAccountLabel(v.Book), v.Status.State
			if accessOfView(v).readOnly() {
				seal = sealGlyph()
			}
		}
	}
	return name, acct, seal, st, true
}

// chipLayout is the chip's text widths: the name and account as fitted
// to the row, and the chip's total width (the click target).
func (m Model) chipLayout() (name, acct string, width int) {
	n, a, seal, _, ok := m.chipParts()
	avail := max(8, m.width-8)
	n = truncate(n, max(4, min(lipgloss.Width(n), avail*3/5)))
	if ok {
		a = truncate(a, max(0, avail-lipgloss.Width(n)-4))
	}
	// " ◫ name  acct 🔒 ● "
	width = 3 + lipgloss.Width(n) + 1
	if a != "" {
		width += 1 + lipgloss.Width(a) + 1
	}
	if seal != "" {
		width += lipgloss.Width(seal) + 1
	}
	if ok {
		width += 2
	}
	return n, a, width
}

// renderChipRow is the screen's first row.
func (m Model) renderChipRow() string {
	t := theme.Current
	name, acct, _ := m.chipLayout()
	_, _, seal, st, ok := m.chipParts()
	nameSt := lipgloss.NewStyle().Foreground(t.Text).Bold(true)
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	line := lipgloss.NewStyle().Foreground(primaryColor).Render(" ◫ ") + nameSt.Render(name) + " "
	if acct != "" {
		line += " " + dim.Render(acct) + " "
	}
	if seal != "" {
		line += dim.Render(seal) + " "
	}
	if ok {
		line += m.syncGlyph(st) + " "
	}
	if lab := m.startChipHintLabel(); lab != "" {
		line = lab + cutVisual(line, lipgloss.Width(stripAnsi(lab)), m.width)
	}
	return padVisual(cutVisual(line, 0, m.width), m.width)
}
