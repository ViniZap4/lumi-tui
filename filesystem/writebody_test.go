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

// A header with blanks after its fences is text here, as on the server. Only
// Lumi.app reads it as one: it stays at the top.
func TestALooseHeaderIsKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.md")
	const head = "--- \ntitle: a\n---\n\n"
	if err := os.WriteFile(p, []byte(head+"um\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if h, body, err := ReadRaw(p); h != "" || body != head+"um" || err != nil {
		t.Fatalf("head %q, body %q, %v", h, body, err)
	}
	if err := WriteBody(p, head+"dois", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != head+"dois\n" {
		t.Fatalf("%q", got)
	}
}

// edges are files whose text has something at its ends, or line endings, that a
// save could lose.
var edges = map[string]string{
	"code first":            "---\nid: a\n---\n\n    codigo\n\ntexto\n",
	"code first, no header": "    codigo\n\ntexto\n",
	"a hard break last":     "---\nid: a\n---\n\num\ndois  \n",
	"no last ending":        "---\nid: a\n---\n\num\ndois",
	"blank lines last":      "---\nid: a\n---\n\num\ndois\n\n\n",
	"blank lines first":     "\n\n  um\ndois\n",
	"many after the header": "---\nid: a\n---\n\n\n\num\n",
	"none after the header": "---\nid: a\n---\num\n",
	"CRLF":                  "---\r\nid: a\r\n---\r\n\r\n    um\r\n\r\ndois  \r\n",
	"CRLF, no last ending":  "um\r\ndois",
	"both endings":          "um\r\ndois\ntres\r\n\nquatro\n",
	"BOM":                   "\ufeff---\nid: a # x\n---\n\num\n",
	"BOM, no header":        "\ufeffum\ndois\n",
	"BOM and CRLF":          "\ufeff---\r\nid: a\r\n---\r\num\r\n",
	"blanks after fences":   "--- \nid: a\n---\t\n\num\n",
	"only a header":         "---\nid: a\n---",
	"only blank lines":      "\n\n\n",
	"blanks only":           "  \n",
	"empty":                 "",
}

// Nothing changed: every way to write a note gives the bytes that were there.
func TestWritingTheSameTextKeepsEveryByte(t *testing.T) {
	for name, in := range edges {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "n.md")
			for how, write := range map[string]func() error{
				"WriteBody": func() error {
					_, body, err := ReadRaw(p)
					if err != nil {
						return err
					}
					return WriteBody(p, body, true, time.Now())
				},
				"WriteNote": func() error {
					n, err := ReadNote(p)
					if err != nil {
						return err
					}
					return WriteNote(n)
				},
				"ReplaceBody": func() error {
					n, err := ReadNote(p)
					if err != nil {
						return err
					}
					return ReplaceBody(n)
				},
			} {
				if err := os.WriteFile(p, []byte(in), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := write(); err != nil {
					t.Fatal(how, err)
				}
				want := in
				if in == "" {
					want = "\n" // a file lumi writes ends with a line ending
				}
				if got, _ := os.ReadFile(p); string(got) != want && string(got) != in {
					t.Errorf("%s: %q\nwant %q", how, got, in)
				}
			}
		})
	}
}

