package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
)

// yankFlashMsg redraws once the editor's yank flash has expired.
type yankFlashMsg time.Time

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.loadItems, m.shapeCmd()}
	if m.mouseOn {
		cmds = append(cmds, tea.EnableMouseCellMotion)
	}
	if m.bookMgr != nil {
		cmds = append(cmds, m.waitForBooks)
	}
	if m.viewMode == ViewStart {
		cmds = append(cmds, m.loadStartAgenda(0))
	}
	if m.tellRecovered {
		cmds = append(cmds, sweepRecovered)
	}
	m.afterUpdate()
	m.refreshLostNotes()
	cmds = append(cmds, m.settleEmptyBook(), m.mo.kick(), m.refreshFolderStylesCmd(), m.refreshRestrictedCmd(), settingsProblem(m.cfg))
	return tea.Batch(cmds...)
}

// Update handles one message, then keeps the per-book last note and
// the motion state in step and schedules a frame only when something
// moves (motion.go).
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.dropWiped() // a key never reaches a sheet a wipe covered
	tm, cmd := m.update(msg)
	nm, ok := tm.(Model)
	if !ok {
		return tm, cmd
	}
	if s := nm.acct; s != nil && s.needCheck {
		s.needCheck = false
		cmd = tea.Batch(cmd, s.checkAll())
	}
	nm.afterUpdate()
	if c := nm.settleEmptyBook(); c != nil {
		cmd = tea.Batch(cmd, c)
	}
	if c := nm.loadNewP2(); c != nil {
		cmd = tea.Batch(cmd, c)
	}
	if c := nm.quietNote(); c != nil {
		cmd = tea.Batch(cmd, c)
	}
	if c := nm.showWarning(); c != nil {
		cmd = tea.Batch(cmd, c)
	}
	if k := nm.mo.kick(); k != nil {
		cmd = tea.Batch(cmd, k)
	}
	return nm, cmd
}

// afterUpdate runs after every message: remembers the focused note and
// tells the motion whether a card waits on work (the spinner).
func (m *Model) afterUpdate() {
	m.observeNav()
	m.noteRemembered()
	m.warmCanvasFiles()
	if m.edits != nil {
		m.edits.follow(m)
	}
	if m.ws != nil {
		for path, b := range m.ws.bufs {
			if b.waiting && !b.eng.Typing() {
				m.reloadBuffer(path)
			}
		}
	}
	if m.mo == nil {
		return
	}
	m.mo.setSpinning(m.spinnerWanted())
}

