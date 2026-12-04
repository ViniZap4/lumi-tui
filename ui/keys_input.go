package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/linkmove"
)

func (m Model) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.pendingLinkMove != nil {
		lp, note, title := m.pendingLinkMove, m.pendingLinkNote, m.pendingLinkTitle
		switch msg.String() {
		case "y", "enter", "s":
			m.clearLinkMove()
			return m.applyLinkMove(lp, note, title, msg.String() != "s")
		case "n", "esc":
			m.clearLinkMove()
			return m, nil
		}
		return m, nil
	}
	switch msg.String() {
	case "y", "enter":
		if m.pendingDeleteFolder != "" {
			if err := filesystem.DeleteFolder(m.pendingDeleteFolder); err == nil {
				m.showConfirm = false
				m.pendingDeleteFolder = ""
				m.confirmMsg = ""
				return m, m.loadItems
			}
		} else if m.pendingDeleteNote != nil {
			if err := filesystem.DeleteNote(m.pendingDeleteNote); err == nil {
				m.showConfirm = false
				m.pendingDeleteNote = nil
				m.confirmMsg = ""
				return m, m.loadItems
			}
		}
		m.showConfirm = false
		m.pendingDeleteNote = nil
		m.pendingDeleteFolder = ""
		m.confirmMsg = ""
		return m, nil
	case "n", "esc":
		m.showConfirm = false
		m.pendingDeleteNote = nil
		m.pendingDeleteFolder = ""
		m.confirmMsg = ""
		return m, nil
	}
	return m, nil
}

func (m Model) updateInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.showInput = false
		m.inputValue = ""
		return m, nil
	case "enter":
		mode, value := m.inputMode, m.inputValue
		m.showInput = false
		m.inputValue = ""
		return m.submitInput(mode, value)
	}
	if v, ok := editLine(m.inputValue, msg); ok {
		m.inputValue = v
	}
	return m, nil
}

func (m Model) inputErr(err string) (tea.Model, tea.Cmd) {
	return m, m.showToast(err, ToastError, 4*time.Second)
}

// submitInput runs a prompt (a / r / settings) through the plans in
// fileops.go; errors keep everything as it was and show a toast.
func (m Model) submitInput(mode, value string) (tea.Model, tea.Cmd) {
	switch {
	case mode == "caladd" || mode == "calfilter":
		return m.calSubmit(mode, value)
	case strings.HasPrefix(mode, "proj"):
		return m.projSubmit(mode, value)
	case strings.HasPrefix(mode, "new:"):
		return m.newSubmit(strings.TrimPrefix(mode, "new:"), value)
	case mode == "tplnew":
		return m.templateNewSubmit(value)
	}
	switch mode {
	case "find":
		if m.ws != nil && m.ws.focus != nil {
			// the reader's own search (moves the cursor, n / N repeat)
			if p := m.ws.focus; p.view == viewReader && strings.TrimSpace(value) != "" {
				d, h := m.readerDoc(p)
				d.eng.Height = h
				d.eng.Feed("/")
				for _, r := range value {
					d.eng.Feed(string(r))
				}
				d.eng.Feed("enter")
				p.scroll = d.eng.Top
			}
		}
		return m, nil
	case "create":
		if strings.TrimSpace(value) == "" {
			return m, m.showToast("Cancelled — name required", ToastInfo, 2*time.Second)
		}
		p := planCreate(m.relOf(m.currentDir), value)
		if p.kind == planError {
			return m.inputErr(p.err)
		}
		dir, sel, err := m.applyCreate(p)
		if err != nil {
			return m.inputErr(err.Error())
		}
		m.clearFilter()
		cmd := m.navigateTo(dir, 0)
		if cmd == nil {
			cmd = m.loadItems
		}
		m.pendingSelect = sel
		return m, cmd
	case "rename":
		it, ok := m.currentItem()
		if !ok || it.Note == nil {
			return m, nil
		}
		p := planRename(m.relOf(it.Path), it.Note.Title, value)
		switch p.kind {
		case planError:
			return m.inputErr(p.err)
		case planNone:
			return m, nil
		}
		// A path change (or a plain note's title rename, which renames its
		// file) runs through note.move so links follow the note.
		to := p.path
		title := p.title
		if title != "" && !it.Note.HadFrontmatter {
			// a plain note's title is its file name: one move, to the slug
			dir := filepath.Dir(it.Note.Path)
			if to != "" {
				dir = filepath.Dir(m.absOf(to))
			}
			if abs := filesystem.RenameTargetIn(dir, title); abs != "" {
				to, title = m.relOf(abs), ""
			}
		}
		if to != "" {
			return m.startLinkMove(it.Note, to, title)
		}
		newPath, err := m.applyRename(it.Note, p)
		if err != nil {
			return m.inputErr(err.Error())
		}
		return m.afterRename(newPath)
	case "rename_folder":
		it, ok := m.currentItem()
		if !ok || !it.IsFolder {
			return m, nil
		}
		p := planFolderRename(m.relOf(it.Path), value)
		switch p.kind {
		case planError:
			return m.inputErr(p.err)
		case planNone:
			return m, nil
		}
		to, err := m.applyFolderRename(p)
		if err != nil {
			return m.inputErr(err.Error())
		}
		if dir := filepath.Dir(to); dir != m.currentDir {
			m.clearFilter()
			cmd := m.navigateTo(dir, 0)
			m.pendingSelect = to
			return m, cmd
		}
		m.pendingSelect = to
		return m, m.loadItems
	case "config_escape":
		m.applyConfigChange("escape", value)
		m.configItems = m.buildConfigItems(m.configCfg)
		return m, nil
	case "config_editor":
		v := strings.TrimSpace(value)
		if v == "" {
			return m, nil
		}
		m.applyConfigChange("editor", v)
		m.configItems = m.buildConfigItems(m.configCfg)
		return m, nil
	}
	return m, nil
}

