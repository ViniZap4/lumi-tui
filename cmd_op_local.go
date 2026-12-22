package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/attachments"
	"github.com/vinizap/lumi/tui-client/filesystem"

	"github.com/vinizap/lumi/tui-client/booktpl"
	"github.com/vinizap/lumi/tui-client/bookyaml"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// Local-only books (and loose folders) are planned in-process with the
// canonical go/ops planners in inline frontmatter mode (the text is the
// whole file) and written with a lock plus an atomic rename (SPEC-OPS
// §10.7). Each write keeps a local changeset (the inverse edits) so
// `lumi undo lcs_…` works without a server.

// opToday is the date planners stamp with (tests pin it).
var opToday = func() string { return time.Now().Format("2006-01-02") }

// opNow is the wall clock templates render {{time}} with (tests pin it).
var opNow = func() string { return time.Now().Format(time.RFC3339) }

// templateOps read the book's templates folder and folder rules
// (SPEC-TEMPLATES); a broken .lumi/book.yaml fails them loudly.
var templateOps = map[string]bool{
	"note.create": true, "task.promote": true, "card.promote": true, "template.list": true, "template.insert": true,
}

const maxLocalNote = 4 << 20 // notes larger than this are skipped by multi-note ops and search

func kindOf(rel, text string) string {
	if strings.HasSuffix(strings.ToLower(rel), ".canvas") {
		return "canvas"
	}
	if ops.IsKanbanText(text) {
		return "board"
	}
	return "markdown"
}

// opsRun is ops.Run that turns a planner panic into an internal error.
func opsRun(name, text string, args json.RawMessage, ctx ops.Ctx) (out *ops.Output, oerr *ops.OpError) {
	defer func() {
		if r := recover(); r != nil {
			out, oerr = nil, &ops.OpError{Code: "internal", Message: fmt.Sprint("planner panic: ", r)}
		}
	}()
	return ops.Run(name, text, args, ctx)
}

func opsRunMulti(name string, in ops.MultiIn, args json.RawMessage, ctx ops.Ctx) (out *ops.MultiOutput, oerr *ops.OpError) {
	defer func() {
		if r := recover(); r != nil {
			out, oerr = nil, &ops.OpError{Code: "internal", Message: fmt.Sprint("planner panic: ", r)}
		}
	}()
	return ops.RunMulti(name, in, args, ctx)
}

func fromOpError(e *ops.OpError) *cliErr {
	msg := defaultMessagePT[e.Code]
	if e.Message != "" {
		if msg != "" {
			msg += " (" + e.Message + ")"
		} else {
			msg = e.Message
		}
	}
	return newCliErr(e.Code, msg, e.Details)
}

// execLocal runs an op on a local book or folder.
func execLocal(inv *opInvocation, t *opTarget) (*opResponse, *cliErr) {
	if t.root == "" {
		return nil, usageErrK(i18n.CliLocalNoFolder)
	}
	if inv.op.Executor == "server" {
		return localSearch(inv, t)
	}
	raw, err := json.Marshal(inv.args)
	if err != nil {
		return nil, newCliErr("internal", err.Error(), nil)
	}
	unlock, lerr := lockBook(t.root)
	if lerr != nil {
		return nil, newCliErrK("conflict", i18n.CliLocalLocked, nil, lerr.Error())
	}
	defer unlock()
	key := newULID()
	ctx := ops.Ctx{Frontmatter: ops.FrontmatterInline, Today: opToday(), Seed: key + "#0", Path: t.rel, LinkStyle: inv.linkStyle}
	// SPEC-DATES §5: a local book's daily setting lives in .lumi/book.yaml.
	ctx.Daily = localDaily(t.root)
	// SPEC-TEMPLATES: the clock, the book's name, templates folder and rules.
	ctx.Now = opNow()
	if t.book != nil {
		ctx.Book = t.book.Name
	}
	if bs, err := booktpl.Local(t.root); err == nil {
		bs.Ctx(&ctx)
	} else if templateOps[inv.op.Name] {
		return nil, newCliErrK("invalid_args", i18n.CliLocalBookYaml, nil, err.Error())
	}
	// SPEC-PROJECTS §2: and its task status registry.
	ctx.TaskStatuses = localTaskStatuses(t.root)
	// SPEC-PROJECTS-V2: the book's projects model, registries and folders.
	fillProjectsCtx(t.root, &ctx)
	if t.book != nil {
		ctx.Me = t.book.Account
	}
	resp := &opResponse{Local: true, DryRun: inv.dryRun}
	if inv.op.Scope == "note" {
		return resp, execLocalNote(inv, t, raw, ctx, resp)
	}
	return resp, execLocalMulti(inv, t, raw, ctx, resp)
}

