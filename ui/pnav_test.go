package ui

// SPEC-NAVEGACAO-PROJETOS N1 on the TUI: the shared vectors in
// spec/vectors/projnav through the Go reference package (views, history,
// the `g`-digit machine, the command line), then the same vectors where
// they meet the TUI's own keys and pane history, and the goldens of the
// view bar, the view picker and the empty Ciclo / Relatórios. Skips cleanly
// without the spec dir (as the keymap runner does).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/projnav"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// pnavVectors reads spec/vectors/projnav/<name> into v.
func pnavVectors(t *testing.T, name string, v any) {
	t.Helper()
	cands := []string{"../spec/vectors/projnav", "../../spec/vectors/projnav"}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		cands = append([]string{filepath.Join(s, "vectors", "projnav")}, cands...)
	}
	for _, c := range cands {
		b, err := os.ReadFile(filepath.Join(c, name))
		if err != nil {
			continue
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return
	}
	t.Skip("spec/vectors/projnav not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
}

type pnavViews struct {
	Registry []struct {
		Digit int    `json:"digit"`
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"registry"`
	Default []struct {
		Overview bool   `json:"overview"`
		Expect   string `json:"expect"`
	} `json:"default"`
	Step []struct {
		From   string `json:"from"`
		By     int    `json:"by"`
		Expect string `json:"expect"`
	} `json:"step"`
	Parse []struct {
		View    string  `json:"view"`
		Display string  `json:"display"`
		Expect  *string `json:"expect"`
	} `json:"parse"`
	Cursor []struct {
		Name      string   `json:"name"`
		View      string   `json:"view"`
		Shared    string   `json:"shared"`
		Visible   []string `json:"visible"`
		Ancestors []string `json:"ancestors"`
		Expect    string   `json:"expect"`
	} `json:"cursor"`
}

type pnavHistCase struct {
	Name   string          `json:"name"`
	Ops    []projnav.Op    `json:"ops"`
	Expect projnav.History `json:"expect"`
}

type pnavJump struct {
	Keys []struct {
		Keys   []string           `json:"keys"`
		Expect projnav.GotoResult `json:"expect"`
	} `json:"keys"`
	Cmdline []struct {
		Line   string           `json:"line"`
		Expect *projnav.Command `json:"expect"`
	} `json:"cmdline"`
}

// TestProjnavVectors holds the shared package to the N1 vectors (views,
// history, the `g`-digit machine, the command line) in this suite.
func TestProjnavVectors(t *testing.T) {
	var views pnavViews
	pnavVectors(t, "views.json", &views)
	for _, c := range views.Registry {
		if v, _ := projnav.ByDigit(c.Digit); string(v) != c.ID || projnav.Labels[v] != c.Label {
			t.Errorf("registry %d: %s %q", c.Digit, v, projnav.Labels[v])
		}
	}
	for _, c := range views.Default {
		if got := projnav.Default(c.Overview); string(got) != c.Expect {
			t.Errorf("default overview=%v: %s", c.Overview, got)
		}
	}
	for _, c := range views.Step {
		if got := projnav.StepView(projnav.View(c.From), c.By); string(got) != c.Expect {
			t.Errorf("step %s %+d: %s", c.From, c.By, got)
		}
	}
	for _, c := range views.Parse {
		got, ok := projnav.Parse(c.View, c.Display)
		if (c.Expect == nil) == ok || (ok && string(got) != *c.Expect) {
			t.Errorf("parse %q/%q: %q %v", c.View, c.Display, got, ok)
		}
	}
	for _, c := range views.Cursor {
		if got := projnav.CursorIn(projnav.View(c.View), c.Shared, c.Visible, c.Ancestors); got != c.Expect {
			t.Errorf("cursor %s: %q", c.Name, got)
		}
	}
	var hist struct {
		Cases []pnavHistCase `json:"cases"`
	}
	pnavVectors(t, "history.json", &hist)
	for _, c := range hist.Cases {
		h := projnav.NewHistory()
		for _, op := range c.Ops {
			h.Apply(op)
		}
		if !reflect.DeepEqual(pnavNorm(h.Entries), pnavNorm(c.Expect.Entries)) || h.At != c.Expect.At || h.Panel != c.Expect.Panel || h.Edge != c.Expect.Edge {
			t.Errorf("history %s: %+v", c.Name, h)
		}
	}
	var jump pnavJump
	pnavVectors(t, "jump.json", &jump)
	for _, c := range jump.Keys {
		got := projnav.GotoKeys(c.Keys)
		if got.Result != c.Expect.Result || got.N != c.Expect.N || got.Text != c.Expect.Text || strings.Join(got.Rest, " ") != strings.Join(c.Expect.Rest, " ") {
			t.Errorf("keys %v: %+v", c.Keys, got)
		}
	}
	for _, c := range jump.Cmdline {
		got, ok := projnav.ParseCommand(c.Line)
		if (c.Expect == nil) == ok {
			t.Errorf("cmdline %q: ok=%v", c.Line, ok)
			continue
		}
		if ok && (got.ID != c.Expect.ID || fmt.Sprint(got.Args) != fmt.Sprint(pnavArgs(c.Expect.Args))) {
			t.Errorf("cmdline %q: %+v", c.Line, got)
		}
	}
}

func pnavNorm(es []projnav.Entry) []projnav.Entry {
	if len(es) == 0 {
		return nil
	}
	return es
}

// pnavArgs turns JSON numbers into the ints ParseCommand returns.
func pnavArgs(a map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		if f, ok := v.(float64); ok {
			v = int(f)
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// --- where the vectors meet the TUI -------------------------------------------------

// pnavBook is a v2 book with the vectors' paths: two projects, the
// overview, two issues of Web and two notes.
func pnavBook(t *testing.T) (Model, string) {
	t.Helper()
	m, _, dir := p2Book(t, 0)
	for _, d := range []string{"Projetos", "Issues/2026/12", "Notas"} {
		_ = os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	for _, p := range []string{"Projetos/Web.md", "Projetos/Server.md"} {
		mustWrite(t, filepath.Join(dir, p), "---\nlumi: project\ntitle: "+strings.TrimSuffix(filepath.Base(p), ".md")+"\n---\n# x\n")
	}
	mustWrite(t, filepath.Join(dir, "Projetos/Visão geral.md"), "---\nlumi: project\ntitle: Visão geral\nscope: all\n---\n# Visão geral\n")
	for i, k := range []string{"LUMI-41", "LUMI-7"} {
		mustWrite(t, filepath.Join(dir, "Issues/2026/12", k+".md"), fmt.Sprintf("---\nlumi: issue\nkey: %s\ntitle: Item %d\nstatus: todo\ntype: task\nprojects:\n  - \"[[Web]]\"\nrank: %s\n---\n# %s\n", k, i, rankOf(i+1), k))
	}
	for _, n := range []string{"Notas/A.md", "Notas/B.md"} {
		mustWrite(t, filepath.Join(dir, n), "# "+n+"\n")
	}
	return m, dir
}

// pnavOpen shows rel in the focused pane as a navigation (a push).
func pnavOpen(t *testing.T, m Model, dir, rel string) Model {
	t.Helper()
	note, err := filesystem.ReadNote(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	if m.ws == nil {
		m.ws = &workspace{bufs: map[string]*noteBuffer{}}
	}
	if m.floatExp {
		m.closeOverlay()
	}
	m.syncFocusOut()
	cmd := m.openNoteIn(note, "replace")
	m.viewMode = ViewFullNote
	m = p2Settle(t, m, cmd)
	m.observeNav()
	return m
}

// pnavHistOf reads the focused pane's history as projnav entries.
func pnavHistOf(m Model, dir string) projnav.History {
	h := projnav.History{At: -1}
	if m.ws == nil || m.ws.focus == nil {
		return h
	}
	n := m.ws.nodeOf(m.ws.focus)
	if n == nil || n.hist == nil {
		return h
	}
	for _, e := range n.hist.entries {
		rel, _ := filepath.Rel(dir, e.path)
		rel = filepath.ToSlash(rel)
		switch e.kind {
		case "project2":
			var pe projnav.Entry
			_ = json.Unmarshal([]byte(e.extra), &pe)
			if pe.Cursor != "" {
				pe.Cursor = strings.TrimSuffix(filepath.Base(pe.Cursor), ".md") // the vectors name issues by key
			}
			h.Entries = append(h.Entries, pe)
		default:
			kind := "note"
			if strings.Contains(frontmatterOf(e.path), "lumi: issue") {
				kind = "issue"
			}
			h.Entries = append(h.Entries, projnav.Entry{Kind: kind, Target: rel})
		}
	}
	h.At, h.Edge = n.hist.cur, n.hist.edge
	if v := m.focusedP2(); v != nil {
		h.Panel = v.panel.open
	}
	return h
}

// TestPnavHistoryVectorsOnTUI drives the TUI's pane history with the
// history vectors' ops: a view, lens, filter, grouping or cursor change
// updates the project entry, navigations push and close the panel, and
// back restores the view state without the panel.
func TestPnavHistoryVectorsOnTUI(t *testing.T) {
	var hist struct {
		Cases []pnavHistCase `json:"cases"`
	}
	pnavVectors(t, "history.json", &hist)
	for _, c := range hist.Cases {
		t.Run(c.Name, func(t *testing.T) {
			for _, op := range c.Ops {
				if op.Op == "cycle" {
					t.Skip("the viewed cycle lands with Ciclo (N3)")
				}
			}
			m, dir := pnavBook(t)
			for _, op := range c.Ops {
				v := m.focusedP2()
				switch op.Op {
				case "open_note", "open_issue":
					m = pnavOpen(t, m, dir, op.Target)
				case "open_project", "overview":
					if op.Remembered != "" {
						key := m.activeBookID + "/" + op.Target
						m.cfg.SetProjectDisplay(key, string(op.Remembered))
					}
					tm, cmd := m.showP2(p2Project{Path: op.Target, Overview: op.Op == "overview"}, string(op.View), false)
					m = p2Settle(t, tm.(Model), cmd)
				case "view":
					if v != nil {
						mm, c2 := m.p2SetView(v, op.View)
						m = p2Settle(t, mm, c2)
					}
				case "lens", "filter", "group", "cursor":
					if v != nil {
						switch op.Op {
						case "lens":
							v.lens = op.Value
						case "filter":
							v.query = op.Value
						case "group":
							for i, g := range p2GroupIDs {
								if g == op.Value {
									v.group = i
								}
							}
						case "cursor":
							v.focus = "Issues/2026/12/" + op.Value + ".md"
							v.shared = v.focus // the person moved it
						}
					}
				case "panel_open":
					if v != nil {
						v.panel.open = true
					}
				case "back", "forward":
					mm, cmd := m.navMove(map[string]int{"back": -1, "forward": 1}[op.Op])
					m = p2Settle(t, mm, cmd)
				}
				m.observeNav()
			}
			got := pnavHistOf(m, dir)
			if !reflect.DeepEqual(pnavNorm(got.Entries), pnavNorm(c.Expect.Entries)) || got.At != c.Expect.At || got.Panel != c.Expect.Panel || got.Edge != c.Expect.Edge {
				t.Errorf("TUI history\n got %+v\nwant %+v", got, c.Expect)
			}
		})
	}
}

// TestPnavViewKeysMeetVectors: the digits, `]v` / `[v` and the defaults
// of the TUI give the views the registry, step and default vectors name;
// the bar labels are the registry's.
func TestPnavViewKeysMeetVectors(t *testing.T) {
	var views pnavViews
	pnavVectors(t, "views.json", &views)
	m, _, _ := p2Book(t, 3)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	if want := views.Default[0]; string(v.viewID()) != want.Expect {
		t.Fatalf("opened on %s, want %s", v.viewID(), want.Expect)
	}
	for _, c := range views.Registry {
		m = p2Settle(t, keys(t, m, fmt.Sprint(c.Digit)), nil)
		if string(v.viewID()) != c.ID || p2ViewLabel(v.viewID()) != c.Label {
			t.Errorf("%d → %s %q, want %s %q", c.Digit, v.viewID(), p2ViewLabel(v.viewID()), c.ID, c.Label)
		}
	}
	for _, c := range views.Step {
		if c.By != 1 && c.By != -1 || projnav.Digit(projnav.View(c.From)) == 0 {
			continue // the keys step by one from a real view
		}
		m, _ = m.p2SetView(v, projnav.View(c.From))
		k := map[int]string{1: "]", -1: "["}[c.By]
		m = p2Settle(t, keys(t, m, k, "v"), nil)
		if string(v.viewID()) != c.Expect {
			t.Errorf("%sv from %s → %s, want %s", k, c.From, v.viewID(), c.Expect)
		}
	}
}

// TestPnavGotoKeysMeetVectors feeds the jump vectors' `g`-digit sequences
// to the TUI: pending shows "g42" (the legend and the pending text),
// Enter jumps (here, a book without cycles: the notice in place), Esc and other keys drop it
// and the other key is handled alone, and `g` + digit never picks a view.
func TestPnavGotoKeysMeetVectors(t *testing.T) {
	var jump pnavJump
	pnavVectors(t, "jump.json", &jump)
	for _, c := range jump.Keys {
		m, _, _ := p2Book(t, 3)
		m = p2Open(t, m, "App")
		v := m.ws.focus.p2
		focus := v.focus
		for _, k := range c.Keys {
			msg, _ := kmKey(k)
			next, cmd := m.Update(msg)
			m = p2Settle(t, next.(Model), cmd)
		}
		name := strings.Join(c.Keys, " ")
		switch c.Expect.Result {
		case "pending":
			if v.prefix != c.Expect.Text {
				t.Errorf("%s: pending %q, want %q", name, v.prefix, c.Expect.Text)
			}
			if len(c.Keys) > 1 && !strings.Contains(stripAnsi(m.View()), c.Expect.Text) {
				t.Errorf("%s: the legend does not show %q", name, c.Expect.Text)
			}
		case "goto":
			// a book without cycles: the jump refuses in place (§6.3)
			if v.prefix != "" || m.statusMsg != i18n.T(i18n.PnavCycNone) && len(c.Expect.Rest) == 0 || v.viewID() != projnav.ViewBoard {
				t.Errorf("%s: prefix %q status %q view %s", name, v.prefix, m.statusMsg, v.viewID())
			}
		case "cancel", "drop":
			moved := v.focus != focus
			if v.prefix != "" || v.viewID() != projnav.ViewBoard || moved != (strings.Join(c.Expect.Rest, " ") == "j") {
				t.Errorf("%s: prefix %q view %s moved %v", name, v.prefix, v.viewID(), moved)
			}
		case "other":
			if strings.HasPrefix(v.prefix, "g") && len(v.prefix) > 1 {
				t.Errorf("%s: a cycle number started (%q)", name, v.prefix)
			}
			if c.Keys[0] != "g" {
				// digits outside `g` pick views at once: the last one wins
				last := projnav.View("")
				for _, k := range c.Keys {
					if d := int(k[0] - '0'); len(k) == 1 && d >= 1 && d <= 6 {
						last, _ = projnav.ByDigit(d)
					}
				}
				if v.viewID() != last {
					t.Errorf("%s: view %s, want %s", name, v.viewID(), last)
				}
			}
		}
	}
}

// TestPnavZonesAndEdges: Esc's ladder, Tab with no issue, the board's
// edges and the panel's refusals (§3.1–§3.3).
func TestPnavZonesAndEdges(t *testing.T) {
	m, _, _ := p2Book(t, 4)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	// the first column refuses h with its notice; Esc with nothing open
	// is consumed silently and never leaves the project
	m = keys(t, m, "h")
	if m.statusMsg != "primeira coluna" || v.refused != 1 {
		t.Fatalf("h at the first column: %q (%d)", m.statusMsg, v.refused)
	}
	m = keys(t, m, "esc")
	if m.ws.focus.p2 != v || m.statusMsg != "" {
		t.Fatalf("Esc left or spoke: %q", m.statusMsg)
	}
	// the ladder: the selection, then the panel; the filter stays
	v.query = "status:todo"
	m = keys(t, m, "V", "tab", "tab", "esc")
	if v.visual || !v.panel.open || v.query == "" {
		t.Fatalf("Esc 1: visual %v panel %v query %q", v.visual, v.panel.open, v.query)
	}
	m = keys(t, m, "esc")
	if v.panel.open || v.query == "" {
		t.Fatalf("Esc 2: panel %v query %q", v.panel.open, v.query)
	}
	// with the panel focused the board's keys are refused there
	m = keys(t, m, "tab")
	col, _ := v.focusColumn(v.layout())
	for _, k := range []string{"l", "L", "v", "3", "]", "c"} {
		m = keys(t, m, k)
	}
	if c2, _ := v.focusColumn(v.layout()); c2 != col || v.viewID() != projnav.ViewBoard || m.popup != nil || !v.panel.focus {
		t.Fatalf("a panel key reached the board (col %d → %d, view %s)", col, c2, v.viewID())
	}
	if !strings.Contains(m.statusMsg, "não age no painel") {
		t.Fatalf("no refusal notice: %q", m.statusMsg)
	}
	// g a is the board's (Ciclo atual): refused in the panel
	m = keys(t, m, "g", "a")
	if m.statusMsg != "g a não age no painel" || m.acct != nil || !v.panel.focus {
		t.Fatalf("g a in the panel: %q", m.statusMsg)
	}
	// Relatórios: Tab has no issue; R is 6 with its notice
	m = keys(t, m, "tab", "esc", "R") // back to the body, the panel closed
	if v.viewID() != projnav.ViewReports || m.statusMsg != "R agora é 6 · Relatórios" {
		t.Fatalf("R: %s %q", v.viewID(), m.statusMsg)
	}
	m = keys(t, m, "tab")
	if m.statusMsg != "sem issue aqui" || v.panel.open {
		t.Fatalf("Tab on Relatórios: %q", m.statusMsg)
	}
	// Ciclo in a book without cycles (its empty state): no issue either
	m = keys(t, m, "4", "tab")
	if v.viewID() != projnav.ViewCycle || m.statusMsg != "sem issue aqui" || v.panel.open {
		t.Fatalf("Tab on Ciclo: %s %q", v.viewID(), m.statusMsg)
	}
}

// TestPnavPanelLetsShellGThrough: §3.1, the shell's g prefixes (g b)
// reach the shell from the focused panel; only the board's g a refuses.
func TestPnavPanelLetsShellGThrough(t *testing.T) {
	m, _, _ := p2Book(t, 4)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	m = keys(t, m, "tab")
	if !v.panel.focus {
		t.Fatal("panel not focused")
	}
	m = keys(t, m, "g", "b")
	if m.viewMode != ViewStart || strings.Contains(m.statusMsg, "painel") {
		t.Fatalf("g b from the panel did not open the books (%v, %q)", m.viewMode, m.statusMsg)
	}
}

// TestPnavNoteAndCommands: Space v s and :nota show the project note's
// source; :ciclo opens Ciclo; a view change never pushes history.
func TestPnavNoteAndCommands(t *testing.T) {
	m, _, _ := p2Book(t, 2)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	n := m.ws.nodeOf(m.ws.focus)
	before := len(n.hist.entries)
	m = p2Settle(t, keys(t, m, "2", "3", "5", "1"), nil)
	if len(n.hist.entries) != before {
		t.Fatalf("view changes pushed history: %d → %d", before, len(n.hist.entries))
	}
	tm, _ := m.p2Command(v, "ciclo")
	m = tm.(Model)
	if v.viewID() != projnav.ViewCycle {
		t.Fatalf(":ciclo → %s", v.viewID())
	}
	m = keys(t, m, " ", "v", "s")
	if m.ws.focus.p2 != nil || m.ws.focus.view != viewSource {
		t.Fatalf("Space v s: p2 %v view %v", m.ws.focus.p2 != nil, m.ws.focus.view)
	}
}

// TestPnavGoldens: the view bar wide and under 100 columns, the view
// picker, and Ciclo and Relatórios in a book without cycles (pt-BR, one
// English).
func TestPnavGoldens(t *testing.T) {
	m, _, _ := p2Book(t, 4)
	m.width = 120
	m = p2Open(t, m, "App")
	golden(t, "pnav-bar-120x30", m.View())
	m = keys(t, m, "v")
	if m.popup == nil || !m.popup.picker {
		t.Fatal("v opened no view picker")
	}
	golden(t, "pnav-picker-120x30", m.View())
	m = keys(t, m, "4")
	golden(t, "pnav-cycle-empty-120x30", m.View())
	m = keys(t, m, "6")
	golden(t, "pnav-reports-empty-120x30", m.View())
	withLang(t, i18n.En)
	golden(t, "pnav-reports-empty-en-120x30", m.View())
	withLang(t, i18n.PtBR)
	m = keys(t, m, "1")
	m.width = 80
	golden(t, "pnav-bar-narrow-80x30", m.View())
	if out := stripAnsi(m.View()); !strings.Contains(out, "▾ Quadro") || strings.Contains(out, "2 Lista") {
		t.Fatalf("narrow bar:\n%s", out)
	}
}

// TestPnavCtrlOIsTextInTheComposer: inside the comment composer Ctrl-o
// never goes back in the pane history (§3.1).
func TestPnavCtrlOIsTextInTheComposer(t *testing.T) {
	m, dir := pnavBook(t)
	m = pnavOpen(t, m, dir, "Notas/A.md")
	m = pnavOpen(t, m, dir, "Projetos/Web.md")
	v := m.ws.focus.p2
	if v == nil {
		t.Fatal("Web did not open its screen")
	}
	m = p2Settle(t, m, m.loadP2(v))
	m = keys(t, m, "C")
	if s := m.activeSheet(); s == nil || !s.composing {
		t.Fatal("C opened no composer")
	}
	m = keys(t, m, "ctrl+o")
	if m.ws.focus.p2 != v || m.activeSheet() == nil {
		t.Fatal("Ctrl-o left the composer")
	}
	v.panel.sheet.close()
	v.panel.open, v.panel.focus = false, false
	m = keys(t, m, "ctrl+o") // from the body: back to the note
	if m.ws.focus.p2 != nil {
		t.Fatal("Ctrl-o from the body did not go back")
	}
}