// startLinkMove plans a note move with note.move and asks "Atualizar N
// links em M notas?" when links would change; otherwise it just moves.
// title is a frontmatter note's new title, applied after the move.
func (m Model) startLinkMove(n *domain.Note, to, title string) (tea.Model, tea.Cmd) {
	lp, err := linkmove.PlanMove(m.rootDir, m.relOf(n.Path), to)
	if err != nil {
		return m.inputErr(err.Error())
	}
	if lp.Links == 0 {
		return m.applyLinkMove(lp, n, title, false)
	}
	m.pendingLinkMove, m.pendingLinkNote, m.pendingLinkTitle = lp, n, title
	m.confirmMsg = fmt.Sprintf("Atualizar %s em %s?", countPT(lp.Links, "link", "links"), countPT(lp.Notes, "nota", "notas"))
	m.confirmHint = "y mover e atualizar · s só mover · n cancelar"
	m.showConfirm = true
	return m, nil
}

func (m *Model) clearLinkMove() {
	m.pendingLinkMove, m.pendingLinkNote, m.pendingLinkTitle = nil, nil, ""
	m.showConfirm, m.confirmMsg, m.confirmHint = false, "", ""
}

// applyLinkMove runs a planned move (with or without the link rewrites),
// then the title change of a frontmatter note.
func (m Model) applyLinkMove(lp *linkmove.Plan, n *domain.Note, title string, rewrite bool) (tea.Model, tea.Cmd) {
	if err := lp.Apply(rewrite); err != nil {
		m.localEdit()
		return m.inputErr(err.Error())
	}
	newPath := lp.AbsTo()
	n.Path = newPath
	if title != "" {
		if err := filesystem.RenameNote(n, title); err != nil {
			m.localEdit()
			return m.inputErr(err.Error())
		}
		newPath = n.Path
	}
	mm, cmd := m.afterRename(newPath)
	if rewrite && lp.Links > 0 {
		model := mm.(Model)
		toast := model.showToast(fmt.Sprintf("%s atualizados", countPT(lp.Links, "link", "links")), ToastInfo, 2*time.Second)
		return model, tea.Batch(cmd, toast)
	}
	return mm, cmd
}

// afterRename syncs and reselects a renamed or moved note.
func (m Model) afterRename(newPath string) (tea.Model, tea.Cmd) {
	m.localEdit()
	if dir := filepath.Dir(newPath); dir != m.currentDir {
		m.clearFilter()
		cmd := m.navigateTo(dir, 0)
		m.pendingSelect = newPath
		return m, cmd
	}
	m.pendingSelect = newPath
	return m, m.loadItems
}

func countPT(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
