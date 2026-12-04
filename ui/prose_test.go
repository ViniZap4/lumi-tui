package ui

import (
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/internal/perfcorpus"
)

func TestSplitProseCalloutsAndFootnotes(t *testing.T) {
	segs, defs := splitProse("a[^x]\n\n> [!TIP]- Hi\n> body\n> more\n\nafter\n\n```\n> [!note] not a callout\n[^y]: not a def\n```\n[^x]: the note\n    not a continuation\n[^x]: second definition loses")
	if len(segs) != 3 || segs[1].callout != "TIP" || segs[1].fold != "-" || segs[1].title != "Hi" || segs[1].body != "body\nmore" {
		t.Fatalf("segs = %+v", segs)
	}
	if !strings.Contains(segs[2].body, "> [!note] not a callout") || !strings.Contains(segs[2].body, "[^y]: not a def") {
		t.Fatalf("fenced code was rewritten: %q", segs[2].body)
	}
	if len(defs) != 1 || defs["x"] != "the note" {
		t.Fatalf("defs = %v", defs)
	}
	// numbered by first reference; a reference without a definition stays text
	ids := map[string]int{}
	defs["z"] = "zed"
	if got := replaceFootRefs("see[^z] and[^x] and[^new] again[^z]", defs, ids); got != "see¹ and² and[^new] again¹" {
		t.Fatalf("refs = %q", got)
	}
}

func TestProseGolden(t *testing.T) {
	golden(t, "prose-60", newProseCache().render(proseSample, 60))
}

func TestProseCacheHits(t *testing.T) {
	c := newProseCache()
	a := c.render("# x", 30)
	b := c.render("# x", 30)
	if a != b || len(c.out) != 1 {
		t.Fatalf("cache: %d entries", len(c.out))
	}
	for i := 0; i < proseCacheCap+5; i++ {
		c.render(strings.Repeat("y", i+1), 30)
	}
	if len(c.out) > proseCacheCap {
		t.Fatalf("cache grew to %d", len(c.out))
	}
}

// The segment-cached render is byte-identical to an uncached one,
// and an edit to one segment re-renders only that one.
func TestProseSegmentsMatchSerialRender(t *testing.T) {
	md := perfcorpus.Prose(40 * perfcorpus.KB)
	c := newProseCache()
	want := renderProse(nil, md, 72)
	if got := c.render(md, 72); got != want {
		t.Fatal("parallel render differs from the serial one")
	}
	before := len(c.segs)
	edited := strings.Replace(md, "\n\n", "\n\nnovo parágrafo\n\n", 1)
	if got := c.render(edited, 72); got != renderProse(nil, edited, 72) {
		t.Fatal("render after an edit differs from the serial one")
	}
	if added := len(c.segs) - before; added != 1 {
		t.Fatalf("an edit to one segment rendered %d segments", added)
	}
}

func TestExplorerGolden(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, root+"/projects")
	mustWrite(t, root+"/projects/plan.md", "# plan\n")
	mustWrite(t, root+"/guide.md", proseSample)
	m := NewModelWithInitialNote(root, "")
	m = drive(m)
	m.width, m.height = 100, 30
	m = keys(t, m, "j")
	golden(t, "explorer-100x30", headerless(m.View()))
	m = keys(t, m, "g")
	// the which-key row is the overlay's footer now
	foot, _ := m.explorerFooter(m.overlayRect().w - 2)
	golden(t, "explorer-which-key-g", foot)
	m = keys(t, m, "esc", "enter")
	golden(t, "reader-100x30", headerless(m.View()))
}

// headerless drops the first line (it names the temp folder).
func headerless(s string) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[1:], "\n")
}

func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[len(lines)-n:], "\n")
}
