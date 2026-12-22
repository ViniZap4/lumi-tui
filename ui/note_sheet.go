package ui

// The quiet note in a whole note (docs/SPEC-QUADRO-VIVO.md §10.5, §11.1):
// the reader pins the properties line above the prose and the
// conversation line below it, and any markdown pane holds the
// conversations sheet over its lower half (Space v c, C in the reader).
// Comment writes go through the same comment.* ops as the panel
// (Services.ProjectOp: the executor on a bound book, the planners on a
// local one); the buffer reloads from disk after each.

import (
	"errors"
	"time"

	"github.com/ViniZap4/lumi-spec/go/notaline"
	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
)

// markFmt is a read marker's time (floating, minute resolution).
const markFmt = "2006-01-02 15:04"

// noteKey is this device's key of a book note (drafts, read markers).
func (m Model) noteKey(rel string) notestate.Key {
	k := notestate.Key{Book: m.activeBookID, Note: rel}
	if k.Book == "" {
		k.Book = m.rootDir
	}
	if b := m.activeBook(); b != nil {
		k.Server, k.Account = b.ServerURL, b.Account
	}
	return k
}

// noteKey is the key of one of the screen's issue notes.
func (v *p2View) noteKey(rel string) notestate.Key {
	k := v.nk
	k.Note = rel
	return k
}

// convSummary is a note's conversation line. It only reads: the read
// marker is set by the open events (noteOpened, the panel's card), never
// by a frame, so nothing a wipe removed comes back on the next render.
func convSummary(k notestate.Key, n convNote) notaline.Conv {
	var seen *string
	if at, ok := notestate.Seen(k); ok {
		seen = &at
	}
	return notaline.Summarise(convInput(n, meFor(k), seen, notestate.LoadDraft(k).Body != ""))
}

// noteOpened is a note opening in a pane: its first open on this device
// sets the read marker (earlier comments are not news).
func (m Model) noteOpened(p *notePane) {
	if sheetPane(p) {
		notestate.Opened(m.noteKey(m.relOf(p.buf.path)), p2Now().Format(markFmt))
	}
}

// quietNote runs after every update: a wipe drops the sheets it covered,
// an issue panel that shows another card marks it opened, a book whose
// comments heading is not known yet asks for it, and a refresh held by insert
// mode gets its timer.
func (m Model) quietNote() tea.Cmd {
	m.dropWiped()
	held := m.watchHeld()
	if m.ws == nil || m.viewMode != ViewFullNote {
		return held
	}
	for _, p := range m.ws.leaves() {
		if p.p2 != nil {
			p.p2.panelCard()
		}
	}
	return tea.Batch(held, m.loadCommentsHeading())
}

// commentsHeadingMsg carries a book's comments.heading.
type commentsHeadingMsg struct{ book, heading string }

// loadCommentsHeading reads the open book's comments.heading once.
func (m Model) loadCommentsHeading() tea.Cmd {
	book := m.noteKey("").Book
	if _, ok := m.headings[book]; ok || Services.CommentsHeading == nil || m.headings == nil {
		return nil
	}
	m.headings[book] = "" // asked: the default until it answers
	fn, bookID, root := Services.CommentsHeading, m.activeBookID, m.rootDir
	return func() tea.Msg { return commentsHeadingMsg{book: book, heading: fn(bookID, root)} }
}

// commentsHeading is the open book's comments.heading ("" = default).
func (m Model) commentsHeading() string { return m.headings[m.noteKey("").Book] }

// paneLines caches what a pane's quiet lines read from its buffer.
type paneLines struct {
	gen  int
	ok   bool
	line notaline.Line
	conv convNote
}

