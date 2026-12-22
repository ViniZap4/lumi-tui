package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/i18n"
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
