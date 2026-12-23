package ui

// Templates and task → note in the TUI (docs/SPEC-TEMPLATES.md §4, §6;
// SPEC-KEYMAP §3.1):
//
//	Space n t   Nova nota a partir de modelo: a picker over template.list
//	            (with a preview), then the name; note.create {path,
//	            template} — the folder's rule names the file
//	Space i t   Inserir modelo (editor): template.insert at the caret, one
//	            undo step, the caret on the template's {{cursor}}
//	Space t n   Transformar tarefa em nota: task.promote for the task on the
//	            cursor line (the promote_target rule picks the folder)
//	Space t t, gt   toggle the task on the line · gS its status picker
//
// Like the explorer's `a` with a folder rule and the project view, these
// plan with the shared go/ops planners over the book's files (inline
// frontmatter) with the book's templates folder and rules (local books:
// .lumi/book.yaml; bound books: the server's settings, cached) and write
// the files; the feed pushes them like any edit.

import (
	"encoding/json"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/vim"
)

// tplItem is one template.list row.
type tplItem struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Preview string `json:"preview"`
}

// bookCtx adds the book's clock, name, templates folder and folder rules
// to a planning ctx (SPEC-TEMPLATES §4.1).
func (m Model) bookCtx(ctx *ops.Ctx) {
	now := rulesNow()
	ctx.Now = now.Format("2006-01-02T15:04:05")
	if b := m.activeBook(); b != nil {
		ctx.Book = b.Name
	}
	m.bookTemplates().Ctx(ctx)
}

// templateList runs template.list over the book's templates folder.
func (m Model) templateList() ([]tplItem, error) {
	in, err := m.projectNotes(".")
	if err != nil {
		return nil, err
	}
	ctx := ops.Ctx{Frontmatter: ops.FrontmatterInline, Today: opsToday()}
	m.bookCtx(&ctx)
	// canvases are listed too: hand their text
	folder := ops.DefaultTemplatesFolder
	if ctx.Templates != nil && ctx.Templates.Folder != "" {
		folder = ctx.Templates.Folder
	}
	for _, p := range in.Paths {
		if strings.HasPrefix(p, folder+"/") && strings.HasSuffix(p, ".canvas") && pathIsInsideVault(m.rootDir, m.absOf(p)) {
			if b, rerr := os.ReadFile(m.absOf(p)); rerr == nil {
				in.Notes[p] = ops.NoteIn{Text: string(b)}
			}
		}
	}
	out, oerr := ops.RunMulti("template.list", in, []byte("{}"), ctx)
	if oerr != nil {
		return nil, fmt.Errorf("%s", oerr.Message)
	}
	var res struct {
		Templates []tplItem `json:"templates"`
	}
	raw, _ := json.Marshal(out.Result)
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return res.Templates, nil
}

// templatePicker opens the template picker (markdownOnly: template.insert
// takes no board or canvas); pick runs with the chosen template's path.
func (m Model) templatePicker(title string, markdownOnly bool, pick func(m Model, tpl string) (tea.Model, tea.Cmd)) (Model, tea.Cmd) {
	if !m.hasBook() {
		return m, m.showToast(i18n.T(i18n.StartOpenBookFirst), ToastInfo, 3*time.Second)
	}
	list, err := m.templateList()
	if err != nil {
		return m, m.showToast(i18n.T(i18n.TplListErr, err.Error()), ToastError, 4*time.Second)
	}
	p := &popup{title: title}
	for _, t := range list {
		if markdownOnly && t.Kind != "markdown" {
			continue
		}
		it := popItem{label: t.Name, value: t.Path, preview: t.Preview}
		if n := len(p.items); n < 9 {
			it.key = string(rune('1' + n))
		}
		if t.Kind != "" && t.Kind != "markdown" {
			it.label += "  (" + map[string]string{"board": i18n.T(i18n.TplKindBoard), "canvas": i18n.T(i18n.TplKindCanvas)}[t.Kind] + ")"
		}
		p.items = append(p.items, it)
	}
	if len(p.items) == 0 {
		folder := m.bookTemplates().Folder
		if folder == "" {
			folder = ops.DefaultTemplatesFolder
		}
		return m, m.showToast(i18n.T(i18n.TplNone, folder), ToastInfo, 4*time.Second)
	}
	p.run = func(m Model, it popItem, _ string) (tea.Model, tea.Cmd) { return pick(m, it.value) }
	m.openPopup(p)
	return m, nil
}

// --- Space n t: nova nota a partir de modelo ------------------------------------

