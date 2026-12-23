package ui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
	"github.com/vinizap/lumi/tui-client/notestate"
	"github.com/vinizap/lumi/tui-client/vim"
)

func conflictCopies(t *testing.T, dir string) []string {
	t.Helper()
	out, err := filepath.Glob(filepath.Join(dir, "*.conflict-*"))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A canvas another program (or the sync) wrote after it was opened: its
// version is never written over.
func TestSaveCanvasKeepsAChangeOnDisk(t *testing.T) {
	const text = "{\"nodes\":[\n{\"id\":\"a\",\"type\":\"text\",\"text\":\"um\",\"x\":0,\"y\":0,\"width\":9,\"height\":9},\n" +
		"{\"id\":\"b\",\"type\":\"text\",\"text\":\"dois\",\"x\":0,\"y\":0,\"width\":9,\"height\":9},\n" +
		"{\"id\":\"c\",\"type\":\"text\",\"text\":\"tres\",\"x\":0,\"y\":0,\"width\":9,\"height\":9}\n],\"edges\":[]}\n"
	sub := func(from, to string) string { return strings.Replace(text, from, to, 1) }
	wide := func(w string) string { return strings.Replace(text, "\"width\":9", "\"width\":"+w, 1) }
	node := func(id string) string { return "{\"id\":\"" + id + "\",\"type\":\"text\",\"text\":\"n\"}," }
	first, lastNode := func(id string) string { return sub("[\n", "[\n"+node(id)+"\n") }, func(id string) string {
		return sub("{\"id\":\"c\"", node(id)+"\n{\"id\":\"c\"")
	}
	edge := sub("\"edges\":[]", "\"edges\":[{\"id\":\"e\",\"fromNode\":\"a\",\"toNode\":\"c\"}]")
	noA := sub("{\"id\":\"a\",\"type\":\"text\",\"text\":\"um\",\"x\":0,\"y\":0,\"width\":9,\"height\":9},\n", "")
	for name, c := range map[string]struct {
		disk, mine string
		want, kept string // the file, and the copy ("" for none)
	}{
		"nobody else":    {text, sub("um", "meu"), sub("um", "meu"), ""},
		"far apart":      {sub("tres", "deles"), sub("um", "meu"), strings.Replace(sub("tres", "deles"), "um", "meu", 1), ""},
		"same line":      {sub("um", "deles"), sub("um", "meu"), sub("um", "deles"), sub("um", "meu")},
		"one number":     {wide("15"), wide("20"), wide("15"), wide("20")},
		"same new id":    {lastNode("n"), first("n"), lastNode("n"), first("n")},
		"two new ids":    {lastNode("n"), first("m"), strings.Replace(lastNode("n"), "[\n", "[\n"+node("m")+"\n", 1), ""},
		"edge, no node":  {edge, noA, edge, noA},
		"mine not valid": {sub("tres", "deles"), sub("\"um\"", "\"um"), sub("tres", "deles"), sub("\"um\"", "\"um")},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "mapa.canvas")
			mustWrite(t, file, text)
			m := newTreeModel(t, dir)
			m = openNamed(t, m, "mapa")
			b := m.ws.focus.buf
			b.eng.SetText(c.mine)
			mustWrite(t, file, c.disk)
			m.saveBuffer(b)
			if got := readFile(t, file); got != c.want || b.eng.Text() != c.want || b.dirty() {
				t.Fatalf("file:\n%s\nbuffer (dirty %v):\n%s\nwant:\n%s", got, b.dirty(), b.eng.Text(), c.want)
			}
			if _, err := canvas.Parse([]byte(c.want)); err != nil {
				t.Fatal(err)
			}
			copies := conflictCopies(t, dir)
			if c.kept == "" {
				if len(copies) != 0 {
					t.Fatalf("copies %v", copies)
				}
				return
			}
			if len(copies) != 1 || readFile(t, copies[0]) != c.kept {
				t.Fatalf("copies %v", copies)
			}
			if !strings.Contains(m.toastMsg, filepath.Base(copies[0])) {
				t.Fatalf("toast %q", m.toastMsg)
			}
		})
	}
}

// canvas.Parse mends a missing comma; a merge may not need it to. What a side
// already had wrong is not the merge's fault.
func TestGoodCanvasMerge(t *testing.T) {
	const twice = `{"nodes":[{"id":"a"},{"id":"a"}],"edges":[]}`
	if goodCanvasMerge(`{"nodes":[{"id":"a"}{"id":"b"}]}`, "{}", "{}") {
		t.Error("missing comma")
	}
	if goodCanvasMerge(twice, "{}", "{}") || !goodCanvasMerge(twice, twice, "{}") || !goodCanvasMerge(twice, "{}", twice) {
		t.Error("an id twice")
	}
}

// Inserting a template writes the whole note: the text the file got since it
// was opened stays.
func TestTemplateInsertKeepsAChangeOnDisk(t *testing.T) {
	const tpl = "Modelos/simples.md"
	setup := func(t *testing.T) (Model, string, string) {
		dir := tplVault(t)
		file := filepath.Join(dir, "alvo.md")
		mustWrite(t, file, "---\nid: alvo\ntitle: Alvo\n---\n\num\n\ndois\n\ntres\n")
		mustWrite(t, filepath.Join(dir, filepath.FromSlash(tpl)), "do modelo\n")
		m := newTreeModel(t, dir)
		return openNamed(t, m, "Alvo"), dir, file
	}
	t.Run("merged", func(t *testing.T) {
		m, dir, file := setup(t)
		mustWrite(t, file, strings.Replace(readFile(t, file), "um", "um, deles", 1))
		m, _ = m.templateInsert(m.ws.focus.buf, tpl, vim.Pos{}, false)
		got := readFile(t, file)
		if !strings.Contains(got, "um, deles") || !strings.Contains(got, "do modelo") || len(conflictCopies(t, dir)) != 0 {
			t.Fatalf("copies %v, file:\n%s", conflictCopies(t, dir), got)
		}
	})
	t.Run("both kept", func(t *testing.T) {
		m, dir, file := setup(t)
		b := m.ws.focus.buf
		b.eng.SetText(strings.Replace(b.eng.Text(), "um", "meu", 1))
		disk := strings.Replace(readFile(t, file), "um", "deles", 1)
		mustWrite(t, file, disk)
		m.templateInsert(b, tpl, vim.Pos{}, false)
		copies := conflictCopies(t, dir)
		if readFile(t, file) != disk || len(copies) != 1 || !strings.Contains(readFile(t, copies[0]), "meu") {
			t.Fatalf("copies %v, file:\n%s", copies, readFile(t, file))
		}
	})
}

