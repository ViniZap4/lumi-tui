package ui

// Project boards (docs/SPEC-PROJECTS.md, projects v2): on a project's
// backlog or sprint every card is an issue note. Adding a card runs
// issue.create (the note plus its link card where the user typed it),
// moving a card runs issue.move (the card plus the issue's status, one
// plan), Enter on an issue card opens the note, `o` opens it in a vsplit
// and `g p` opens the project note. The plans come from the shared go/ops
// planners over the project folder on disk (inline frontmatter); the
// files they touch are written, open buffers reloaded and the book's sync
// told, like any local edit.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/attachments"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kanban"
)

// projectOfBuffer is the project folder of a board buffer ("." at the book
// root) when the board is the project's backlog.md or one of its
// sprints/*.md; rel is the board's book path.
func (m Model) projectOfBuffer(b *noteBuffer) (proj, rel string, ok bool) {
	if b == nil || !b.isBoard || m.rootDir == "" {
		return "", "", false
	}
	r, err := filepath.Rel(m.rootDir, b.path)
	if err != nil || strings.HasPrefix(r, "..") {
		return "", "", false
	}
	rel = filepath.ToSlash(r)
	dir := path.Dir(rel)
	switch {
	case path.Base(rel) == "backlog.md":
		proj = dir
	case path.Base(dir) == "sprints":
		proj = path.Dir(dir)
	default:
		return "", "", false
	}
	if _, err := os.Stat(m.absOf(path.Join(proj, "project.md"))); err != nil {
		return "", "", false
	}
	return proj, rel, true
}

// projectNotes hands the planners the project folder (texts, inline
// frontmatter) and every note path of the book (issue numbering).
func (m Model) projectNotes(proj string) (ops.MultiIn, error) {
	in := ops.MultiIn{Notes: map[string]ops.NoteIn{}}
	prefix := ""
	if proj != "." {
		prefix = proj + "/"
	}
	err := filesystem.WalkDir(m.rootDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != m.rootDir && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".md") && !strings.HasSuffix(name, ".canvas") {
			return nil
		}
		r, rerr := filepath.Rel(m.rootDir, p)
		if rerr != nil {
			return nil
		}
		rel := filepath.ToSlash(r)
		if strings.HasSuffix(rel, ".md") && !attachments.IsConflictCopy(rel) && (prefix == "" || strings.HasPrefix(rel, prefix)) &&
			(d.Type()&fs.ModeSymlink == 0 || pathIsInsideVault(m.rootDir, p)) { // the text of a link out of the book is not the book's
			data, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			in.Notes[rel] = ops.NoteIn{Text: string(data)}
			return nil
		}
		in.Paths = append(in.Paths, rel)
		return nil
	})
	return in, err
}

// projectOpSeed varies the planners' ^id seed per call.
var projectOpSeed = func() string { return fmt.Sprintf("tui-%d", time.Now().UnixNano()) }

// opWrite puts a planned text in a note that exists (tests make it fail).
var opWrite = atomicWrite

// plannedWrite is one step of an op, ready to be written.
type plannedWrite struct {
	abs, note, next string
	create          bool
}