// templateNew is `Space n t`: the picker, then the name prompt (prefilled
// with the folder being looked at).
func (m Model) templateNew() (Model, tea.Cmd) {
	return m.templatePicker(i18n.T(i18n.TplNewTitle), false, func(m Model, tpl string) (tea.Model, tea.Cmd) {
		m.tplPick = tpl
		folder := m.newNoteFolder()
		m.showInput, m.inputMode, m.inputValue = true, "tplnew", ""
		if folder != "" {
			m.inputValue = folder + "/"
		}
		return m, m.refreshRulesCmd()
	})
}

// newNoteFolder is where a new note goes by default: the explorer's
// folder when it is open, else the focused note's folder (book-relative).
func (m Model) newNoteFolder() string {
	dir := ""
	switch {
	case m.floatExp && m.currentDir != "":
		dir = m.relOf(m.currentDir)
	case m.ws != nil && m.ws.focus != nil && m.ws.focus.buf != nil:
		dir = path.Dir(m.relOf(m.ws.focus.buf.path))
	case m.currentDir != "":
		dir = m.relOf(m.currentDir)
	}
	if dir == "." || strings.HasPrefix(dir, "..") {
		return ""
	}
	return dir
}

// templateNewSubmit creates the note (note.create with the template; the
// folder's rule names it) and opens it.
func (m Model) templateNewSubmit(value string) (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(value)
	tpl := m.tplPick
	m.tplPick = ""
	if name == "" || strings.HasSuffix(name, "/") || tpl == "" {
		return m, m.showToast(i18n.T(i18n.TplNameRequired), ToastInfo, 2*time.Second)
	}
	res, err := m.runBookOp("note.create", map[string]any{"path": name, "template": tpl})
	if err != nil {
		return m, m.showToast(i18n.T(i18n.TplNewErr, err.Error()), ToastError, 4*time.Second)
	}
	rel := str(res["path"])
	tm, cmd := m.startOpenNote(m.activeBookID, m.rootDir, rel)
	return tm, tea.Batch(cmd, m.showToast(i18n.T(i18n.TplCreated, rel), ToastSuccess, 2*time.Second))
}

// runBookOp plans a multi-note op over the whole book with its templates
// and rules, and writes the files (runProjectOp at the book root).
func (m Model) runBookOp(op string, args map[string]any) (map[string]any, error) {
	return m.runProjectOp(".", op, args)
}

// --- Space i t: inserir modelo ------------------------------------------------------

// focusMarkdown is the focused pane when it holds a markdown note.
func (m Model) focusMarkdown() (*notePane, bool) {
	if m.ws == nil || m.ws.focus == nil || m.ws.focus.buf == nil || m.viewMode != ViewFullNote {
		return nil, false
	}
	p := m.ws.focus
	if p.buf.isBoard || p.buf.isCanvas || p.cal != nil || p.proj != nil || p.p2 != nil {
		return nil, false
	}
	return p, true
}

// templateInsertStart is `Space i t`.
func (m Model) templateInsertStart() (Model, tea.Cmd) {
	p, ok := m.focusMarkdown()
	if !ok {
		return m, m.showToast(i18n.T(i18n.TplInsertNeedsNote), ToastInfo, 3*time.Second)
	}
	buf := p.buf
	at, was := buf.eng.Cursor(), buf.eng.Text()
	atCaret := p.view == viewSource || p.view == viewSplit
	return m.templatePicker(i18n.T(i18n.TplInsertTitle), true, func(m Model, tpl string) (tea.Model, tea.Cmd) {
		m.reloadBuffer(buf.path)
		at, sure := vim.Follow(was, buf.eng.Text())(at)
		if atCaret && !sure {
			return m.templateAskAgain(nil)
		}
		return m.templateInsert(buf, tpl, at, atCaret)
	})
}

// templateAskAgain: the note changed where the template was to go. The picker
// opens again, for the place where the cursor is now.
func (m Model) templateAskAgain(cmd tea.Cmd) (Model, tea.Cmd) {
	m, next := m.templateInsertStart()
	return m, tea.Batch(cmd, next, m.showToast(i18n.T(i18n.TplPlaceChanged), ToastInfo, 5*time.Second))
}