// A note of the project saved by another program between the read and the
// write of a board action: the action stops before its first write.
func TestProjectOpStopsWhenANoteChangedMeanwhile(t *testing.T) {
	dir := projectVault(t)
	m := newTreeModel(t, dir)
	m = openNamed(t, m, "Backlog")
	issue, board := filepath.Join(dir, "notas", "APP-1 Login.md"), filepath.Join(dir, "backlog.md")
	before, theirs := readFile(t, board), readFile(t, issue)+"\ndeles\n"
	seed := projectOpSeed
	t.Cleanup(func() { projectOpSeed = seed })
	projectOpSeed = func() string { // called after the notes were read
		if err := os.WriteFile(issue, []byte(theirs), 0o644); err != nil {
			t.Error(err)
		}
		return seed()
	}
	m.ws.focus.bcol, m.ws.focus.bcard = 0, 0
	m = keys(t, m, "L")
	if readFile(t, issue) != theirs || readFile(t, board) != before {
		t.Fatalf("issue:\n%s\nboard:\n%s", readFile(t, issue), readFile(t, board))
	}
	if want := i18n.T(i18n.ProjNoteChanged, "APP-1 Login.md"); !strings.Contains(m.toastMsg+m.statusMsg, want) {
		t.Fatalf("toast %q, status %q", m.toastMsg, m.statusMsg)
	}
}

// The issue's note became a link out of the book, with the same text, between
// the read and the write: the board, written first, stays as it was too.
func TestProjectOpChecksEveryPathBeforeTheFirstWrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require admin on Windows")
	}
	dir := projectVault(t)
	m := openNamed(t, newTreeModel(t, dir), "Backlog")
	issue, board := filepath.Join(dir, "notas", "APP-1 Login.md"), filepath.Join(dir, "backlog.md")
	outside := filepath.Join(t.TempDir(), "fora.md")
	before, text := readFile(t, board), readFile(t, issue)
	mustWrite(t, outside, text)
	seed := projectOpSeed
	t.Cleanup(func() { projectOpSeed = seed })
	projectOpSeed = func() string { // called after the notes were read
		if err := errors.Join(os.Remove(issue), os.Symlink(outside, issue)); err != nil {
			t.Error(err)
		}
		return seed()
	}
	m.ws.focus.bcol, m.ws.focus.bcard = 0, 0
	m = keys(t, m, "L")
	if readFile(t, outside) != text || readFile(t, board) != before {
		t.Fatalf("outside:\n%s\nboard:\n%s", readFile(t, outside), readFile(t, board))
	}
	if !strings.Contains(m.toastMsg, "fora do livro") {
		t.Fatalf("toast %q", m.toastMsg)
	}
}

// A write that fails halfway: undo has the notes that changed, not the others.
func TestProjectOpThatFailsHalfway(t *testing.T) {
	dir := projectVault(t)
	m := openNamed(t, newTreeModel(t, dir), "Backlog")
	files := []string{filepath.Join(dir, "backlog.md"), filepath.Join(dir, "notas", "APP-1 Login.md")}
	before := map[string]string{}
	for _, f := range files {
		before[f] = readFile(t, f)
	}
	t.Cleanup(func() { opWrite = atomicWrite })
	var tried []string
	opWrite = func(path string, data []byte) error {
		if tried = append(tried, path); len(tried) == 2 {
			return errors.New("disk full")
		}
		return atomicWrite(path, data)
	}
	p := m.ws.focus
	addr := opsCardAddr(p, p.board(), 0, 0)
	var rec []fileChange
	m.opRec = &rec
	_, err := m.runProjectOp(".", "issue.move", map[string]any{
		"card": addr, "from": "backlog.md", "to_lane": map[string]any{"title": "Pronto", "i": 1}, "to_index": 0})
	if err == nil || !strings.HasPrefix(err.Error(), "disk full") || len(tried) != 2 || !strings.Contains(err.Error(), filepath.Base(tried[0])) {
		t.Fatalf("err %v, tried %v", err, tried)
	}
	if len(rec) != 1 || rec[0].abs != tried[0] || rec[0].before != before[tried[0]] || rec[0].after != readFile(t, tried[0]) {
		t.Fatalf("recorded %+v", rec)
	}
	if readFile(t, tried[1]) != before[tried[1]] {
		t.Fatal("the other note changed")
	}
}

// The board the person sees is not the one on the disk and the two do not
// merge: the action would be on another board than theirs.
func TestProjectOpStopsWhenTheBoardIsOnlyInACopy(t *testing.T) {
	dir := projectVault(t)
	m := openNamed(t, newTreeModel(t, dir), "Backlog")
	issue, board := filepath.Join(dir, "notas", "APP-1 Login.md"), filepath.Join(dir, "backlog.md")
	b, was := m.ws.focus.buf, readFile(t, issue)
	b.eng.SetText(strings.Replace(b.eng.Text(), "## Pronto", "## Meu", 1))
	theirs := strings.Replace(readFile(t, board), "## Pronto", "## Deles", 1)
	mustWrite(t, board, theirs)
	m.ws.focus.bcol, m.ws.focus.bcard = 0, 0
	m = keys(t, m, "L")
	if readFile(t, board) != theirs || readFile(t, issue) != was || len(conflictCopies(t, dir)) != 1 {
		t.Fatalf("copies %v, board:\n%s\nissue:\n%s", conflictCopies(t, dir), readFile(t, board), readFile(t, issue))
	}
	if !strings.Contains(m.toastMsg, ".conflict-") {
		t.Fatalf("toast %q", m.toastMsg)
	}
}

// The file went away, as when the access to the note ends, with unsaved edits in
// the editor: it comes back with its header, so it is never taken for a new note.
func TestANoteWhoseFileIsGoneKeepsItsHeader(t *testing.T) {
	const head = "---\nid: n0op\ntitle: Nota\nlumi: x\n---\n\n"
	insert := func(t *testing.T, m Model, b *noteBuffer) Model {
		m, _ = m.templateInsert(b, "modelos/t.md", vim.Pos{}, false)
		return m
	}
	save := func(_ *testing.T, m Model, _ *noteBuffer) Model { return autosaved(m) }
	for name, c := range map[string]struct {
		head string
		do   func(*testing.T, Model, *noteBuffer) Model
	}{
		"autosave":          {head, save},
		"template":          {head, insert},
		"no header, always": {"", save},
	} {
		t.Run(name, func(t *testing.T) {
			dir := notesVault(t)
			file := filepath.Join(dir, "nota.md")
			mustMkdir(t, filepath.Join(dir, "modelos"))
			mustWrite(t, filepath.Join(dir, "modelos", "t.md"), "do modelo\n")
			mustWrite(t, file, c.head+"corpo\n")
			m := openNamed(t, newTreeModel(t, dir), "Nota")
			b := m.ws.focus.buf
			b.eng.SetText("corpo meu")
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			c.do(t, m, b)
			if got := readFile(t, file); strings.Contains(got, "do modelo") != (name == "template") || !strings.HasPrefix(got, c.head+"corpo meu\n") || strings.Count(got, "---") != strings.Count(c.head, "---") {
				t.Fatalf("%q", got)
			}
		})
	}
	// a header written by somebody else meanwhile is the one that counts
	t.Run("the last one seen", func(t *testing.T) {
		dir := notesVault(t)
		file := filepath.Join(dir, "nota.md")
		mustWrite(t, file, head+"corpo\n")
		m := openNamed(t, newTreeModel(t, dir), "Nota")
		b := m.ws.focus.buf
		newer := strings.Replace(head, "n0op", "n0novo", 1)
		mustWrite(t, file, newer+"corpo\n")
		m.reloadBuffer(b.path)
		b.eng.SetText("corpo meu")
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		autosaved(m)
		if got := readFile(t, file); got != newer+"corpo meu\n" {
			t.Fatalf("%q", got)
		}
	})
}

