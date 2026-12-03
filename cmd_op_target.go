package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
)

// opTarget is where an op runs: a book (bound or local) or a loose
// folder, and the note inside it.
type opTarget struct {
	book   *books.Book // nil: a loose folder that is not a registered book
	root   string      // the folder on this device ("" for a bound book without one)
	rel    string      // note path inside the book, slash-separated, with extension
	noteID string      // bound books: the server id when known here
}

func (t *opTarget) remote() bool { return t.book != nil && t.book.IsBound() }

// noteRef is what the executor request names the note by: its id when
// this device knows it, else its book-relative path.
func (t *opTarget) noteRef() string {
	if t.noteID != "" {
		return t.noteID
	}
	return t.rel
}

func (t *opTarget) bookName() string {
	if t.book != nil {
		return t.book.Name
	}
	return t.root
}

// resolveOpTarget finds the book and note for an op, like `lumi open`:
//   - --book B picks the book and the note is a path inside it;
//   - a path to an existing file picks the book that holds it (or its
//     folder, for files outside every book);
//   - <book>/<note> splits on the longest book name;
//   - otherwise the note is relative to the book of the current folder,
//     else the active book.
func resolveOpTarget(bookRef, noteRef string, needNote bool) (*opTarget, *cliErr) {
	st, err := books.Open()
	if err != nil {
		return nil, newCliErr("internal", "books.yaml: "+err.Error(), nil)
	}
	reg := st.Registry
	var b *books.Book
	note := noteRef
	switch {
	case bookRef != "":
		if b = reg.Find(bookRef); b == nil {
			if abs, err := filepath.Abs(books.ExpandHome(bookRef)); err == nil {
				if st, err := os.Stat(abs); err == nil && st.IsDir() {
					return looseTarget(abs, noteRef, needNote)
				}
			}
			return nil, newCliErr("not_found", "nenhum livro corresponde a "+quote(bookRef)+" (lumi books list)", nil)
		}
	case noteRef != "":
		if t := fileTarget(reg, noteRef); t != nil {
			return t, nil
		}
		if b = reg.Find(noteRef); b != nil {
			note = ""
			break
		}
		for i := strings.LastIndex(noteRef, "/"); i > 0; i = strings.LastIndex(noteRef[:i], "/") {
			if b = reg.Find(noteRef[:i]); b != nil {
				note = noteRef[i+1:]
				break
			}
		}
		if b == nil {
			b = cwdOrActiveBook(reg)
		}
		if b == nil {
			return nil, newCliErr("not_found", "nenhum livro corresponde a "+quote(noteRef)+" e não há livro ativo (lumi books list)", nil)
		}
	default:
		if b = cwdOrActiveBook(reg); b == nil {
			return nil, newCliErr("not_found", "nenhum livro aqui e nenhum livro ativo (use --book)", nil)
		}
	}
	if b.IncompleteBinding() {
		return nil, usageErr("%q tem uma ligação incompleta (lumi books link)", b.Name)
	}
	t := &opTarget{book: b, root: b.AbsPath()}
	if !needNote {
		if note != "" {
			// multi-note ops that name a note in the book (links.convert B/nota)
			rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(note)))
			if filepath.IsAbs(note) || rel == ".." || strings.HasPrefix(rel, "../") || rel == "." {
				return nil, usageErr("o caminho %q fica fora do livro", note)
			}
			t.rel = withNoteExt(t.root, rel)
		}
		return t, nil
	}
	if note == "" {
		return nil, usageErr("diga qual nota de %q", b.Name)
	}
	rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(note)))
	if filepath.IsAbs(note) || rel == ".." || strings.HasPrefix(rel, "../") || rel == "." {
		return nil, usageErr("o caminho %q fica fora do livro", note)
	}
	t.rel = withNoteExt(t.root, rel)
	if b.IsBound() {
		t.noteID = boundNoteID(*b, t.rel)
		return t, nil
	}
	if t.root == "" {
		return nil, usageErr("%q não tem pasta neste dispositivo", b.Name)
	}
	if _, err := os.Stat(filepath.Join(t.root, filepath.FromSlash(t.rel))); err != nil {
		return nil, newCliErr("not_found", "nota "+quote(note)+" não existe em "+b.Name, nil)
	}
	return t, nil
}

func quote(s string) string { return "\"" + s + "\"" }

// multiNoteArgs are the multi-note args that name an existing note
// (registry `$defs/path`, SPEC-OPS §7.3, §7.5). The planners and the
// server executor look notes up by their exact book path, extension
// included; `path` (creates) gets its extension from the planner, and
// `folder` / `project` are folders.
var multiNoteArgs = []string{"board", "sprint", "backlog", "next", "note", "issue", "from"}

