package kanban

import (
	"sort"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// Fuzz targets for the board parser and its edit planners (Phase 3
// quality harness, docs/phase3/research/09 Q6). Run locally with
//
//	go test ./kanban -run '^$' -fuzz FuzzParse -fuzztime 2m
//
// The nightly CI job runs each target for longer; any crasher lands in
// testdata/fuzz/<Target>/ and becomes a permanent regression input.

func seedBoards(f *testing.F) {
	f.Add(sample)
	f.Add("")
	f.Add("---\nkanban-plugin: board\n---\n\n## A\n\n- [ ] one\n")
	f.Add("## A\r\n- [x] crlf\r\n\t body\r\n## B\r\n")
	f.Add("## A\n```\n- [ ] fenced\n```\n- [ ] real\n%% kanban:settings\n%%")
	f.Add("## A\n- [ ] no newline at end")
	f.Add("## Só\n- [ ] ação 😀\n  - [ ] nested is body\n")
	f.Add("---\n---\n## \n- [ ]\n")
}

// checkBoard asserts the adapter's invariants: every card has a title
// line and the parsed board keeps the text it was parsed from.
func checkBoard(t *testing.T, text string, b *Board) {
	t.Helper()
	if b.Text != text {
		t.Fatal("board text changed")
	}
	for ci, c := range b.Columns {
		for ki, k := range c.Cards {
			if strings.Contains(k.Title, "\n") {
				t.Fatalf("column %d card %d title spans lines: %q", ci, ki, k.Title)
			}
		}
	}
}

// checkEdits asserts that planned edits fit the text (ascending,
// disjoint, on UTF-16 boundaries) and applies them.
func checkEdits(t *testing.T, text string, es []Edit) string {
	t.Helper()
	out, err := ops.ApplyWire(text, es)
	if err != nil {
		t.Fatalf("edits %+v do not fit %q: %v", es, text, err)
	}
	return out
}

func titles(b *Board) []string {
	var out []string
	for _, c := range b.Columns {
		for _, k := range c.Cards {
			// Title plus body: a move must not hand lines to another card.
			out = append(out, k.Title+"\x01"+strings.Join(k.Body, "\x01"))
		}
	}
	sort.Strings(out)
	return out
}

func cardCount(b *Board) int {
	n := 0
	for _, c := range b.Columns {
		n += len(c.Cards)
	}
	return n
}

// FuzzEdits drives every planner with fuzzed indices and checks the
// minimal-edit contract: edits are in range, toggle is one byte, and a
// move or a toggle never changes which cards exist.
func FuzzEdits(f *testing.F) {
	f.Add(sample, uint8(0), 0, 1, 1, 0, "novo")
	f.Add(sample, uint8(4), 0, 1, 1, 0, "")
	f.Add(sample, uint8(4), 0, 0, 0, 2, "")
	f.Add("## A\n- [ ] a\n- [ ] b\n## B\n", uint8(4), 0, 0, 1, 0, "")
	f.Add("## A\n- [ ] a", uint8(3), 0, 9, 0, 0, "x\ny")
	f.Fuzz(func(t *testing.T, text string, op uint8, c, i, tc, ti int, s string) {
		b := Parse(text)
		var es []Edit
		switch op % 6 {
		case 0:
			es = b.Toggle(c, i)
			// one character, or "[x] " for a card without a checkbox
			if len(es) > 1 || len(es) == 1 && es[0].To-es[0].From != 1 && !(es[0].From == es[0].To && es[0].Insert == "[x] ") {
				t.Fatalf("toggle is not a one-character edit: %+v", es)
			}
		case 1:
			es = b.SetText(c, i, s)
		case 2:
			es = b.Delete(c, i)
		case 3:
			es = b.Insert(c, i, s)
		case 4:
			es = b.Move(c, i, tc, ti)
			if len(es) > 2 {
				t.Fatalf("move is not one delete plus one insert: %+v", es)
			}
		case 5:
			es = b.AddColumn(s)
		}
		out := checkEdits(t, text, es)
		switch op % 6 {
		case 0, 4:
			// A toggle or a move must keep the same set of cards. Only
			// meaningful when the board text is plain LF and the moved
			// card's source is well-formed; the parser itself is the
			// oracle, so skip inputs it cannot re-read identically.
			if strings.ContainsRune(text, '\r') || strings.Contains(text, "```") || strings.Contains(text, "~~~") {
				return
			}
			after := Parse(out)
			if cardCount(after) != cardCount(b) {
				t.Fatalf("op %d changed the card count %d -> %d\nbefore:\n%q\nafter:\n%q", op%6, cardCount(b), cardCount(after), text, out)
			}
			if strings.Join(titles(after), "\x00") != strings.Join(titles(b), "\x00") {
				t.Fatalf("op %d changed the cards\nbefore %q\nafter  %q", op%6, titles(b), titles(after))
			}
		}
	})
}

// TestInsertSkipsOrphanIndentedLines: a card moved or added into an empty
// lane whose heading is followed by indented lines with no card above
// them used to absorb those lines as its body (found by the web
// fast-check properties; same planner shape here).
//
// The canonical go/ops cardInsertion does not port that fix from
// web-client kanban-edits.ts yet (lumi-spec follow-up), so this pins the
// web behaviour and skips until the spec planner gains it.
func TestInsertSkipsOrphanIndentedLines(t *testing.T) {
	t.Skip("go/ops cardInsertion lacks the kanban-edits.ts orphan-indent fix (lumi-spec follow-up)")
	text := "## A\n- [ ] plain item\n## B\n  indented\n"
	out := Apply(text, Parse(text).Move(0, 0, 1, 0))
	b := Parse(out)
	if got := b.Columns[1].Cards; len(got) != 1 || got[0].Title != "plain item" || len(got[0].Body) != 0 {
		t.Fatalf("moved card %+v in %q", got, out)
	}
	text = "## A\n\n\torphan\n\n\tmore\ntext\n"
	out = Apply(text, Parse(text).Insert(0, 0, "novo"))
	if got := Parse(out).Columns[0].Cards; len(got) != 1 || got[0].Title != "novo" || len(got[0].Body) != 0 {
		t.Fatalf("inserted card %+v in %q", got, out)
	}
}