// boundTo is a manager with the bound book "b" at dir, whose cache has what put
// writes in it.
func boundTo(t *testing.T, dir string, put func(*feed.BookCache)) *feed.Manager {
	t.Helper()
	b := books.Book{ID: "b", Name: "Livro", Kind: books.KindBound, ServerURL: "https://s.example", Account: "ana", VaultID: "v", Path: dir}
	reg := &books.Registry{}
	reg.Add(b)
	mgr := feed.NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	cache := t.TempDir()
	mgr.SetCacheDir(cache)
	c := feed.LoadCache(cache, b.ID, b.VaultID, b.ServerURL)
	put(c)
	if err := c.Save(cache, b.ID); err != nil {
		t.Fatal(err)
	}
	return mgr
}

// An open note this account does not see any more, without an id in its header,
// is written again: its mark follows the text, and the editor says so.
func TestAHiddenNoteWrittenAgainIsMarked(t *testing.T) {
	dir := notesVault(t)
	file := filepath.Join(dir, "nota.md")
	mustWrite(t, file, "corpo\n")
	t.Cleanup(resetRestrictedState)
	m := openNamed(t, newTreeModel(t, dir), "Nota")
	m.bookMgr, m.activeBookID = boundTo(t, dir, func(c *feed.BookCache) {
		c.Unsynced = map[string]feed.UnsyncedNote{"outro": {Reason: feed.UnsyncedHidden, Hashes: []string{feed.BodyHash("corpo")}}}
	}), "b"
	m.edits.follow(&m)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	for i, text := range []string{"corpo meu", "corpo meu, de novo"} {
		m.ws.focus.buf.eng.SetText(text)
		m = autosaved(m)
		if got := m.bookMgr.UnsyncedPaths("b"); len(got) != 1 || got[0] != "nota.md" || !isLostNote(dir, file) {
			t.Fatalf("save %d: %v", i, got)
		}
		// the text of this save is known now: another file with it is the same note
		if !m.bookMgr.Wrote("b", feed.Wrote{Path: "nota.md", Was: text, Now: text}) {
			t.Fatalf("save %d: the text is not known", i)
		}
	}
	if m.bookMgr.Wrote("b", feed.Wrote{Path: "two.md", Was: "outra coisa", Now: "nova"}) {
		t.Fatal("a note of its own")
	}
}

// A header typed into a hidden note, with an id or without: its text of now is
// known, so that it does not go out from another file.
func TestAHeaderTypedIntoAHiddenNoteKeepsItsMark(t *testing.T) {
	for _, head := range []string{"title: Nota", "id: novo\ntitle: Nota"} {
		dir := notesVault(t)
		mustWrite(t, filepath.Join(dir, "nota.md"), "corpo\n")
		t.Cleanup(resetRestrictedState)
		m := openNamed(t, newTreeModel(t, dir), "Nota")
		m.bookMgr, m.activeBookID = boundTo(t, dir, func(c *feed.BookCache) {
			c.Unsynced = map[string]feed.UnsyncedNote{"nota": {Path: "nota.md", Reason: feed.UnsyncedHidden, Hashes: []string{feed.BodyHash("corpo")}}}
		}), "b"
		m.edits.follow(&m)
		m.ws.focus.buf.eng.SetText("---\n" + head + "\n---\n\ncorpo meu")
		m.saveBuffer(m.ws.focus.buf)
		if m.ws.focus.buf.head == "" {
			t.Fatal("setup: the header was not taken")
		}
		if !m.bookMgr.Wrote("b", feed.Wrote{Path: "nota.md", Was: "corpo meu", Now: "corpo meu"}) {
			t.Fatalf("%q: the text is not known", head)
		}
	}
}