// One line is added in the editor: everything else keeps its bytes, and the new
// line ends as its neighbour does.
func TestAnEditKeepsTheBytesAroundIt(t *testing.T) {
	for name, c := range map[string]struct{ in, old, new, want string }{
		"code first":           {edges["code first"], "texto", "texto\nnovo", "---\nid: a\n---\n\n    codigo\n\ntexto\nnovo\n"},
		"a hard break last":    {edges["a hard break last"], "um", "zero\num", "---\nid: a\n---\n\nzero\num\ndois  \n"},
		"no last ending":       {edges["no last ending"], "um", "1", "---\nid: a\n---\n\n1\ndois"},
		"blank lines last":     {edges["blank lines last"], "um", "1", "---\nid: a\n---\n\n1\ndois\n\n\n"},
		"blank lines first":    {edges["blank lines first"], "dois", "2", "\n\n  um\n2\n"},
		"CRLF":                 {edges["CRLF"], "dois", "novo\ndois", "---\r\nid: a\r\n---\r\n\r\n    um\r\n\r\nnovo\r\ndois  \r\n"},
		"CRLF, no last ending": {edges["CRLF, no last ending"], "um", "um\nnovo", "um\r\nnovo\r\ndois"},
		"both endings":         {edges["both endings"], "dois\ntres", "2\nnovo\ntres", "um\r\n2\r\nnovo\r\ntres\r\n\nquatro\n"},
		"two places":           {"a\r\nb\nc\r\nd\ne\r\n", "b\nc\nd", "1\nc\n2", "a\r\n1\r\nc\r\n2\r\ne\r\n"},
		"a line kept between":  {"a\nb\r\nc\nd\r\ne\n", "b\nc\nd", "1\nb\nc\n2", "a\n1\nb\r\nc\n2\ne\n"},
		"BOM":                  {edges["BOM"], "um", "dois", "\ufeff---\nid: a # x\n---\n\ndois\n"},
		"BOM, no header":       {edges["BOM, no header"], "um", "1", "\ufeff1\ndois\n"},
		"blanks after fences":  {edges["blanks after fences"], "um", "dois", "--- \nid: a\n---\t\n\ndois\n"},
		"a blank line taken":   {"um\n\n", "um\n", "um", "um\n"},
		"a blank line added":   {"um", "um", "um\n", "um\n\n"},
		"the rule goes":        {"\n---\na: b\n---\num\n", "---\na: b\n---\n", "", "um\n"},
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "n.md")
			if err := os.WriteFile(p, []byte(c.in), 0o644); err != nil {
				t.Fatal(err)
			}
			_, body, err := ReadRaw(p)
			if err != nil || strings.Contains(body, "\r") || strings.Count(body, c.old) != 1 {
				t.Fatalf("setup: body %q, %v", body, err)
			}
			body = strings.Replace(body, c.old, c.new, 1)
			if err := WriteBody(p, body, true, time.Now()); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(p); string(got) != c.want {
				t.Fatalf("%q\nwant %q", got, c.want)
			}
			if _, back, _ := ReadRaw(p); back != AsRead(body) {
				t.Fatalf("read back %q, want %q", back, AsRead(body))
			}
		})
	}
}

// The server's text and values: the header keeps the bytes of every line whose
// value is the same.
func TestTheMirrorKeepsAHeaderAnotherProgramWrote(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"LF":   {"---\nid: a # daqui\ntitle: 'Um'\n---\n\nx\n", "---\nid: a # daqui\ntitle: 'Dois'\n---\n\n    codigo  \n"},
		"CRLF": {"---\r\n# c\r\nid: a\r\ntitle: Um\r\n---\r\n\r\nx\r\n", "---\r\n# c\r\nid: a\r\ntitle: Dois\r\n---\r\n\r\n    codigo  \n"},
	} {
		p := filepath.Join(t.TempDir(), "n.md")
		if err := os.WriteFile(p, []byte(c.in), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, wrote := range []bool{true, false} {
			if got, err := MirrorNote(p, []byte("id: a\ntitle: Dois"), nil, "    codigo  \n"); got != wrote || err != nil {
				t.Fatalf("%s: wrote %v, %v", name, got, err)
			}
			if got, _ := os.ReadFile(p); string(got) != c.want {
				t.Fatalf("%s: %q\nwant %q", name, got, c.want)
			}
		}
	}
}

// A conflict copy and a copy of a note have the whole text too.
func TestCopiesKeepTheWholeText(t *testing.T) {
	const text = "    codigo\r\n\r\nfim  \r\n\r\n"
	p := filepath.Join(t.TempDir(), "n.md")
	if err := os.WriteFile(p, []byte("---\r\nid: a\r\ntitle: A\r\n---\r\n\r\n"+text), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := ReadNote(p)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := KeepConflict(n, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	dup, err := CopyNote(n, filepath.Dir(p), "B")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{cp, dup.Path} {
		if got, _ := os.ReadFile(f); !strings.HasSuffix(string(got), "---\r\n\r\n"+text) {
			t.Fatalf("%s: %q", f, got)
		}
	}
}
