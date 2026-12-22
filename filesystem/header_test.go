package filesystem

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/domain"
)

// updated_at is the one value these tests do not compare; its line, comment
// and line ending they do.
var reStamp = regexp.MustCompile(`(?m)^( *updated_at: *)["']?\d{4}-[0-9T:.+Z-]*["']?`)

func unstamp(s string) string { return reStamp.ReplaceAllString(s, "${1}T") }

func headerFile(t *testing.T, text string) (string, *domain.Note) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "nota.md")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	n, _ := ReadNote(p)
	if n == nil {
		t.Fatal("note not read")
	}
	return p, n
}

func sameFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if unstamp(string(got)) != unstamp(want) {
		t.Fatalf("file:\n%q\nwant:\n%q", got, want)
	}
}

const richHeader = `# escrito à mão
due: 2026-03-01 # prazo
created_at: 2026-02-16
title: Antigo   # o nome
key: LUMI-7
codigo: 007
longform:
  format: scenes
  title: de dentro
  scenes:
    - um
    -   - dois

resumo: |
  linha um

  # isto é texto
  linha três

# antes das tags
tags: [ a,  "b" ] # duas
updated_at: 2026-02-16T10:00:00-03:00 # carimbo
id: nota
vazio:
`

func TestRenameKeepsEveryOtherHeaderByte(t *testing.T) {
	cases := map[string][2]string{
		"rich":                     {richHeader, strings.Replace(richHeader, "title: Antigo ", "title: Novo ", 1)},
		"no id, no dates, no tags": {"title: Antigo\n", "title: Novo\n"},
		"no title":                 {"id: nota\ntags:\n- a\n", "title: Novo\nid: nota\ntags:\n- a\n"},
		"nested title only":        {"longform:\n  title: Antigo\n", "title: Novo\nlongform:\n  title: Antigo\n"},
		"nested title first":       {"livro:\n  title: dentro\ntitle: Antigo\n", "livro:\n  title: dentro\ntitle: Novo\n"},
		"double quotes":            {"title: \"An#tigo\" # c\nx: 1\n", "title: \"Novo\" # c\nx: 1\n"},
		"single quotes":            {"title: 'An''tigo'\n", "title: 'Novo'\n"},
		"quoted key":               {"\"title\": Antigo\n", "\"title\": Novo\n"},
		"empty title":              {"title:\nx: 1\n", "title: Novo\nx: 1\n"},
		"folded title":             {"title: >-\n  An\n  tigo\n\n# c\nx: 1\n", "title: Novo\n\n# c\nx: 1\n"},
		"indented root":            {"  id: nota\n  title: Antigo\n", "  id: nota\n  title: Novo\n"},
		"tags as a block":          {"tags:\n    - a # um\n    - 'b'\ntitle: Antigo\n", "tags:\n    - a # um\n    - 'b'\ntitle: Novo\n"},
		"tags as text":             {"tags: a, b\ntitle: Antigo\ndue: 2026-01-02\n", "tags: a, b\ntitle: Novo\ndue: 2026-01-02\n"},
		"anchors":                  {"base: &b {x: 1}\ntitle: Antigo\noutro: *b\n", "base: &b {x: 1}\ntitle: Novo\noutro: *b\n"},
		"accents before":           {"ação: já\ntitle: \"é\"\nfim: ü\n", "ação: já\ntitle: \"Novo\"\nfim: ü\n"},
		"empty header":             {"", "title: Novo\n"},
	}
	body := "corpo\n\n---\n\ntitle: no corpo\n---\nfim\n"
	for name, c := range cases {
		for _, eol := range []string{"\n", "\r\n"} {
			t.Run(name+fmt.Sprintf(" %q", eol), func(t *testing.T) {
				in := strings.ReplaceAll("---\n"+c[0]+"---\n\n"+body, "\n", eol)
				want := strings.ReplaceAll("---\n"+c[1]+"---\n\n"+body, "\n", eol)
				p, n := headerFile(t, in)
				if err := RenameNote(n, "Novo"); err != nil {
					t.Fatal(err)
				}
				sameFile(t, p, want)
				if got, _ := ReadNote(p); got.Title != "Novo" {
					t.Fatalf("title read back = %q", got.Title)
				}
			})
		}
	}
}