// Somebody moved the open note and changed it: unsaved edits go to the file that
// has it now, and no second file with its id is written at the old path.
func TestAMovedNoteIsFollowed(t *testing.T) {
	const head = "---\nid: n0op\ntitle: Nota\n---\n\n"
	const text = "um\n\ndois\n\ntres\n"
	setup := func(t *testing.T) (m Model, dir, old, now string) {
		dir = notesVault(t)
		old, now = filepath.Join(dir, "nota.md"), filepath.Join(dir, "sub", "b.md")
		mustWrite(t, old, head+text)
		m = openNamed(t, newTreeModel(t, dir), "Nota")
		b := m.ws.focus.buf
		b.eng.SetText(strings.Replace(b.eng.Text(), "tres", "tres meu", 1))
		if err := errors.Join(os.MkdirAll(filepath.Dir(now), 0o755), os.Rename(old, now)); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, now, head+strings.Replace(text, "um", "um deles", 1))
		return m, dir, old, now
	}
	check := func(t *testing.T, dir, old, now, want string) {
		t.Helper()
		if _, err := os.Stat(old); err == nil {
			t.Fatal("a second file at the old path")
		}
		if got := readFile(t, now); got != head+want || len(conflictCopies(t, dir))+len(conflictCopies(t, filepath.Dir(now))) != 0 {
			t.Fatalf("%q", got)
		}
	}
	const both = "um deles\n\ndois\n\ntres meu\n"
	t.Run("autosave", func(t *testing.T) {
		m, dir, old, now := setup(t)
		m = autosaved(m)
		check(t, dir, old, now, both)
		b := m.ws.focus.buf
		if b.path != now || m.ws.bufs[now] != b || m.ws.bufs[old] != nil || b.dirty() || b.note.Path != now || !strings.Contains(m.statusMsg, "sub/b.md") {
			t.Fatalf("buffer at %s, status %q", b.path, m.statusMsg)
		}
		b.eng.SetText(strings.Replace(b.eng.Text(), "dois", "dois meu", 1))
		autosaved(m)
		check(t, dir, old, now, strings.Replace(both, "dois", "dois meu", 1))
	})
	t.Run("open in its new place too", func(t *testing.T) {
		m, dir, old, now := setup(t)
		first := m.ws.focus
		n, err := filesystem.ReadNote(now)
		if err != nil {
			t.Fatal(err)
		}
		m.openNoteIn(n, "vsplit")
		other := m.ws.focus.buf
		if other == first.buf {
			t.Fatal("setup: one buffer")
		}
		m.saveBuffer(first.buf)
		check(t, dir, old, now, both)
		if b := first.buf; m.ws.focus.buf != b || m.ws.bufs[now] != b || m.ws.bufs[old] != nil || b.eng.Text() != strings.TrimSpace(both) || b.dirty() {
			t.Fatalf("%q, dirty %v", b.eng.Text(), b.dirty())
		}
	})
	// split opens the note at its new place, beside the one with the edits
	split := func(t *testing.T, m *Model, now string) (first, second *notePane) {
		t.Helper()
		first = m.ws.focus
		n, err := filesystem.ReadNote(now)
		if err != nil {
			t.Fatal(err)
		}
		m.openNoteIn(n, "vsplit")
		return first, m.ws.focus
	}
	t.Run("while typing in it", func(t *testing.T) {
		m, dir, old, now := setup(t)
		first, second := split(t, &m, now)
		m.setFocus(first)
		m = keys(t, m, "i", "G", "A")
		m = autosaved(m)
		check(t, dir, old, now, both)
		m = typeText(t, m, "dd")
		const want = "um deles\n\ndois\n\ntres meudd\n"
		if b := m.ws.focus.buf; m.ws.focus != first || second.buf != b || b.eng.Mode() != vim.ModeInsert || b.eng.Text() != strings.TrimSpace(want) {
			t.Fatalf("mode %v, %q", b.eng.Mode(), b.eng.Text())
		}
		autosaved(m)
		check(t, dir, old, now, want)
	})
	t.Run("while typing in the other pane", func(t *testing.T) {
		m, dir, old, now := setup(t)
		first, second := split(t, &m, now)
		b := first.buf
		m = typeText(t, keys(t, m, "i", "g", "g", "I"), "x")
		tick := func() {
			next, _ := m.Update(autosaveMsg{path: b.path, seq: b.editSeq})
			m = next.(Model)
		}
		tick()
		if second.buf == b || second.buf.eng.Mode() != vim.ModeInsert || b.path != old || !b.dirty() {
			t.Fatal("the pane being typed in got another buffer")
		}
		m = keys(t, m, "esc")
		tick()
		if second.buf != b || m.ws.focus != second || b.eng.Cursor().Line != 0 {
			t.Fatalf("cursor %v", b.eng.Cursor())
		}
		check(t, dir, old, now, "x"+both)
	})
	// a buffer in a pane is always the one the saves know
	known := func(t *testing.T, m Model, now string) {
		t.Helper()
		b := m.ws.focus.buf
		if m.ws.bufs[now] != b || len(m.ws.bufs) != 1 || b.eng.Text() != strings.TrimSpace(both) {
			t.Fatalf("%d buffers, %q", len(m.ws.bufs), b.eng.Text())
		}
	}
	t.Run("opened over it", func(t *testing.T) {
		m, dir, old, now := setup(t)
		n, err := filesystem.ReadNote(now)
		if err != nil {
			t.Fatal(err)
		}
		m.openNoteIn(n, "replace")
		check(t, dir, old, now, both)
		known(t, m, now)
	})
	t.Run("its pane closes", func(t *testing.T) {
		m, dir, old, now := setup(t)
		first, _ := split(t, &m, now)
		m.setFocus(first)
		m.closePane()
		check(t, dir, old, now, both)
		known(t, m, now)
	})
	t.Run("only the other pane stays", func(t *testing.T) {
		m, dir, old, now := setup(t)
		split(t, &m, now)
		m.onlyPane()
		check(t, dir, old, now, both)
		known(t, m, now)
	})
	// a second file with the id, first in the order of the folders
	copied := func(t *testing.T, dir string) string {
		t.Helper()
		f := filepath.Join(dir, "backup", "nota.md")
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, f, head+text)
		return f
	}
	t.Run("a copy too, and the last sync knows which", func(t *testing.T) {
		m, dir, old, now := setup(t)
		backup := copied(t, dir)
		m.bookMgr, m.activeBookID = boundTo(t, dir, func(c *feed.BookCache) {
			c.Notes["n0op"] = feed.NoteEntry{Path: "sub/b.md"}
		}), "b"
		m.edits.follow(&m)
		m.saveBuffer(m.ws.focus.buf)
		check(t, dir, old, now, both)
		if readFile(t, backup) != head+text {
			t.Fatal("the copy was written")
		}
	})
	t.Run("a copy too, and nobody knows", func(t *testing.T) {
		m, dir, old, now := setup(t)
		backup, before := copied(t, dir), readFile(t, now)
		m = autosaved(m)
		if readFile(t, backup) != head+text || readFile(t, now) != before {
			t.Fatal("one of them was taken for the note")
		}
		if got := readFile(t, old); got != head+strings.Replace(text, "tres", "tres meu", 1) || m.ws.focus.buf.dirty() || m.toastMsg != i18n.T(i18n.CoreNoteSeveral, "nota.md") {
			t.Fatalf("%q, toast %q", got, m.toastMsg)
		}
	})
	t.Run("back at its old path meanwhile", func(t *testing.T) {
		m, _, old, now := setup(t)
		before := readFile(t, now)
		t.Cleanup(func() { afterWalk = func() {} })
		afterWalk = func() { mustWrite(t, old, head+strings.Replace(text, "um", "um de volta", 1)) }
		m = autosaved(m)
		if got := readFile(t, old); got != head+"um de volta\n\ndois\n\ntres meu\n" || readFile(t, now) != before || m.ws.focus.buf.path != old {
			t.Fatalf("%q", got)
		}
	})
	t.Run("after a panic", func(t *testing.T) {
		m, dir, old, now := setup(t)
		before := readFile(t, now)
		var out bytes.Buffer
		(&Edits{ws: m.ws, root: m.rootDir}).Flush(&out, true)
		if kept := namedFile(t, out.String()); readFile(t, kept) != before {
			t.Fatalf("kept %q", readFile(t, kept))
		}
		check(t, dir, old, now, both)
	})
	t.Run("at the end", func(t *testing.T) {
		m, dir, old, now := setup(t)
		(&Edits{ws: m.ws, root: m.rootDir}).Flush(io.Discard, false)
		check(t, dir, old, now, both)
	})
	t.Run("at the end, typing in the other pane", func(t *testing.T) {
		m, dir, old, now := setup(t)
		split(t, &m, now)
		m = typeText(t, keys(t, m, "i", "g", "g", "I"), "x")
		(&Edits{ws: m.ws, root: m.rootDir}).Flush(io.Discard, false)
		check(t, dir, old, now, "x"+both)
	})
	t.Run("a panic leaves the feed alone", func(t *testing.T) { // it may have left it locked
		m, _, _, _ := setup(t)
		e := &Edits{ws: m.ws, root: m.rootDir, book: "b", mgr: boundTo(t, m.rootDir, func(*feed.BookCache) {})}
		var out bytes.Buffer
		e.Flush(&out, true)
		namedFile(t, out.String())
		if e.mgr != nil {
			t.Fatal("it is asked after a panic")
		}
	})
	t.Run("half a command in the other pane", func(t *testing.T) {
		m, dir, old, now := setup(t)
		first, second := split(t, &m, now)
		b := first.buf
		m = keys(t, m, "i", "esc", "d")
		m.saveBuffer(b)
		if second.buf == b || b.path != old {
			t.Fatal("the pane with half a command got another buffer")
		}
		m = keys(t, m, "esc")
		m.saveBuffer(b)
		check(t, dir, old, now, both)
	})
	t.Run("a link to it too", func(t *testing.T) {
		m, dir, old, now := setup(t)
		if err := os.Symlink("b.md", filepath.Join(filepath.Dir(now), "z.md")); err != nil {
			t.Skip(err)
		}
		b := m.ws.focus.buf
		autosaved(m)
		check(t, dir, old, now, both)
		if b.path != now {
			t.Fatalf("buffer at %s", b.path)
		}
	})
	// two more panes show the note at its new place, one of them with the focus
	t.Run("the cursors of the other panes", func(t *testing.T) {
		for _, typing := range []bool{false, true} {
			m, dir, old, now := setup(t)
			theirs := strings.Replace(text, "tres", "tres deles", 1)
			mustWrite(t, now, head+theirs)
			first, second := split(t, &m, now)
			_, third := split(t, &m, now)
			b := first.buf
			b.eng.Replace(strings.TrimSpace(text)) // no older step: its "tres meu" is where theirs is
			b.eng.SetText("novo\nnovo dois\n" + strings.TrimSpace(text))
			third.buf.eng.SetCursor(vim.Pos{Line: 4})
			third.buf.eng.Top = 1
			if typing {
				m.setFocus(first) // third keeps its own cursor
				b.eng.FeedKeys("i")
				b.eng.SetCursor(vim.Pos{Line: 1, Col: 2})
			}
			second.cur, second.top = vim.Pos{Line: 2}, 1
			m.saveBuffer(b)
			check(t, dir, old, now, "novo\nnovo dois\n"+theirs)
			if second.buf != b || third.buf != b || second.cur != (vim.Pos{Line: 4}) || second.top != 3 {
				t.Fatalf("typing %v: second at %v, top %d", typing, second.cur, second.top)
			}
			cur, top := third.cur, third.top
			if !typing {
				cur, top = b.eng.Cursor(), b.eng.Top
			} else if b.eng.Mode() != vim.ModeInsert || b.eng.Cursor() != (vim.Pos{Line: 1, Col: 2}) {
				t.Fatalf("typing went on in mode %v at %v", b.eng.Mode(), b.eng.Cursor())
			}
			if cur != (vim.Pos{Line: 6}) || top != 3 {
				t.Fatalf("typing %v: third at %v, top %d", typing, cur, top)
			}
			b.eng.FeedKeys("<Esc>u")
			if got := b.eng.Text(); got != strings.TrimSpace(theirs) {
				t.Fatalf("typing %v: undone to %q", typing, got)
			}
		}
	})
	t.Run("half a command left in it", func(t *testing.T) {
		m, _, _, now := setup(t)
		first, second := split(t, &m, now)
		b := first.buf
		m.setFocus(first)
		b.eng.FeedKeys("d")
		m.setFocus(second) // a click, which ends no command
		if b.eng.Pending() == "" {
			t.Fatal("setup: no command is waiting")
		}
		m.saveBuffer(b)
		b.eng.FeedKeys("w")
		if got := b.eng.Text(); second.buf != b || got != strings.TrimSpace(both) {
			t.Fatalf("%q", got)
		}
	})
	t.Run("the other text is only in a copy", func(t *testing.T) {
		m, dir, old, now := setup(t)
		first, second := split(t, &m, now)
		second.buf.eng.SetText(strings.Replace(second.buf.eng.Text(), "um deles", "um outro", 1))
		mustWrite(t, now, head+strings.Replace(text, "um", "um novo", 1))
		_, ok := m.saveDone(first.buf, "feito")
		if _, err := os.Stat(old); ok || err == nil || len(conflictCopies(t, filepath.Dir(now)))+len(conflictCopies(t, dir)) != 1 {
			t.Fatalf("done %v, old path %v, status %q", ok, err, m.statusMsg)
		}
	})
	t.Run("its owner follows", func(t *testing.T) {
		m, _, _, _ := setup(t)
		b := m.ws.focus.buf
		b.owner = &notestate.Key{Note: "nota.md"}
		autosaved(m)
		if b.owner.Note != "sub/b.md" {
			t.Fatalf("%+v", b.owner)
		}
	})
	t.Run("a template, and it is back meanwhile", func(t *testing.T) {
		m, dir, old, now := setup(t)
		mustMkdir(t, filepath.Join(dir, "modelos"))
		mustWrite(t, filepath.Join(dir, "modelos", "t.md"), "do modelo\n")
		walked := afterWalk
		t.Cleanup(func() { afterWalk = walked })
		afterWalk = func() {
			afterWalk = walked
			if err := os.Rename(now, old); err != nil {
				t.Error(err)
			}
		}
		b := m.ws.focus.buf
		m, _ = m.templateInsert(b, "modelos/t.md", vim.Pos{}, false)
		if got := readFile(t, old); b.path != old || !strings.Contains(got, "um deles") || !strings.Contains(got, "tres meu") || !strings.Contains(got, "do modelo") {
			t.Fatalf("%q, buffer at %s", got, b.path)
		}
	})
	t.Run("the same line changed", func(t *testing.T) {
		m, dir, old, now := setup(t)
		theirs := head + strings.Replace(text, "tres", "tres deles", 1)
		mustWrite(t, now, theirs)
		autosaved(m)
		if _, err := os.Stat(old); err == nil || readFile(t, now) != theirs || len(conflictCopies(t, filepath.Dir(now)))+len(conflictCopies(t, dir)) != 1 {
			t.Fatalf("old path %v, %q", err, readFile(t, now))
		}
	})
}

