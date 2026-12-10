package ui

import (
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Floating explorer (SPEC-PARTE2 §2): the main and only navigation.
// A centred bordered overlay (~80% × 80%) with yazi Miller columns and
// a preview, or a full-height sheet on small terminals. It opens over
// the notes or over the empty home with `-`, `<leader>e`, `:explore`,
// the palette and the "≡ notas" button in the top line. It navigates
// notes inside the book only: `gb` or `h` at the book root drop the book
// switcher from the chip (switcher.go).
//
// Inside it the whole explorer keymap works (j/k/h/l, /, a r d y p m .
// R H L ~ …); ⏎ opens the note in the current pane, ⌃v / ⌃s in a
// vertical / horizontal split, Esc / q close it.

// sheetCols / sheetRows: below either the overlay becomes a sheet.
const (
	sheetCols = 100
	sheetRows = 30
)

// isSheet: small terminal, the overlay takes the whole body.
func (m Model) isSheet() bool { return m.width < sheetCols || m.height < sheetRows }

// overlayRect is the settled overlay box (border included).
func (m Model) overlayRect() rect {
	h := m.contentHeight()
	if m.isSheet() {
		return rect{0, 0, m.width, h}
	}
	bw := max(30, m.width*80/100)
	bh := max(8, h*80/100)
	return rect{(m.width - bw) / 2, (h - bh) / 2, bw, bh}
}

// explorerFrame is a copy of m sized to the overlay's inner area, so
// the explorer renders and hit-tests exactly as inside the box.
func (m Model) explorerFrame() (Model, rect) {
	r := m.overlayRect()
	inner := m
	inner.width = max(1, r.w-2)
	// the last inner row is the footer legend
	rows := m.bottomRows()
	if m.sheetCarriesLegend() {
		rows++ // the copy draws without the overlay: it counts the row
	}
	inner.height = max(1, r.h-3) + rows
	return inner, rect{r.x + 1, r.y + 1, inner.width, max(1, r.h-3)}
}

// openOverlay shows the overlay (files level), drawn at once.
func (m *Model) openOverlay() {
	m.floatExp = true
	m.bk = nil
}

// closeOverlay hides it, at once.
func (m *Model) closeOverlay() {
	m.floatExp = false
	m.bk = nil
	m.ctxMenu = nil
	m.filterTyping = false
	m.treePrefix, m.count = "", ""
}

// flashTitle: the note just opened from the explorer shows its title
// in accent for one short beat (DESIGN-LANGUAGE §6.10 row 3, TUI).
func (m *Model) flashTitle() { m.mo.flash(beatTitle) }

// openFloatExplorer opens the overlay at the focused note's folder
// (or where the explorer last was, on the empty home).
func (m Model) openFloatExplorer() (Model, tea.Cmd) {
	m.syncFocusOut()
	dir := m.currentDir
	if m.ws != nil && m.ws.focus != nil {
		dir = filepath.Dir(m.ws.focus.buf.path)
		m.pendingSelect = m.ws.focus.buf.path
	}
	m.clearFilter()
	m.pane = PaneList
	m.openOverlay()
	cmd := m.navigateTo(dir, 0)
	if cmd == nil {
		cmd = m.loadItems
	}
	return m, cmd
}

// focusedPane is the focused pane pointer (nil without a workspace).
func (m Model) focusedPane() *notePane {
	if m.ws == nil {
		return nil
	}
	return m.ws.focus
}

func (m Model) updateFloatExplorer(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.ctxMenu != nil {
		return m.updateCtxMenuKey(msg.String())
	}
	key := msg.String()
	busy := m.fsPick != nil || m.filterTyping || m.showInput || m.showConfirm || m.showNav || m.treePrefix != "" || m.count != ""
	if !busy {
		switch key {
		case "esc":
			if m.filter != "" {
				m.clearFilter()
				return m, m.loadItems
			}
			m.closeOverlay()
			return m, m.shapeCmd()
		case "q":
			m.closeOverlay()
			return m, m.shapeCmd()
		case "enter", "l", "right", "ctrl+v", "ctrl+s":
			if m.pane == PaneParent {
				break
			}
			it, ok := m.currentItem()
			if ok && !it.IsFolder && it.Note != nil {
				how := map[string]string{"ctrl+v": "vsplit", "ctrl+s": "hsplit"}[key]
				if how == "" || m.ws == nil || m.ws.root == nil {
					how = "replace"
				}
				m.closeOverlay()
				cmd := m.openNoteIn(it.Note, how)
				m.flashTitle()
				return m, tea.Batch(cmd, m.shapeCmd())
			}
			if key == "ctrl+v" || key == "ctrl+s" {
				return m, nil
			}
		case "h", "left", "backspace":
			if m.pane == PaneList && m.currentDir == m.rootDir && m.bookMgr != nil {
				// the book root: the switcher drops from the chip (the
				// explorer stays under it; Esc comes back here)
				return m, m.openBooksLevel()
			}
		case "e", "i", "E":
			it, ok := m.currentItem()
			if ok && it.Note != nil && m.pane != PaneParent {
				external := m.noteCfg().DefaultEditor == "external"
				if key == "E" {
					external = !external
				}
				if external {
					return m, m.editCmd(&noteRef{note: it.Note, path: it.Path}, false)
				}
				m.closeOverlay()
				cmd := m.openNoteIn(it.Note, "replace")
				var c2 tea.Cmd
				m, c2 = m.editInternal(m.ws.focus)
				return m, tea.Batch(cmd, c2)
			}
		}
	}
	before := m.focusedPane()
	mm, cmd := m.updateTree(msg)
	nm := mm.(Model)
	switch {
	case nm.viewMode == ViewConfig:
		nm.closeOverlay()
	case nm.focusedPane() != before && nm.focusedPane() != nil:
		// a note was opened from inside (parent column, palette jump)
		nm.closeOverlay()
		nm.flashTitle()
	}
	return nm, cmd
}

// renderFloatExplorer draws the overlay over base.
func (m Model) renderFloatExplorer(base string) string {
	if !m.floatExp {
		return base
	}
	r := m.overlayRect()
	iw, ih := max(1, r.w-2), max(1, r.h-2)
	var content string
	inner, _ := m.explorerFrame()
	inner.floatExp = false
	inner.bk = nil
	content = inner.renderTree()
	content = fitHeight(content, max(1, ih-1))
	if ih > 1 {
		fm := m
		fm.bk = nil // the switcher over it has its own legend
		foot, _ := fm.explorerFooter(iw)
		content += "\n" + foot
	}
	lines := strings.Split(fitHeight(content, ih), "\n")
	for i := range lines {
		lines[i] = padVisual(lines[i], iw)
	}
	border := theme.Current.Accent
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Background(surfaceBg).Render(strings.Join(lines, "\n"))
	out := overlayBox(base, box, r.x, r.y, m.width)
	if m.ctxMenu != nil {
		mb, mr := m.ctxMenuBox()
		out = overlayBox(out, mb, mr.x, mr.y, m.width)
	}
	return out
}