// templateInsert runs template.insert on buf (the whole file, inline): at
// the caret, else appended; the body changes as one undo step and the
// caret lands on {{cursor}} (else the end of the inserted text).
func (m Model) templateInsert(buf *noteBuffer, tpl string, at vim.Pos, atCaret bool) (Model, tea.Cmd) {
	read := time.Now()
	head, disk, err := filesystem.ReadRaw(buf.path)
	if err != nil && !os.IsNotExist(err) {
		return m, m.showToast(i18n.T(i18n.TplInsertErr, err.Error()), ToastError, 4*time.Second)
	}
	var notice tea.Cmd
	if err != nil {
		switch where := m.movedTo(buf); {
		case where.back:
			return m.templateInsert(buf, tpl, at, atCaret)
		case where.to != "":
			save := m.saveMoved(buf, where.to)
			return m.templateAskAgain(save) // the place was in the text before
		case where.several:
			notice = m.showToast(i18n.T(i18n.CoreNoteSeveral, m.relOf(buf.path)), ToastInfo, 6*time.Second)
		}
		head = buf.head // the file is gone: it comes back with its header
	}
	if head != "" && !strings.HasSuffix(head, "\n") {
		head += "\n"
	}
	if err == nil && m.otherNote(buf, head) {
		return m.templateAskAgain(m.takeOther(buf, head, disk, read))
	}
	body := buf.eng.Text()
	if err == nil && disk != buf.savedBody {
		// the file changed since it was loaded: its new text stays too
		var merged bool
		was := body
		if body, merged, notice = m.mergeDisk(buf, body, disk); !merged {
			return m, notice
		}
		var sure bool
		if at, sure = vim.Follow(was, body)(at); atCaret && !sure {
			save := m.saveBuffer(buf)
			return m.templateAskAgain(tea.Batch(notice, save))
		}
	}
	text := head + body + "\n"
	ctx := ops.Ctx{Kind: "markdown", Frontmatter: ops.FrontmatterInline, Today: opsToday(), Path: m.relOf(buf.path)}
	m.bookCtx(&ctx)
	ctx.Template = m.readTemplate(tpl, ctx)
	args := map[string]any{"template": tpl}
	if atCaret {
		args["at"] = map[string]any{"cursor": utf16Len(head) + utf16Len(prefixAt(body, at))}
	}
	raw, _ := json.Marshal(args)
	out, oerr := ops.Run("template.insert", text, raw, ctx)
	if oerr != nil {
		return m, m.showToast(i18n.T(i18n.TplInsertErr, oerr.Message), ToastError, 4*time.Second)
	}
	next, aerr := ops.ApplyWire(text, out.Edits)
	if aerr != nil {
		return m, m.showToast(i18n.T(i18n.TplInsertErr, aerr.Error()), ToastError, 4*time.Second)
	}
	nh, nb := filesystem.SplitNote(next)
	if err := filesystem.WriteHead(buf.path, nh, nb); err != nil {
		return m, m.showToast(i18n.T(i18n.TplInsertErr, err.Error()), ToastError, 4*time.Second)
	}
	buf.read = time.Now()
	h2, b2, _ := filesystem.ReadRaw(buf.path)
	if strings.Contains(next, b2) {
		buf.eng.SetText(b2) // one undo step
	} else {
		m.tellUndo(buf, m.replaceText(buf, b2)) // somebody wrote right after
	}
	was := buf.savedBody
	buf.savedBody, buf.savedGen = b2, buf.eng.Gen()
	buf.head, buf.meta = h2, bufferMeta(h2, b2)
	m.tellMarks(buf, was, b2, err != nil)
	if n, err := filesystem.ReadNote(buf.path); err == nil {
		buf.note = n
	}
	res, _ := out.Result.(map[string]any)
	caret, ok := res["cursor"].(int)
	if !ok {
		caret, _ = res["to"].(int)
	}
	if start := strings.Index(next[len(h2):], b2); start >= 0 && b2 != "" {
		start += len(h2)
		if off := utf16ToByte(next, caret) - start; off >= 0 && off <= len(b2) {
			buf.eng.SetCursor(posAt(b2, off))
		}
	}
	m.localEdit()
	m.statusMsg = i18n.T(i18n.TplInserted, strings.TrimSuffix(path.Base(tpl), ".md"))
	return m, notice
}

// readTemplate reads the template a template.insert names (the first
// existing candidate; nil lets the planner answer not_found).
func (m Model) readTemplate(arg string, ctx ops.Ctx) *ops.TemplateNote {
	cands, err := ops.TemplateCandidates(arg, ctx)
	if err != nil {
		return nil
	}
	for _, rel := range cands {
		abs := m.absOf(rel)
		if !pathIsInsideVault(m.rootDir, abs) {
			continue
		}
		b, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		kind := "markdown"
		switch {
		case strings.HasSuffix(rel, ".canvas"):
			kind = "canvas"
		case strings.Contains(string(b), "kanban-plugin"):
			kind = "board"
		}
		return &ops.TemplateNote{Path: rel, Text: string(b), Kind: kind}
	}
	return nil
}