// A card moved on a project board, and only one of the two notes could be
// written: the notice names it, and `u` takes it back, also at the second try.
func TestUndoOfAMoveThatStoppedMidway(t *testing.T) {
	dir := projectVault(t)
	m := openNamed(t, newTreeModel(t, dir), "Backlog")
	files := []string{filepath.Join(dir, "backlog.md"), filepath.Join(dir, "notas", "APP-1 Login.md")}
	before := map[string]string{}
	for _, f := range files {
		before[f] = readFile(t, f)
	}
	t.Cleanup(func() { opWrite = atomicWrite })
	failAt := func(k int) {
		n := 0
		opWrite = func(path string, data []byte) error {
			if n++; n == k {
				return errors.New("disk full")
			}
			return atomicWrite(path, data)
		}
	}
	m.ws.focus.bcol, m.ws.focus.bcard = 0, 0
	failAt(2)
	m = keys(t, m, "L")
	var changed []string
	for _, f := range files {
		if readFile(t, f) != before[f] {
			changed = append(changed, filepath.Base(f))
		}
	}
	if len(changed) != 1 || !strings.Contains(m.toastMsg, "disk full") || !strings.Contains(m.toastMsg, changed[0]) {
		t.Fatalf("changed %v, toast %q", changed, m.toastMsg)
	}
	failAt(1)
	m = keys(t, m, "u")
	opWrite = atomicWrite
	m = keys(t, m, "u")
	for _, f := range files {
		if got := readFile(t, f); got != before[f] {
			t.Fatalf("%s:\n%s", f, got)
		}
	}
	if m.half != nil {
		t.Fatal("it can be undone twice")
	}
}