func execLocalNote(inv *opInvocation, t *opTarget, raw json.RawMessage, ctx ops.Ctx, resp *opResponse) *cliErr {
	abs := filepath.Join(t.root, filepath.FromSlash(t.rel))
	data, err := os.ReadFile(abs)
	if err != nil {
		return newCliErrK("not_found", i18n.CliLocalNoteNotFound, nil, quote(t.rel))
	}
	text := string(data)
	ctx.Kind = kindOf(t.rel, text)
	if inv.op.Name == "template.insert" {
		ctx.Template = localTemplate(t.root, inv.args, ctx)
	}
	// SPEC-QUADRO-VIVO §8.1, §10.2: the issue's follow rule (its project's
	// override over the book's) and the local comment author.
	ctx.Follow = localIssueFollow(t.root, t.rel, text, ctx.Follow)
	ctx.Author = localCommentAuthor()
	out, oerr := opsRun(inv.op.Name, text, raw, ctx)
	if oerr != nil {
		return fromOpError(oerr)
	}
	r := opResult{OK: true, Op: inv.op.Name, Note: t.rel, Result: out.Result}
	if inv.dryRun || inv.includeEdits {
		r.Edits, r.Inverse = out.Edits, out.Inverse
	}
	if inv.op.Read || inv.dryRun || len(out.Edits) == 0 {
		resp.Results = append(resp.Results, r)
		return nil
	}
	next, err := ops.ApplyWire(text, out.Edits)
	if err != nil {
		return newCliErrK("internal", i18n.CliLocalBadEdits, nil, err.Error())
	}
	if err := writeNoteAtomic(t.root, abs, text, next, false); err != nil {
		return err
	}
	cs := &localChangeset{ID: "lcs_" + newULID(), CreatedAt: time.Now().UTC(), Root: t.root, Ops: []string{inv.op.Name},
		Steps: []localStep{{Note: t.rel, Edits: out.Edits, Inverse: out.Inverse}}}
	if t.book != nil {
		cs.Book = t.book.ID
	}
	if saveChangeset(cs) == nil {
		resp.ChangesetID = cs.ID
	}
	resp.Results = append(resp.Results, r)
	return nil
}

