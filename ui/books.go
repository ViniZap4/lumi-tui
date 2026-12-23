package ui

import (
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/theme"
)

// booksChangedMsg fires whenever the feed manager reports a change.
type booksChangedMsg struct{}

// WithBooks attaches the book registry/feed manager. activeID is the book
// whose folder this model is showing ("" when the folder is not a
// registered book).
func (m Model) WithBooks(mgr *feed.Manager, activeID string) Model {
	m.bookMgr = mgr
	m.activeBookID = activeID
	if mgr != nil {
		if v, ok := mgr.View(activeID); ok {
			m.lastMirrorGen, m.lastSettingsGen, m.lastFoldersGen = v.MirrorGen, v.SettingsGen, v.FoldersGen
		}
	}
	return m
}

// SwitchTarget is the folder of the book the user switched to, or "" when
// the program ended normally.
func (m Model) SwitchTarget() string { return m.switchTo }

func (m Model) waitForBooks() tea.Msg {
	if m.bookMgr == nil {
		return nil
	}
	<-m.bookMgr.Notify()
	return booksChangedMsg{}
}

func (m Model) onBooksChanged() (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.waitForBooks}
	for _, n := range m.bookMgr.PopNotices() {
		cmds = append(cmds, m.showToast(n, ToastInfo, 5*time.Second))
	}
	v, ok := m.bookMgr.View(m.activeBookID)
	// a catch-up may have stopped syncing notes (folder loss, §8.8)
	m.refreshLostNotes()
	if ok && v.FoldersGen != m.lastFoldersGen {
		// a folder rule changed: the locks are read again
		m.lastFoldersGen = v.FoldersGen
		cmds = append(cmds, m.refreshRestrictedCmd(), m.loadItems, m.p2RefreshCmd(false, false, true))
	}
	if ok && v.SettingsGen != m.lastSettingsGen {
		// The book settings changed (property schema): project screens re-read them.
		m.lastSettingsGen = v.SettingsGen
		m.headAsked = m.headAsking
		cmds = append(cmds, m.p2RefreshCmd(true, false, false))
	}
	if ok && v.MirrorGen != m.lastMirrorGen {
		// The feed pulled server changes into this folder.
		m.lastMirrorGen = v.MirrorGen
		m.mo.flash(beatSync) // the sync dot lights once
		cmds = append(cmds, m.loadItems, m.p2RefreshCmd(false, true, false))
		if m.showNav {
			cmds = append(cmds, m.loadNavItems)
		}
		if m.ws != nil {
			for path := range m.ws.bufs {
				m.reloadBuffer(path)
			}
		}
	}
	return m, tea.Batch(cmds...)
}

// localEdit tells the feed manager a note in the active book changed on
// disk, so it is pushed (3-way) right away when online, or counted as
// pending when not.
func (m *Model) localEdit() {
	if m.bookMgr != nil && m.activeBookID != "" {
		go m.bookMgr.LocalEdit(m.activeBookID)
	}
}

// pendingLabel is "1 pendente" / "N pendentes".
func pendingLabel(n int) string {
	if n == 1 {
		return i18n.T(i18n.BookPendingOne)
	}
	return i18n.T(i18n.BookPendingMany, n)
}

// switchToBook opens book n (0-based picker index).
func (m Model) switchToBook(idx int) (tea.Model, tea.Cmd) {
	if m.bookMgr == nil {
		return m, nil
	}
	list := m.bookMgr.Registry()
	if idx < 0 || idx >= len(list) {
		return m, nil
	}
	b := list[idx]
	if b.Path == "" {
		// no folder on this device: clone it here (or link a folder)
		return m.beginBookFlow(b, cloneKindClone)
	}
	if b.ID == m.activeBookID {
		if m.viewMode == ViewStart {
			return m.openThisBook()
		}
		return m, nil
	}
	return m.leave(func(m Model) (Model, tea.Cmd) {
		if err := m.bookMgr.SetActive(b.ID); err != nil {
			cmd := m.showToast(i18n.T(i18n.BookToastErr, err.Error()), ToastError, 4*time.Second)
			return m, cmd
		}
		m.switchTo = b.AbsPath()
		return m, tea.Quit
	})
}