// lines is the pane note's properties line and comments, read once per
// buffer version.
func (p *notePane) lines() paneLines {
	if p.nl.ok && p.nl.gen == p.buf.eng.Gen() {
		return p.nl
	}
	text := p.buf.eng.Text()
	in := notaline.Input{Today: opsToday(), Tasks: lineTasks(ops.TaskProgress(text, nil, opsToday())),
		Props: noteProps(p.buf.meta, nil, ops.PropCtx{Issue: p.buf.meta["lumi"] == "issue"})}
	p.nl = paneLines{gen: p.buf.eng.Gen(), ok: true, line: notaline.Compose(in), conv: readConv(text)}
	return p.nl
}

// sheetPane: the pane holds a markdown note the sheet can open on.
func sheetPane(p *notePane) bool {
	return p != nil && p.buf != nil && p.p2 == nil && p.cal == nil && p.proj == nil && !p.buf.isBoard && !p.buf.isCanvas
}

// activeSheet is the sheet that has the keyboard (nil: none).
func (m Model) activeSheet() *convSheet {
	if m.ws == nil || m.ws.focus == nil {
		return nil
	}
	p := m.ws.focus
	if v := p.p2; v != nil {
		if v.panel.focus && v.sheetOn() {
			return &v.panel.sheet
		}
		return nil
	}
	if sheetPane(p) && p.sheet.open {
		return &p.sheet
	}
	return nil
}

// commentSheet is Space v c (toggle) and C (compose) on the focused
// pane: the panel's sheet on the projects screen, the note's elsewhere.
func (m Model) commentSheet(compose bool) (Model, tea.Cmd) {
	if m.ws == nil || m.ws.focus == nil {
		return m, nil
	}
	p := m.ws.focus
	if v := p.p2; v != nil {
		if !compose && v.sheetOn() {
			v.panel.sheet.close()
			return m, nil
		}
		return m.p2SheetOpen(v, compose)
	}
	if !compose && p.sheet.open {
		p.sheet.close()
		return m, nil
	}
	return m.paneSheetOpen(p, compose)
}

// propsGrid is Space v p: the panel's grid (the TUI has it on the panel only).
func (m Model) propsGrid() (Model, tea.Cmd) {
	if m.ws != nil && m.ws.focus != nil && m.ws.focus.p2 != nil {
		return m.p2GridToggle(m.ws.focus.p2), nil
	}
	return m, nil
}

// paneSheetOpen opens the sheet on the pane's note; the book's members
// (the @ list) load behind it.
func (m Model) paneSheetOpen(p *notePane, compose bool) (Model, tea.Cmd) {
	if !sheetPane(p) {
		return m, nil
	}
	k := m.noteKey(m.relOf(p.buf.path))
	p.sheet.openSheet(k, compose, p2Now())
	if compose && notestate.Hidden(k) {
		m.statusMsg = i18n.T(i18n.EntNoteUnsynced)
	}
	info, bookID, root, path := PropsInfo, m.activeBookID, m.rootDir, p.buf.path
	var members tea.Cmd
	if info != nil && p.sheet.members == nil {
		members = func() tea.Msg {
			_, members := info(bookID, root)
			return sheetMembersMsg{path: path, members: members}
		}
	}
	run := Services.ProjectOp
	if run == nil {
		return m, members
	}
	return m, tea.Batch(members, verifyCmd(k, func(args map[string]any) (any, error) {
		args[NoteArg] = k.Note
		res, _, err := run(bookID, root, "comment.list", args)
		return res, err
	}))
}

// sheetVerifyMsg carries the comments of a note the book's ledger does
// not vouch for (comment.list `verified: false`, §10.2).
type sheetVerifyMsg struct {
	note       notestate.Key
	unverified map[string]bool
}

// verifyCmd asks comment.list on a bound book (local books have no
// ledger: nothing to mark).
func verifyCmd(k notestate.Key, list func(args map[string]any) (any, error)) tea.Cmd {
	if k.Server == "" {
		return nil
	}
	return func() tea.Msg {
		res, err := list(map[string]any{})
		if err != nil {
			return nil
		}
		out := map[string]bool{}
		unverifiedIDs(res, out)
		return sheetVerifyMsg{note: k, unverified: out}
	}
}