// prefixAt is body up to position p (rune columns).
func prefixAt(body string, p vim.Pos) string {
	lines := strings.Split(body, "\n")
	if p.Line >= len(lines) {
		return body
	}
	var b strings.Builder
	for i := 0; i < p.Line; i++ {
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	r := []rune(lines[p.Line])
	b.WriteString(string(r[:clamp(p.Col, 0, len(r))]))
	return b.String()
}

// posAt is byte offset off of body as a rune position.
func posAt(body string, off int) vim.Pos {
	pre := body[:off]
	line := strings.Count(pre, "\n")
	col := len([]rune(pre[strings.LastIndex(pre, "\n")+1:]))
	return vim.Pos{Line: line, Col: col}
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// utf16ToByte is UTF-16 offset u of s as a byte offset.
func utf16ToByte(s string, u int) int {
	n := 0
	for i, r := range s {
		if n >= u {
			return i
		}
		n += len(utf16.Encode([]rune{r}))
	}
	return len(s)
}

// --- Space t n / Space t t / gt / gS: the task on the line -------------------------

// focusTaskLine is the body line the task verbs act on: the editor's
// caret line, or the reader's cursor line (its source line).
func (m Model) focusTaskLine(p *notePane) (int, bool) {
	if p.view == viewReader {
		d, _ := m.readerDoc(p)
		c := d.eng.Cursor()
		if c.Line < len(d.tasks) && d.tasks[c.Line] >= 0 {
			return d.tasks[c.Line], true
		}
		return 0, false
	}
	return p.buf.eng.Cursor().Line, true
}

// taskAddrAt is the lumi-ops address of the task on body line l (0-based).
func taskAddrAt(body string, l int, meta map[string]any) (json.RawMessage, bool) {
	ctx := ops.Ctx{Kind: "markdown", Frontmatter: ops.FrontmatterExternal, Meta: meta, Today: opsToday()}
	out, oerr := ops.Run("note.outline", body, nil, ctx)
	if oerr != nil {
		return nil, false
	}
	raw, _ := json.Marshal(out.Result)
	var view struct {
		Tasks []struct {
			Addr json.RawMessage `json:"addr"`
			Line int             `json:"line"`
		} `json:"tasks"`
	}
	if json.Unmarshal(raw, &view) != nil {
		return nil, false
	}
	for _, t := range view.Tasks {
		if t.Line == l+1 {
			return t.Addr, true
		}
	}
	return nil, false
}

// taskPromote is `Space t n`: the task on the line becomes a note.
func (m Model) taskPromote() (Model, tea.Cmd) {
	p, ok := m.focusMarkdown()
	if !ok {
		return m, m.showToast(i18n.T(i18n.TplPromoteNeedsNote), ToastInfo, 3*time.Second)
	}
	l, ok := m.focusTaskLine(p)
	var addr json.RawMessage
	if ok {
		addr, ok = taskAddrAt(p.buf.eng.Text(), l, p.buf.meta)
	}
	if !ok {
		m.statusMsg = i18n.T(i18n.TplPromoteNoTask)
		return m, nil
	}
	var a any
	_ = json.Unmarshal(addr, &a)
	res, err := m.runBookOp("task.promote", map[string]any{"note": m.relOf(p.buf.path), "task": a})
	if err != nil {
		return m, m.showToast(i18n.T(i18n.TplPromoteErr, err.Error()), ToastError, 4*time.Second)
	}
	return m, m.showToast(i18n.T(i18n.StartPromotedTo, str(res["note"])), ToastSuccess, 3*time.Second)
}

// editorTaskToggle is `Space t t` / `gt`: toggle the task on the line
// (task.toggle; the compound modifier stays), saved like the reader's x.
func (m Model) editorTaskToggle() (Model, tea.Cmd) {
	p, ok := m.focusMarkdown()
	if !ok {
		return m, nil
	}
	l, ok := m.focusTaskLine(p)
	if !ok {
		m.statusMsg = i18n.T(i18n.TplNoTask)
		return m, nil
	}
	buf := p.buf
	next, ok := planTaskToggle(buf.eng.Text(), l, buf.meta)
	if !ok {
		m.statusMsg = i18n.T(i18n.TplNoTask)
		return m, nil
	}
	at := buf.eng.Cursor()
	buf.eng.SetText(next)
	buf.eng.SetCursor(at)
	return m, m.saveBuffer(buf)
}

// editorStatusPick is `gS` in the editor: the status picker of the task
// on the caret line (task.setStatus, one undo step).
func (m Model) editorStatusPick() (Model, tea.Cmd) {
	p, ok := m.focusMarkdown()
	if !ok {
		return m, nil
	}
	if p.view == viewReader {
		d, _ := m.readerDoc(p)
		return m.readerStatusPick(p, d)
	}
	buf := p.buf
	l, was := buf.eng.Cursor().Line, buf.eng.Text()
	lines := strings.Split(was, "\n")
	cur := ""
	if l < len(lines) {
		if loc := reTask.FindStringSubmatch(lines[l]); loc != nil {
			cur = loc[2] + loc[3]
		}
	}
	if cur == "" {
		m.statusMsg = i18n.T(i18n.TplStatusNoTask)
		return m, nil
	}
	m.openPopup(statusPopup(i18n.T(i18n.TplTaskStatus), cur, func(m Model, sym, mod string) (tea.Model, tea.Cmd) {
		l, ok := m.lineStill(buf, was, l)
		if !ok {
			return m, nil
		}
		next, ok := planSetStatus(buf.eng.Text(), l, buf.meta, sym, mod)
		if !ok {
			m.statusMsg = i18n.T(i18n.TplNoStatus)
			return m, nil
		}
		at := buf.eng.Cursor()
		buf.eng.SetText(next)
		buf.eng.SetCursor(at)
		cmd, _ := m.saveDone(buf, i18n.T(i18n.TplStatusSet, statusSet.Of(sym).Name))
		return m, cmd
	}))
	return m, nil
}

// templateCommand runs the template / task leader commands; ok=false for
// any other id.
func (m Model) templateCommand(id string) (Model, tea.Cmd, bool) {
	switch id {
	case "template:new":
		mm, cmd := m.templateNew()
		return mm, cmd, true
	case "template:insert":
		mm, cmd := m.templateInsertStart()
		return mm, cmd, true
	case "task:promote":
		mm, cmd := m.taskPromote()
		return mm, cmd, true
	case "task:toggle":
		mm, cmd := m.editorTaskToggle()
		return mm, cmd, true
	case "task:status":
		mm, cmd := m.editorStatusPick()
		return mm, cmd, true
	case "task:cancel":
		if v := m.focusedP2(); v != nil {
			mm, cmd := m.p2CancelTask(v)
			return mm, cmd, true
		}
		mm, cmd := m.editorTaskCancel()
		return mm, cmd, true
	case "task:recurrence":
		if v := m.focusedP2(); v != nil {
			mm, cmd := m.p2Recurrence(v)
			return mm, cmd, true
		}
		if bp, ok := m.focusBoardCard(); ok {
			mm, cmd := m.boardRecurrence(bp)
			return mm, cmd, true
		}
		mm, cmd := m.editorRecurrence()
		return mm, cmd, true
	}
	return m, nil, false
}

// editorTaskCancel is `Space t c` (and X in the reader): the task on the
// line becomes cancelled, or to-do when it was (SPEC-QUADRO-VIVO §9.2);
// the modifier stays.
func (m Model) editorTaskCancel() (Model, tea.Cmd) {
	p, ok := m.focusMarkdown()
	if !ok {
		return m, nil
	}
	l, ok := m.focusTaskLine(p)
	if !ok {
		m.statusMsg = i18n.T(i18n.TplNoTask)
		return m, nil
	}
	buf := p.buf
	lines := strings.Split(buf.eng.Text(), "\n")
	sym, mod := "", ""
	if l < len(lines) {
		if loc := reTask.FindStringSubmatch(lines[l]); loc != nil {
			sym, mod = loc[2], loc[3]
		}
	}
	if sym == "" {
		m.statusMsg = i18n.T(i18n.TplNoTask)
		return m, nil
	}
	to := cancelTarget(sym)
	next, ok := planSetStatus(buf.eng.Text(), l, buf.meta, to, mod)
	if !ok {
		m.statusMsg = i18n.T(i18n.TplNoStatus)
		return m, nil
	}
	at := buf.eng.Cursor()
	buf.eng.SetText(next)
	buf.eng.SetCursor(at)
	cmd, _ := m.saveDone(buf, i18n.T(i18n.TplStatusSet, statusSet.Of(to).Name))
	return m, cmd
}