func execLocalMulti(inv *opInvocation, t *opTarget, raw json.RawMessage, ctx ops.Ctx, resp *opResponse) *cliErr {
	ctx.Path = ""
	calls := []json.RawMessage{raw}
	for _, a := range inv.more {
		b, err := json.Marshal(a)
		if err != nil {
			return newCliErr("internal", err.Error(), nil)
		}
		calls = append(calls, b)
	}
	var cs *localChangeset
	seed := ctx.Seed
	for k, call := range calls {
		// each call plans over the book as the previous ones left it
		// (a batch is one request and one changeset, like the server)
		in, err := loadBookNotes(t.root)
		if err != nil {
			return newCliErrK("internal", i18n.CliLocalReadBook, nil, err.Error())
		}
		skipConflictCopies(&in, string(call))
		if k > 0 {
			ctx.Seed = strings.TrimSuffix(seed, "#0") + "#" + strconv.Itoa(k)
		}
		out, oerr := opsRunMulti(inv.op.Name, in, call, ctx)
		if oerr != nil {
			if cs != nil && len(cs.Steps) > 0 && saveChangeset(cs) == nil {
				resp.ChangesetID = cs.ID
			}
			return fromOpError(oerr)
		}
		r := opResult{OK: true, Op: inv.op.Name, Result: out.Result}
		for _, s := range out.Steps {
			r.Notes = append(r.Notes, s.Note)
		}
		if inv.dryRun || inv.includeEdits {
			r.Steps = out.Steps
		}
		if inv.op.Read || inv.dryRun || len(out.Steps) == 0 {
			resp.Results = append(resp.Results, r)
			continue
		}
		if cs == nil {
			cs = &localChangeset{ID: "lcs_" + newULID(), CreatedAt: time.Now().UTC(), Root: t.root}
			if t.book != nil {
				cs.Book = t.book.ID
			}
		}
		if inv.op.Name == "project.migrate" { // before any note changes
			if err := canSetLocalModel(t.root, 2); err != nil {
				return err
			}
		}
		for _, s := range out.Steps { // nor through a link out of the book
			if (s.Create || len(s.Edits) > 0) && !insideBook(t.root, s.Note, false) {
				return outsideErr(s.Note)
			}
			if s.MoveTo != "" && !insideBook(t.root, s.MoveTo, true) {
				return outsideErr(s.MoveTo)
			}
		}
		cs.Ops = append(cs.Ops, inv.op.Name)
		// steps run in order: inserts before deletes (§4.4)
		for i, s := range out.Steps {
			rel := s.Note
			if !safeRel(rel) {
				return newCliErrK("invalid_args", i18n.CliLocalOutside, nil, rel)
			}
			abs := filepath.Join(t.root, filepath.FromSlash(rel))
			cur := ""
			if !s.Create {
				cur = in.Notes[rel].Text
			}
			next, aerr := ops.ApplyWire(cur, s.Edits)
			if aerr != nil {
				return newCliErrK("internal", i18n.CliLocalBadEdits, nil, aerr.Error())
			}
			if s.MoveTo != "" {
				// note.move: rewrite the note's own links, then rename the file.
				if werr := moveNoteLocal(t.root, rel, s.MoveTo, cur, next); werr != nil {
					return werr
				}
				cs.Steps = append(cs.Steps, localStep{Note: s.MoveTo, MovedFrom: rel, Edits: s.Edits, Inverse: s.Inverse})
				continue
			}
			if werr := writeNoteAtomic(t.root, abs, cur, next, s.Create); werr != nil {
				if i > 0 || len(cs.Steps) > 0 {
					// earlier steps stay applied, like a 207: keep their undo
					if saveChangeset(cs) == nil {
						resp.ChangesetID = cs.ID
					}
					werr.Details = map[string]any{"applied": cs.notes()}
				}
				return werr
			}
			cs.Steps = append(cs.Steps, localStep{Note: rel, Create: s.Create, Edits: s.Edits, Inverse: s.Inverse})
		}
		if err := afterLocalProjectsOp(inv.op.Name, t.root, out.Result); err != nil {
			if cs != nil && saveChangeset(cs) == nil { // written: keep the undo
				resp.ChangesetID = cs.ID
			}
			return newCliErr("internal", bookyaml.Message(err), nil)
		}
		resp.Results = append(resp.Results, r)
	}
	if cs != nil && saveChangeset(cs) == nil {
		resp.ChangesetID = cs.ID
	}
	return nil
}

// localTemplate reads the template a template.insert names (the first
// existing candidate; nil lets the planner answer not_found).
func localTemplate(root string, args map[string]any, ctx ops.Ctx) *ops.TemplateNote {
	arg, _ := args["template"].(string)
	cands, err := ops.TemplateCandidates(arg, ctx)
	if err != nil {
		return nil
	}
	for _, rel := range cands {
		if !safeRel(rel) || !insideBook(root, rel, false) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		return &ops.TemplateNote{Path: rel, Text: string(data), Kind: kindOf(rel, string(data))}
	}
	return nil
}