// bookState is the active book's state (StateLocal without one).
func (m Model) bookState() books.State {
	if m.bookMgr == nil {
		return books.StateLocal
	}
	if v, ok := m.bookMgr.View(m.activeBookID); ok {
		return v.Status.State
	}
	return books.StateLocal
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case frameMsg:
		return m, m.mo.frame()

	case barSearchTickMsg:
		return m.onBarSearchTick(msg)

	case barSearchMsg:
		return m.onBarSearch(msg)

	case barPreviewTickMsg:
		return m.onBarPreviewTick(msg)

	case barPreviewMsg:
		return m.onBarPreview(msg)

	case startAgendaMsg:
		return m.onStartAgenda(msg)

	case p2LoadedMsg:
		return m.onP2Loaded(msg)

	case p2RefreshMsg:
		if msg.book != m.p2ref.book || !m.p2ref.pending {
			return m, nil
		}
		return m, m.p2RefreshFire()

	case p2DoneMsg:
		return m.onP2Done(msg)

	case sheetDoneMsg:
		return m.onSheetDone(msg)

	case sheetFlushMsg:
		m.onSheetFlush(msg)
		return m, nil

	case sheetVerifyMsg:
		if s := m.sheetOf(msg.note); s != nil {
			s.unverif = msg.unverified
		}
		return m, nil

	case commentsHeadingMsg:
		if m.headings != nil {
			m.headings[msg.book] = msg.heading
		}
		return m, nil

	case sheetMembersMsg:
		if p := m.paneOf(msg.path); p != nil {
			p.sheet.members = msg.members
		}
		return m, nil

	case startToggledMsg:
		return m.onStartToggled(msg)

	case startDailyMsg:
		return m.onStartDaily(msg)

	case itemOpMsg:
		return m.onItemOp(msg)

	case folderMoveMsg:
		return m.onFolderMove(msg)
	case restrictedMsg:
		return m.onRestricted(msg)
	case folderStylesMsg:
		return m.onFolderStyles(msg)

	case promotedMsg:
		return m.onPromoted(msg)

	case calAgendaMsg:
		return m.onCalAgenda(msg)

	case calDailyMsg:
		return m.onCalDaily(msg)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case yankFlashMsg:
		return m, nil

	case itemsLoadedMsg:
		if msg.dir != "" && msg.dir != m.currentDir {
			return m, nil // a listing for a folder we already left
		}
		m.allItems = msg.items
		m.vc.reset()
		if m.filter != "" {
			m.applyFilter()
		} else {
			m.items = msg.items
		}
		if m.pendingSelect != "" {
			m.selectPath(m.pendingSelect)
			m.pendingSelect = ""
		}
		if m.pane == PaneParent && m.currentDir == m.rootDir {
			m.pane = PaneList
		}
		// Clamp the cursor: a history jump (`H`/`L`) restores the
		// selection index that was valid when the folder was last
		// visited, but the folder may have shrunk since.
		if m.cursor >= len(m.items) {
			m.cursor = len(m.items) - 1
			if m.cursor < 0 {
				m.cursor = 0
			}
		}
		// a listing is the moment to notice an open note gone from disk
		return m, m.goneNoteCheck()

	case navItemsLoadedMsg:
		m.navItems = msg.items
		return m, nil

	case searchResultsMsg:
		// Drop stale results: a slow walk for an earlier query must not
		// overwrite the fresh result for the current one. dispatchSearch
		// bumps searchGen on every keystroke; results carry the gen
		// they were dispatched at.
		if msg.gen != m.searchGen {
			return m, nil
		}
		m.searchResults = msg.results
		m.searchCursor = 0
		return m, nil

	case editorDoneMsg:
		// Re-read note from disk after editor exits, then refresh items.
		// The feed manager pushes the edit (3-way, CRDT §7) right away.
		cmds := []tea.Cmd{m.loadItems}
		if m.mouseOn {
			cmds = append(cmds, tea.EnableMouseCellMotion)
		}
		if msg.err != nil {
			cmds = append(cmds, m.showToast(i18n.T(i18n.CoreEditorErr, msg.err.Error()), ToastError, 4*time.Second))
		}
		m.reloadBuffer(msg.notePath)
		if m.ws != nil && m.ws.root != nil && msg.reopen {
			m.closeOverlay()
			m.viewMode = ViewFullNote
		}
		m.pendingSelect = msg.notePath
		m.localEdit()
		m.lastShape = ""
		cmds = append(cmds, m.shapeCmd())
		return m, tea.Batch(cmds...)

	case toastDismissMsg:
		if msg.id == m.toastID {
			m.toastMsg = ""
		}
		return m, nil

	case booksChangedMsg:
		return m.onBooksChanged()

	case tea.FocusMsg:
		// back from another window: what changed on disk meanwhile
		// (a note deleted outside closes, the listing refreshes)
		return m, m.loadItems

	case tea.MouseMsg:
		return m.updateMouse(msg)

	case appOpenedMsg:
		return m.onAppOpened(msg)

	case autosaveMsg:
		if m.ws != nil {
			if b, ok := m.ws.bufs[msg.path]; ok && b.editSeq == msg.seq && b.dirty() {
				if m.typingHeader(b) {
					return m, m.autosaveTick(b)
				}
				return m, m.saveBuffer(b)
			}
		}
		return m, nil

	case refreshHeldMsg:
		m.refreshHeld(msg)
		return m, nil

	case headPropsMsg:
		m.headAsking = false
		if msg.schema != nil {
			m.headProps = msg.schema
		}
		return m, nil

	case loginDoneMsg:
		return m.onLoginDone(msg)

	case loginSettledMsg:
		return m.onLoginSettled(msg)

	case serverCheckMsg:
		return m.onServerCheck(msg)

	case serverCheckTickMsg:
		return m.onServerCheckTick(msg)

	case cloneProgressMsg:
		return m.onCloneProgress(msg)

	case cloneDoneMsg:
		return m.onCloneDone(msg)

	case imageReadyMsg:
		return m, nil // the frame that follows draws it (buildDoc)

	case signOutDoneMsg:
		return m, nil

	case basesKeptMsg:
		return m, m.basesKept(msg)

	case settingsProblemMsg:
		return m, m.showToast(loadProblemText(msg.err), ToastError, 10*time.Second)

	case recoveredMsg:
		if m.toastMsg != "" { // the other notice first
			return m, tea.Tick(time.Second, func(time.Time) tea.Msg { return msg })
		}
		text := i18n.N(i18n.CoreRecovered, msg.n, msg.n, tildePath(msg.dir))
		notestate.RecoveredTold(msg.at)
		m.statusMsg = text // a toast wider than the terminal is not drawn
		return m, m.showToast(text, ToastInfo, 10*time.Second)

	case ThemesChangedMsg:
		return m.onThemesChanged()

	case AccountsChangedMsg:
		return m.onAccountsChanged(msg)

	case LinkAskMsg:
		return m.onLinkAsk(msg)

	case linkAnsweredMsg:
		return m.onLinkAnswered(msg)

	case settingsReloadMsg:
		return m.onSettingsReload(msg)

	case tea.KeyMsg:
		if m.pendingLeave != nil {
			return m.updateLeave(msg)
		}
		if m.acct != nil {
			return m.updateAccounts(msg)
		}
		if m.clone != nil {
			return m.updateClone(msg)
		}
		if m.propEd != nil {
			return m.updatePropEditor(msg)
		}
		if m.popup != nil {
			return m.updatePopup(msg)
		}
		if m.recur != nil {
			return m.updateRecur(msg)
		}
		if m.hover != nil && m.viewMode == ViewFullNote && !m.showPalette && !m.showHelp {
			return m.updateHover(msg.String())
		}
		if m.showPalette {
			return m.updatePalette(msg)
		}
		if m.showHelp {
			return m.updateHelp(msg)
		}
		if m.showBookDetails {
			if cmd := m.waitingCommand(); cmd != "" && msg.String() == "y" {
				if err := projClipboard(cmd); err != nil {
					return m, m.showToast(err.Error(), ToastError, 4*time.Second)
				}
				return m, m.showToast(i18n.T(i18n.BookCommandCopied), ToastSuccess, 2*time.Second)
			}
			m.showBookDetails = false
			return m, nil
		}
		if m.showConfirm {
			return m.updateConfirm(msg)
		}
		if m.showInput {
			return m.updateInput(msg)
		}
		if m.showSearch {
			return m.updateSearch(msg)
		}
		if m.floatExp && m.viewMode != ViewConfig {
			return m.updateFloatExplorer(msg)
		}

		if msg.String() == "ctrl+o" && (m.viewMode == ViewStart || m.viewMode == ViewConfig) && !m.set.filtering && !m.set.stepper && m.set.confirm == nil {
			return m.navMove(-1)
		}
		switch m.viewMode {
		case ViewHome:
			return m.updateHome(msg)
		case ViewStart:
			return m.updateStart(msg)
		case ViewSolo:
			return m.updateSolo(msg)
		case ViewFullNote:
			return m.updateNote(msg)
		case ViewConfig:
			return m.updateConfig(msg)
		}
	}

	return m, nil
}
