package feed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/filesystem"
)

// The header of a file that syncs belongs to the person: /diff carries only
// the body, so nothing a push does may touch another header byte.
const ownHeader = "---\n# meu\nkey: LUMI-7\nid: a # não mude\ntitle: A   # nome\ndue: 2026-03-01 # prazo\nlongform:\n  id: dentro\n  title: x\nresumo: |\n  um\n\n  dois\ncreated_at: 2026-02-16\n---\n\n"

func (e *pushEnv) file(rel string) string {
	e.t.Helper()
	b, err := os.ReadFile(e.path(rel))
	if err != nil {
		e.t.Fatal(err)
	}
	return string(b)
}

func (e *pushEnv) put(rel, text string) {
	e.t.Helper()
	if err := os.WriteFile(e.path(rel), []byte(text), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func TestMergedPushKeepsHeaderBytes(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "hello world")
	e.pull("a", "a.md")
	e.put("a.md", ownHeader+"hello brave world\n")
	e.srv.RemoteEdit("a", "# hello world")
	if res := e.push("a.md"); res.Outcome != PushMerged {
		t.Fatalf("outcome = %v", res.Outcome)
	}
	if got := e.file("a.md"); got != ownHeader+"# hello brave world\n" {
		t.Fatalf("file:\n%s", got)
	}
}

func TestPulledNoteKeepsHeaderBytes(t *testing.T) {
	e := newPushEnv(t)
	e.srv.AddNote("a", "a.md", "hello world")
	e.pull("a", "a.md")
	e.put("a.md", ownHeader+"hello world\n")
	e.srv.RemoteEdit("a", "# hello world")
	res, err := e.s.SyncNote(context.Background(), e.path("a.md"))
	if err != nil || res.Outcome != PushPulled {
		t.Fatalf("outcome = %v, %v", res.Outcome, err)
	}
	if got := e.file("a.md"); got != ownHeader+"# hello world\n" {
		t.Fatalf("file:\n%s", got)
	}
}

func TestConflictKeepsHeaderBytesInNoteAndCopy(t *testing.T) {
	flow := "---\n{id: a, title: A, due: 2026-03-01}\n---\n\n"
	twice := "---\nid: a\ntitle: A\ntitle: B\n---\n\n"
	for name, c := range map[string]struct{ head, copy string }{
		"rich":       {ownHeader, strings.Replace(strings.Replace(ownHeader, "id: a # não mude\n", "", 1), "title: A   #", "title: A (conflito 2026-11-22 15:04)   #", 1)},
		"two titles": {twice, "---\ntitle: A\ntitle: B\n---\n\n"},
		"flow map":   {flow, "---\n{title: A, due: 2026-03-01}\n---\n\n"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newPushEnv(t)
			e.srv.AddNote("a", "a.md", "hello world")
			e.pull("a", "a.md")
			e.put("a.md", c.head+"hello brave world\n")
			n, _ := filesystem.ReadNote(e.path("a.md")) // a broken header is a soft error
			n.ID = "a"
			e.srv.RemoteEdit("a", "# hello world")
			snap, err := e.cl.GetNoteSnapshot(context.Background(), "v1", "a")
			if err != nil {
				t.Fatal(err)
			}
			res, err := e.s.conflictAs(n, snap, PushResult{}, "")
			if err != nil || res.Outcome != PushConflict {
				t.Fatalf("outcome = %v, %v", res.Outcome, err)
			}
			if got := e.file("a.md"); got != c.head+"# hello world\n" {
				t.Errorf("note:\n%s", got)
			}
			if got := e.file(res.ConflictPath); got != c.copy+"hello brave world\n" {
				t.Errorf("copy:\n%s\nwant:\n%s", got, c.copy)
			}
		})
	}
}

// The mirror gets the server's header as JSON: lines that say the same keep
// their bytes, and a change touches only its own line.
func TestMirrorChangesOnlyTheHeaderLinesThatDiffer(t *testing.T) {
	e := newPushEnv(t)
	front := func(due string) map[string]any {
		return map[string]any{"id": "a", "title": "A", "key": "LUMI-7", "due": due + "T00:00:00Z", "resumo": "um\n\ndois\n",
			"created_at": "2026-02-16T00:00:00Z", "longform": map[string]any{"title": "x", "id": "dentro"}}
	}
	e.srv.AddNote("a", "a.md", "um")
	e.srv.SetFrontmatter("a", front("2026-03-01"))
	catchUp := func() {
		t.Helper()
		if _, err := e.s.CatchUp(context.Background(), e.cl); err != nil {
			t.Fatal(err)
		}
	}
	catchUp()
	e.put("a.md", ownHeader+"um\n")
	e.srv.RemoteEdit("a", "dois")
	catchUp()
	if got := e.file("a.md"); got != ownHeader+"dois\n" {
		t.Fatalf("same values, file:\n%s", got)
	}
	e.srv.SetFrontmatter("a", front("2026-04-02"))
	catchUp()
	if got, want := e.file("a.md"), strings.Replace(ownHeader, "due: 2026-03-01 #", "due: 2026-04-02 #", 1)+"dois\n"; got != want {
		t.Fatalf("one value, file:\n%s\nwant:\n%s", got, want)
	}
	f := front("2026-04-02")
	delete(f, "due")
	f["publish"] = true
	e.srv.SetFrontmatter("a", f)
	catchUp()
	want := strings.Replace(ownHeader, "due: 2026-03-01 # prazo\n", "", 1)
	want = strings.Replace(want, "created_at: 2026-02-16\n", "created_at: 2026-02-16\npublish: true\n", 1) + "dois\n"
	if got := e.file("a.md"); got != want {
		t.Fatalf("a key less and one more, file:\n%s\nwant:\n%s", got, want)
	}
	if m, _ := filepath.Glob(e.path("*")); len(m) != 1 {
		t.Fatalf("files %v", m)
	}
}
