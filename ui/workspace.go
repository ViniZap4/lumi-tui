package ui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/attachments"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kanban"
	"github.com/vinizap/lumi/tui-client/notestate"
	"github.com/vinizap/lumi/tui-client/vim"
)

// The note area is a tree of panes (SPEC-PARTE2 §3). Each pane shows
// one note in a view (reader, source editor, source+preview, kanban
// board, canvas outline). Panes on the same note share one buffer (one
// vim engine = one session/doc); each pane keeps its own cursor.

type paneView int

const (
	viewReader paneView = iota
	viewSource
	viewSplit // source + rendered preview
	viewBoard
	viewCanvas
)

func (v paneView) String() string {
	return i18n.T([...]i18n.Key{i18n.CoreViewReading, i18n.CoreViewSource, i18n.CoreViewSplit, i18n.CoreViewBoard, i18n.CoreViewCanvas}[v])
}

// noteBuffer is one open note: the editor engine and save state.
type noteBuffer struct {
	path     string
	note     *domain.Note
	eng      *vim.Engine
	savedGen int
	// savedBody is the body as on disk after the last load or save, as
	// readBody gives it.
	savedBody string
	// head is the file's header as last seen: a file that is gone (moved, or
	// taken away with the access) is written again with it, or the note would
	// come back as a new one, without its id.
	head string
	// read is when the file at path was last seen there: a note that the sync
	// moved away from path before that is another one.
	read     time.Time
	isBoard  bool
	isCanvas bool
	canvasID string // what the server calls it; its file does not say
	// meta is the frontmatter read at load (boards plan in external mode
	// against the body: `lumi: sprint` stamps, WIP limits).
	meta    map[string]any
	editSeq int // bumps on every change (autosave debounce)
	saveErr string
	waiting bool // the file changed; it is read when insert mode ends (refreshHeld)
	held    bool // a refreshHeldMsg is on its way
	// owner is whose note it is, up to wipe number ownerGen: where its text
	// may be kept (flush.go). It does not follow the book from an account to
	// another. ownerOut: that account signed out, or lost the book.
	owner    *notestate.Key
	ownerGen int
	ownerOut bool
	copied   string // the last conflict copy
	// lastCanvas is the last valid parse (JSON may be invalid mid-edit).
	lastCanvas *canvas.Canvas
}

func (b *noteBuffer) dirty() bool { return b.eng.Gen() != b.savedGen }

// notePane is one leaf of the layout.
type notePane struct {
	buf  *noteBuffer
	view paneView
	cur  vim.Pos // editor cursor while unfocused
	top  int
	// reader: the read-only prose engine (reader.go); scroll mirrors
	// its top line, link the last Tab-selected link
	rd     *readerDoc
	scroll int
	link   int // focused link (-1: none)
	// source+preview: the preview's read-only prose engine
	pv *readerDoc
	// source+preview: the preview has keyboard focus
	previewFocus bool
	// board: bedit is the Edit mode (SPEC-PARTE2 §5a); false is Reading,
	// where nothing changes the note
	bedit       bool
	bcol, bcard int
	binput      string // "", "card", "edit", "column", "filter"
	bvalue      string
	bfilter     string
	bconfirm    bool
	bpending    string
	bv          boardState // board_view.go
	// canvas: crow is the selection's place in reading order
	crow int
	cv   canvasState // canvas_view.go
	// anchor is a heading/block link's source line + 1 the reader moves
	// to on its next render (0: none)
	anchor int
	// pane views shown instead of the note (the note stays: q shows it
	// again): the calendar / agenda (calendar.go) and the project view
	// of a project.md (project_view.go); projOff: the project view was
	// closed here (it does not come back on its own).
	cal     *calView
	proj    *projView
	projOff bool
	// p2 is the projects v2 screen of a `lumi: project` note on a model 2
	// book (p2_view.go).
	p2 *p2View
	// sheet is the note's conversations sheet and nl its quiet lines,
	// read once per buffer version (note_sheet.go).
	sheet convSheet
	nl    paneLines
}

type layoutNode struct {
	dir    byte // 0 leaf, 'v' side by side, 'h' stacked
	pane   *notePane
	kids   []*layoutNode
	parent *layoutNode
	// hist is the pane's back/forward history (nav.go); it stays with the
	// node when the pane object is replaced.
	hist *paneHist
}

type workspace struct {
	root  *layoutNode
	focus *notePane
	prev  *notePane
	// zoom is the pane filling the note area (⌃w z); nil: none. Never
	// persisted.
	zoom *notePane
	bufs map[string]*noteBuffer
}

