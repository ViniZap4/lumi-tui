package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/editor"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/vim"
)

// Note keymap (SPEC-PARTE2 §2–§5, §9). The focused pane's view decides:
//
//	reader   j k d u f b  gg G  Tab ⇧Tab ⏎/gf K  y  /n N  i e E  zv  q
//	editor   the vim engine; :w :q :wq :x :edit!/:ext :vs :sp :only …
//	board    h l j k  H L J K  a o A  ⏎/i  x  dd  /  zv
//	canvas   j k Tab  ⏎/gf  ⌃w f  zv
//
// everywhere: ⌃w v s q o = w p h j k l f F, ⌃h/j/k/l, - and <leader>e
// (floating explorer), <leader>z (Modo zen), : / space (palette),
// ? help, , settings.

// updateNote routes a key to the focused pane.
func (m Model) updateNote(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.ws == nil || m.ws.focus == nil {
		m.viewMode = ViewHome
		return m, m.loadItems
	}
	m.statusMsg = ""
	key := msg.String()
	if m.winPending {
		m.winPending = false
		return m.windowCmd(key)
	}
	p := m.ws.focus
	if sheetPane(p) && p.sheet.open && m.notePrefix == "" {
		// the sheet has the keyboard (context `comments`, §10.5)
		if mm, cmd, ok := m.paneSheetKey(p, msg); ok {
			return mm, cmd
		}
	}
	if mm, cmd, ok := m.navKey(key); ok {
		return mm, cmd
	}
	if p.cal != nil {
		return m.updateCalPane(msg)
	}
	if p.proj != nil {
		return m.updateProjPane(msg)
	}
	if p.p2 != nil {
		return m.updateP2Pane(msg)
	}
	switch p.view {
	case viewSource, viewSplit:
		if p.view == viewSplit && p.previewFocus {
			return m.updatePreviewFocus(key)
		}
		return m.updateEditor(msg)
	case viewBoard:
		return m.updateBoard(msg)
	case viewCanvas:
		return m.updateCanvas(key)
	}
	return m.updateReader(key)
}

// commonNoteKey handles keys shared by the reader, board and canvas.
func (m Model) commonNoteKey(key string) (Model, tea.Cmd, bool) {
	p := m.ws.focus
	if m.notePrefix != "" {
		pre := m.notePrefix
		m.notePrefix = ""
		switch pre + key {
		case "zv":
			m.cycleView(p)
			return m, nil, true
		case "gs":
			if m.bookMgr != nil {
				m.showBookDetails = true
			}
			return m, nil, true
		case "gb":
			mm, cmd, _ := m.chord("gb")
			return mm, cmd, true
		case "ga":
			m.openAccounts()
			return m, nil, true
		}
		if pre == m.leaderKey() && key == "e" {
			mm, cmd := m.openFloatExplorer()
			return mm, cmd, true
		}
		if pre == m.leaderKey() && key == "z" {
			m.toggleZen()
			return m, nil, true
		}
		if pre == "g" || pre == "z" || pre == m.leaderKey() {
			return m, nil, false
		}
	}
	switch key {
	case "ctrl+c":
		mm, cmd := m.quit()
		return mm, cmd, true
	case "ctrl+w":
		m.winPending = true
		return m, nil, true
	case "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l":
		if m.paneNav {
			m.moveFocusDir(key[len(key)-1:])
		}
		return m, nil, true
	case "-":
		mm, cmd := m.openFloatExplorer()
		return mm, cmd, true
	case "z", "g":
		m.notePrefix = key
		return m, nil, true
	case "q":
		// close the pane (⌃w q); the last one leaves the empty home
		// with the floating explorer open
		m.syncFocusOut()
		return m, m.closePane(), true
	case "esc":
		// clears the link focus and the find; there is no "back":
		// the floating explorer is the navigation (-, <leader>e)
		p.link = -1
		m.statusMsg = ""
		return m, nil, true
	case "i", "e":
		mm, cmd := m.editDefault(p)
		return mm, cmd, true
	case "E":
		mm, cmd := m.editOther(p)
		return mm, cmd, true
	}
	if key == m.leaderKey() {
		m.notePrefix = key
		return m, nil, true
	}
	if mm, cmd, ok := m.globalKey(key); ok {
		return mm, cmd, true
	}
	return m, nil, false
}

