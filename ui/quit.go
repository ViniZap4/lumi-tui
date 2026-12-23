package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
)

// quit ends lumi.
func (m Model) quit() (Model, tea.Cmd) {
	return m.leave(func(m Model) (Model, tea.Cmd) { return m, tea.Quit })
}

// leave saves what is open and then runs do, which ends the program or opens
// another book. Edits that could not be saved (a full disk) are only here, so
// it asks first.
func (m Model) leave(do func(Model) (Model, tea.Cmd)) (Model, tea.Cmd) {
	cmd := m.saveAll()
	if lost := m.unsaved(); len(lost) > 0 {
		name := lost[0]
		if len(lost) > 1 {
			name += fmt.Sprintf(" +%d", len(lost)-1)
		}
		m.pendingLeave = do
		m.showConfirm = true
		m.confirmMsg = i18n.T(i18n.CoreLeaveUnsavedQ, name)
		m.confirmHint = i18n.T(i18n.CoreLeaveUnsavedHint)
		return m, cmd
	}
	m, next := do(m)
	if cmd == nil {
		return m, next
	}
	return m, tea.Sequence(cmd, next)
}

// unsaved names the notes whose edits are not in their file, with a pane or
// not.
func (m Model) unsaved() []string {
	if m.ws == nil {
		return nil
	}
	var out []string
	for p, b := range m.ws.bufs {
		if b.dirty() {
			out = append(out, termsafe.Name(filepath.Base(p)))
		}
	}
	sort.Strings(out)
	return out
}

// unsavedAway counts the unsaved notes that no pane shows: they could not be
// saved when theirs closed.
func (m Model) unsavedAway() (n int) {
	if m.ws == nil {
		return 0
	}
	for _, b := range m.ws.bufs {
		if b.dirty() && !slices.ContainsFunc(m.ws.leaves(), func(p *notePane) bool { return p.buf == b }) {
			n++
		}
	}
	return n
}

// updateLeave answers leave's question. Enter does not: it is too easily pressed.
func (m Model) updateLeave(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key != "y" && key != "n" && key != "esc" && key != "ctrl+c" {
		return m, nil
	}
	do := m.pendingLeave
	m.pendingLeave = nil
	m.showConfirm, m.confirmMsg, m.confirmHint = false, "", ""
	if key == "y" {
		return do(m)
	}
	return m, nil
}