// resolveMultiPaths turns the note names of a multi-note op into full
// book paths ("sprints/2026-S49" → "sprints/2026-S49.md", "./x" → "x.md")
// before the op is validated against a server or planned locally.
func resolveMultiPaths(inv *opInvocation, t *opTarget) *cliErr {
	if inv.op.Scope != "multi" {
		return nil
	}
	for _, k := range multiNoteArgs {
		v, ok := inv.args[k].(string)
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(strings.TrimSpace(v))))
		if filepath.IsAbs(v) || rel == ".." || strings.HasPrefix(rel, "../") || rel == "." {
			return usageErr("o caminho %q fica fora do livro", v)
		}
		inv.args[k] = withNoteExt(t.root, rel)
	}
	return nil
}

// withNoteExt adds ".md" to a path without a note extension unless a
// file by that exact name exists.
func withNoteExt(root, rel string) string {
	if strings.HasSuffix(rel, ".md") || strings.HasSuffix(rel, ".canvas") {
		return rel
	}
	if root != "" {
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil && !st.IsDir() {
			return rel
		}
	}
	return rel + ".md"
}

// boundNoteID is the server id of a bound book's note, from the sync
// cache or the `id:` of the local file's frontmatter ("" when unknown:
// the executor then resolves the path, for every kind). Ids the local
// reader synthesises (a canvas's file name, a plain note's stem) are not
// server ids and are never sent.
func boundNoteID(b books.Book, rel string) string {
	if dir, err := feed.CacheDir(); err == nil && b.VaultID != "" {
		c := feed.LoadCache(dir, b.ID, b.VaultID, b.ServerURL)
		for id, n := range c.Notes {
			if filepath.ToSlash(n.Path) == rel {
				return id
			}
		}
	}
	if root := b.AbsPath(); root != "" {
		if filesystem.IsCanvas(rel) {
			return ""
		}
		if n, err := filesystem.ReadNote(filepath.Join(root, filepath.FromSlash(rel))); err == nil && n.HadFrontmatter && n.RawFrontmatter == nil {
			return n.ID
		}
	}
	return ""
}

// looseTarget is a folder that is not a registered book: a local book
// in all but name.
func looseTarget(root, note string, needNote bool) (*opTarget, *cliErr) {
	t := &opTarget{root: root}
	if !needNote {
		return t, nil
	}
	if note == "" {
		return nil, usageErr("diga qual nota de %q", root)
	}
	rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(note)))
	if filepath.IsAbs(note) || rel == ".." || strings.HasPrefix(rel, "../") || rel == "." {
		return nil, usageErr("o caminho %q fica fora do livro", note)
	}
	t.rel = withNoteExt(root, rel)
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(t.rel))); err != nil {
		return nil, newCliErr("not_found", "nota "+quote(note)+" não existe em "+root, nil)
	}
	return t, nil
}

// fileTarget resolves a ref that names an existing file on disk.
func fileTarget(reg *books.Registry, ref string) *opTarget {
	abs, err := filepath.Abs(books.ExpandHome(ref))
	if err != nil {
		return nil
	}
	st, err := os.Stat(abs)
	if err != nil && !strings.HasSuffix(abs, ".md") && !strings.HasSuffix(abs, ".canvas") {
		abs += ".md"
		st, err = os.Stat(abs)
	}
	if err != nil || st.IsDir() {
		return nil
	}
	var best *books.Book
	bestLen := -1
	for i := range reg.Books {
		root := reg.Books[i].AbsPath()
		if root == "" {
			continue
		}
		if r, err := filepath.Rel(root, abs); err == nil && !strings.HasPrefix(r, "..") && len(root) > bestLen {
			best, bestLen = &reg.Books[i], len(root)
		}
	}
	if best == nil {
		return &opTarget{root: filepath.Dir(abs), rel: filepath.Base(abs)}
	}
	r, _ := filepath.Rel(best.AbsPath(), abs)
	t := &opTarget{book: best, root: best.AbsPath(), rel: filepath.ToSlash(r)}
	if best.IsBound() {
		t.noteID = boundNoteID(*best, t.rel)
	}
	return t
}

// cwdOrActiveBook is the book holding the current folder, else the
// active book.
func cwdOrActiveBook(reg *books.Registry) *books.Book {
	if wd, err := os.Getwd(); err == nil {
		var best *books.Book
		for i := range reg.Books {
			p := reg.Books[i].AbsPath()
			if p != "" && (books.SameDir(p, wd) || strings.HasPrefix(wd, p+string(filepath.Separator))) {
				if best == nil || len(p) > len(best.AbsPath()) {
					best = &reg.Books[i]
				}
			}
		}
		if best != nil {
			return best
		}
	}
	return reg.ActiveBook()
}