// unverifiedIDs collects the ids of every comment view in a comment.list
// result marked `verified: false` (absent = not checked, never marked).
func unverifiedIDs(v any, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		if id, ok := x["id"].(string); ok && x["verified"] == false {
			out[id] = true
		}
		for _, y := range x {
			unverifiedIDs(y, out)
		}
	case []any:
		for _, y := range x {
			unverifiedIDs(y, out)
		}
	case []map[string]any:
		for _, y := range x {
			unverifiedIDs(y, out)
		}
	}
}

// paneSheetKey runs a key of the pane's sheet; ok=false leaves it to the view.
func (m Model) paneSheetKey(p *notePane, msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	act := p.sheet.key(msg, p.lines().conv)
	switch {
	case act.pass:
		return m, nil, !sheetPass[msg.String()]
	case act.save:
		return m, saveLater(&p.sheet), true
	case act.warn != "":
		m.statusMsg = act.warn
	case act.undo:
		mm, cmd := m.paneUndo(p)
		return mm, cmd, true
	case act.op != "":
		act.args[NoteArg] = m.relOf(p.buf.path)
		run, bookID, root, path, sent := Services.ProjectOp, m.activeBookID, m.rootDir, p.buf.path, p.sheet.sendingDraft()
		return m, func() tea.Msg {
			if run == nil {
				return sheetDoneMsg{path: path, err: errors.New(i18n.T(i18n.P2Unavailable)), sent: sent}
			}
			_, cs, err := run(bookID, root, act.op, act.args)
			return sheetDoneMsg{path: path, changeset: cs, err: err, note: act.note, sent: sent}
		}, true
	}
	return m, nil, true
}

// paneUndo reverts the pane's last comment write.
func (m Model) paneUndo(p *notePane) (Model, tea.Cmd) {
	s := &p.sheet
	if len(s.undo) == 0 {
		m.statusMsg = i18n.T(i18n.ProjNothingUndo)
		return m, nil
	}
	cs := s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	undo, bookID, root, path := Services.Undo, m.activeBookID, m.rootDir, p.buf.path
	return m, func() tea.Msg {
		if undo == nil {
			return sheetDoneMsg{path: path, err: errors.New(i18n.T(i18n.P2Unavailable))}
		}
		_, err := undo(bookID, root, cs)
		return sheetDoneMsg{path: path, err: err, note: i18n.T(i18n.ProjUndone)}
	}
}

// sheetDoneMsg is a comment write's (or its undo's) answer.
type sheetDoneMsg struct {
	path, changeset, note string
	err                   error
	sent                  *sentDraft // a comment send: its draft goes only when it lands
}

// sentDraft is the draft a send carries.
type sentDraft struct {
	note notestate.Key
	body string
}

// sendingDraft is the send in flight (nil: the act is not a send).
func (s *convSheet) sendingDraft() *sentDraft {
	if s.sending == "" {
		return nil
	}
	return &sentDraft{note: s.note, body: s.sending}
}

// draftSent settles a send: landed, its draft goes (unless typing went
// on); failed, the composer comes back with it.
func (m Model) draftSent(sd *sentDraft, err error) {
	if sd == nil {
		return
	}
	s := m.sheetOf(sd.note)
	switch {
	case s != nil && err != nil:
		s.sending, s.composing = "", s.open
	case s != nil && !s.hidden:
		s.sent(sd.body)
	case err == nil:
		notestate.DropDraft(sd.note, sd.body)
	}
}

// sheets are the sheets on screen: each pane's, each issue panel's.
func (m Model) sheets() []*convSheet {
	if m.ws == nil {
		return nil
	}
	var out []*convSheet
	for _, p := range m.ws.leaves() {
		out = append(out, &p.sheet)
		if p.p2 != nil {
			out = append(out, &p.p2.panel.sheet)
		}
	}
	return out
}

// sheetOf is the sheet holding note k (nil: none).
func (m Model) sheetOf(k notestate.Key) *convSheet {
	for _, s := range m.sheets() {
		if s.note == k {
			return s
		}
	}
	return nil
}