func stateColor(s books.State) lipgloss.Color {
	switch s {
	case books.StateSignIn:
		return theme.Current.Warning
	case books.StateError:
		return theme.Current.Error
	case books.StateOffline, books.StateLocal:
		return theme.Current.TextDim
	case books.StateSyncing:
		return theme.Current.Info
	default:
		return theme.Current.Accent
	}
}

// renderBookSegment is the status-line segment ("● atualizado").
func (m Model) renderBookSegment() string {
	if m.bookMgr == nil {
		return ""
	}
	v, ok := m.bookMgr.View(m.activeBookID)
	if !ok {
		return ""
	}
	st := v.Status.State
	seg := m.syncGlyph(st) + lipgloss.NewStyle().Foreground(stateColor(st)).Render(" "+st.Label())
	if n := len(v.Pending); n > 0 {
		seg += lipgloss.NewStyle().Foreground(theme.Current.Warning).Render(" · " + pendingLabel(n))
	}
	return seg
}

func (m Model) modalBox(title, body string, width int) string {
	var s strings.Builder
	s.WriteString(lipgloss.NewStyle().Bold(true).Foreground(theme.Current.Primary).Render(title))
	s.WriteString("\n\n")
	s.WriteString(body)
	modal := lipgloss.NewStyle().
		Width(width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.Current.Border).
		Background(surfaceBg).
		Padding(1, 2).
		Render(s.String())
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceForeground(theme.Current.OverlayBg),
		lipgloss.WithWhitespaceBackground(overlaySurface))
}

// firstPaths is up to three paths and how many more there are.
func firstPaths(paths []string) (out []string) {
	for i, p := range paths {
		if i == 3 {
			return append(out, i18n.T(i18n.BookAndMore, len(paths)-3))
		}
		out = append(out, truncate(termsafe.Name(p), 48))
	}
	return out
}

// unsentRows are the notes the mirror left alone: why, then which.
func unsentRows(v feed.BookView) []string {
	why := i18n.T(i18n.BookUnsentLeft, len(v.Dirty))
	if v.AccessKnown && !v.CanEdit {
		why = i18n.T(i18n.BookUnsentReadOnly, len(v.Dirty))
	}
	return append([]string{why}, firstPaths(v.Dirty)...)
}

// waitingCommand is the command for the first canvas that waits, "" without one.
func (m Model) waitingCommand() string {
	if m.bookMgr == nil {
		return ""
	}
	v, ok := m.bookMgr.View(m.activeBookID)
	if !ok || len(v.Waiting) == 0 {
		return ""
	}
	return feed.NewCanvasCommand(v.Book.ServerURL, v.Slug, v.Book.AbsPath(), v.Waiting[0])
}

