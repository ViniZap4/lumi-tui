package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/notaline"
	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/charmbracelet/lipgloss"
)

// spec/vectors/notaline through the TUI's wiring (docs/SPEC-QUADRO-VIVO
// §10.5, §11.1): the frontmatter as noteProps reads it into Compose,
// Fit with the separator propLine measures, the parsed comments as
// convInput hands them to Summarise. Skips when the spec dir is absent.

func nlVectors(t *testing.T, name string, v any) { specVectors(t, "notaline", name, v) }

// specVectors reads spec/vectors/<family>/<name> (the umbrella checkout
// or $LUMI_SPEC); skips when absent.
func specVectors(t *testing.T, family, name string, v any) {
	t.Helper()
	cands := []string{"../spec/vectors/" + family, "../../spec/vectors/" + family}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		cands = append([]string{filepath.Join(s, "vectors", family)}, cands...)
	}
	for _, c := range cands {
		if b, err := os.ReadFile(filepath.Join(c, name)); err == nil {
			if err := json.Unmarshal(b, v); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return
		}
	}
	t.Skip("spec/vectors/" + family + " not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
}

// sameJSON compares through the JSON form (number types normalise).
func sameJSON(t *testing.T, name string, got, want any) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	var gv, wv any
	_ = json.Unmarshal(g, &gv)
	_ = json.Unmarshal(w, &wv)
	if !reflect.DeepEqual(gv, wv) {
		t.Errorf("%s:\n got  %s\n want %s", name, g, w)
	}
}

func TestNotalinePropVectors(t *testing.T) {
	var f struct {
		Compose []struct {
			Name   string          `json:"name"`
			Input  notaline.Input  `json:"input"`
			Expect json.RawMessage `json:"expect"`
		} `json:"compose"`
		Fit []struct {
			Name  string `json:"name"`
			Input struct {
				Items  []notaline.FitItem `json:"items"`
				Sep    int                `json:"sep"`
				More   int                `json:"more"`
				Budget int                `json:"budget"`
			} `json:"input"`
			Expect json.RawMessage `json:"expect"`
		} `json:"fit"`
	}
	nlVectors(t, "propline.json", &f)
	for _, c := range f.Compose {
		meta, keys := map[string]any{}, []string{}
		for _, p := range c.Input.Props {
			meta[p.Key] = p.Value
			keys = append(keys, p.Key)
		}
		in := c.Input
		_, issue := meta["status"]
		in.Props = noteProps(meta, keys, ops.PropCtx{Issue: issue})
		var want any
		_ = json.Unmarshal(c.Expect, &want)
		sameJSON(t, "compose/"+c.Name, notaline.Compose(in), want)
	}
	for _, c := range f.Fit {
		if c.Input.Sep != lipgloss.Width(lineSep) {
			t.Fatalf("fit/%s: sep %d, the TUI measures %d", c.Name, c.Input.Sep, lipgloss.Width(lineSep))
		}
		kept, more, clipped := notaline.Fit(c.Input.Items, c.Input.Sep, c.Input.Budget, c.Input.More)
		var want any
		_ = json.Unmarshal(c.Expect, &want)
		sameJSON(t, "fit/"+c.Name, map[string]any{"kept": kept, "more": more, "clipped": clipped}, want)
	}
}

func TestNotalineConvVectors(t *testing.T) {
	var f struct {
		Cases []struct {
			Name   string             `json:"name"`
			Input  notaline.ConvInput `json:"input"`
			Expect json.RawMessage    `json:"expect"`
		} `json:"cases"`
	}
	nlVectors(t, "convline.json", &f)
	for _, c := range f.Cases {
		var n convNote
		for _, th := range c.Input.Threads {
			ct := ops.CommentThread{Root: th.Root, Resolved: th.Resolved}
			for i, cm := range th.Comments {
				n.comments = append(n.comments, ops.Comment{ID: cm.ID, Author: cm.Author, Agent: cm.Agent, At: cm.At})
				if i > 0 {
					ct.Replies = append(ct.Replies, cm.ID)
				}
			}
			n.threads = append(n.threads, ct)
		}
		in := convInput(n, c.Input.Me, c.Input.LastSeen, c.Input.Draft)
		in.Pending, in.CanComment = c.Input.Pending, c.Input.CanComment
		var want any
		_ = json.Unmarshal(c.Expect, &want)
		sameJSON(t, c.Name, notaline.Summarise(in), want)
	}
}