// moveNoteLocal writes a moved note's rewritten text (when it changed)
// and renames it to `to`, refusing to replace an existing file.
func moveNoteLocal(root, from, to, cur, next string) *cliErr {
	if !safeRel(to) {
		return newCliErrK("invalid_args", i18n.CliLocalOutside, nil, to)
	}
	if !insideBook(root, to, true) {
		return outsideErr(to)
	}
	src := filepath.Join(root, filepath.FromSlash(from))
	dst := filepath.Join(root, filepath.FromSlash(to))
	if _, err := os.Lstat(dst); err == nil && !sameFile(src, dst) {
		return newCliErrK("conflict", i18n.CliLocalExists, nil, to)
	}
	if next != cur {
		if werr := writeNoteAtomic(root, src, cur, next, false); werr != nil {
			return werr
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return newCliErr("internal", err.Error(), nil)
	}
	if err := os.Rename(src, dst); err != nil {
		return newCliErr("internal", err.Error(), nil)
	}
	return nil
}

// sameFile: a case-only rename on a case-insensitive file system.
func sameFile(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

func safeRel(rel string) bool {
	c := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	return rel != "" && !filepath.IsAbs(rel) && c != ".." && !strings.HasPrefix(c, "../") && !strings.Contains(rel, "\\")
}

// loadBookNotes reads every note (.md, .canvas) of a book for the
// multi-note planners, skipping dot folders and oversized files.
func loadBookNotes(root string) (ops.MultiIn, error) {
	in := ops.MultiIn{Notes: map[string]ops.NoteIn{}}
	err := filesystem.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if p != root && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		low := strings.ToLower(name)
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(low, ".md") && !strings.HasSuffix(low, ".canvas") {
			// attachments: link targets for links.convert / note.move
			in.Paths = append(in.Paths, rel)
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 && !filesystem.Inside(root, p) {
			in.Paths = append(in.Paths, rel) // a link target, never its text
			return nil
		}
		info, ierr := d.Info()
		if ierr == nil && info.Size() > maxLocalNote {

			in.Paths = append(in.Paths, rel)
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		n := ops.NoteIn{Text: string(data), Kind: kindOf(rel, string(data))}
		if ierr == nil {
			// issue.relocate / issue.adopt {relocate}: the fallback of created_at
			n.MTime = fileInstant(info).Format(time.RFC3339)
		}
		in.Notes[rel] = n
		return nil
	})
	return in, err
}

// skipConflictCopies leaves the local conflict copies out of the notes a
// planner sees: one has the key and properties of its note, so it would be a
// second issue. They stay as paths, and as notes when the call names them.
func skipConflictCopies(in *ops.MultiIn, args string) {
	for p := range in.Notes {
		if attachments.IsConflictCopy(p) && !strings.Contains(args, path.Base(p)) {
			delete(in.Notes, p)
			in.Paths = append(in.Paths, p)
		}
	}
	sort.Strings(in.Paths)
}

// insideBook is filesystem.Inside for a book-relative path. dir looks at its
// folder only: a rename replaces a link, it does not follow it.
func insideBook(root, rel string, dir bool) bool {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if dir {
		abs = filepath.Dir(abs)
	}
	return filesystem.Inside(root, abs)
}

func outsideErr(rel string) *cliErr {
	return newCliErr("invalid_args", rel+": "+filesystem.ErrOutside.Error(), nil)
}

// writeNoteAtomic replaces abs with next when it still holds prev (or,
// for a create, when it does not exist), through a temp file and a
// rename in the same folder. The file mode is kept.
// A path that leaves root through a link is refused.
func writeNoteAtomic(root, abs, prev, next string, create bool) *cliErr {
	if !filesystem.Inside(root, abs) {
		return outsideErr(relTo(root, abs))
	}
	mode := fs.FileMode(0o644)
	if create {
		if _, err := os.Lstat(abs); err == nil {
			return newCliErrK("conflict", i18n.CliLocalNoteExists, nil, abs)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return newCliErr("internal", err.Error(), nil)
		}
	} else {
		st, err := os.Stat(abs)
		if err != nil {
			return newCliErrK("not_found", i18n.CliLocalNoteGone, nil, abs)
		}
		mode = st.Mode().Perm()
		cur, err := os.ReadFile(abs)
		if err != nil || string(cur) != prev {
			return newCliErrK("conflict", i18n.CliLocalChangedDuring, nil)
		}
	}
	abs = filesystem.RealPath(abs) // a symlinked note keeps its link
	tmp, err := os.CreateTemp(filepath.Dir(abs), "."+filepath.Base(abs)+".lumi-op-*")
	if err != nil {
		return newCliErr("internal", err.Error(), nil)
	}
	tmpName := tmp.Name()
	_, werr := tmp.WriteString(next)
	if werr == nil {
		werr = tmp.Sync()
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmpName, mode)
	}
	if werr == nil {
		werr = os.Rename(tmpName, abs)
	}
	if werr != nil {
		_ = os.Remove(tmpName)
		return newCliErr("internal", werr.Error(), nil)
	}
	return nil
}

// lockBook serialises lumi CLI writers on one book folder. The lock file
// lives in the user cache dir, never inside the book.
func lockBook(root string) (func(), error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "lumi", "locks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	return acquireOpLock(filepath.Join(dir, hex.EncodeToString(sum[:8])+".lock"), 10*time.Second)
}

// ---- local search -------------------------------------------------------------

// localSearch is `search` for a local book: the server op has no text
// planner, so the CLI scans the files (text: lines containing the query,
// case-insensitive; title: file names and `title:`; tag: `#tag` or
// frontmatter tags; link: [[target]]).
func localSearch(inv *opInvocation, t *opTarget) (*opResponse, *cliErr) {
	q, _ := inv.args["query"].(string)
	mode, _ := inv.args["mode"].(string)
	if mode == "" {
		mode = "text"
	}
	limit := 20
	if l, ok := inv.args["limit"]; ok {
		var n int
		if json.Unmarshal([]byte(fmt.Sprint(l)), &n) == nil && n > 0 {
			limit = n
		}
	}
	in, err := loadBookNotes(t.root)
	if err != nil {
		return nil, newCliErr("internal", err.Error(), nil)
	}
	paths := make([]string, 0, len(in.Notes))
	for p := range in.Notes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	ql := strings.ToLower(strings.TrimPrefix(q, "#"))
	type hit struct {
		Path string `json:"path"`
		Line int    `json:"line,omitempty"`
		Text string `json:"text,omitempty"`
	}
	hits := []hit{}
	for _, p := range paths {
		if len(hits) >= limit {
			break
		}
		text := in.Notes[p].Text
		switch mode {
		case "title":
			title := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			if v, ok := ops.ReadFrontmatter(text)["title"].(string); ok {
				title = v
			}
			if strings.Contains(strings.ToLower(title), ql) {
				hits = append(hits, hit{Path: p, Text: title})
			}
			continue
		}
		sc := bufio.NewScanner(strings.NewReader(text))
		sc.Buffer(make([]byte, 0, 64<<10), maxLocalNote)
		n := 0
		for sc.Scan() && len(hits) < limit {
			n++
			line := sc.Text()
			low := strings.ToLower(line)
			var ok bool
			switch mode {
			case "tag":
				ok = strings.Contains(low, "#"+ql) || strings.TrimSpace(low) == "- "+ql
			case "link":
				ok = strings.Contains(low, "[["+ql)
			default:
				ok = strings.Contains(low, ql)
			}
			if ok {
				hits = append(hits, hit{Path: p, Line: n, Text: strings.TrimSpace(line)})
			}
		}
	}
	return &opResponse{Local: true, Results: []opResult{{OK: true, Op: "search", Result: map[string]any{"hits": hits}}}}, nil
}
