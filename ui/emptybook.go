package ui

import (
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// "No dead ends" (SPEC-PARTE2 §2, HOME2; the Mac's EmptyBookGuard): an
// open book never sits blank. Whatever path leaves it with no note in
// view — the book opened on nothing, the last note or pane closed (q,
// Ctrl-w q, :q), a gone last note, a deep link to the book alone, a
// closed agenda or calendar, Início left back to an empty book, an open
// note deleted outside — the floating explorer comes up at the right
// folder. One guard watches a snapshot after every update instead of
// each path remembering to do it. Esc on the explorer is not an
// arrival: it leaves the bare backdrop (renderHome) and stays there.

// emptySnap is what the guard needs of the screen.
type emptySnap struct {
	book     string // the open book's folder
	inicio   bool   // Início covers the book
	note     bool   // a note (or a pane layout) is in view
	surface  bool   // the calendar / agenda on its own
	explorer bool   // the floating explorer is up
	modal    bool   // something modal has the keys (palette, help, settings…)
}

func (s emptySnap) empty() bool { return s.book != "" && !s.inicio && !s.note && !s.surface }

// arrival is why the book came to show nothing.
type arrival int

const (
	arrivalNone    arrival = iota
	arrivalEntered         // entered (opened, left Início): "Ao abrir um livro" picks the folder
	arrivalClosed          // a note, pane or surface closed: the explorer stays where it is
)

// emptyBookGuard is shared by Model copies (pointer).
type emptyBookGuard struct {
	last    *emptySnap
	pending arrival
}

// step feeds one snapshot; it returns the arrival to explore now.
func (g *emptyBookGuard) step(s emptySnap) arrival {
	if g == nil {
		return arrivalNone
	}
	prev := g.last
	g.last = &s
	if !s.empty() {
		g.pending = arrivalNone
		return arrivalNone
	}
	if prev == nil || !prev.empty() || prev.book != s.book {
		g.pending = arrivalClosed
		if prev == nil || prev.book != s.book || prev.inicio {
			g.pending = arrivalEntered
		}
	}
	if g.pending == arrivalNone {
		return arrivalNone // still the same empty book (Esc left the backdrop)
	}
	if s.explorer {
		g.pending = arrivalNone // the book's own opening brought it up
		return arrivalNone
	}
	if s.modal {
		return arrivalNone // wait for the palette, help or settings to close
	}
	a := g.pending
	g.pending = arrivalNone
	return a
}

// emptySnapshot is the guard's view of m.
func (m Model) emptySnapshot() emptySnap {
	return emptySnap{
		book:     m.rootDir,
		inicio:   m.viewMode == ViewStart,
		note:     m.ws != nil && m.ws.root != nil && m.viewMode == ViewFullNote,
		surface:  m.viewMode == ViewSolo,
		explorer: m.floatExp,
		modal: m.viewMode == ViewConfig || m.showPalette || m.showHelp || m.popup != nil || m.recur != nil || m.propEd != nil || m.acct != nil ||
			m.showSearch || m.showNav || m.clone != nil || m.showBookDetails || m.showConfirm || m.showInput,
	}
}

// settleEmptyBook brings the explorer up when the book arrived at
// showing nothing.
func (m *Model) settleEmptyBook() tea.Cmd {
	a := m.empty.step(m.emptySnapshot())
	if a == arrivalNone {
		return nil
	}
	if m.viewMode == ViewFullNote {
		m.viewMode = ViewHome
	}
	if a == arrivalEntered {
		mode := config.OnBookOpenRoot
		if m.cfg != nil && m.cfg.OnBookOpen == config.OnBookOpenLastFolder {
			mode = config.OnBookOpenLastFolder
		}
		dir, sel, _ := bookLanding(mode, m.rootDir, lastNoteFor(m.rootDir))
		m.currentDir, m.pendingSelect, m.cursor = dir, sel, 0
		m.clearFilter()
	}
	m.openOverlay()
	m.empty.step(m.emptySnapshot()) // the explorer is up: no second arrival
	return m.loadItems
}

// goneNoteCheck: the open notes whose file is gone (deleted or moved
// outside lumi, or from the explorer) close; when that leaves the book
// empty, the explorer opens on the gone note's folder. A note with
// unsaved edits stays open (saving writes it back).
func (m *Model) goneNoteCheck() tea.Cmd {
	if m.ws == nil || m.ws.root == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, p := range m.ws.leaves() {
		if p.buf == nil || p.buf.path == "" || p.cal != nil {
			continue
		}
		if _, err := os.Stat(p.buf.path); !os.IsNotExist(err) {
			continue
		}
		title := paneTitle(p)
		if p.buf.dirty() {
			m.statusMsg = i18n.T(i18n.CoreNoteGoneDisk, title)
			continue
		}
		dir := filepath.Dir(p.buf.path)
		if m.ws.focus != p {
			m.setFocus(p)
		}
		cmds = append(cmds, m.closePane())
		if m.ws == nil || m.ws.root == nil {
			// the last pane: closePane opened the explorer on its row;
			// the row is gone, so the folder (or the root) it is
			if st, err := os.Stat(dir); err != nil || !st.IsDir() || !pathIsInsideVault(m.rootDir, dir) {
				dir = m.rootDir
			}
			m.pendingSelect = ""
			cmds = append(cmds, m.navigateTo(dir, 0))
		}
		cmds = append(cmds, m.showToast(i18n.T(i18n.CoreNoteDeletedHere, title), ToastInfo, 4*time.Second))
		if m.ws == nil || m.ws.root == nil {
			break
		}
	}
	return tea.Batch(cmds...)
}