// leaderKey is the vimrc leader as a key ("\\" by default).
func (m Model) leaderKey() string {
	l := `\`
	if m.ws != nil && m.ws.focus != nil {
		l = m.ws.focus.buf.eng.Opts.Leader
	}
	ks, err := vim.ParseKeys(l, `\`)
	if err != nil || len(ks) != 1 {
		return `\`
	}
	return ks[0]
}

// cycleView is zv: reader → source → source+preview (→ board/canvas).
func (m *Model) cycleView(p *notePane) {
	// boards: Reading → Edit → Source (SPEC-PARTE2 §5a)
	if p.buf.isBoard && p.view == viewBoard && !p.bedit {
		p.bedit = true
		m.statusMsg = i18n.T(i18n.CoreViewIs, p.modeLabel())
		return
	}
	if p.buf.isBoard && p.view == viewSource {
		m.setView(p, viewBoard)
		p.bedit = false
		m.statusMsg = i18n.T(i18n.CoreViewIs, p.modeLabel())
		return
	}
	order := []paneView{viewReader, viewSource, viewSplit}
	if p.buf.isBoard {
		order = []paneView{viewBoard, viewSource}
	}
	if p.buf.isCanvas {
		order = []paneView{viewCanvas, viewSource}
	}
	next := order[0]
	for i, v := range order {
		if v == p.view {
			next = order[(i+1)%len(order)]
		}
	}
	m.setView(p, next)
}

func (m *Model) setView(p *notePane, v paneView) {
	if (v == viewBoard && !p.buf.isBoard) || (v == viewCanvas && !p.buf.isCanvas) {
		m.statusMsg = i18n.T(i18n.CoreNotA, v.String())
		return
	}
	if p.view == viewSource || p.view == viewSplit {
		m.syncFocusOut()
	}
	p.view = v
	p.previewFocus = false
	if v != viewReader && (p.proj != nil || p.p2 != nil) {
		p.proj, p.p2, p.projOff = nil, nil, true
	}
	p.cal = nil
	m.statusMsg = i18n.T(i18n.CoreViewIs, p.modeLabel())
	m.saveLayout()
}

// editDefault is i/e: the editor chosen in settings.
func (m Model) editDefault(p *notePane) (Model, tea.Cmd) {
	if m.noteCfg().DefaultEditor == "external" {
		return m, m.editExternal(p)
	}
	return m.editInternal(p)
}

// editOther is E: the editor that is not the default.
func (m Model) editOther(p *notePane) (Model, tea.Cmd) {
	if m.noteCfg().DefaultEditor == "external" {
		return m.editInternal(p)
	}
	return m, m.editExternal(p)
}

func (m Model) editInternal(p *notePane) (Model, tea.Cmd) {
	if p.view != viewSource && p.view != viewSplit {
		m.setView(p, viewSource)
		m.statusMsg = ""
	}
	return m, nil
}

// editExternal saves the buffer and hands the file to $VISUAL/$EDITOR
// (or the editor command in settings); the edit is pushed 3-way after.
func (m Model) editExternal(p *notePane) tea.Cmd {
	var cmds []tea.Cmd
	if p.buf.dirty() {
		cmds = append(cmds, m.saveBuffer(p.buf))
	}
	c := p.buf.eng.Cursor()
	if p.view == viewReader {
		c = vim.Pos{}
	}
	note := p.buf.note
	path := p.buf.path
	// hand the terminal over with its default cursor shape
	cmds = append(cmds, cursorShapeCmd(vim.ResetCursorShape))
	cmds = append(cmds, tea.ExecProcess(editor.OpenCmdAt(note, c.Line, c.Col), func(err error) tea.Msg {
		return editorDoneMsg{notePath: path, reopen: true, err: err}
	}))
	return tea.Sequence(cmds...)
}

// reloadBuffer re-reads a buffer from disk (after $EDITOR or a pull).
func (m *Model) reloadBuffer(path string) { m.reload(path, false) }

// heldFor is how long nobody types before a refresh held by insert mode is
// applied.
const heldFor = 20 * time.Second

// refreshHeldMsg applies a held refresh when nothing was typed since.
type refreshHeldMsg struct {
	path string
	seq  int
}

// watchHeld arms refreshHeldMsg for the buffers that hold a refresh.
func (m Model) watchHeld() tea.Cmd {
	if m.ws == nil {
		return nil
	}
	var cmds []tea.Cmd
	for path, b := range m.ws.bufs {
		if b.waiting && !b.held {
			b.held = true
			msg := refreshHeldMsg{path, b.editSeq}
			cmds = append(cmds, tea.Tick(heldFor, func(time.Time) tea.Msg { return msg }))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) refreshHeld(msg refreshHeldMsg) {
	if m.ws == nil || m.ws.bufs[msg.path] == nil {
		return
	}
	b := m.ws.bufs[msg.path]
	b.held = false
	if b.waiting && b.editSeq == msg.seq {
		m.reload(msg.path, true)
	}
}

// reload is reloadBuffer; idle: nobody has typed for a while, so the text may
// change in insert mode too. What is typed next then gets a line of its own.
func (m *Model) reload(path string, idle bool) {
	if m.ws == nil {
		return
	}
	b, ok := m.ws.bufs[path]
	if !ok {
		return
	}
	b.waiting = false
	read := time.Now()
	body, err := readBody(path)
	if err != nil {
		return
	}
	if !b.isCanvas {
		if h, _, err := filesystem.ReadRaw(path); err == nil {
			if m.otherNote(b, h) {
				switch lost := b.lostPlace(body); {
				case b.dirty(): // the save keeps them in a copy: b is still the other note
					m.statusMsg = i18n.T(i18n.CoreChangedOnDisk)
				case lost && !idle:
					b.waiting = true
					m.statusMsg = i18n.T(i18n.CoreChangedOnDisk)
				default:
					m.becomeOther(b, h, body, read)
					m.statusMsg = i18n.T(i18n.CoreOtherNote)
				}
				return
			}
			b.head = h
		}
	}
	b.read = read
	if body == b.savedBody {
		return
	}
	if b.dirty() {
		// keep the edits; saving merges or keeps both (saveBuffer)
		m.statusMsg = i18n.T(i18n.CoreChangedOnDisk)
		return
	}
	lost := b.lostPlace(body)
	if lost && !idle {
		// not under the hands of who types: when insert mode ends (afterUpdate)
		b.waiting = true
		m.statusMsg = i18n.T(i18n.CoreChangedOnDisk)
		return
	}
	m.takeText(b, body)
	if lost {
		b.eng.OpenBlank()
	}
	b.savedBody, b.savedGen = body, b.eng.Gen()
	if n, err := filesystem.ReadNote(path); err == nil {
		b.note = n
	}
}

// lostPlace: somebody is typing in b, and text does not say where that line is.
func (b *noteBuffer) lostPlace(text string) bool {
	if !b.eng.Typing() {
		return false
	}
	_, sure := vim.Follow(b.eng.Text(), text)(b.eng.Cursor())
	return !sure
}

// lineStill is where line l of was, b's text when a popup opened over it, is
// now. ok is false, and the status line says so, when that is not sure.
func (m *Model) lineStill(b *noteBuffer, was string, l int) (line int, ok bool) {
	m.reloadBuffer(b.path)
	at, ok := vim.Follow(was, b.eng.Text())(vim.Pos{Line: l})
	if !ok {
		m.statusMsg = i18n.T(i18n.CoreTaskMoved)
	}
	return at.Line, ok
}

// takeText puts a text from the disk in b. A step back takes only what was done
// here out of it: with the other side's change in it, one `u` and the autosave
// would take that from everybody.
func (m *Model) takeText(b *noteBuffer, text string) {
	m.tellUndo(b, m.rebaseText(b, text))
}

// undoLeft is what a text from outside left of the undo history.
type undoLeft int

const (
	undoAll undoLeft = iota
	undoSome
	undoNone // it starts again
)

// tellUndo says so when steps of the focused note went.
func (m *Model) tellUndo(b *noteBuffer, left undoLeft) {
	if left == undoAll || m.ws == nil || m.ws.focus == nil || m.ws.focus.buf != b {
		return
	}
	m.statusMsg = i18n.T(map[undoLeft]i18n.Key{undoSome: i18n.CoreUndoShorter, undoNone: i18n.CoreUndoRestarts}[left])
}

// rebaseText is replaceText that keeps undo, for a text with b's own in it. A
// canvas starts again: a step that merges as text may not be a sound one.
func (m *Model) rebaseText(b *noteBuffer, text string) (left undoLeft) {
	if b.isCanvas {
		return m.replaceText(b, text)
	}
	m.movePanes(b, text, func() {
		switch kept, dropped := b.eng.Rebase(text, merge3); {
		case dropped && kept == 0:
			left = undoNone
		case dropped:
			left = undoSome
		}
	})
	return left
}

// replaceText is Engine.Replace: undo starts again.
func (m *Model) replaceText(b *noteBuffer, text string) (left undoLeft) {
	m.movePanes(b, text, func() {
		if b.eng.Replace(text) {
			left = undoNone
		}
	})
	return left
}

// movePanes runs put, which gives b another text. The note may be open in several
// panes: each one's cursor stays on its words.
func (m *Model) movePanes(b *noteBuffer, text string, put func()) {
	to := vim.Follow(b.eng.Text(), text)
	put()
	if m.ws != nil {
		for _, p := range m.ws.leaves() {
			if p.buf == b && p != m.ws.focus {
				cur, _ := to(p.cur)
				p.cur, p.top = cur, max(0, p.top+cur.Line-p.cur.Line)
			}
		}
	}
}

func readBody(path string) (string, error) {
	if isCanvasPath(path) {
		data, err := os.ReadFile(path)
		return string(data), err
	}
	_, body, err := filesystem.ReadRaw(path)
	return body, err
}

// saveAll saves every dirty buffer.
func (m *Model) saveAll() tea.Cmd {
	if m.ws == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, b := range m.ws.bufs {
		if b.dirty() {
			cmds = append(cmds, m.saveBuffer(b))
		}
	}
	return tea.Batch(cmds...)
}

// --- editor ----------------------------------------------------------

func (m Model) updateEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.ws.focus
	e := p.buf.eng
	key := msg.String()
	_, _, h := m.paneRect(p)
	e.Height = max(1, h-1)
	idle := e.Mode() == vim.ModeNormal && e.Pending() == ""
	if idle {
		switch key {
		case "ctrl+w":
			m.winPending = true
			return m, nil
		case "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l":
			if m.paneNav {
				if key == "ctrl+l" && p.view == viewSplit {
					p.previewFocus = true
					return m, nil
				}
				m.moveFocusDir(key[len(key)-1:])
				return m, nil
			}
		case "-":
			return m.openFloatExplorer()
		case "enter":
			if l, ok := m.linkUnderCursor(p); ok {
				return m.followLink(p, l, "replace")
			}
		case "ctrl+c":
			return m.quit()
		}
	}
	before := e.Gen()
	var effs []vim.Effect
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !msg.Alt {
		if e.Mode() == vim.ModeInsert || e.Mode() == vim.ModeReplace || e.Mode() == vim.ModeCmdline {
			effs = e.Feed(string(msg.Runes))
		} else {
			for _, r := range msg.Runes {
				effs = append(effs, e.Feed(string(r))...)
			}
		}
	} else {
		effs = e.Feed(key)
	}
	var cmds []tea.Cmd
	if e.Gen() != before {
		cmds = append(cmds, m.changed(p.buf))
	}
	if _, _, _, ok := e.Flash(time.Second); ok {
		cmds = append(cmds, tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return yankFlashMsg(t) }))
	}
	mm := m
	for _, ef := range effs {
		var cmd tea.Cmd
		mm, cmd = mm.runEffect(p, ef)
		cmds = append(cmds, cmd)
	}
	cmds = append(cmds, mm.shapeCmd())
	return mm, tea.Batch(cmds...)
}

// shapeCmd emits DECSCUSR when the focused editor's mode shape changed.
func (m *Model) shapeCmd() tea.Cmd {
	seq := vim.ResetCursorShape
	if m.viewMode == ViewFullNote && m.ws != nil && m.ws.focus != nil {
		if v := m.ws.focus.view; v == viewSource || v == viewSplit {
			seq = m.ws.focus.buf.eng.Shape(m.normalShape()).DECSCUSR()
		}
	}
	if seq == m.lastShape || (m.lastShape == "" && seq == vim.ResetCursorShape) {
		return nil
	}
	m.lastShape = seq
	return cursorShapeCmd(seq)
}

func (m Model) normalShape() vim.CursorShape {
	switch m.noteCfg().CursorStyle {
	case "bar":
		return vim.ShapeBar
	case "underline":
		return vim.ShapeUnderline
	}
	return vim.ShapeBlock
}

func (m Model) runEffect(p *notePane, ef vim.Effect) (Model, tea.Cmd) {
	switch ef.Kind {
	case vim.EffWrite:
		if ef.Name == "all" {
			return m, m.saveAll()
		}
		cmd, _ := m.saveDone(p.buf, i18n.T(i18n.CoreWritten, filepath.Base(p.buf.path)))
		return m, cmd
	case vim.EffQuit, vim.EffWriteQuit:
		if ef.Name == "all" && !ef.Bang {
			return m.quit()
		}
		cmd := m.saveAll()
		if ef.Name == "all" { // :qa! goes even if it could not save
			return m, tea.Sequence(cmd, tea.Quit)
		}
		if p.buf.dirty() && !ef.Bang {
			return m, cmd // it could not be saved: it stays in sight
		}
		if len(m.ws.leaves()) > 1 {
			return m, tea.Batch(cmd, m.closePane())
		}
		// one pane: leave the editor for the reader (web parity)
		if p.buf.isCanvas {
			m.setView(p, viewCanvas)
		} else if p.buf.isBoard {
			m.setView(p, viewBoard)
		} else {
			m.setView(p, viewReader)
		}
		m.statusMsg = ""
		return m, tea.Batch(cmd, m.shapeCmd())
	case vim.EffEditExternal:
		return m, m.editExternal(p)
	case vim.EffWindow:
		return m.windowCmd(ef.Arg)
	case vim.EffFollowLink:
		if l, ok := m.linkUnderCursor(p); ok {
			return m.followLink(p, l, "replace")
		}
		m.statusMsg = i18n.T(i18n.CoreNoLinkAtCursor)
	case vim.EffHover:
		if l, ok := m.linkUnderCursor(p); ok {
			return m.openHover(p, l)
		}
		m.statusMsg = i18n.T(i18n.CoreNoLinkAtCursor)
	case vim.EffOpenURL:
		if l, ok := m.linkUnderCursor(p); ok && l.external {
			openURLFn(l.target)
			m.statusMsg = i18n.T(i18n.CoreOpenedInBrowser)
		} else if m.cursorInMermaid(p) {
			return m, m.openNoteInApp(p)
		}
	case vim.EffHostMap:
		switch ef.Arg {
		case "explorer":
			return m.openFloatExplorer()
		case "zen":
			m.toggleZen()
		case "cmdline":
			m.openPalette(";")
		case "inicio":
			return m.goStart()
		default:
			tm, cmd := m.runCommand(ef.Arg)
			if mm, ok := tm.(Model); ok {
				return mm, cmd
			}
			return m, cmd
		}
	case vim.EffEx:
		return m.exCommand(p, ef)
	}
	return m, nil
}

// exCommand runs host ex commands (:vsplit, :only, :reader, …).
func (m Model) exCommand(p *notePane, ef vim.Effect) (Model, tea.Cmd) {
	switch ef.Name {
	case "vs", "vsp", "vsplit", "sp", "split", "new", "vnew":
		how := "hsplit"
		if strings.HasPrefix(ef.Name, "v") {
			how = "vsplit"
		}
		note := p.buf.note
		if ef.Args != "" {
			note = m.resolveLink(p.buf.path, ef.Args)
			if note == nil {
				m.statusMsg = i18n.T(i18n.CoreNoteNotFound, ef.Args)
				return m, nil
			}
		}
		return m, m.splitWith(note, how)
	case "edit", "e":
		if n := m.resolveLink(p.buf.path, ef.Args); n != nil {
			return m, m.openNoteIn(n, "replace")
		}
		m.statusMsg = i18n.T(i18n.CoreNoteNotFound, ef.Args)
	case "on", "only":
		return m, m.onlyPane()
	case "zoom", "zo":
		m.toggleZoom()
	case "reader", "read", "leitura", "reading":
		// Reading: the board / canvas in its read-only mode, else prose
		switch {
		case p.buf.isBoard:
			m.setView(p, viewBoard)
			p.bedit = false
		case p.buf.isCanvas:
			m.setView(p, viewCanvas)
		default:
			m.setView(p, viewReader)
		}
		m.statusMsg = i18n.T(i18n.CoreViewIs, p.modeLabel())
		return m, m.shapeCmd()
	case "source", "fonte":
		m.setView(p, viewSource)
	case "preview", "prévia":
		if p.view == viewSplit {
			m.setView(p, viewSource)
		} else {
			m.setView(p, viewSplit)
		}
	case "board", "quadro", "editboard":
		// the board's Edit mode
		m.setView(p, viewBoard)
		if p.view == viewBoard {
			p.bedit = true
			m.statusMsg = i18n.T(i18n.CoreViewIs, p.modeLabel())
		}
		return m, m.shapeCmd()
	case "canvas":
		m.setView(p, viewCanvas)
		return m, m.shapeCmd()
	case "Ex", "Explore", "explore", "explorer":
		return m.openFloatExplorer()
	case "inicio", "início", "home":
		return m.goStart()
	case "zen":
		m.toggleZen()
	case "agenda", "calendario", "calendário", "hoje", "projeto", "backlog", "sprint", "roadmap", "issues", "relatorios", "relatórios", "vagenda", "vcalendario", "vcalendário":
		tm, cmd := m.runCommand(exAliasCommand(ef.Name))
		if mm, ok := tm.(Model); ok {
			return mm, cmd
		}
		return m, cmd
	case "lumi":
		m.openPalette(";")
	case "settings", "set":
		m.enterConfigAt(ef.Args)
	case "books", "livros":
		return m, m.openBooks()
	case "accounts", "contas":
		m.openAccounts()
	case "help", "h":
		m.showHelp, m.helpScroll = true, 0
	case "layout":
		if !m.restoreLayout("") {
			m.statusMsg = i18n.T(i18n.CoreNoLayout)
		}
	default:
		m.statusMsg = i18n.T(i18n.CoreUnknownCommand, ef.Name)
	}
	return m, nil
}

// splitWith opens note in a split next to the focused pane, keeping the
// current view and cursor when it is the same note.
func (m *Model) splitWith(note *domain.Note, how string) tea.Cmd {
	cur := m.ws.focus
	cmd := m.openNoteIn(note, how)
	if p := m.ws.focus; p != cur && p.buf == cur.buf {
		p.view = cur.view
		p.cur, p.top, p.scroll = cur.cur, cur.top, cur.scroll
		if cur.rd != nil {
			// the new reader pane starts where this one reads
			d, _ := m.readerDoc(p)
			d.eng.SetCursor(cur.rd.eng.Cursor())
			d.eng.Top = cur.rd.eng.Top
		}
		m.focusIn(p)
	}
	m.saveLayout()
	return cmd
}

// windowCmd runs Ctrl-w <key>.
func (m Model) windowCmd(key string) (Model, tea.Cmd) {
	p := m.ws.focus
	if p.p2 != nil {
		// the project screen's docked panel is a window (p2_window.go)
		if mm, cmd, ok := m.p2WindowKey(p.p2, key); ok {
			return mm, cmd
		}
	}
	switch key {
	case "v", "ctrl+v":
		m.syncFocusOut()
		return m, m.splitWith(p.buf.note, "vsplit")
	case "s", "S", "ctrl+s":
		m.syncFocusOut()
		return m, m.splitWith(p.buf.note, "hsplit")
	case "q", "c", "ctrl+q":
		return m, m.closePane()
	case "o", "ctrl+o":
		return m, m.onlyPane()
	case "=":
		m.statusMsg = i18n.T(i18n.CorePanesEqual)
	case "z", "ctrl+z":
		m.toggleZoom()
	case "w", "ctrl+w":
		m.cycleFocus(1)
	case "W":
		m.cycleFocus(-1)
	case "p", "ctrl+p":
		if prev := m.ws.prev; prev != nil && m.ws.nodeOf(prev) != nil {
			m.setFocus(prev)
		}
	case "h", "j", "k", "l", "left", "down", "up", "right", "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l":
		d := map[string]string{"left": "h", "down": "j", "up": "k", "right": "l"}[key]
		if d == "" {
			d = key[len(key)-1:]
		}
		m.moveFocusDir(d)
	case "f", "enter", "F", "ctrl+f":
		how := "vsplit"
		if key == "F" {
			how = "hsplit"
		}
		if l, ok := m.focusedLink(p); ok {
			mm, cmd := m.followLink(p, l, how)
			return mm, cmd
		}
		if p.view == viewCanvas {
			return m.openCanvasRow(p, how)
		}
		m.statusMsg = i18n.T(i18n.CoreNoLinkFocus)
	}
	return m, nil
}

func (m *Model) cycleFocus(d int) {
	ls := m.ws.leaves()
	for i, p := range ls {
		if p == m.ws.focus {
			m.setFocus(ls[(i+d+len(ls))%len(ls)])
			return
		}
	}
}

// moveFocusDir moves focus to the nearest pane in direction h/j/k/l.
func (m *Model) moveFocusDir(d string) {
	rects := m.layoutRects()
	cur, ok := rects[m.ws.focus]
	if !ok {
		return
	}
	var best *notePane
	bestDist := 1 << 30
	cx, cy := cur.x+cur.w/2, cur.y+cur.h/2
	for p, r := range rects {
		if p == m.ws.focus {
			continue
		}
		var ok bool
		var dist int
		switch d {
		case "h":
			ok = r.x+r.w <= cur.x && r.y < cur.y+cur.h && cur.y < r.y+r.h
			dist = cur.x - (r.x + r.w)
		case "l":
			ok = r.x >= cur.x+cur.w && r.y < cur.y+cur.h && cur.y < r.y+r.h
			dist = r.x - (cur.x + cur.w)
		case "k":
			ok = r.y+r.h <= cur.y && r.x < cur.x+cur.w && cur.x < r.x+r.w
			dist = cur.y - (r.y + r.h)
		case "j":
			ok = r.y >= cur.y+cur.h && r.x < cur.x+cur.w && cur.x < r.x+r.w
			dist = r.y - (cur.y + cur.h)
		}
		if !ok {
			continue
		}
		dist = dist*1000 + abs(r.x+r.w/2-cx) + abs(r.y+r.h/2-cy)
		if dist < bestDist {
			best, bestDist = p, dist
		}
	}
	if best != nil {
		m.setFocus(best)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// --- links -----------------------------------------------------------

// linkUnderCursor is the link under the focused cursor: the reader's
// (or the focused preview's) read-only cursor, else the editor's.
func (m Model) linkUnderCursor(p *notePane) (noteLink, bool) {
	var d *readerDoc
	switch {
	case p.view == viewReader:
		d, _ = m.readerDoc(p)
	case p.view == viewSplit && p.previewFocus:
		d, _ = m.previewDoc(p)
	}
	if d != nil {
		if i := d.linkAtCursor(); i >= 0 {
			return d.links[i], true
		}
		return noteLink{}, false
	}
	c := p.buf.eng.Cursor()
	return linkAt(findLinks(p.buf.eng.Text()), c.Line, c.Col)
}

// focusedLink is the link the pane points at: the cursor's in the
// editor, the Tab-selected one in the reader.
func (m Model) focusedLink(p *notePane) (noteLink, bool) {
	switch p.view {
	case viewSource, viewSplit, viewReader:
		return m.linkUnderCursor(p)
	case viewBoard:
		if ls := p.cardLinks(p.board()); len(ls) > 0 {
			return ls[0], true
		}
	}
	return noteLink{}, false
}

// followLink opens a link: notes in the pane / a split, URLs in the
// browser.
func (m Model) followLink(p *notePane, l noteLink, how string) (Model, tea.Cmd) {
	if l.external {
		openURLFn(l.target)
		m.statusMsg = i18n.T(i18n.CoreOpenedInBrowserAt, truncate(l.target, 40))
		return m, nil
	}
	if l.target == "" && l.anchor != "" {
		// a heading / block of this note
		if how == "replace" {
			m.jumpToAnchor(p, l.anchor)
			return m, nil
		}
		m.syncFocusOut()
		cmd := m.openNoteIn(p.buf.note, how)
		m.jumpToAnchor(m.ws.focus, l.anchor)
		return m, cmd
	}
	n := m.resolveLink(p.buf.path, l.target)
	if n == nil {
		m.statusMsg = i18n.T(i18n.CoreNoteNotFound, l.target)
		return m, nil
	}
	m.syncFocusOut()
	cmd := m.openNoteIn(n, how)
	if l.anchor != "" {
		m.jumpToAnchor(m.ws.focus, l.anchor)
	}
	return m, cmd
}