// The prototype issue fitted in cells (§11.1 TUI): the whole line when
// it fits, `● Revisão · p1 · vence dom · 1 atrasada · +6` in the
// 120-column panel (44 inner), `● Revisão · 1 atrasada · +8` at 80 (28).
func TestPropLineFitsTheBox(t *testing.T) {
	in := notaline.Input{Today: "2026-12-11", Tasks: notaline.Tasks{Total: 3, Done: 1, Late: 1}}
	meta := map[string]any{"status": "revisao", "type": "bug", "priority": "p1", "assignee": "ana", "due": "2026-12-13", "start": "",
		"projects": []any{"projetos/lumi-0.5.md"}, "cycle": "ciclos/ciclo-42.md", "labels": []any{"sync", "offline"}, "est": 3, "parent": "issues/LUMI-270.md"}
	in.Props = noteProps(meta, nil, ops.PropCtx{Issue: true})
	look := func(string) (string, string, string) { return "●", "Revisão", "accent" }
	item := func(it notaline.Item) (string, string) { return lineItem(it, "2026-12-11", look) }
	l := notaline.Compose(in)
	for w, want := range map[int]string{
		80: "● Revisão · p1 · @ana · vence dom · 1/3 · 1 atrasada · +5",
		44: "● Revisão · p1 · vence dom · 1 atrasada · +6",
		28: "● Revisão · 1 atrasada · +8",
		20: "● Revisão · 1 atras…",
	} {
		if got := stripAnsi(propLine(l, w, item)); got != want {
			t.Errorf("%d cells: %q, want %q", w, got, want)
		}
		if got := lipgloss.Width(propLine(l, w, item)); got > w {
			t.Errorf("%d cells: %d wide", w, got)
		}
	}
	if propLine(notaline.Compose(notaline.Input{Today: "2026-12-11"}), 40, item) != "" {
		t.Error("an empty note has a line")
	}
}

func TestDateChips(t *testing.T) {
	for _, c := range []struct {
		key, day string
		over     bool
		want     string
	}{
		{"due", "2026-12-13", false, "vence dom"},
		{"due", "2026-12-12", false, "vence amanhã"},
		{"due", "2026-12-10", true, "venceu ontem"},
		{"due", "2026-12-01", true, "venceu 1 dez"},
		{"target", "2027-01-15", false, "alvo 15 jan"},
		{"start", "2026-12-11", false, "início hoje"},
	} {
		if got := dateChip(c.key, c.day, "2026-12-11", c.over); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.key, c.day, got, c.want)
		}
	}
}

// The conversation line drops the resolved count, then the latest
// activity; the open count, pending and draft stay. The dot leads.
func TestConvLineNarrows(t *testing.T) {
	now := mustTime(t, "2026-12-11 16:20")
	c := notaline.Conv{Show: true, Open: 2, Resolved: 1, Unread: true, Draft: true,
		Last: &notaline.Last{Author: "vinizap", Agent: true, At: "2026-12-11 14:20"}}
	for w, want := range map[int]string{
		80: "● 2 conversas · @vinizap (agente) há 2 h · 1 resolvida · rascunho",
		51: "● 2 conversas · @vinizap (agente) há 2 h · rascunho",
		30: "● 2 conversas · rascunho",
		10: "● 2 conve…",
	} {
		if got := stripAnsi(convLine(c, now, w)); got != want {
			t.Errorf("%d: %q, want %q", w, got, want)
		}
	}
	if got := stripAnsi(convLine(notaline.Conv{Show: true, Resolved: 3}, now, 40)); got != "3 resolvidas" {
		t.Errorf("all resolved: %q", got)
	}
	if convLine(notaline.Conv{Hint: true}, now, 40) != "" {
		t.Error("the TUI shows a line without comments")
	}
}

// The comments section the reader hides is the one comment.add writes
// into: vectors/quadro comments.json `section` through withoutComments.
func TestWithoutCommentsVectors(t *testing.T) {
	var f struct {
		Section []struct {
			Name    string `json:"name"`
			Text    string `json:"text"`
			Heading string `json:"heading"`
			Expect  *struct {
				Start int `json:"start"`
				End   int `json:"end"`
			} `json:"expect"`
		} `json:"section"`
	}
	specVectors(t, "quadro", "comments.json", &f)
	if len(f.Section) == 0 {
		t.Skip("the spec predates the section vectors")
	}
	for _, c := range f.Section {
		_, hidden := withoutComments(c.Text, c.Heading)
		var got []int
		for i, h := range hidden {
			if h {
				got = append(got, i)
			}
		}
		var want []int
		if c.Expect != nil {
			for i := c.Expect.Start; i < c.Expect.End; i++ {
				want = append(want, i)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: hides %v, want %v", c.Name, got, want)
		}
	}
}

func TestWithoutComments(t *testing.T) {
	body := strings.Join([]string{
		"# Nota", "", "- [ ] a", "", "## Discussão", "", "> [!comment] @ana · 2026-12-05 10:00 ^c1", "> - [ ] not a task here",
		"### sub", "still hidden", "## Depois", "- [ ] b", "```", "## Comments", "```", "fim",
	}, "\n")
	got, hidden := withoutComments(body, "discussao")
	want := strings.Join([]string{"# Nota", "", "- [ ] a", "", "## Depois", "- [ ] b", "```", "## Comments", "```", "fim"}, "\n") + "\n"
	if got != want {
		t.Fatalf("body:\n%s", got)
	}
	if src := sourceTasks(body, hidden); !reflect.DeepEqual(src, []int{2, 11}) {
		t.Fatalf("tasks %v", src)
	}
	if b, h := withoutComments("# a\n\ntext\n", ""); b != "# a\n\ntext\n" || h != nil {
		t.Fatal("a note without comments changed")
	}
	if b, _ := withoutComments(body, ""); b != body {
		t.Fatal("another heading than the book's was hidden")
	}
}