// runProjectOp plans op over the project folder and writes its steps in
// order (inserts before deletes); it returns the op's result. Every text is
// computed and every path checked before the first write.
func (m *Model) runProjectOp(proj, op string, args map[string]any) (map[string]any, error) {
	// the open buffers hold what the user sees: save them first. A note that
	// does not have it afterwards is not the one the op was asked for.
	unsaved := map[string]error{}
	for _, b := range m.ws.bufs {
		if !b.dirty() {
			continue
		}
		b.copied = ""
		m.saveBuffer(b)
		switch {
		case b.copied != "":
			unsaved[b.path] = errors.New(i18n.T(i18n.CoreConflictCopy, filepath.Base(b.copied)))
		case b.dirty():
			unsaved[b.path] = errors.New(i18n.T(i18n.CoreSaveErr, b.saveErr))
		}
	}
	in, err := m.projectNotes(proj)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(args)
	ctx := ops.Ctx{Frontmatter: ops.FrontmatterInline, Today: opsToday(), Seed: projectOpSeed(), LinkStyle: m.linkStyle()}
	// the book's clock, name, templates folder and folder rules apply to
	// every create (SPEC-TEMPLATES §3: whoever calls note.create,
	// task.promote, card.promote); a canvas template travels as a note
	m.bookCtx(&ctx)
	if tpl, ok := args["template"].(string); ok {
		if t := m.readTemplate(tpl, ctx); t != nil {
			if _, have := in.Notes[t.Path]; !have {
				in.Notes[t.Path] = ops.NoteIn{Text: t.Text}
			}
		}
	}
	out, oerr := ops.RunMulti(op, in, raw, ctx)
	if oerr != nil {
		for _, err := range unsaved { // it may be why: what the user saw is not there
			return nil, err
		}
		return nil, fmt.Errorf("%s", oerr.Message)
	}
	var writes []plannedWrite
	for _, s := range out.Steps {
		abs, cur := m.absOf(s.Note), ""
		if !filepath.IsLocal(filepath.FromSlash(s.Note)) || !pathIsInsideVault(m.rootDir, abs) {
			return nil, fmt.Errorf(i18n.T(i18n.ProjPathOutside), s.Note)
		}
		if err := unsaved[abs]; err != nil {
			return nil, err
		}
		if s.Create {
			if _, err := os.Lstat(abs); err == nil {
				return nil, &fs.PathError{Op: "create", Path: s.Note, Err: fs.ErrExist}
			} else if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		} else {
			// reading the project takes a while: nothing is written over a note
			// that changed meanwhile
			cur = in.Notes[s.Note].Text
			if b, err := os.ReadFile(abs); err != nil || string(b) != cur {
				return nil, errors.New(i18n.T(i18n.ProjNoteChanged, path.Base(s.Note)))
			}
		}
		next, aerr := ops.ApplyWire(cur, s.Edits)
		if aerr != nil {
			return nil, aerr
		}
		writes = append(writes, plannedWrite{abs, s.Note, next, s.Create})
	}
	var rec []fileChange
	if m.opRec == nil { // nobody keeps a history: an op that stops midway needs one
		m.opRec = &rec
		defer func() { m.opRec = nil }()
	}
	var names []string
	defer func() {
		if len(names) > 0 { // also when a later one failed
			m.localEdit()
		}
	}()
	for _, w := range writes {
		if err := m.writePlanned(w); err != nil {
			if len(names) > 0 {
				err = &halfDone{err, strings.Join(names, ", "), rec}
			}
			return nil, err
		}
		names = append(names, path.Base(w.note))
		m.reloadBuffer(w.abs)
	}
	res := map[string]any{}
	b, _ := json.Marshal(out.Result)
	_ = json.Unmarshal(b, &res)
	return res, nil
}

// halfDone is an op that stopped after it wrote some of its notes.
type halfDone struct {
	err   error
	names string
	step  []fileChange // to undo it; empty when the caller records (opRec)
}

func (e *halfDone) Error() string { return i18n.T(i18n.ProjHalfDone, e.err.Error(), e.names) }
func (e *halfDone) Unwrap() error { return e.err }

// halfOp is what `u` on a board takes back after such an op, while the board is
// as the op left it.
type halfOp struct {
	step []fileChange
	buf  *noteBuffer
	gen  int
}

func (m *Model) keepHalf(b *noteBuffer, err error) {
	if h := (*halfDone)(nil); errors.As(err, &h) && len(h.step) > 0 {
		m.half = &halfOp{h.step, b, b.eng.Gen()}
	}
}

// undoHalf is `u` right after an op that stopped midway; ok false: there is none.
func (m *Model) undoHalf(b *noteBuffer) (cmd tea.Cmd, ok bool) {
	h := m.half
	if h == nil || h.buf != b || h.gen != b.eng.Gen() {
		return nil, false
	}
	if err := m.applyStep(h.step, false); err != nil {
		h.gen = b.eng.Gen() // it can be tried again
		return m.showToast(err.Error(), ToastError, 4*time.Second), true
	}
	m.half, m.statusMsg = nil, i18n.T(i18n.BoardUndone)
	return nil, true
}

// writePlanned writes one step and notes it for undo.
func (m *Model) writePlanned(w plannedWrite) (err error) {
	defer m.recordWrite(w.abs, w.next)(&err)
	if !w.create {
		return opWrite(w.abs, []byte(w.next))
	}
	if err := os.MkdirAll(filepath.Dir(w.abs), 0o755); err != nil {
		return err
	}
	if !pathIsInsideVault(m.rootDir, w.abs) { // a folder became a link meanwhile
		return fmt.Errorf(i18n.T(i18n.ProjPathOutside), w.note)
	}
	f, err := os.OpenFile(w.abs, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(w.next)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(w.abs) // half a note, made just now
	}
	return err
}