// An undo that stopped midway is finished by the next one, unless a note is
// neither as before nor as after.
func TestAStepIsFinishedByTheNextTry(t *testing.T) {
	dir := notesVault(t)
	m := newTreeModel(t, dir)
	a, b, c := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md"), filepath.Join(dir, "c.md")
	step := []fileChange{{abs: a, existed: true, before: "a1", after: "a2"}, {abs: b, existed: true, before: "b1", after: "b2"}, {abs: c, after: "c2"}}
	for _, s := range step {
		mustWrite(t, s.abs, s.after)
	}
	t.Cleanup(func() { opWrite = atomicWrite })
	opWrite = func(path string, data []byte) error {
		if path == a {
			return errors.New("disk full")
		}
		return atomicWrite(path, data)
	}
	if err := m.applyStep(step, false); err == nil || readFile(t, a) != "a2" || readFile(t, b) != "b1" {
		t.Fatalf("setup: %v", err)
	}
	opWrite = atomicWrite
	if err := m.applyStep(step, false); err != nil || readFile(t, a) != "a1" || readFile(t, b) != "b1" {
		t.Fatalf("%v, a %q", err, readFile(t, a))
	}
	if _, err := os.Stat(c); err == nil {
		t.Fatal("the new note is still there")
	}
	if err := m.applyStep(step, true); err != nil || readFile(t, a) != "a2" || readFile(t, b) != "b2" || readFile(t, c) != "c2" {
		t.Fatalf("redo: %v", err)
	}
	mustWrite(t, b, "deles")
	if err := m.applyStep(step, false); err == nil || readFile(t, a) != "a2" || readFile(t, b) != "deles" || readFile(t, c) != "c2" {
		t.Fatalf("a changed note: %v", err)
	}
}

// A step that wrote the same note twice, as one that moves two cards does.
func TestAStepWithTheSameNoteTwice(t *testing.T) {
	dir := notesVault(t)
	m := newTreeModel(t, dir)
	a := filepath.Join(dir, "a.md")
	step := []fileChange{{abs: a, existed: true, before: "1", after: "2"}, {abs: a, existed: true, before: "2", after: "3"}}
	for _, at := range []string{"3", "2", "1"} { // done, stopped midway, undone already
		mustWrite(t, a, at)
		if err := m.applyStep(step, false); err != nil || readFile(t, a) != "1" {
			t.Fatalf("undo from %s: %v, %q", at, err, readFile(t, a))
		}
	}
	for _, at := range []string{"1", "2", "3"} {
		mustWrite(t, a, at)
		if err := m.applyStep(step, true); err != nil || readFile(t, a) != "3" {
			t.Fatalf("redo from %s: %v, %q", at, err, readFile(t, a))
		}
	}
	mustWrite(t, a, "deles")
	if err := m.applyStep(step, false); err == nil || readFile(t, a) != "deles" {
		t.Fatal("somebody else's text was taken")
	}
}

// The open note was moved to a restricted folder, which gave it another id, and
// changed there, all in one pass: the unsaved text goes to it, under the new
// header, and nothing is left where it was. A note without a header too: only its
// old path says which one it was.
func TestANoteMovedWithANewIDIsFollowed(t *testing.T) {
	for name, plain := range map[string]bool{"header": false, "no header": true} {
		t.Run(name, func(t *testing.T) { followsANewID(t, plain) })
	}
}

// The server's file has no header either: the moved one is known by the sync only.
func TestAMovedNoteWithoutAHeaderIsFollowed(t *testing.T) {
	t.Run("open before", func(t *testing.T) { followsWithoutAHeader(t, true) })
	// a later note at the free path: the record is not about it
	t.Run("open after", func(t *testing.T) { followsWithoutAHeader(t, false) })
}

func followsWithoutAHeader(t *testing.T, before bool) {
	dir, cache := t.TempDir(), t.TempDir()
	old, now := filepath.Join(dir, "nota.md"), filepath.Join(dir, "sub", "nota.md")
	mustWrite(t, old, "um\n")
	n, err := filesystem.ReadNote(old)
	if err != nil {
		t.Fatal(err)
	}
	m := newTreeModel(t, dir)
	m.openNoteIn(n, "replace")
	moved := time.Now().Add(time.Second)
	if !before {
		moved = moved.Add(-time.Hour)
	}
	b := m.ws.focus.buf
	b.eng.SetText("um meu")
	mustMkdir(t, filepath.Dir(now))
	if err := os.Rename(old, now); err != nil {
		t.Fatal(err)
	}
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b", Name: "Livro", Kind: books.KindBound, ServerURL: "https://s.example", Account: "ana", VaultID: "v", Path: dir})
	m.bookMgr, m.activeBookID = feed.NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil), "b"
	m.bookMgr.SetCacheDir(cache)
	m.edits.follow(&m)
	c := feed.LoadCache(cache, "b", "v", "https://s.example")
	c.Notes["x"] = feed.NoteEntry{Path: "sub/nota.md", Hash: feed.BodyHash("um")}
	c.Moved = map[string]feed.MovedFile{"nota.md": {ID: "x", At: moved}}
	if err := c.Save(cache, "b"); err != nil {
		t.Fatal(err)
	}
	m = autosaved(m)
	if !before {
		if readFile(t, old) != "um meu\n" || readFile(t, now) != "um\n" || b.path != old {
			t.Fatalf("%q, buffer at %s", readFile(t, now), b.path)
		}
		return
	}
	if _, err := os.Stat(old); err == nil || readFile(t, now) != "um meu\n" || b.path != now {
		t.Fatalf("%q, buffer at %s", readFile(t, now), b.path)
	}
}