// draftDebounce is how long a draft waits after a key before it is
// stored (Esc and closing store it at once).
const draftDebounce = 300 * time.Millisecond

// sheetFlushMsg stores a sheet's draft when no key came since.
type sheetFlushMsg struct {
	note  notestate.Key
	edits int
}

func saveLater(s *convSheet) tea.Cmd {
	msg := sheetFlushMsg{note: s.note, edits: s.edits}
	return tea.Tick(draftDebounce, func(time.Time) tea.Msg { return msg })
}

func (m Model) onSheetFlush(msg sheetFlushMsg) {
	if s := m.sheetOf(msg.note); s != nil && s.edits == msg.edits {
		s.flush()
	}
}

// dropWiped drops every sheet whose note a wipe covered since it opened
// (sign-out, a revoked book): closed, its draft and state gone unsaved. The
// others follow their book's access.
func (m Model) dropWiped() {
	for _, s := range m.sheets() {
		if s.note.Note != "" && notestate.WipedSince(s.note, s.gen) {
			*s = convSheet{}
		}
		s.follow()
	}
}

// sheetMembersMsg carries the book's members for the @ list.
type sheetMembersMsg struct {
	path    string
	members []string
}

func (m Model) onSheetDone(msg sheetDoneMsg) (tea.Model, tea.Cmd) {
	m.draftSent(msg.sent, msg.err)
	if msg.err != nil {
		return m, m.showToast(msg.err.Error(), ToastError, 4*time.Second)
	}
	m.reloadBuffer(msg.path)
	if p := m.paneOf(msg.path); p != nil && msg.changeset != "" {
		p.sheet.undo = append(p.sheet.undo, msg.changeset)
	}
	m.statusMsg = msg.note
	return m, nil
}

// paneOf is the focused pane when it shows path, else the first that does.
func (m Model) paneOf(path string) *notePane {
	if m.ws == nil {
		return nil
	}
	if p := m.ws.focus; p != nil && p.buf != nil && p.buf.path == path {
		return p
	}
	for _, p := range m.ws.leaves() {
		if p.buf != nil && p.buf.path == path {
			return p
		}
	}
	return nil
}

// sheetOver lays the open sheet over the lower part of a pane body that
// is not the reader (source, split): the reader places its own.
func (m Model) sheetOver(p *notePane, body []string, w, h int) []string {
	if p.view == viewReader || !sheetPane(p) || !p.sheet.open {
		return body
	}
	sh := sheetHeight(h)
	pad := lipgloss.NewStyle().PaddingLeft(1)
	out := fitBlock(body, w, h)[:h-sh]
	for _, l := range p.sheet.render(p.lines().conv, max(8, w-2), sh, p2Now(), m.ws.focus == p) {
		out = append(out, pad.Render(l))
	}
	return out
}

// readerChrome are the reader's quiet lines around the prose in a pane w
// wide and h tall: the properties line on top, the conversation line or
// the sheet at the bottom (at the reader's measure).
func (m Model) readerChrome(p *notePane, w, h int) (top, foot []string) {
	if !sheetPane(p) {
		return nil, nil
	}
	rw, pad := readerWidth(w), lipgloss.NewStyle().PaddingLeft(readerMargin(w))
	nl := p.lines()
	if s := propLine(nl.line, rw, func(it notaline.Item) (string, string) { return lineItem(it, opsToday(), plainStatus) }); s != "" {
		top = []string{pad.Render(s)}
	}
	switch {
	case p.sheet.open:
		foot = p.sheet.render(nl.conv, rw, sheetHeight(h-len(top)), p2Now(), m.ws.focus == p)
	default:
		if s := convLine(convSummary(m.noteKey(m.relOf(p.buf.path)), nl.conv), p2Now(), rw); s != "" {
			foot = []string{s}
		}
	}
	for i := range foot {
		foot[i] = pad.Render(foot[i])
	}
	return top, foot
}
