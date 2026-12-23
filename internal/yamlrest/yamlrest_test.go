package yamlrest

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func restOf(t *testing.T, doc string, known ...string) (string, error) {
	t.Helper()
	root, err := Root([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return Rest(root, known...)
}

func TestRestKeepsWhatIsNotKnown(t *testing.T) {
	for name, c := range map[string]struct{ doc, want string }{
		"none":      {"a: 1\nb: 2\n", ""},
		"blank":     {"# nothing\n", ""},
		"in order":  {"z: 1\na: 1\nnew: \"x\"\nb: 2\ny:\n  - 1\n  - k: v\n", "z: 1\nnew: \"x\"\ny:\n  - 1\n  - k: v\n"},
		"an alias":  {"a: &x {k: v}\nnew: *x\n", "new: {k: v}\n"},
		"a merge":   {"a: &x {a: 0, b: 1, far: 2}\n<<: *x\nnew: 1\n", "new: 1\nfar: 2\n"},
		"multiline": {"new: |\n  one\n\n  two\n", "new: |\n  one\n\n  two\n"},
	} {
		got, err := restOf(t, c.doc, "a", "b")
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, want %q", name, got, err, c.want)
		}
	}
}

func TestWriteIndents(t *testing.T) {
	rest, err := restOf(t, "new: |\n  one\n\n  two\nlist: [1, 2]\n")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("rows:\n  - id: 1\n")
	Write(&b, rest, "    ")
	var got struct {
		Rows []struct {
			ID   int
			New  string
			List []int
		}
	}
	if err := yaml.Unmarshal([]byte(b.String()), &got); err != nil {
		t.Fatalf("%v\n%s", err, b.String())
	}
	if len(got.Rows) != 1 || got.Rows[0].ID != 1 || got.Rows[0].New != "one\n\ntwo\n" || len(got.Rows[0].List) != 2 {
		t.Fatalf("%+v\n%s", got, b.String())
	}
}

// A few lines of aliases can stand for a tree of any size: refused, so that
// the caller leaves the file alone.
func TestRestRefusesAnAliasBomb(t *testing.T) {
	var b strings.Builder
	b.WriteString("a0: &a0 [1, 1, 1, 1, 1, 1, 1, 1, 1, 1]\n")
	for i := 1; i < 9; i++ {
		p, n := string(rune('0'+i-1)), string(rune('0'+i))
		b.WriteString("a" + n + ": &a" + n + " [" + strings.TrimSuffix(strings.Repeat("*a"+p+", ", 10), ", ") + "]\n")
	}
	if got, err := restOf(t, b.String()); err == nil {
		t.Fatalf("kept %d bytes", len(got))
	}
}
