package filesystem

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteBodyKeepsFrontmatterBytes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "board.md")
	src := "---\nkanban-plugin: board\nid: b\nupdated_at: 2026-01-01T00:00:00Z\ncustom: [1, 2]  # comment\n---\n\n## A\n\n- [ ] x\n"
	os.WriteFile(p, []byte(src), 0o600)
	head, body, err := ReadRaw(p)
	if err != nil || body != "## A\n\n- [ ] x" || head != src[:len(src)-len("## A\n\n- [ ] x\n")] {
		t.Fatalf("head %q body %q %v", head, body, err)
	}
	if err := WriteBody(p, "## A\n\n- [x] x", false, time.Time{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "---\nkanban-plugin: board\nid: b\nupdated_at: 2026-01-01T00:00:00Z\ncustom: [1, 2]  # comment\n---\n\n## A\n\n- [x] x\n" {
		t.Fatalf("%q", got)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Fatal("perm changed")
	}
	now := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	WriteBody(p, "y", true, now)
	got, _ = os.ReadFile(p)
	if string(got) != "---\nkanban-plugin: board\nid: b\nupdated_at: 2026-11-24T10:00:00Z\ncustom: [1, 2]  # comment\n---\n\ny\n" {
		t.Fatalf("%q", got)
	}
}

func TestWriteBodyPlain(t *testing.T) {
	p := filepath.Join(t.TempDir(), "plain.md")
	os.WriteFile(p, []byte("# hi\n"), 0o644)
	WriteBody(p, "# hi\nação", true, time.Now())
	got, _ := os.ReadFile(p)
	if string(got) != "# hi\nação\n" {
		t.Fatalf("%q", got)
	}
}

func TestTypedHead(t *testing.T) {
	for text, want := range map[string]string{
		"---\ntitle: a\n---\n\num ":        "---\ntitle: a\n---\n\n",
		"---\ntitle: a\n---":               "---\ntitle: a\n---",
		"---\n\nprosa\n\n---\nfim":         "",
		"---\n---\num":                     "",
		"---\n# so um comentario\n---\num": "",
		"---\n{}\n---\num":                 "",
		"---\n- a\n---\num":                "",
		"---\na: 1\na: 2\n---\num":         "",
		"---\ntitle: a\num":                "",
		"\n---\ntitle: a\n---\num":         "",
		"--- \ntitle: a\n---\t\n\num":      "---\ntitle: a\n---\n\n",
		"--- a\ntitle: a\n---\num":         "",
	} {
		head, body, ok := TypedHead(text)
		if head != want || head+body != strings.NewReplacer("--- \n", "---\n", "---\t\n", "---\n").Replace(text) || ok != (want != "") {
			t.Errorf("%q: %q, %q, %v", text, head, body, ok)
		}
	}
}

// A body that opens with a rule stays a body, with one blank line before it
// however often it is written.
func TestARuleAtTheTopIsNotAHeader(t *testing.T) {
	for _, body := range []string{"---\nObs: um\n---\n\ndois", "--- \nObs: um\n---\n\ndois", "---\nObs: um\n---\t\n\ndois"} {
		p := filepath.Join(t.TempDir(), "n.md")
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if err := WriteBody(p, body, true, time.Now()); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(p)
			head, back, err := ReadRaw(p)
			if string(got) != "\n"+body+"\n" || head != "" || back != body || err != nil || string(MarkdownBytes(nil, body)) != string(got) {
				t.Fatalf("%q: head %q, body %q, %v", got, head, back, err)
			}
		}
	}
}

// A file whose header only Lumi.app reads (`--- `) keeps it there.
func TestALooseHeaderIsKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.md")
	const head = "--- \ntitle: a\n---\n\n"
	if err := os.WriteFile(p, []byte(head+"um\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteBody(p, head+"dois", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != head+"dois\n" {
		t.Fatalf("%q", got)
	}
}