func (m Model) linkStyle() string {
	if m.cfg != nil && m.cfg.LinkFormat == "wiki" {
		return "wiki"
	}
	return ""
}

// opsCardAddr is the lumi-ops address of card ci of column c of the
// buffer's board (nil when the two parsers disagree on the shape).
func opsCardAddr(p *notePane, b *kanban.Board, c, ci int) map[string]any {
	return cardAddrOf(p.buf.eng.Text(), p.buf.meta, b, c, ci)
}

// cardAddrOf is opsCardAddr over any board text.
func cardAddrOf(text string, meta map[string]any, b *kanban.Board, c, ci int) map[string]any {
	ctx := ops.Ctx{Kind: "board", Frontmatter: ops.FrontmatterExternal, Meta: meta}
	out, oerr := ops.Run("board.read", text, nil, ctx)
	if oerr != nil {
		return nil
	}
	var v struct {
		Lanes []struct {
			Title string           `json:"title"`
			Cards []map[string]any `json:"cards"`
		} `json:"lanes"`
	}
	raw, _ := json.Marshal(out.Result)
	if json.Unmarshal(raw, &v) != nil || len(v.Lanes) != len(b.Columns) || c >= len(v.Lanes) {
		return nil
	}
	l := v.Lanes[c]
	if l.Title != b.Columns[c].Title || ci >= len(l.Cards) || len(l.Cards) != len(b.Columns[c].Cards) {
		return nil
	}
	addr, _ := l.Cards[ci]["addr"].(map[string]any)
	return addr
}

// projectAddCard: `a`/`o` on a project board create an issue whose card
// lands at index at of column c.
func (m Model) projectAddCard(p *notePane, proj, rel string, b *kanban.Board, c, at int, title string) (tea.Model, tea.Cmd) {
	res, err := m.runProjectOp(proj, "issue.create", map[string]any{
		"project": proj, "title": title, "board": rel, "lane": b.Columns[c].Title, "index": at})
	if err != nil {
		m.keepHalf(p.buf, err)
		return m, m.showToast(i18n.T(i18n.ProjNewIssueErr, err.Error()), ToastError, 4*time.Second)
	}
	p.bfilter = ""
	p.bcol, p.bcard = c, at
	m.statusMsg = i18n.T(i18n.ProjIssueKeyCreated, res["key"])
	return m, nil
}

// projectMoveCard: H/J/K/L on a project board run issue.move (the card and
// the issue's status). ok=false falls back to the plain board move.
func (m Model) projectMoveCard(p *notePane, proj, rel string, b *kanban.Board, ci, tc, ti int) (tea.Model, tea.Cmd, bool) {
	addr := opsCardAddr(p, b, p.bcol, ci)
	if addr == nil {
		return m, nil, false
	}
	res, err := m.runProjectOp(proj, "issue.move", map[string]any{
		"card": addr, "from": rel, "to_lane": map[string]any{"title": b.Columns[tc].Title, "i": tc}, "to_index": ti})
	if err != nil {
		m.keepHalf(p.buf, err)
		return m, m.showToast(i18n.T(i18n.ProjMoveErr, err.Error()), ToastError, 4*time.Second), true
	}
	p.bfilter = ""
	p.bcol, p.bcard = tc, ti
	if s, ok := res["status"].(string); ok {
		m.statusMsg = i18n.T(i18n.ProjStatusIs, s)
	}
	return m, nil, true
}

// openProjectNote is `g p` on a project board: the project note.
func (m Model) openProjectNote(p *notePane) (tea.Model, tea.Cmd) {
	proj, _, ok := m.projectOfBuffer(p.buf)
	if !ok {
		m.statusMsg = i18n.T(i18n.ProjBoardNotProject)
		return m, nil
	}
	n, err := filesystem.ReadNote(m.absOf(path.Join(proj, "project.md")))
	if err != nil {
		m.statusMsg = i18n.T(i18n.ProjMdNotFound)
		return m, nil
	}
	m.syncFocusOut()
	return m, m.openNoteIn(n, "replace")
}

// openCardLink opens the focused card's first link (the issue note on a
// project board) here or in a vsplit.
func (m Model) openCardLink(p *notePane, b *kanban.Board, how string) (tea.Model, tea.Cmd) {
	if ls := p.cardLinks(b); len(ls) > 0 {
		return m.followLink(p, ls[0], how)
	}
	m.statusMsg = i18n.T(i18n.ProjNoLinkInCard)
	return m, nil
}
