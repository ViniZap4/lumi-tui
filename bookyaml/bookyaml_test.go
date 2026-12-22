package bookyaml

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
)

func book(t *testing.T, text string) (root string) {
	t.Helper()
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, root, text)
	return root
}

func put(t *testing.T, root, text string) {
	t.Helper()
	if err := os.WriteFile(Path(root), []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func to(v any) func(any) any { return func(any) any { return v } }

// everything around the edited lines: comments, blank lines, odd spacing,
// keys no version knows, one-line and anchored sections of others.
const full = `# book settings

timezone:   America/Sao_Paulo   # odd spacing stays

projects: # the model
    # four spaces here
    model: 1 # not yet
    folders: {issues: Tarefas}

future: &f {a: [1, 2], b: "x"}
again: *f

issues:
  prefix: LUMI
  novelty:
    - deep: 'yes'

issue_statuses:
- {id: novo, name: Novo}
notes: |
  # not a comment
  last line
`

func TestScalarsChangeOnlyTheirLine(t *testing.T) {
	for _, crlf := range []bool{false, true} {
		conv := func(s string) string {
			if crlf {
				return strings.ReplaceAll(s, "\n", "\r\n")
			}
			return s
		}
		root := book(t, conv(full))
		for _, s := range []struct {
			section, key string
			v            any
		}{{"projects", "model", 2}, {"issues", "seq", 41}, {"issues", "prefix", "NO"}, {"issues", "seq", 42}, {"extra", "n", 7}} {
			if err := SetScalar(root, s.section, s.key, to(s.v)); err != nil {
				t.Fatal(s, err)
			}
		}
		want := strings.NewReplacer("model: 1 #", "model: 2 #", "issues:\n  prefix: LUMI\n", "issues:\n  seq: 42\n  prefix: \"NO\"\n").Replace(full) + "extra:\n  n: 7\n"
		if got := text(t, root); got != conv(want) {
			t.Errorf("crlf %v:\n%q\nwant\n%q", crlf, got, conv(want))
		}
		if st, _ := os.Stat(Path(root)); st.Mode().Perm() != 0o640 {
			t.Errorf("mode %v", st.Mode())
		}
	}
}

func TestScalarShapes(t *testing.T) {
	for in, want := range map[string]string{
		"":                               "issues:\n  seq: 5\n",
		"# only this":                    "# only this\nissues:\n  seq: 5\n",
		"timezone: UTC":                  "timezone: UTC\nissues:\n  seq: 5\n",
		"\ufefftimezone: UTC\r\n":        "\ufefftimezone: UTC\r\nissues:\r\n  seq: 5\r\n",
		"\ufeffissues:\n  seq: 1\n":      "\ufeffissues:\n  seq: 5\n",
		"issues: # soon\n":               "issues: # soon\n  seq: 5\n",
		"issues:\n  seq:\n  prefix: A\n": "issues:\n  seq: 5\n  prefix: A\n",
		"issues:\n  seq: \"4\"   # x\n":  "issues:\n  seq: 5   # x\n",
		"issues:\n  prefix: A":           "issues:\n  seq: 5\n  prefix: A",
	} {
		root := book(t, in)
		if err := SetScalar(root, "issues", "seq", to(5)); err != nil {
			t.Errorf("%q: %v", in, err)
		} else if got := text(t, root); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	root := t.TempDir() // no file and no .lumi
	if err := SetScalar(root, "issues", "seq", to(5)); err != nil || text(t, root) != "issues:\n  seq: 5\n" {
		t.Error(err)
	}
}

// What cannot be edited in place is refused and the file stays, byte for
// byte: never replaced by an empty section.
func TestOtherFormsAreRefusedNotErased(t *testing.T) {
	for _, in := range []string{
		"issues: {prefix: LUMI, seq: 4}\n",
		"issues: &i\n  prefix: LUMI\nother: *i\n",
		"base: &b\n  prefix: A\nissues: *b\n",
		"issues: !custom\n  prefix: A\n",
		"issues:\n  - a list\n",
		"issues: text\n",
		"issues:\n  seq: &n 4\nother: *n\n",
		"issues:\n  seq: [1]\n",
		"issues:\n  seq: |\n    4\n",
		"{issues: {seq: 4}, timezone: UTC}\n",
		"- not\n- a mapping\n",
		"timezone: UTC\n...\n",
		"notes: |\n  no line end, and one more would change it",
		"timezone: UTC\n---\nsecond: 1\n",
	} {
		root := book(t, in)
		err := SetScalar(root, "issues", "seq", to(5))
		var refused *RefusedError
		if !errors.As(err, &refused) || text(t, root) != in {
			t.Errorf("%q: %v, now %q", in, err, text(t, root))
		}
		if m := Message(err); i18n.IsPT() && !strings.Contains(m, "não foi alterado") {
			t.Error(m)
		}
	}
	for _, in := range []string{
		"explorer:\n  folders: [{path: A, tone: info}]\n",
		"explorer: {folders: [{path: A, tone: info}]}\n",
		"explorer:\n  folders: &l\n    - {path: A, tone: info}\nother: *l\n",
		"explorer:\n  folders:\n    - &a {path: A, tone: info}\nother: *a\n",
		"explorer:\n  folders: text\n",
	} {
		root := book(t, in)
		_, err := EditList(root, "explorer", "folders", func(l []any) ([]Edit, [][]KV, error) {
			if len(l) == 0 {
				return nil, [][]KV{{{"path", "B"}}}, nil
			}
			return []Edit{{Index: 0, Set: []KV{{"tone", "ink"}}}}, nil, nil
		})
		var refused *RefusedError
		if !errors.As(err, &refused) || text(t, root) != in {
			t.Errorf("%q: %v, now %q", in, err, text(t, root))
		}
	}
}

// A file that is there and cannot be read or parsed is never replaced.
func TestUnreadableFileIsNeverReplaced(t *testing.T) {
	for name, make := range map[string]func(p string) error{
		"a link to itself":  func(p string) error { return os.Symlink(p, p) },
		"a link to nowhere": func(p string) error { return os.Symlink(p+".gone", p) },
		"a folder":          func(p string) error { return os.Mkdir(p, 0o755) },
		"not yaml":          func(p string) error { return os.WriteFile(p, []byte("a: [1\nb: }\n"), 0o644) },
		"a key twice":       func(p string) error { return os.WriteFile(p, []byte("a: 1\na: 2\n"), 0o644) },
	} {
		root := book(t, "")
		p := Path(root)
		_ = os.Remove(p)
		if err := make(p); err != nil {
			t.Skip(err)
		}
		before, _ := os.Lstat(p)
		err := SetScalar(root, "issues", "seq", to(5))
		var bad *UnreadableError
		after, serr := os.Lstat(p)
		if !errors.As(err, &bad) || serr != nil || !os.SameFile(before, after) {
			t.Errorf("%s: %v, %v", name, err, serr)
		}
		if l, _ := os.ReadDir(filepath.Dir(p)); len(l) != 1 {
			t.Errorf("%s: left files behind: %v", name, l)
		}
	}
}

func TestLinkedFileStaysALink(t *testing.T) {
	root := book(t, "")
	real := filepath.Join(t.TempDir(), "shared.yaml")
	if err := os.WriteFile(real, []byte("timezone: UTC\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(Path(root))
	if err := os.Symlink(real, Path(root)); err != nil {
		t.Skip(err)
	}
	if err := SetScalar(root, "issues", "seq", to(5)); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(Path(root)); st.Mode()&os.ModeSymlink == 0 || !strings.Contains(text(t, root), "UTC\nissues") {
		t.Error("the link was replaced")
	}
}

// Another program writes the file between the read and the write: the
// change is made again on what it wrote.
func TestChangeMeanwhileIsKept(t *testing.T) {
	t.Cleanup(func() { beforeReplace = func() {} })
	root := book(t, "issues:\n  seq: 1\n")
	n := 0
	beforeReplace = func() {
		if n++; n == 1 {
			put(t, root, "timezone: UTC\nissues:\n  seq: 8\n")
		}
	}
	max := func(old any) any {
		if v, ok := old.(int); ok && v >= 5 {
			return nil
		}
		return 5
	}
	if err := SetScalar(root, "issues", "seq", max); err != nil || text(t, root) != "timezone: UTC\nissues:\n  seq: 8\n" {
		t.Errorf("%v %q", err, text(t, root))
	}
	beforeReplace = func() { n++; put(t, root, "x: "+strings.Repeat("1", n)+"\n") }
	if err := SetScalar(root, "issues", "seq", to(9)); !errors.Is(err, ErrBusy) || strings.Contains(text(t, root), "seq") {
		t.Errorf("%v %q", err, text(t, root))
	}
}

// Entries in both forms: only the touched keys change, comments and
// unknown keys included.
func TestListEntries(t *testing.T) {
	in := `explorer:
  sort: name
  folders: # styles
    # the work
    - {path: A, tone: info, glow: "a, b}"} # keep
    - path: 'B: b' # name
      tone: rainbow # new
      extra: |
        text
          more

    - tone: ink
      path: C
    - {tone: ink, path: "D"}
    - {path: E, icon: folder.star}
timezone: UTC
`
	want := `explorer:
  sort: name
  folders: # styles
    # the work
    - {path: A, glow: "a, b}", inherit: false} # keep
    - path: 'B2, x' # name
      icon: folder.star
      extra: |
        text
          more

    - path: C
    - {path: "D"}
    - {path: "yes", tone: primary}
timezone: UTC
`
	for _, crlf := range []bool{false, true} {
		conv := func(s string) string {
			if crlf {
				return strings.ReplaceAll(s, "\n", "\r\n")
			}
			return s
		}
		root := book(t, conv(in))
		_, err := EditList(root, "explorer", "folders", func([]any) ([]Edit, [][]KV, error) {
			return []Edit{
				{Index: 0, Set: []KV{{"tone", nil}, {"inherit", false}}},
				{Index: 1, Set: []KV{{"path", "B2, x"}, {"tone", nil}, {"icon", "folder.star"}}},
				{Index: 2, Set: []KV{{"tone", nil}}},
				{Index: 3, Set: []KV{{"tone", nil}}},
				{Index: 4, Remove: true},
			}, [][]KV{{{"path", "yes"}, {"tone", "primary"}}}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := text(t, root); got != conv(want) {
			t.Errorf("crlf %v:\n%s\nwant\n%s", crlf, got, conv(want))
		}
	}
}

func TestListComesAndGoes(t *testing.T) {
	add := func(l []any) ([]Edit, [][]KV, error) { return nil, [][]KV{{{"path", "A"}, {"tone", "info"}}}, nil }
	clear := func(l []any) (e []Edit, _ [][]KV, _ error) {
		for i := range l {
			e = append(e, Edit{Index: i, Remove: true})
		}
		return e, nil, nil
	}
	for in, want := range map[string][2]string{
		"timezone: UTC\n":                    {"timezone: UTC\nexplorer:\n  folders:\n    - {path: A, tone: info}\n", "timezone: UTC\n"},
		"explorer:\n  sort: name\nz: 1\n":    {"explorer:\n  folders:\n    - {path: A, tone: info}\n  sort: name\nz: 1\n", "explorer:\n  sort: name\nz: 1\n"},
		"explorer:\n  folders:\nz: 1\n":      {"explorer:\n  folders:\n    - {path: A, tone: info}\nz: 1\n", "z: 1\n"},
		"explorer: # mine\nz: 1\n":           {"explorer: # mine\n  folders:\n    - {path: A, tone: info}\nz: 1\n", "explorer: # mine\nz: 1\n"},
		"explorer:\n  folders:\n  - path: B": {"explorer:\n  folders:\n  - path: B\n  - {path: A, tone: info}\n", ""},
	} {
		root := book(t, in)
		if _, err := EditList(root, "explorer", "folders", add); err != nil || text(t, root) != want[0] {
			t.Errorf("%q: %v\n%s", in, err, text(t, root))
		}
		if _, err := EditList(root, "explorer", "folders", clear); err != nil || text(t, root) != want[1] {
			t.Errorf("%q emptied: %v\n%q", in, err, text(t, root))
		}
	}
}
