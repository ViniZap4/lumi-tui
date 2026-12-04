package ui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// updateHome handles keys on the empty book view (the floating explorer
// is closed, no note open): the explorer, Início, books, search. Never a
// dead end: Esc / q go to Início.
func (m Model) updateHome(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.notePrefix != "" {
		pre := m.notePrefix
		m.notePrefix = ""
		switch pre + key {
		case "gb":
			m.openBooksLevel()
			return m, nil
		case "gs":
			m.showBookDetails = m.bookMgr != nil
			return m, nil
		case "ga":
			m.openAccounts()
			return m, nil
		case `\e`:
			return m.openFloatExplorer()
		}
		if pre == "g" && len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			return m.switchToBook(int(key[0] - '1'))
		}
		if pre+key == "gg" {
			return m.openFloatExplorer() // a motion opens the list
		}
		if key == "esc" {
			return m, nil
		}
	}
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q", "h", "left":
		return m.goStart()
	case "-", "enter", "l", "right", "j", "k", "down", "up", "G", "ctrl+d", "ctrl+u":
		return m.openFloatExplorer()
	case "g", `\`:
		m.notePrefix = key
	case "/":
		m.showSearch, m.searchQuery, m.searchType, m.searchCursor = true, "", "content", 0
		return m, m.dispatchSearch()
	default:
		if mm, cmd, ok := m.globalKey(key); ok {
			return mm, cmd
		}
	}
	return m, nil
}
