package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Another program on this computer (lumi desktop) asks to sign in with a
// session of this one. A notice says so, and the question waits in the
// accounts card (`ga`), under keys that do nothing else there: what is being
// typed when it arrives never answers it.

// LinkAskMsg is that question, sent by the account sync loop. Without Answer
// the question with this ID is over.
type LinkAskMsg struct {
	ID         string
	Name       string // what the program calls itself: a claim
	User, Host string
	Answer     func(allow bool) error // may wait on the network
}

type linkAnsweredMsg struct {
	ask   LinkAskMsg
	allow bool
	err   error
}

func (m Model) onLinkAsk(msg LinkAskMsg) (tea.Model, tea.Cmd) {
	if msg.Answer == nil {
		if m.linkAsk != nil && m.linkAsk.ID == msg.ID {
			m.linkAsk = nil
		}
		return m, nil
	}
	m.linkAsk = &msg
	text := i18n.T(i18n.AcctAskNotice, msg.Name, msg.User, msg.Host)
	m.statusMsg = text // a toast wider than the terminal is not drawn
	return m, m.showToast(text, ToastInfo, 10*time.Second)
}

// answerLink answers the question that is open.
func (m Model) answerLink(allow bool) (tea.Model, tea.Cmd) {
	ask := *m.linkAsk
	m.linkAsk = nil
	return m, func() tea.Msg {
		return linkAnsweredMsg{ask: ask, allow: allow, err: ask.Answer(allow)}
	}
}

func (m Model) onLinkAnswered(msg linkAnsweredMsg) (tea.Model, tea.Cmd) {
	if m.acct != nil && !m.acct.busy && m.acct.form == nil {
		m.reloadAccounts()
	}
	switch {
	case msg.err != nil:
		return m, m.showToast(msg.err.Error(), ToastError, 8*time.Second)
	case msg.allow:
		return m, m.showToast(i18n.T(i18n.AcctAskAllowed, msg.ask.Name, msg.ask.User), ToastInfo, 5*time.Second)
	}
	return m, m.showToast(i18n.T(i18n.AcctAskDenied), ToastInfo, 5*time.Second)
}

// linkAskLines is the question in the accounts card.
func (m Model) linkAskLines(c *cardBuilder, w int) {
	a := m.linkAsk
	warn := lipgloss.NewStyle().Foreground(theme.Current.Warning)
	for _, l := range wrapText(i18n.T(i18n.AcctAskQuestion, a.Name, a.User, a.Host), w) {
		c.line(warn.Render(l))
	}
	c.button("p", i18n.T(i18n.AcctBtnAllow), "p")
	c.gap(3)
	c.button("N", i18n.T(i18n.AcctBtnDeny), "N")
	c.nl()
	c.nl()
}