func followsANewID(t *testing.T, plain bool) {
	srv := fakeserver.New("v", "livro")
	t.Cleanup(srv.Close)
	cl, err := account.NewClient(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cl.SetToken("tok")
	dir, cache := t.TempDir(), t.TempDir()
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b", Name: "Livro", Kind: books.KindBound, ServerURL: srv.URL, Account: "ana", VaultID: "v", Path: dir})
	mgr := feed.NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	mgr.SetCacheDir(cache)
	syncer := func() *feed.Syncer {
		return &feed.Syncer{API: cl, VaultID: "v", Root: dir, Cache: feed.LoadCache(cache, "b", "v", srv.URL), Bases: feed.BasesFor(cache, "b")}
	}
	pass := func() {
		t.Helper()
		s := syncer()
		if _, err := s.CatchUp(context.Background(), cl); err != nil {
			t.Fatal(err)
		}
		if err := s.Cache.Save(cache, "b"); err != nil {
			t.Fatal(err)
		}
	}
	old, now := filepath.Join(dir, "nota.md"), filepath.Join(dir, "restrita", "nota.md")
	id := "n0op"
	if plain {
		id = "nota" // from the path
		mustWrite(t, old, "um\n\ndois\n\ntres\n")
	}
	srv.AddNote(id, "nota.md", "um\n\ndois\n\ntres")
	pass()
	n, err := filesystem.ReadNote(old)
	if err != nil {
		t.Fatal(err)
	}
	if filesystem.HasHeaderID(n) == plain {
		t.Fatalf("setup: %q", readFile(t, old))
	}
	m := newTreeModel(t, dir)
	m.openNoteIn(n, "replace")
	m.bookMgr, m.activeBookID = mgr, "b"
	m.edits.follow(&m)
	b := m.ws.focus.buf
	b.eng.SetText("um\n\ndois\n\ntres meu")
	srv.RekeyNote(id, "n0novo", "restrita/nota.md")
	srv.RemoteEdit("n0novo", "um deles\n\ndois\n\ntres")
	pass()
	if _, err := os.Stat(old); err == nil {
		t.Fatal("setup: the file is still at the old path")
	}
	m = autosaved(m)
	const both = "um deles\n\ndois\n\ntres meu"
	if got, err := filesystem.ReadNote(now); err != nil || filesystem.HasHeaderID(got) && got.ID != "n0novo" || got.Content != both || b.path != now || b.dirty() {
		t.Fatalf("%+v (%v), buffer at %s", got, err, b.path)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("a second file at the old path")
	}
	if _, err := syncer().Push(context.Background(), now); err != nil || srv.Text("n0novo") != both || len(srv.ImportedPaths()) != 0 {
		t.Fatalf("%v, server %q, imported %v", err, srv.Text("n0novo"), srv.ImportedPaths())
	}
	// the old path is free: a new note there is its own, open or not
	mustWrite(t, old, "outra nota\n")
	if n, err = filesystem.ReadNote(old); err != nil {
		t.Fatal(err)
	}
	m.openNoteIn(n, "vsplit")
	m.ws.focus.buf.eng.SetText("outra nota, minha")
	m = autosaved(m)
	if got, err := filesystem.ReadNote(old); err != nil || got.Content != "outra nota, minha" || m.ws.focus.buf.path != old {
		t.Fatalf("%+v, %v", got, err)
	}
}

// The card's own note is open with edits that do not merge with the disk: the
// move would be written over a text the person has not seen.
func TestProjectOpStopsWhenTheCardIsOnlyInACopy(t *testing.T) {
	dir := projectVault(t)
	m := openNamed(t, newTreeModel(t, dir), "Backlog")
	board := m.ws.focus
	issue, file := filepath.Join(dir, "notas", "APP-1 Login.md"), filepath.Join(dir, "backlog.md")
	n, err := filesystem.ReadNote(issue)
	if err != nil {
		t.Fatal(err)
	}
	was := readFile(t, file)
	m.openNoteIn(n, "vsplit")
	b := m.ws.focus.buf
	b.eng.SetText("meu\n" + b.eng.Text())
	theirs := readFile(t, issue)
	i := strings.LastIndex(theirs, "---\n") + 4
	theirs = theirs[:i] + "deles\n" + theirs[i:]
	mustWrite(t, issue, theirs)
	m.setFocus(board)
	board.bcol, board.bcard = 0, 0
	m = keys(t, m, "L")
	if readFile(t, file) != was || readFile(t, issue) != theirs || len(conflictCopies(t, filepath.Dir(issue))) != 1 {
		t.Fatalf("copies %v, board:\n%s\nissue:\n%s", conflictCopies(t, filepath.Dir(issue)), readFile(t, file), readFile(t, issue))
	}
}

// A note whose file is gone comes back with the header it had, so a second one
// typed at its top is text: the autosave does not wait for it.
func TestAHeaderIsNotWaitedForWhenTheNoteHadOne(t *testing.T) {
	for head, want := range map[string]bool{"": true, "---\nid: a\ntitle: Nota\n---\n\n": false} {
		dir := notesVault(t)
		file := filepath.Join(dir, "nota.md")
		mustWrite(t, file, head+"corpo\n")
		m := openNamed(t, newTreeModel(t, dir), "Nota")
		p := m.ws.focus
		p.view = viewSource
		p.buf.eng.SetText("---\ntags: [a]\n---\n\ncorpo")
		p.buf.eng.SetCursor(vim.Pos{Line: 1})
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if got := m.typingHeader(p.buf); got != want {
			t.Errorf("header %q: waits %v", head, got)
		}
	}
}

// The board changes at a try that stops midway: the next one still finishes it.
// After an edit of the person's own, `u` is that edit's.
func TestTheHalfOpIsTheBoardsLastChange(t *testing.T) {
	dir := notesVault(t)
	file, other := filepath.Join(dir, "nota.md"), filepath.Join(dir, "outra.md")
	mustWrite(t, file, "depois\n")
	mustWrite(t, other, "depois\n")
	m := openNamed(t, newTreeModel(t, dir), "Nota")
	b := m.ws.focus.buf
	step := []fileChange{{abs: other, existed: true, before: "antes\n", after: "depois\n"}, {abs: file, existed: true, before: "antes\n", after: "depois\n"}}
	t.Cleanup(func() { opWrite = atomicWrite })
	opWrite = func(path string, data []byte) error {
		if path == other {
			return errors.New("disk full")
		}
		return atomicWrite(path, data)
	}
	m.half = &halfOp{step, b, b.eng.Gen()}
	if _, ok := m.undoHalf(b); !ok || b.eng.Text() != "antes" || m.half == nil {
		t.Fatalf("setup: %v, %q", ok, b.eng.Text())
	}
	opWrite = atomicWrite
	if _, ok := m.undoHalf(b); !ok || readFile(t, other) != "antes\n" || m.half != nil {
		t.Fatalf("second try %v, %q", ok, readFile(t, other))
	}
	m.half = &halfOp{step, b, b.eng.Gen()}
	b.eng.SetText("antes, meu")
	if _, ok := m.undoHalf(b); ok || b.eng.Text() != "antes, meu" {
		t.Fatal("it took back more than the last change")
	}
}

// The same as TestAHiddenNoteWrittenAgainIsMarked, known by its id: the mark had
// no file and gets this one, whatever the text says.
func TestAHiddenNoteWithAnIDWrittenAgainGetsItsFile(t *testing.T) {
	dir := notesVault(t)
	file := filepath.Join(dir, "nota.md")
	mustWrite(t, file, "---\nid: n0op\ntitle: Nota\n---\n\ncorpo\n")
	t.Cleanup(resetRestrictedState)
	m := openNamed(t, newTreeModel(t, dir), "Nota")
	m.bookMgr, m.activeBookID = boundTo(t, dir, func(c *feed.BookCache) {
		c.Unsynced = map[string]feed.UnsyncedNote{"n0op": {Reason: feed.UnsyncedHidden}}
	}), "b"
	m.edits.follow(&m)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	m.ws.focus.buf.eng.SetText("corpo meu")
	m = autosaved(m)
	if got := m.bookMgr.UnsyncedPaths("b"); len(got) != 1 || got[0] != "nota.md" || !isLostNote(dir, file) {
		t.Fatalf("%v", got)
	}
}

// The sync gave the path of an open note, which this account no longer sees, to a
// new one from the same template: nothing of the first goes to the second, neither
// by a save nor by a step back.
func TestAnotherNoteAtThePathOfAnOpenOne(t *testing.T) {
	const body = "## Pauta\n\n- itens\n\n## Notas"
	const newHead = "---\nid: n2\ntitle: Nova\n---\n\n"
	freed := func(d time.Duration) func(*feed.BookCache) {
		return func(c *feed.BookCache) { c.Freed = map[string]time.Time{"nota.md": time.Now().Add(d)} }
	}
	for name, c := range map[string]struct {
		head, now string // of the open note, and of the file after the sync
		put       func(*feed.BookCache)
		same      bool // the note of the buffer is the one that is there
	}{
		"another id":          {"---\nid: n1\ntitle: Segredo\n---\n\n", newHead, func(*feed.BookCache) {}, false},
		"no id there":         {"---\nid: n1\ntitle: Segredo\n---\n\n", "", freed(0), false},
		"no id, freed since":  {"", newHead, freed(0), false},
		"no id, freed before": {"", newHead, freed(-time.Hour), true},
		"a new id of the same": {"---\nid: n1\ntitle: Nova\n---\n\n", newHead, func(c *feed.BookCache) {
			c.Aliases = map[string]string{"n1": "n2"}
			c.Notes["n2"] = feed.NoteEntry{Path: "nota.md", Header: true}
		}, true},
	} {
		theirs := c.now + body + "\n"
		open := func(t *testing.T) (Model, string, string) {
			dir := t.TempDir()
			file := filepath.Join(dir, "nota.md")
			mustWrite(t, file, c.head+body+"\n")
			n, err := filesystem.ReadNote(file)
			if err != nil {
				t.Fatal(err)
			}
			m := newTreeModel(t, dir)
			m.openNoteIn(n, "replace")
			m.bookMgr, m.activeBookID = boundTo(t, dir, func(*feed.BookCache) {}), "b"
			m.edits.follow(&m)
			return m, dir, file
		}
		// swap is what the sync does
		swap := func(t *testing.T, m *Model, dir, file string) {
			mustWrite(t, file, theirs)
			m.bookMgr = boundTo(t, dir, c.put)
			m.edits.follow(m)
		}
		t.Run(name+", one line not saved", func(t *testing.T) {
			m, dir, file := open(t)
			b := m.ws.focus.buf
			b.eng.SetText(strings.Replace(body, "- itens", "- itens\n- demissao", 1))
			swap(t, &m, dir, file)
			m = autosaved(m)
			copies := conflictCopies(t, dir)
			if c.same {
				if len(copies) != 0 || !strings.Contains(readFile(t, file), "demissao") {
					t.Fatalf("copies %v, file\n%s", copies, readFile(t, file))
				}
				return
			}
			if readFile(t, file) != theirs || b.eng.Text() != body || b.dirty() || b.head != c.now || b.note.HadFrontmatter != (c.now != "") {
				t.Fatalf("file\n%s\nbuffer %q, head %q", readFile(t, file), b.eng.Text(), b.head)
			}
			if len(copies) != 1 {
				t.Fatalf("copies %v", copies)
			}
			if got := readFile(t, copies[0]); !strings.Contains(got, "demissao") || strings.Contains(got, "Nova") || strings.Contains(got, "id: n") {
				t.Fatalf("copy\n%s", got)
			}
			b.eng.FeedKeys("<Esc>u")
			if m = autosaved(m); readFile(t, file) != theirs || b.eng.Text() != body {
				t.Fatalf("after u: file\n%s\nbuffer %q", readFile(t, file), b.eng.Text())
			}
		})
		if c.same {
			continue
		}
		t.Run(name+", nothing unsaved and u", func(t *testing.T) {
			m, dir, file := open(t)
			b := m.ws.focus.buf
			for _, text := range []string{body + "\n\ndemissao", body} { // the template again, with steps to undo
				b.eng.SetText(text)
				m = autosaved(m)
			}
			swap(t, &m, dir, file)
			m.reloadBuffer(file)
			for range 2 {
				b.eng.FeedKeys("<Esc>u")
				m = autosaved(m)
			}
			if readFile(t, file) != theirs || b.eng.Text() != body || b.head != c.now || len(conflictCopies(t, dir)) != 0 {
				t.Fatalf("file\n%s\nbuffer %q, head %q, copies %v", readFile(t, file), b.eng.Text(), b.head, conflictCopies(t, dir))
			}
		})
	}
}

// A save changes what was typed and nothing else in the file.
func TestASaveKeepsTheRestOfTheFile(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"code first, hard break last": {"---\nid: a\n---\n\n    codigo\n\nfim  \n", "---\nid: a\n---\n\n    codigo\nnovo\n\nfim  \n"},
		"CRLF and BOM":                {"\ufeff---\r\nid: a\r\n---\r\n    codigo\r\n\r\nfim", "\ufeff---\r\nid: a\r\n---\r\n    codigo\r\nnovo\r\n\r\nfim"},
	} {
		dir := t.TempDir()
		file := filepath.Join(dir, "nota.md")
		mustWrite(t, file, c.in)
		n, err := filesystem.ReadNote(file)
		if err != nil {
			t.Fatal(err)
		}
		m := newTreeModel(t, dir)
		m.openNoteIn(n, "replace")
		b := m.ws.focus.buf
		b.eng.SetText(strings.Replace(b.eng.Text(), "codigo\n", "codigo\nnovo\n", 1))
		for range 2 { // the second finds its own text there
			m = autosaved(m)
			if got := readFile(t, file); got != c.want || b.dirty() || len(conflictCopies(t, dir)) != 0 {
				t.Fatalf("%s: %q\nwant %q", name, got, c.want)
			}
		}
	}
}