func (w *workspace) leaves() []*notePane {
	var out []*notePane
	var walk func(n *layoutNode)
	walk = func(n *layoutNode) {
		if n == nil {
			return
		}
		if n.dir == 0 {
			out = append(out, n.pane)
			return
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(w.root)
	return out
}

func (w *workspace) nodeOf(p *notePane) *layoutNode {
	var found *layoutNode
	var walk func(n *layoutNode)
	walk = func(n *layoutNode) {
		if n == nil || found != nil {
			return
		}
		if n.dir == 0 && n.pane == p {
			found = n
			return
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(w.root)
	return found
}

// --- engine options --------------------------------------------------

// systemClipboard is the clipboard the editor uses (TestMain swaps in a
// memory clipboard; production: OS clipboard with an OSC 52 fallback).
var systemClipboard vim.Clipboard = newTermClipboard()

// vimrcCache keeps the parsed vimrc between buffers.
type vimrcState struct {
	loaded bool
	rc     vim.Vimrc
	err    string
}

var vimrcCache vimrcState

// loadVimrc parses ~/.config/lumi/vimrc (safe subset; never executed).
func loadVimrc(base vim.Options) vim.Vimrc {
	path := config.VimrcPath()
	data, err := os.ReadFile(path)
	if err != nil {
		rc := vim.Vimrc{Options: base}
		return rc
	}
	if len(data) > vim.MaxVimrcBytes*2 {
		data = data[:vim.MaxVimrcBytes*2]
	}
	return vim.ParseVimrc(string(data), base)
}

func (m Model) engineOptions() vim.Options {
	cfg := m.noteCfg()
	o := vim.DefaultOptions()
	o.EscapeSeqs = cfg.EscapeSequences
	o.EscapeTimeout = time.Duration(cfg.EscapeTimeoutMs) * time.Millisecond
	o.ClipboardUnnamed = cfg.ClipboardSync
	o.Number = cfg.ShowLineNumbers
	if cfg.Vimrc {
		rc := loadVimrc(o)
		vimrcCache = vimrcState{loaded: true, rc: rc}
		o = rc.Options
		if rc.Set["clipboard"] {
			o.ClipboardUnnamed = rc.Options.ClipboardUnnamed
		}
	}
	// `Space ;` / `<leader>;`: lumi's command line (":" stays vim's ex,
	// owner 2026-12-01). Space with any other key still moves right.
	o.HostMaps = map[string]string{"<leader>e": "explorer", "<leader>z": "zen", "<leader>;": "cmdline", "<Space>;": "cmdline"}
	for k, v := range editorHostMaps() {
		o.HostMaps[k] = v
	}
	return o
}

// noteCfg is the cached config (reloaded when settings change).
func (m Model) noteCfg() *config.Config {
	if m.cfg != nil {
		return m.cfg
	}
	return config.Load()
}

// --- buffers ---------------------------------------------------------

func isCanvasPath(p string) bool { return strings.HasSuffix(strings.ToLower(p), ".canvas") }

func (m *Model) bufferFor(note *domain.Note) (*noteBuffer, error) {
	if m.ws == nil {
		m.ws = &workspace{bufs: map[string]*noteBuffer{}}
	}
	if b, ok := m.ws.bufs[note.Path]; ok {
		return b, nil
	}
	read := time.Now()
	head, body, err := filesystem.ReadRaw(note.Path)
	if err != nil {
		return nil, err
	}
	if isCanvasPath(note.Path) {
		data, _ := os.ReadFile(note.Path)
		body = string(data)
	}
	eng := vim.New(body, m.engineOptions())
	eng.Clip = systemClipboard
	b := &noteBuffer{path: note.Path, note: note, eng: eng, savedGen: eng.Gen(), savedBody: body, head: head, read: read,
		isBoard: !isCanvasPath(note.Path) && (kanban.IsBoard(head) || kanban.HasSettingsBlock(body)), isCanvas: isCanvasPath(note.Path), meta: bufferMeta(head, body)}
	m.ws.bufs[note.Path] = b
	return b, nil
}

func (m Model) defaultView(b *noteBuffer) paneView {
	switch {
	case b.isCanvas:
		return viewCanvas
	case b.isBoard:
		return viewBoard
	case m.noteCfg().OpenIn == "source":
		return viewSource
	}
	return viewReader
}

// openNoteIn opens note in the focused pane ("replace"), a new vertical
// split ("vsplit") or a horizontal split ("hsplit").
func (m *Model) openNoteIn(note *domain.Note, how string) tea.Cmd {
	if note == nil {
		return nil
	}
	b, err := m.bufferFor(note)
	if err != nil {
		return m.showToast(i18n.T(i18n.CoreOpenErr, err.Error()), ToastError, 4*time.Second)
	}
	p := &notePane{buf: b, view: m.defaultView(b), link: -1}
	var cmd tea.Cmd
	switch {
	case m.ws.root == nil:
		m.ws.root = &layoutNode{pane: p}
		m.ws.focus = p
	case how == "vsplit" || how == "hsplit":
		m.syncFocusOut()
		dir := byte('v')
		if how == "hsplit" {
			dir = 'h'
		}
		m.splitLeaf(m.ws.focus, p, dir)
	default:
		old := m.ws.focus
		cmd = m.releaseBuffer(old, b)
		// old's note may have been moved to this very file, and saved there
		if m.ws.bufs[note.Path] != b {
			if n, err := filesystem.ReadNote(note.Path); err == nil {
				if now, err := m.bufferFor(n); err == nil {
					p.buf, note = now, now.note
				}
			}
		}
		n := m.ws.nodeOf(old)
		n.pane = p
		m.ws.focus = p
	}
	m.focusIn(p)
	m.viewMode = ViewFullNote
	m.fullNote = note
	m.attachProject(p)
	m.noteOpened(p)
	m.saveLayout()
	if isLostNote(m.rootDir, note.Path) {
		// the file is the user's; it no longer syncs (SPEC-ENTERPRISE §8.8)
		m.statusMsg = i18n.T(i18n.EntNoteUnsynced)
	}
	return cmd
}

// splitLeaf puts p next to target (after it) in direction dir.
func (m *Model) splitLeaf(target, p *notePane, dir byte) {
	n := m.ws.nodeOf(target)
	if n == nil {
		return
	}
	m.unzoom() // a split shows the layout again
	leaf := &layoutNode{pane: p}
	if par := n.parent; par != nil && par.dir == dir {
		for i, k := range par.kids {
			if k == n {
				leaf.parent = par
				par.kids = append(par.kids[:i+1], append([]*layoutNode{leaf}, par.kids[i+1:]...)...)
				break
			}
		}
	} else {
		old := &layoutNode{pane: n.pane, parent: n}
		leaf.parent = n
		n.dir, n.pane, n.kids = dir, nil, []*layoutNode{old, leaf}
	}
	m.ws.prev = target
	m.ws.focus = p
}

// releaseBuffer saves and forgets old's buffer when no other pane (and
// not the replacement) uses it.
func (m *Model) releaseBuffer(old *notePane, keep *noteBuffer) tea.Cmd {
	if old == nil || old.buf == keep {
		return nil
	}
	for _, p := range m.ws.leaves() {
		if p != old && p.buf == old.buf {
			return nil
		}
	}
	return m.dropBuffer(old.buf, func(p *notePane) bool { return p == old })
}

// dropBuffer saves and forgets b, whose panes are closing. One that could not be
// saved stays open without a pane: the note opens with its edits again, and
// quitting asks. One that the save gave another pane (saveMoved) stays too.
func (m *Model) dropBuffer(b *noteBuffer, closing func(*notePane) bool) tea.Cmd {
	var cmd tea.Cmd
	if b.dirty() {
		cmd = m.saveBuffer(b)
	}
	if !b.dirty() && !slices.ContainsFunc(m.ws.leaves(), func(p *notePane) bool { return p.buf == b && !closing(p) }) {
		delete(m.ws.bufs, b.path)
	}
	return cmd
}

// focusIn loads p's cursor into its engine; syncFocusOut stores the
// focused pane's cursor (panes on one note keep separate cursors).
func (m *Model) focusIn(p *notePane) {
	if p == nil {
		return
	}
	e := p.buf.eng
	if e.Mode() != vim.ModeNormal {
		e.Feed("esc")
		e.Feed("esc")
	}
	e.SetCursor(p.cur)
	e.Top = p.top
	m.fullNote = p.buf.note
}

func (m *Model) syncFocusOut() {
	if m.ws == nil || m.ws.focus == nil {
		return
	}
	p := m.ws.focus
	e := p.buf.eng
	if e.Mode() == vim.ModeInsert || e.Mode() == vim.ModeReplace || e.Mode().IsVisual() || e.Mode() == vim.ModeCmdline {
		e.Feed("esc")
		e.Feed("esc")
	}
	p.cur, p.top = e.Cursor(), e.Top
}

func (m *Model) setFocus(p *notePane) {
	if m.ws == nil || p == nil || p == m.ws.focus {
		return
	}
	m.unzoom() // moving to another pane shows the layout again
	m.syncFocusOut()
	m.ws.prev = m.ws.focus
	m.ws.focus = p
	m.focusIn(p)
}

// closePane closes the focused pane; the last pane leaves the empty
// home with the floating explorer open at that note.
func (m *Model) closePane() tea.Cmd {
	if m.ws == nil || m.ws.focus == nil {
		return nil
	}
	p := m.ws.focus
	m.unzoom()
	cmd := m.releaseBuffer(p, nil)
	n := m.ws.nodeOf(p)
	par := n.parent
	if par == nil {
		m.ws.root, m.ws.focus = nil, nil
		m.viewMode = ViewHome
		m.clearFilter()
		m.pane = PaneList
		m.openOverlay()
		var nav tea.Cmd
		if p.buf != nil {
			nav = m.navigateTo(filepath.Dir(p.buf.path), 0)
			m.pendingSelect = p.buf.path
		}
		m.saveLayout()
		return tea.Batch(cmd, nav, m.loadItems)
	}
	for i, k := range par.kids {
		if k == n {
			par.kids = append(par.kids[:i], par.kids[i+1:]...)
			break
		}
	}
	if len(par.kids) == 1 {
		only := par.kids[0]
		par.dir, par.pane, par.kids = only.dir, only.pane, only.kids
		for _, k := range par.kids {
			k.parent = par
		}
	}
	next := m.ws.prev
	if next == nil || m.ws.nodeOf(next) == nil {
		next = m.ws.leaves()[0]
	}
	m.ws.focus = nil
	m.ws.prev = nil
	m.ws.focus = next
	m.focusIn(next)
	m.saveLayout()
	return cmd
}

// onlyPane keeps the focused pane (Ctrl-w o).
func (m *Model) onlyPane() tea.Cmd {
	if m.ws == nil || m.ws.focus == nil {
		return nil
	}
	var cmds []tea.Cmd
	keep := m.ws.focus
	for _, p := range m.ws.leaves() {
		if p != keep && p.buf != keep.buf {
			if _, open := m.ws.bufs[p.buf.path]; open {
				cmds = append(cmds, m.dropBuffer(p.buf, func(p *notePane) bool { return p != keep }))
			}
		}
	}
	m.ws.root = &layoutNode{pane: keep}
	m.ws.prev, m.ws.zoom = nil, nil
	m.saveLayout()
	return tea.Batch(cmds...)
}

// --- saving ----------------------------------------------------------

// autosaveMsg fires after the autosave debounce.
type autosaveMsg struct {
	path string
	seq  int
}

// changed records an edit and returns the autosave tick.
func (m *Model) changed(b *noteBuffer) tea.Cmd {
	b.editSeq++
	return tea.Batch(m.askHeadProps(b), m.autosaveTick(b))
}

func (m *Model) autosaveTick(b *noteBuffer) tea.Cmd {
	cfg := m.noteCfg()
	if !cfg.Autosave {
		return nil
	}
	path, seq := b.path, b.editSeq
	d := time.Duration(cfg.AutosaveMs) * time.Millisecond
	return tea.Tick(d, func(time.Time) tea.Msg { return autosaveMsg{path: path, seq: seq} })
}

// saveNow is the clock for saves (tests pin it).
var saveNow = time.Now

// saveBuffer writes the buffer through the same path as an external
// edit: the file is written (frontmatter kept byte for byte), then the
// feed manager pushes it 3-way with the epoch check (CRDT §7.1).
// When the file changed on disk since it was loaded (a pull from the
// server), the edits are merged when they do not overlap; otherwise
// this version is kept as a conflict copy and the disk version loaded.
func (m *Model) saveBuffer(b *noteBuffer) tea.Cmd {
	if b == nil {
		return nil
	}
	body := b.eng.Text()
	if b.isCanvas {
		return m.saveCanvas(b, body)
	}
	read := time.Now()
	head, disk, err := filesystem.ReadRaw(b.path)
	if err != nil && !os.IsNotExist(err) {
		b.saveErr = err.Error()
		return m.showToast(i18n.T(i18n.CoreSaveErr, err.Error()), ToastError, 4*time.Second)
	}
	gone := err != nil
	if !gone && m.otherNote(b, head) {
		return m.takeOther(b, head, disk, read)
	}
	var notice tea.Cmd
	if gone {
		switch at := m.movedTo(b); {
		case at.back:
			return m.saveBuffer(b)
		case at.to != "":
			return m.saveMoved(b, at.to)
		case at.several:
			notice = m.showToast(i18n.T(i18n.CoreNoteSeveral, m.relOf(b.path)), ToastInfo, 6*time.Second)
		}
		head = b.head
	} else {
		b.read = read
	}
	b.head = head
	if err == nil && disk != b.savedBody {
		var merged bool
		if body, merged, notice = m.mergeDisk(b, body, disk); !merged {
			return notice
		}
	}
	if head == "" {
		if h, rest, ok := m.typedHead(b, body); ok {
			return tea.Batch(notice, m.takeHeader(b, h, rest))
		}
		if m.staysText(b, body) {
			notice = tea.Batch(notice, m.showToast(i18n.T(i18n.CoreHeaderText), ToastInfo, 5*time.Second))
		}
	}
	saved := filesystem.AsRead(body)
	if err == nil && disk == saved {
		b.saveErr = ""
		b.savedGen = b.eng.Gen()
		if b.note != nil {
			b.note.Content = body
		}
		return notice
	}
	if gone && head != "" {
		err = filesystem.RestoreNote(b.path, head, body, saveNow())
	} else {
		err = filesystem.WriteBody(b.path, body, true, saveNow())
	}
	if err != nil {
		b.saveErr = err.Error()
		return m.showToast(i18n.T(i18n.CoreSaveErr, err.Error()), ToastError, 4*time.Second)
	}
	b.saveErr = ""
	if gone {
		b.read = time.Now() // a new file, at a path that was free
	}
	m.tellMarks(b, b.savedBody, saved, gone)
	b.savedBody, b.savedGen = saved, b.eng.Gen()
	if b.note != nil {
		b.note.Content = body
	}
	m.localEdit()
	return notice
}

// otherNote: the file at b's path, whose header is head, is not the note b was
// read from, which had another id. The sync can give the path of a note this
// account no longer sees to a new one, and merging would send the text of the
// first to everybody who sees the second. The same note with a new id is not
// another. Where one of the two says no id, the sync says when it freed the path.
func (m *Model) otherNote(b *noteBuffer, head string) bool {
	if b.isCanvas {
		return false
	}
	was, _ := filesystem.ParseNote(b.path, []byte(b.head))
	now, _ := filesystem.ParseNote(b.path, []byte(head))
	if was == nil || now == nil || !filesystem.HasHeaderID(was) || !filesystem.HasHeaderID(now) {
		return m.edits.freed(m.relOf(b.path), b.read)
	}
	if now.ID == was.ID {
		return false
	}
	_, id := m.edits.notePath(was, m.relOf(b.path), b.read)
	return id != now.ID
}

// takeOther makes b the note that is at its path now (otherNote). What was not
// saved stays in a conflict copy, with the header it had, and no step back brings
// anything of the other note.
func (m *Model) takeOther(b *noteBuffer, head, disk string, read time.Time) tea.Cmd {
	cp := ""
	if b.dirty() {
		var err error
		if cp, err = writeCopyOf(b); err != nil {
			b.saveErr = err.Error()
			return m.showToast(i18n.T(i18n.CoreConflictErr, err.Error()), ToastError, 5*time.Second)
		}
		b.copied = cp
	}
	m.becomeOther(b, head, disk, read)
	if cp == "" {
		return m.showToast(i18n.T(i18n.CoreOtherNote), ToastInfo, 5*time.Second)
	}
	return m.showToast(i18n.T(i18n.CoreOtherNoteCopy, filepath.Base(cp)), ToastError, 6*time.Second)
}

// becomeOther gives b, which has nothing unsaved, the note at its path.
func (m *Model) becomeOther(b *noteBuffer, head, disk string, read time.Time) {
	lost := b.lostPlace(disk)
	m.replaceText(b, disk)
	if lost { // what is typed next goes to no line of the other note
		b.eng.OpenBlank()
	}
	b.saveErr, b.head, b.read = "", head, read
	b.savedBody, b.savedGen = disk, b.eng.Gen()
	b.meta, b.isBoard = bufferMeta(head, disk), kanban.IsBoard(head) || kanban.HasSettingsBlock(disk)
	if n, err := filesystem.ReadNote(b.path); err == nil {
		b.note = n
		if m.ws.focus != nil && m.ws.focus.buf == b {
			m.fullNote = n
		}
	}
}

// writeCopyOf is writeConflictCopy with the header b was read with.
func writeCopyOf(b *noteBuffer) (string, error) {
	n, err := filesystem.ParseNote(b.path, []byte(b.head))
	if n == nil {
		return "", err
	}
	n.Content = b.eng.Text() + "\n"
	return filesystem.KeepConflict(n, "", saveNow())
}

// moved says where the note of a buffer is when the file it was read from is gone.
type moved struct {
	to      string // its file now, by the id in the header
	several bool   // more than one file says that id, and none is known to be it
	back    bool   // the file is at its old path again
}

// afterWalk runs when movedTo has read the book (tests).
var afterWalk = func() {}

// movedTo looks for the note of b: somebody moved or renamed it. The file the
// last sync knows is the note's, also with a new id (a move to a restricted
// folder gives one); without one, a file that says the id counts only when it is
// alone (a copy in a backup folder says it too). A note without an id in its
// header is found only when the sync moved it; so is a canvas, by the id that b
// remembers.
func (m *Model) movedTo(b *noteBuffer) (at moved) {
	if m.rootDir == "" {
		return at
	}
	if b.isCanvas {
		if rel := m.edits.canvasPath(b, m.relOf(b.path)); isCanvasPath(rel) && !attachments.IsConflictCopy(rel) {
			p := filepath.Join(m.rootDir, filepath.FromSlash(rel))
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && pathIsInsideVault(m.rootDir, p) {
				at.to = p
			}
		}
		if _, err := os.Stat(b.path); err == nil {
			return moved{back: true}
		}
		return at
	}
	n, _ := filesystem.ParseNote(b.path, []byte(b.head))
	if n == nil {
		return at
	}
	plain := !filesystem.HasHeaderID(n)
	// plain: the file at the path the sync knows may have no id either
	says := func(p, id string) bool {
		if p == b.path || !strings.HasSuffix(strings.ToLower(p), ".md") || attachments.IsConflictCopy(filepath.ToSlash(p)) {
			return false
		}
		data, err := os.ReadFile(p)
		if err != nil || !plain && !bytes.Contains(data, []byte(id)) {
			return false
		}
		o, _ := filesystem.ParseNote(p, data)
		if o == nil || !pathIsInsideVault(m.rootDir, p) {
			return false
		}
		if !filesystem.HasHeaderID(o) {
			return plain
		}
		return o.ID == id
	}
	if rel, now := m.edits.notePath(n, m.relOf(b.path), b.read); rel != "" {
		if p := filepath.Join(m.rootDir, filepath.FromSlash(rel)); says(p, now) || !plain && says(p, n.ID) {
			at.to = p
		}
	}
	if at.to == "" && !plain {
		_ = filesystem.WalkDir(m.rootDir, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return nil
			case d.IsDir():
				if p != m.rootDir && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			case !says(p, n.ID) || at.to != "" && sameFile(at.to, p):
				return nil
			case at.to != "":
				at = moved{several: true}
				return filepath.SkipAll
			}
			at.to = p
			return nil
		})
	}
	afterWalk()
	if _, err := os.Stat(b.path); err == nil {
		return moved{back: true}
	}
	return at
}

// sameFile: two names of one file (a link and what it leads to).
func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// saveMoved saves b to the file its note has now, as saveBuffer does. From then
// on b is that file's: a file written at the old path would be a second note
// with the same id, and what is in it would never be sent. When the file is
// open too, its text is saved first and b gets its panes: what is typed goes to
// b's engine, whose mode and cursor stay.
func (m *Model) saveMoved(b *noteBuffer, to string) tea.Cmd {
	var cmds []tea.Cmd
	settle := func() {}
	if other := m.ws.bufs[to]; other != nil && other != b {
		if f := m.ws.focus; f != nil && f.buf == other && (other.eng.Mode() != vim.ModeNormal || other.eng.Pending() != "") {
			// somebody is typing there, and b has another mode: later
			again := autosaveMsg{path: b.path, seq: b.editSeq}
			return tea.Tick(heldFor, func(time.Time) tea.Msg { return again })
		}
		b.copied = ""
		if other.dirty() {
			other.copied = ""
			cmds = append(cmds, m.saveBuffer(other))
			b.copied = other.copied // a text that is only in a copy
		}
		if other.dirty() || m.ws.bufs[to] != other {
			return tea.Batch(cmds...) // two buffers cannot share the file: the next save tries again
		}
		settle = m.takePanes(b, other)
	}
	delete(m.ws.bufs, b.path)
	b.path, m.ws.bufs[to] = to, b
	if b.owner != nil {
		k := *b.owner
		k.Note = m.relOf(to)
		b.owner = &k
	}
	cmds = append(cmds, m.saveBuffer(b))
	settle()
	if b.path != to {
		return tea.Batch(cmds...) // moved again meanwhile
	}
	if n, err := filesystem.ReadNote(to); err == nil {
		b.note = n
	}
	if m.ws.focus != nil && m.ws.focus.buf == b {
		m.fullNote = b.note
	}
	m.statusMsg = i18n.T(i18n.CoreNoteMovedTo, m.relOf(to))
	return tea.Batch(cmds...)
}

// takePanes shows b in the panes of other. Call what it returns when b has the
// text of both: it puts each cursor on the same words. In the pane with the
// focus the next key is a new one: a command left half typed in b ends.
func (m *Model) takePanes(b, other *noteBuffer) (settle func()) {
	type place struct {
		cur vim.Pos
		top int
	}
	was, places := other.eng.Text(), map[*notePane]place{}
	for _, p := range m.ws.leaves() {
		if p.buf != other {
			continue
		}
		places[p] = place{p.cur, p.top}
		if p.buf = b; p == m.ws.focus {
			places[p] = place{other.eng.Cursor(), other.eng.Top}
			if b.eng.Pending() != "" {
				b.eng.Feed("esc")
			}
		}
	}
	return func() {
		at := vim.Follow(was, b.eng.Text())
		for p, old := range places {
			cur, _ := at(old.cur)
			top := max(0, old.top+cur.Line-old.cur.Line)
			if p == m.ws.focus {
				b.eng.SetCursor(cur)
				b.eng.Top = top
				continue
			}
			p.cur, p.top = cur, top
		}
	}
}

// tellMarks: what was just written may be a note this account no longer sees,
// which an open buffer brings back. gone: there was no file.
func (m *Model) tellMarks(b *noteBuffer, was, now string, gone bool) {
	n, _ := filesystem.ParseNote(b.path, []byte(b.head))
	id := ""
	if n != nil && filesystem.HasHeaderID(n) {
		if id = n.ID; !gone {
			return // its mark is found by the id
		}
	}
	m.tellWrote(feed.Wrote{Path: m.relOf(b.path), ID: id, Was: was, Now: now})
}

func (m *Model) tellWrote(w feed.Wrote) {
	if m.edits.wrote(w) && m.bookMgr != nil {
		m.refreshLostNotes()
	}
}

// stored: the note has what saveDone was called with.
func (b *noteBuffer) stored() bool { return b.copied == "" && !b.dirty() }

// saveDone saves what an action of the person did to b and then says done on the
// status line, unless the note does not have it: it is only in a conflict copy,
// or could not be saved. The notice says which.
func (m *Model) saveDone(b *noteBuffer, done string) (cmd tea.Cmd, ok bool) {
	b.copied, m.statusMsg = "", ""
	cmd = m.saveBuffer(b)
	if ok = b.stored(); ok && done != "" {
		if m.statusMsg != "" { // steps of undo went
			done += " · " + m.statusMsg
		}
		m.statusMsg = done
	}
	return cmd, ok
}

// mergeDisk brings disk, a version of the file that is not the one b was
// loaded from, together with body, b's text. merged false: they overlap (or
// the result would not be a sound canvas), so body was kept as a conflict copy and
// b holds the disk version, or that failed and nothing changed. Unless
// it failed, disk is what b's next save compares with, and no step back takes
// disk's changes out: after a merge undo goes on without them, else it starts
// again.
func (m *Model) mergeDisk(b *noteBuffer, body, disk string) (text string, merged bool, notice tea.Cmd) {
	if disk == body || !b.isCanvas && disk == filesystem.AsRead(body) {
		// the other side made the same change: it is theirs too
		m.tellUndo(b, m.replaceText(b, body))
		b.savedBody = disk
		return body, true, nil
	}
	text, merged = merge3(b.savedBody, body, disk)
	if merged && b.isCanvas {
		merged = goodCanvasMerge(text, body, disk)
	}
	if merged {
		m.tellUndo(b, m.rebaseText(b, text))
		b.savedBody = disk
		return text, true, m.showToast(i18n.T(i18n.CoreServerMerged), ToastInfo, 3*time.Second)
	}
	cp, err := writeConflictCopy(b.path, body)
	if err != nil {
		b.saveErr = err.Error()
		return body, false, m.showToast(i18n.T(i18n.CoreConflictErr, err.Error()), ToastError, 5*time.Second)
	}
	lost := b.lostPlace(disk)
	m.replaceText(b, disk)
	if lost { // what is typed next goes to no line of theirs
		b.eng.OpenBlank()
	}
	b.saveErr, b.copied = "", cp
	b.savedBody, b.savedGen = disk, b.eng.Gen()
	return disk, false, m.showToast(i18n.T(i18n.CoreConflictCopy, filepath.Base(cp)), ToastError, 6*time.Second)
}

func (m *Model) saveCanvas(b *noteBuffer, text string) tea.Cmd {
	if text == b.savedBody {
		b.savedGen = b.eng.Gen()
		return nil
	}
	read := time.Now()
	disk, err := readBody(b.path)
	if err == nil {
		b.read = read
	}
	if err != nil && !os.IsNotExist(err) {
		b.saveErr = err.Error()
		return m.showToast(i18n.T(i18n.CoreSaveErr, err.Error()), ToastError, 4*time.Second)
	}
	if err != nil && b.owner != nil && b.owner.Server != "" {
		switch at := m.movedTo(b); {
		case at.back:
			return m.saveCanvas(b, text)
		case at.to != "":
			return m.saveMoved(b, at.to)
		}
		return m.canvasLost(b, text)
	}
	var notice tea.Cmd
	if err == nil && disk != b.savedBody {
		var merged bool
		if text, merged, notice = m.mergeDisk(b, text, disk); !merged {
			return notice
		}
	}
	var warn tea.Cmd
	if _, err := canvas.Parse([]byte(text)); err != nil {
		// the server tolerates invalid JSON mid-edit; say so and save
		warn = m.showToast(i18n.T(i18n.CoreCanvasBadJSON), ToastInfo, 3*time.Second)
	}
	gone := err != nil
	if err := atomicWrite(b.path, []byte(text)); err != nil {
		b.saveErr = err.Error()
		return m.showToast(i18n.T(i18n.CoreSaveErr, err.Error()), ToastError, 4*time.Second)
	}
	if gone {
		b.read = time.Now() // a new file, at a path that was free
	}
	b.saveErr = ""
	b.savedBody, b.savedGen = text, b.eng.Gen()
	m.edits.rememberCanvas(b, m.relOf(b.path)) // a new one has its id after a sync
	m.localEdit()
	return tea.Batch(notice, warn)
}

// canvasLost keeps the text of a canvas of a server whose file is gone, nobody
// knows where to, in a copy that is never sent; b goes on there. Written at its
// old path it would be a second canvas for everybody.
func (m *Model) canvasLost(b *noteBuffer, text string) tea.Cmd {
	was := b.path
	n := &domain.Note{Path: was, Title: strings.TrimSuffix(filepath.Base(was), filepath.Ext(was)), Content: text}
	cp, err := filesystem.KeepConflict(n, "", saveNow())
	if err != nil {
		b.saveErr = err.Error()
		return m.showToast(i18n.T(i18n.CoreConflictErr, err.Error()), ToastError, 5*time.Second)
	}
	delete(m.ws.bufs, was)
	b.path, m.ws.bufs[cp] = cp, b
	k := *b.owner
	k.Note = m.relOf(cp)
	b.owner, b.canvasID, b.read = &k, "", time.Now()
	b.saveErr, b.copied = "", cp
	b.savedBody, b.savedGen = text, b.eng.Gen()
	if disk, err := readBody(cp); err == nil {
		b.savedBody = disk
	}
	if n, err := filesystem.ReadNote(cp); err == nil {
		b.note = n
	}
	if m.ws.focus != nil && m.ws.focus.buf == b {
		m.fullNote = b.note
	}
	return m.showToast(i18n.T(i18n.CoreCanvasGone, m.relOf(was), filepath.Base(cp)), ToastError, 6*time.Second)
}

// atomicWrite writes a file whole or not at all, with the mode it has.
func atomicWrite(path string, data []byte) error {
	return filesystem.AtomicWrite(path, data, 0o600)
}

// writeConflictCopy keeps body, the version that lost, next to the note:
// with its header, under the name sync never sends.
func writeConflictCopy(path, body string) (string, error) {
	n, err := filesystem.ReadNote(path)
	if n == nil {
		return "", err
	}
	if n.Content = body; !isCanvasPath(path) {
		n.Content = filesystem.FromEditor(path, n.Head, body)
	}
	return filesystem.KeepConflict(n, "", saveNow())
}

// goodCanvasMerge says whether text, merged from mine and theirs, is a canvas
// somebody could have made: valid JSON as it is (canvas.Parse mends a missing
// comma), and no id twice nor edge without its node that neither side had.
func goodCanvasMerge(text, mine, theirs string) bool {
	if !json.Valid([]byte(text)) {
		return false
	}
	c, err := canvas.Parse([]byte(text))
	if err != nil {
		return false
	}
	known := map[string]bool{}
	for _, side := range []string{mine, theirs} {
		if c, err := canvas.Parse([]byte(side)); err == nil {
			for _, f := range canvasFaults(c) {
				known[f] = true
			}
		}
	}
	return !slices.ContainsFunc(canvasFaults(c), func(f string) bool { return !known[f] })
}

func canvasFaults(c *canvas.Canvas) (out []string) {
	nodes, edges := map[string]bool{}, map[string]bool{}
	for _, n := range c.Nodes {
		if nodes[n.ID] {
			out = append(out, "node "+n.ID)
		}
		nodes[n.ID] = true
	}
	for _, e := range c.Edges {
		if edges[e.ID] {
			out = append(out, "edge "+e.ID)
		}
		edges[e.ID] = true
		for _, id := range []string{e.FromNode, e.ToNode} {
			if !nodes[id] {
				out = append(out, "edge "+e.ID+" to "+id)
			}
		}
	}
	return out
}

// merge3 is feed.Merge3: what a push that has to put two texts together uses.
func merge3(base, ours, theirs string) (string, bool) { return feed.Merge3(base, ours, theirs) }

// --- layout persistence (per book, per device) ------------------------

type savedPane struct {
	Dir  string      `json:"dir,omitempty"`
	Kids []savedPane `json:"kids,omitempty"`
	Path string      `json:"path,omitempty"`
	View int         `json:"view,omitempty"`
	Line int         `json:"line,omitempty"`
}

type savedLayout struct {
	Root  savedPane `json:"root"`
	Focus string    `json:"focus"`
}

func layoutFile(root string) string {
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	h := sha256.Sum256([]byte(filepath.Clean(root)))
	return filepath.Join(d, "lumi", "layout", hex.EncodeToString(h[:8])+".json")
}

func (m *Model) saveLayout() {
	if m.ws == nil {
		return
	}
	f := layoutFile(m.rootDir)
	if f == "" {
		return
	}
	if m.ws.root == nil || len(m.ws.leaves()) < 2 {
		os.Remove(f)
		return
	}
	var conv func(n *layoutNode) savedPane
	conv = func(n *layoutNode) savedPane {
		if n.dir == 0 {
			rel, _ := filepath.Rel(m.rootDir, n.pane.buf.path)
			return savedPane{Path: filepath.ToSlash(rel), View: int(n.pane.view), Line: n.pane.cur.Line}
		}
		sp := savedPane{Dir: string(n.dir)}
		for _, k := range n.kids {
			sp.Kids = append(sp.Kids, conv(k))
		}
		return sp
	}
	sl := savedLayout{Root: conv(m.ws.root)}
	if m.ws.focus != nil {
		sl.Focus, _ = filepath.Rel(m.rootDir, m.ws.focus.buf.path)
	}
	data, _ := json.Marshal(sl)
	os.MkdirAll(filepath.Dir(f), 0o700)
	_ = os.WriteFile(f, data, 0o600)
}

// restoreLayout rebuilds the saved layout when it holds focusPath (or
// any note when focusPath is ""). ok=false: nothing restored.
func (m *Model) restoreLayout(focusPath string) bool {
	data, err := os.ReadFile(layoutFile(m.rootDir))
	if err != nil {
		return false
	}
	var sl savedLayout
	if json.Unmarshal(data, &sl) != nil {
		return false
	}
	if focusPath != "" {
		rel, _ := filepath.Rel(m.rootDir, focusPath)
		if !layoutHas(sl.Root, filepath.ToSlash(rel)) {
			return false
		}
		sl.Focus = rel
	}
	old := m.ws
	m.ws = &workspace{bufs: map[string]*noteBuffer{}}
	if old != nil {
		for p, b := range old.bufs { // edits that are only here go along
			if b.dirty() {
				m.ws.bufs[p] = b
			}
		}
	}
	var build func(sp savedPane, parent *layoutNode) *layoutNode
	build = func(sp savedPane, parent *layoutNode) *layoutNode {
		if sp.Dir == "" {
			abs := filepath.Join(m.rootDir, filepath.FromSlash(sp.Path))
			if !pathIsInsideVault(m.rootDir, abs) {
				return nil
			}
			note, err := filesystem.ReadNote(abs)
			if err != nil {
				return nil
			}
			b, err := m.bufferFor(note)
			if err != nil {
				return nil
			}
			v := paneView(sp.View)
			if v < viewReader || v > viewCanvas {
				v = m.defaultView(b)
			}
			p := &notePane{buf: b, view: v, link: -1, cur: vim.Pos{Line: sp.Line}}
			m.noteOpened(p)
			if filepath.ToSlash(sp.Path) == filepath.ToSlash(sl.Focus) && m.ws.focus == nil {
				m.ws.focus = p
			}
			return &layoutNode{pane: p, parent: parent}
		}
		n := &layoutNode{dir: sp.Dir[0], parent: parent}
		for _, k := range sp.Kids {
			if c := build(k, n); c != nil {
				n.kids = append(n.kids, c)
			}
		}
		switch len(n.kids) {
		case 0:
			return nil
		case 1:
			c := n.kids[0]
			c.parent = parent
			return c
		}
		return n
	}
	m.ws.root = build(sl.Root, nil)
	if m.ws.root == nil {
		m.ws = old
		return false
	}
	for _, p := range m.ws.leaves() {
		m.attachProject(p)
	}
	if m.ws.focus == nil {
		m.ws.focus = m.ws.leaves()[0]
	}
	m.focusIn(m.ws.focus)
	m.viewMode = ViewFullNote
	return true
}

func layoutHas(sp savedPane, rel string) bool {
	if sp.Dir == "" {
		return sp.Path == rel
	}
	for _, k := range sp.Kids {
		if layoutHas(k, rel) {
			return true
		}
	}
	return false
}

func vimPos(line, col int) vim.Pos { return vim.Pos{Line: line, Col: col} }