// What a title may hold, read back as the same text.
func TestRenameTitlesReadBack(t *testing.T) {
	for _, title := range []string{"007", "yes", "2026-02-16", "null", "a: b", "a # b", "- x", "\"q\"", "it's", "[x]", "*", "a\tb", "é", "título: \"x\" # 'y'"} {
		for _, old := range []string{"Antigo", `"Antigo"`, "'Antigo'", ""} {
			p, n := headerFile(t, "---\ntitle: "+old+" # c\nx: 007\n---\n\nc\n")
			if err := RenameNote(n, title); err != nil {
				t.Fatalf("%q: %v", title, err)
			}
			raw, _ := os.ReadFile(p)
			got, err := ReadNote(p)
			if err != nil || got.Title != title || !strings.HasSuffix(string(raw), " # c\nx: 007\n---\n\nc\n") {
				t.Fatalf("%q over %q: %v\n%s", title, old, err, raw)
			}
		}
	}
}

func TestHeaderLumiCannotEditIsLeftAlone(t *testing.T) {
	for name, head := range map[string]string{
		"two titles":   "title: um\ntitle: dois\n",
		"invalid YAML": "title: [um\nx: : y\n",
		"flow map":     "{title: um, x: 1}\n",
		"a list":       "- title\n",
	} {
		t.Run(name, func(t *testing.T) {
			in := "---\n" + head + "---\n\ncorpo\n"
			p, n := headerFile(t, in)
			if err := RenameNote(n, "Novo"); err == nil {
				t.Error("rename reported success")
			}
			sameFile(t, p, in)
			if err := WriteBody(p, "outro", true, time.Now()); err != nil {
				t.Fatal(err)
			}
			sameFile(t, p, "---\n"+head+"---\n\noutro\n")
		})
	}
}

// A header that never closes, or one behind a BOM, is text to lumi: no
// second header goes on top. Renaming such a note renames its file.
func TestTextThatLooksLikeAHeaderGetsNoSecondOne(t *testing.T) {
	for name, in := range map[string]string{
		"unclosed": "---\ntitle: um\n\ncorpo\n",
		"BOM":      "\ufeff---\ntitle: um\ndue: 2026-01-02\n---\n\ncorpo\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, n := headerFile(t, in)
			if err := RenameNote(n, "Novo"); err != nil {
				t.Fatal(err)
			}
			if err := WriteNote(n); err != nil {
				t.Fatal(err)
			}
			sameFile(t, n.Path, in)
		})
	}
}

func TestWriteNoteChangesOnlyTheFieldsThatChanged(t *testing.T) {
	in := "---\n" + richHeader + "---\n\ncorpo\n"
	p, n := headerFile(t, in)
	n.Content = "outro"
	if err := WriteNote(n); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(in, "\ncorpo\n", "\noutro\n", 1)
	raw, _ := os.ReadFile(p)
	if string(raw) != want { // updated_at included
		t.Fatalf("file:\n%s", raw)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode())
	}
	n.Tags = []string{"a", "c d"}
	n.ID = "007"
	if err := WriteNote(n); err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(want, `tags: [ a,  "b" ] # duas`, `tags: [a, c d]`, 1)
	want = strings.Replace(want, "\nid: nota\n", "\nid: \"007\"\n", 1)
	raw, _ = os.ReadFile(p)
	if string(raw) != want {
		t.Fatalf("file:\n%s\nwant:\n%s", raw, want)
	}
}

func TestNewNoteHeaderHasNoEmptyFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.md")
	if err := WriteNote(&domain.Note{Path: p, Title: "T", Content: "c", Tags: []string{"a"}, HadFrontmatter: true}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if string(raw) != "---\ntitle: T\ntags:\n  - a\n---\n\nc\n" {
		t.Fatalf("file:\n%s", raw)
	}
}

func TestWriteBodyStampKeepsCommentAndCRLF(t *testing.T) {
	in := "---\r\nupdated_at: 2026-02-16 # c\r\nx: |\r\n  updated_at: no\r\n---\r\n\r\ncorpo\r\n"
	p, _ := headerFile(t, in)
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	if err := WriteBody(p, "corpo\r", true, now); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if want := strings.Replace(in, "2026-02-16", "2026-03-01T10:00:00Z", 1); string(raw) != want {
		t.Fatalf("%q\nwant\n%q", raw, want)
	}
}