func (m Model) renderBookDetails() string {
	dim := lipgloss.NewStyle().Foreground(theme.Current.TextDim)
	text := lipgloss.NewStyle().Foreground(theme.Current.Text)
	v, ok := m.bookMgr.View(m.activeBookID)
	if !ok {
		return m.modalBox(i18n.T(i18n.BookDetailsTitle), text.Render(i18n.T(i18n.BookNotRegistered)+"\n\n")+
			dim.Render(i18n.T(i18n.BookLinkHint)), 60)
	}
	b := v.Book
	row := func(k, val string) string { return dim.Render(padRight(k, 12)) + text.Render(val) + "\n" }
	var s strings.Builder
	st := v.Status.State
	s.WriteString(row(i18n.T(i18n.BookRowState), lipgloss.NewStyle().Foreground(stateColor(st)).Render(st.Glyph()+" "+st.Label())))
	if v.Status.Reason != "" {
		s.WriteString(row(i18n.T(i18n.BookRowReason), v.Status.Reason))
	}
	if !b.IsBound() {
		s.WriteString(row(i18n.T(i18n.BookRowFolder), termsafe.Name(b.Path)))
		return m.modalBox(termsafe.Name(b.Name), s.String(), 64)
	}
	s.WriteString(row(i18n.T(i18n.BookRowServer), b.ServerURL))
	s.WriteString(row(i18n.T(i18n.BookRowAccount), b.Account))
	if v.Role != "" {
		s.WriteString(row(i18n.T(i18n.BookRowRole), v.Role))
	}
	feedLine := v.Feed.String()
	if v.RetryIn > 0 && (v.Feed == books.FeedBackoff || v.Feed == books.FeedDisabled) {
		feedLine += i18n.T(i18n.BookRetryIn, v.RetryIn.Round(time.Second))
	}
	s.WriteString(row("feed", feedLine))
	if v.FeedErr != "" {
		s.WriteString(row("", truncate(v.FeedErr, 48)))
	}
	if v.LastSynced.IsZero() {
		s.WriteString(row(i18n.T(i18n.BookRowSynced), i18n.T(i18n.BookNever)))
	} else {
		s.WriteString(row(i18n.T(i18n.BookRowSynced), i18n.Since(time.Since(v.LastSynced))))
	}
	s.WriteString(row("cursor/head", fmt.Sprintf("%d/%d", v.Cursor, v.Head)))
	for i, a := range b.Alternates {
		label := ""
		if i == 0 {
			label = i18n.T(i18n.BookRowAlternates)
		}
		s.WriteString(row(label, a.Account+"@"+books.Host(a.ServerURL)))
	}
	if n := len(v.Pending); n > 0 {
		hint := i18n.T(i18n.BookPendingOffline)
		if st != books.StateOffline {
			hint = i18n.T(i18n.BookPendingSending)
		}
		s.WriteString(row(i18n.T(i18n.BookRowPending), fmt.Sprintf("%s — %s", pendingLabel(n), hint)))
		for _, p := range firstPaths(v.Pending) {
			s.WriteString(row("", p))
		}
	}
	if len(v.Dirty) > 0 {
		for i, l := range unsentRows(v) {
			label := ""
			if i == 0 {
				label = i18n.T(i18n.BookRowUnsent)
			}
			s.WriteString(row(label, l))
		}
	}
	if len(v.Waiting) > 0 {
		for i, p := range firstPaths(v.Waiting) {
			label := ""
			if i == 0 {
				label = i18n.T(i18n.BookRowWaiting)
			}
			s.WriteString(row(label, p))
		}
		s.WriteString("\n")
		for _, l := range wrapText(i18n.T(i18n.BookCanvasWaits), 66) {
			s.WriteString(dim.Render(l) + "\n")
		}
		for _, l := range wrapText(m.waitingCommand(), 66) {
			s.WriteString(text.Render(l) + "\n")
		}
		s.WriteString(dim.Render("y "+i18n.T(i18n.BookCopyCommand)) + "\n")
		s.WriteString("\n")
	}
	for i, c := range v.Conflicts {
		label := ""
		if i == 0 {
			label = i18n.T(i18n.BookRowConflicts)
		}
		s.WriteString(row(label, truncate(i18n.T(i18n.BookConflictCopy, termsafe.Name(c.Path), termsafe.Name(c.Copy)), 48)))
	}
	for i, e := range v.Errors {
		label := ""
		if i == 0 {
			label = i18n.T(i18n.BookRowErrors)
		}
		s.WriteString(row(label, truncate(termsafe.Name(e), 48)))
	}
	s.WriteString("\n")
	switch st {
	case books.StateSignIn:
		s.WriteString(dim.Render(i18n.T(i18n.BookSignInHint, books.Host(b.ServerURL), b.ServerURL)))
	case books.StateError:
		if b.IncompleteBinding() {
			s.WriteString(dim.Render(i18n.T(i18n.BookRelinkHint, b.Path, b.ServerURL)))
		} else {
			s.WriteString(dim.Render(i18n.T(i18n.BookUnlinkHint, b.ID)))
		}
	default:
		s.WriteString(dim.Render(i18n.T(i18n.BookAnyKeyCloses)))
	}
	return m.modalBox(termsafe.Name(b.Name), s.String(), 72)
}