// Random headers: renaming, tagging and stamping change their own lines and
// nothing else.
func TestRandomHeadersKeepTheirBytes(t *testing.T) {
	dir := t.TempDir()
	r := rand.New(rand.NewSource(1))
	pick := func(s ...string) string { return s[r.Intn(len(s))] }
	for i := range 600 {
		title := pick("title: Antigo", "title:   \"An: tigo\"", "title: 'x'", "title: |-\n  a\n  b", "title:", "title: 12", "title: a#b")
		wantTitle := "title: Novo"
		switch {
		case strings.Contains(title, `"`):
			wantTitle = `title:   "Novo"`
		case strings.Contains(title, "'"):
			wantTitle = "title: 'Novo'"
		}
		if !strings.Contains(title, "\n") {
			c := pick("", " # nota", "  \t# a: b", "  ")
			title, wantTitle = title+c, wantTitle+c
		}
		parts := []string{title, "updated_at: 2026-01-01T00:00:00Z" + pick("", " # c", " ")}
		for k := range r.Intn(8) {
			parts = append(parts, fmt.Sprintf("k%d:%s", k, pick(
				" 2026-02-16", " 007", " 0x1F", " ~", "", " yes", " \"a # b\" # c", " 'it''s'", " [a, {b: c}]", " {title: x, id: y}",
				"\n  title: dentro\n  updated_at: 2020-01-01", "\n- a\n-   b # c\n- title: z", " |\n  um\n\n  # texto\n    dois", " >+\n  um\n\n",
				" um texto\n  em duas linhas", " \"em\n  duas\"", " !!str 12", " 1.50", " é ü 日本", "\n\n  a: 1\n\n  # c\n  b: 2")))
		}
		r.Shuffle(len(parts), func(a, b int) { parts[a], parts[b] = parts[b], parts[a] })
		var head, want strings.Builder
		for _, p := range parts {
			sep := pick("", "", "\n", "# comentário\n", "\n# title: não\n\n")
			head.WriteString(sep + p + "\n")
			if p == title {
				p = wantTitle
			}
			want.WriteString(sep + p + "\n")
		}
		eol := pick("\n", "\r\n")
		wrap := func(h string) string {
			return strings.ReplaceAll("---\n"+h+"---\n\ncorpo\n---\ntitle: x\n", "\n", eol)
		}
		p := filepath.Join(dir, "n.md")
		if err := os.WriteFile(p, []byte(wrap(head.String())), 0o644); err != nil {
			t.Fatal(err)
		}
		n, _ := ReadNote(p)
		if err := RenameNote(n, "Novo"); err != nil {
			t.Fatalf("#%d: %v\n%s", i, err, head.String())
		}
		raw, _ := os.ReadFile(p)
		if unstamp(string(raw)) != unstamp(wrap(want.String())) {
			t.Fatalf("#%d\nfrom:\n%q\ngot:\n%q\nwant:\n%q", i, head.String(), raw, wrap(want.String()))
		}
	}
}

// Blank lines at the start of a server text do not pile up under the header.
func TestLeadingBlankLinesAreWrittenOnce(t *testing.T) {
	for _, body := range []string{"\nfoo", "\r\n\n  foo", "  \nfoo", "", "\n\n"} {
		for _, head := range []string{"---\nid: a\n---\n\n", "---\nid: a\n---\n", "---\nid: a\n---"} {
			p, n := headerFile(t, head)
			n.Content = body
			writers := map[string]func() error{
				"ReplaceBody": func() error { return ReplaceBody(n) },
				"MirrorNote":  func() error { _, err := MirrorNote(p, []byte("id: a"), nil, body); return err },
				"WriteBody":   func() error { return WriteBody(p, body, false, time.Time{}) },
			}
			for name, write := range writers {
				if err := write(); err != nil {
					t.Fatal(err)
				}
				first, _ := os.ReadFile(p)
				if err := write(); err != nil {
					t.Fatal(err)
				}
				if second, _ := os.ReadFile(p); string(second) != string(first) {
					t.Fatalf("%s %q over %q: %q then %q", name, body, head, first, second)
				}
			}
			if wrote, err := MirrorNote(p, []byte("id: a"), nil, body); wrote || err != nil {
				t.Fatalf("MirrorNote wrote %v, %v", wrote, err)
			}
		}
	}
	// a new mirror file, then the same text again
	p := filepath.Join(t.TempDir(), "n.md")
	for i, want := range []bool{true, false, false} {
		if wrote, err := MirrorNote(p, []byte("id: a"), nil, "\nfoo"); wrote != want || err != nil {
			t.Fatalf("pass %d: wrote %v, %v", i, wrote, err)
		}
	}
	// plain notes keep theirs
	p, n := headerFile(t, "x\n")
	n.Content = "\n\n  foo"
	if err := ReplaceBody(n); err != nil {
		t.Fatal(err)
	}
	sameFile(t, p, "\n\n  foo\n")
}

// CheckRename answers for the change RenameNote makes, updated_at included.
func TestCheckRenameAgreesWithRename(t *testing.T) {
	for _, head := range []string{
		richHeader, "title: a\ntitle: b\n", "{title: a}\n",
		"title: a\nupdated_at: &t 2026-01-01\nx: *t\n", // an anchor the edit would take away
	} {
		p, n := headerFile(t, "---\n"+head+"---\n\nc\n")
		check := CheckRename(n, "Novo")
		if raw, _ := os.ReadFile(p); string(raw) != "---\n"+head+"---\n\nc\n" {
			t.Fatalf("CheckRename wrote:\n%s", raw)
		}
		if err := RenameNote(n, "Novo"); (err == nil) != (check == nil) {
			t.Fatalf("%q: check %v, rename %v", head, check, err)
		}
	}
}

func TestCopyOfABrokenHeaderDropsItsID(t *testing.T) {
	for in, want := range map[string]string{
		"id: a\nx: [1\n":                   "x: [1\n",
		"# c\n  id: a\n  x: [1\n":          "# c\n  x: [1\n",
		"  x: [1\n  \"id\" : a\n":          "  x: [1\n",
		"  id: a\r\n  x: 1\r\n  x: [2\r\n": "  x: 1\r\n  x: [2\r\n",
		"x: [1\nlongform:\n  id: dentro\n": "x: [1\nlongform:\n  id: dentro\n",
	} {
		if got := copyHead("---\n"+in+"---\n\n", "", "T"); got != "---\n"+want+"---\n\n" {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// Valid YAML with a value of another type still has its own id, the one sync
// knows the note by; without one there is none.
func TestIDSurvivesAValueOfAnotherType(t *testing.T) {
	for head, id := range map[string]string{
		"id: abc\ntags: a, b\n":           "abc",
		"id: 007\ncreated_at: ontem\n":    "007",
		"id: \"x y\" # c\ntags: {a: 1}\n": "x y",
		"title: T\ntags: a\n":             "",
		"id:\ntags: a\n":                  "",
	} {
		_, n := headerFile(t, "---\n"+head+"---\n\nc\n")
		if n.ID != id || n.RawFrontmatter == nil {
			t.Errorf("%q: id %q, want %q", head, n.ID, id)
		}
	}
}

func TestCopiesKeepTheModeOfTheSource(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no POSIX modes")
	}
	for _, text := range []string{"---\nid: a\n---\n\nc\n", "c\n"} {
		p, n := headerFile(t, text) // 0600
		cp, err := CopyNote(n, filepath.Dir(p), "Outra")
		if err != nil {
			t.Fatal(err)
		}
		kept, err := KeepConflict(n, "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{cp.Path, kept} {
			info, err := os.Stat(f)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Errorf("%s: %v", filepath.Base(f), info.Mode())
			}
		}
	}
}

func TestWritesGoThroughASymlink(t *testing.T) {
	real, _ := headerFile(t, "---\nid: a\ntitle: A\n---\n\nc\n")
	link := filepath.Join(t.TempDir(), "nota.md")
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	n, err := ReadNote(link)
	if err != nil {
		t.Fatal(err)
	}
	n.Content = "um"
	for _, w := range []struct {
		name  string
		write func() error
		want  string
	}{
		{"RenameNote", func() error { return RenameNote(n, "B") }, "title: B\n---\n\nc\n"},
		{"ReplaceBody", func() error { return ReplaceBody(n) }, "\num\n"},
		{"WriteBody", func() error { return WriteBody(link, "dois", true, time.Now()) }, "\ndois\n"},
		{"MirrorNote", func() error {
			_, err := MirrorNote(link, []byte("id: a\ntitle: C"), nil, "tres")
			return err
		}, "title: C\n---\n\ntres\n"},
	} {
		if err := w.write(); err != nil {
			t.Fatal(w.name, err)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s replaced the link", w.name)
		}
		if got, _ := os.ReadFile(real); !strings.HasSuffix(string(got), w.want) {
			t.Fatalf("%s, real file:\n%s", w.name, got)
		}
	}
}
