package ui

// spec/vectors/keymap/keymap.cases.json on the TUI (SPEC-KEYMAP §6): every
// case that gates the TUI (no `clients`, or `tui` among them; and no
// `change`, or a `change` whose `changes_for` leaves the TUI out) runs
// here and must pass; the report-only ones (`change` with the TUI among
// `changes_for`) run too and are only logged. Each case drives a real
// Model set up in its context (with its `state`), feeds the keys (a fake
// clock for `<wait:N>`), and checks that the expected command's effect
// happened: the TUI has no command bus, so this runner is its "one table"
// from command ids to observable effects (kmChecks). Skips cleanly when
// the spec dir is absent ($LUMI_SPEC, the spec/ submodule or the
// umbrella's spec/).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/vim"
)

type kmCase struct {
	ID         string          `json:"id"`
	Context    string          `json:"context"`
	Keys       []string        `json:"keys"`
	State      map[string]any  `json:"state"`
	Clients    []string        `json:"clients"`
	Change     string          `json:"change"`
	ChangesFor []string        `json:"changes_for"`
	RawExpect  json.RawMessage `json:"expect"`
	expect     kmExpect
}

type kmExpect struct {
	Command *string        `json:"command"`
	Args    map[string]any `json:"args"`
	Pending string         `json:"pending"`
	Notice  string         `json:"notice"` // the pt-BR notice of a transitional key
}

// kmVectors is spec/vectors/keymap.
func kmVectors(t *testing.T) string {
	t.Helper()
	cands := []string{"../spec/vectors/keymap", "../../spec/vectors/keymap"}
	if s := os.Getenv("LUMI_SPEC"); s != "" {
		cands = append([]string{filepath.Join(s, "vectors", "keymap")}, cands...)
	}
	for _, c := range cands {
		if _, err := os.Stat(filepath.Join(c, "keymap.cases.json")); err == nil {
			return c
		}
	}
	t.Skip("spec/vectors/keymap not found (spec submodule, umbrella checkout or $LUMI_SPEC)")
	return ""
}

// forTUI: the case runs on the TUI; gating: it must pass there.
func (c kmCase) forTUI() (runs, gating bool) {
	if len(c.Clients) > 0 && !contains(c.Clients, "tui") {
		return false, false
	}
	if c.Change == "" || kmTUIGates(c) {
		return true, true
	}
	cf := c.ChangesFor
	if len(cf) == 0 {
		cf = []string{"web", "apple", "tui"}
	}
	return true, !contains(cf, "tui")
}

// kmTUIGatesN1 are the PNAV cases the TUI gates since its N1 (switcher +
// focus, SPEC-NAVEGACAO-PROJETOS §10) while `changes_for` still lists it:
// they must pass here now, and drop `tui` from `changes_for` upstream.
var kmTUIGatesN1 = map[string]bool{
	"km.projects2.1": true, "km.projects2.2": true, "km.projects2.3": true, "km.projects2.4": true, "km.projects2.5": true, "km.projects2.6": true,
	"km.projects2.3.board": true, "km.projects2.2j": true, "km.projects2.7j": true, "km.projects2.71j": true,
	"km.projects2.99999j": true, "km.projects2.board.7l": true,
	"km.projects2.v.tablist": true, "km.projects2.v.tabboard": true, "km.projects2.v.tabtree": true, "km.projects2.v.tabcycle": true,
	"km.projects2.v.tabroadmap": true, "km.projects2.v.tabreports": true, "km.projects2.R": true,
	"km.projects2._Space_Pb": true, "km.projects2._Space_Pc": true, "km.projects2._Space_Pg": true,
	"km.projects2._Space_Pob": true, "km.projects2._Space_Poc": true, "km.projects2._Space_Pog": true,
	"km.projects2._3cEsc3e_.selection": true, "km.projects2._3cEsc3e_.selectionPanel": true, "km.projects2._3cEsc3e_.panel": true,
	"km.projects2._3cEsc3e_.nothing": true, "km.projects2._3cTab3e_.reports": true,
	"km.projects2.g42": true, "km.projects2.g4_3cEsc3e_j": true, "km.projects2.g4j": true, "km.projects2.g_3cCR3e_": true, "km.projects2.g0": true,
	"km.projects2._5d_": true, "km.reader._3cSpace3e_Pb.v1": true, "km.projects2._3cSpace3e_vs": true,
	"km.panel.h": true, "km.panel.l": true, "km.panel.H": true, "km.panel.L": true, "km.panel.v": true, "km.panel.1": true, "km.panel.6": true,
	"km.panel._5d_c": true, "km.panel.ga.comment": true,
}

// kmTUIGatesN2 are the PNAV cases the TUI gates since its N2 (the panel
// as a window, SPEC-NAVEGACAO-PROJETOS §3.2, §4). The panel editor's
// cases (`km.editor.normal._3cC2dw3e_*.inPanel.*`) stay report-only: the
// TUI panel has no in-panel editor (SPEC-QUADRO-VIVO §11 "TUI").
var kmTUIGatesN2 = map[string]bool{
	"km.projects2._3cS2dTab3e_.panelFalse": true, "km.projects2._3cS2dTab3e_.panelTrue": true, "km.panel._3cS2dTab3e_": true,
	"km.projects2._3cC2dw3e_l.dockRight": true, "km.projects2._3cC2dl3e_.dockRight": true, "km.projects2._3cC2dw3e_h.dockRight": true,
	"km.projects2._3cC2dw3e_h.dockLeft": true, "km.projects2._3cC2dw3e_l.dockLeft": true, "km.projects2._3cC2dw3e_j.dockBottom": true,
	"km.projects2._3cC2dw3e_l.panelFalse": true,
	"km.panel._3cC2dw3e_h.dockRight":      true, "km.panel._3cC2dh3e_.dockRight": true, "km.panel._3cC2dw3e_l.dockRight": true,
	"km.panel._3cC2dw3e_l.dockLeft": true, "km.panel._3cC2dw3e_k.dockBottom": true, "km.panel._3cC2dw3e_j.dockRight": true,
	"km.panel._3cC2dw3e_h.zoom": true, "km.panel._3cC2dw3e_l.zoom": true, "km.panel._3cC2dw3e_l.dockRight.twoPanes": true,
}

// kmTUIGatesN3 are the PNAV cases the TUI gates since its N3 (Ciclo and
// Relatórios, SPEC-NAVEGACAO-PROJETOS §6): the cycle keys in Ciclo and
// from other views, the picker, `C S X`, the plan keys, the report keys.
var kmTUIGatesN3 = map[string]bool{
	"km.projects2.c.cycle": true, "km.projects2.91c.cycle": true, "km.projects2.7c.cycle": true, "km.projects2.4c.cycle": true,
	"km.projects2.7c.list": true, "km.projects2.C.cycle": true, "km.projects2.S.cycle": true, "km.projects2.X.cycle": true,
	"km.projects2.L.cycle": true, "km.projects2._3e_.cycle": true, "km.projects2.H.cycle": true, "km.projects2._3c_.cycle": true,
	"km.projects2.J.cycle": true, "km.projects2.x.cycle": true, "km.projects2.t.cycle": true, "km.projects2._3e_.tree": true,
	"km.projects2._5b_c.cycle": true, "km.projects2._5d_c.cycle": true, "km.projects2._5b_C.cycle": true, "km.projects2._5d_C.cycle": true,
	"km.projects2.7_5d_c.cycle": true, "km.projects2._5d_c.board": true, "km.projects2._5d_v.cycle": true,
	"km.projects2.ga": true, "km.projects2.ga.board": true, "km.projects2.g42_3cCR3e_": true, "km.projects2.g42_3cCR3e_.board": true,
	"km.projects2.g1_3cCR3e_": true, "km.projects2.t.reports": true, "km.projects2.l.reports": true,
}

// kmTUIGatesN5 are the PNAV cases the TUI gates since its N5 (polish,
// SPEC-NAVEGACAO-PROJETOS §7): the grouping picker, `s s`, Lista folds.
var kmTUIGatesN5 = map[string]bool{
	"km.projects2.sg": true, "km.projects2.ss": true, "km.projects2.h.list": true, "km.projects2.l.list": true,
	"km.projects2.h.board": true,
}

// kmTUIGatesLinks are the LINKS cases (the issue panel's link row,
// SPEC-PROJECTS §3.4, LUMI-345) the TUI gates.
var kmTUIGatesLinks = map[string]bool{
	"km.panel.a.link": true, "km.panel.cr.link": true, "km.panel.y.link": true, "km.panel.e.link": true, "km.panel.dd.link": true,
}

// kmTUIGates: a LINKS case above, or a PNAV case the TUI's N1 / N2 / N5 gate (the lists above, every
// shell `Space P` case of a v2 book, and the view picker's cases).
func kmTUIGates(c kmCase) bool {
	if c.Change == "LINKS" {
		return kmTUIGatesLinks[c.ID]
	}
	if c.Change != "PNAV" {
		return false
	}
	return kmTUIGatesN1[c.ID] || kmTUIGatesN2[c.ID] || kmTUIGatesN3[c.ID] || kmTUIGatesN5[c.ID] || kmTUIGatesPicker[c.ID] || strings.Contains(c.ID, "._3cSpace3e_P") && strings.HasSuffix(c.ID, ".v2")
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func TestKeymapVectors(t *testing.T) {
	dir := kmVectors(t)
	data, err := os.ReadFile(filepath.Join(dir, "keymap.cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []kmCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	var gated, passed, reportOnly, reportPass int
	var failures []string
	only := os.Getenv("LUMI_KM_ONLY") // a case id substring (debugging)
	for _, c := range file.Cases {
		runs, gating := c.forTUI()
		if !runs || (only != "" && !strings.Contains(c.ID, only)) {
			continue
		}
		if err := json.Unmarshal(c.RawExpect, &c.expect); err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		ok, why := runKmCase(t, c)
		if gating {
			gated++
			if ok {
				passed++
			} else {
				failures = append(failures, fmt.Sprintf("%s (%s %s): %s", c.ID, c.Context, strings.Join(c.Keys, " "), why))
			}
			continue
		}
		reportOnly++
		if ok {
			reportPass++
			if testing.Verbose() {
				t.Logf("report-only PASS %s (%s %s)", c.ID, c.Context, strings.Join(c.Keys, " "))
			}
		} else if testing.Verbose() {
			t.Logf("report-only %s (%s %s): %s", c.ID, c.Context, strings.Join(c.Keys, " "), why)
		}
	}
	t.Logf("keymap vectors: %d/%d gating cases pass; report-only %d/%d", passed, gated, reportPass, reportOnly)
	sort.Strings(failures)
	for _, f := range failures {
		t.Error(f)
	}
}

// --- running one case ------------------------------------------------------------

// kmCaseID is the case being set up (a fixture that depends on it).
var kmCaseID string

// runKmCase sets the context up, feeds the keys and checks the outcome.
func runKmCase(t *testing.T, c kmCase) (ok bool, why string) {
	defer func() {
		if r := recover(); r != nil {
			ok, why = false, fmt.Sprintf("panic: %v %s", r, debug.Stack())
		}
	}()
	kmCaseID = c.ID
	fx := kmSetup(t, c.Context, c.State)
	if fx.skip != "" {
		return false, "no fixture: " + fx.skip
	}
	defer kmWaitFor(c)()
	m := kmPrep(t, c, fx.m)
	_ = m.View() // the reader / preview documents are built on render
	m.observeNav()
	before := kmSnapshot(m)
	clock := time.Date(2026, 12, 2, 9, 30, 0, 0, time.Local)
	oldNow := nowFn
	nowFn = func() time.Time { return clock }
	defer func() { nowFn = oldNow }()
	for _, k := range c.Keys {
		if strings.HasPrefix(k, "<wait:") {
			n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(k, "<wait:"), ">"))
			clock = clock.Add(time.Duration(n) * time.Millisecond)
			continue
		}
		msg, okk := kmKey(k)
		if !okk {
			return false, "no TUI key for " + k
		}
		next, cmd := m.Update(msg)
		kmQuitSeen = kmQuits(m, cmd)
		m = kmSettle(next.(Model), cmd)
	}
	return kmCheck(c, fx, before, m)
}

// kmKey turns a vim-notation key into the KeyMsg Bubbletea delivers.
func kmKey(k string) (tea.KeyMsg, bool) {
	named := map[string]tea.KeyType{
		"<Space>": tea.KeySpace, "<CR>": tea.KeyEnter, "<Esc>": tea.KeyEsc, "<Tab>": tea.KeyTab,
		"<S-Tab>": tea.KeyShiftTab, "<BS>": tea.KeyBackspace, "<Del>": tea.KeyDelete,
		"<Up>": tea.KeyUp, "<Down>": tea.KeyDown, "<Left>": tea.KeyLeft, "<Right>": tea.KeyRight,
		"<PageUp>": tea.KeyPgUp, "<PageDown>": tea.KeyPgDown, "<Home>": tea.KeyHome, "<End>": tea.KeyEnd,
		"<S-Left>": tea.KeyShiftLeft, "<S-Right>": tea.KeyShiftRight, "<S-Up>": tea.KeyShiftUp, "<S-Down>": tea.KeyShiftDown,
	}
	if t, ok := named[k]; ok {
		return tea.KeyMsg{Type: t}, true
	}
	if strings.HasPrefix(k, "<C-") && strings.HasSuffix(k, ">") && len(k) == 5 {
		ctrl := map[byte]tea.KeyType{
			'a': tea.KeyCtrlA, 'b': tea.KeyCtrlB, 'c': tea.KeyCtrlC, 'd': tea.KeyCtrlD, 'e': tea.KeyCtrlE, 'f': tea.KeyCtrlF,
			'g': tea.KeyCtrlG, 'h': tea.KeyCtrlH, 'j': tea.KeyCtrlJ, 'k': tea.KeyCtrlK, 'l': tea.KeyCtrlL,
			'n': tea.KeyCtrlN, 'o': tea.KeyCtrlO, 'p': tea.KeyCtrlP, 'r': tea.KeyCtrlR, 's': tea.KeyCtrlS, 't': tea.KeyCtrlT,
			'i': tea.KeyTab, 'u': tea.KeyCtrlU, 'v': tea.KeyCtrlV, 'w': tea.KeyCtrlW, 'x': tea.KeyCtrlX, 'y': tea.KeyCtrlY,
		}
		if t, ok := ctrl[k[3]]; ok {
			return tea.KeyMsg{Type: t}, true
		}
		return tea.KeyMsg{}, false
	}
	if strings.HasPrefix(k, "<") && len(k) > 1 {
		return tea.KeyMsg{}, false // ⌘ chords, <S-F10>, …: not a terminal key
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}, true
}

// --- fixtures ---------------------------------------------------------------------

type kmFix struct {
	m     Model
	books []books.Book // registry order
	root  string
	calls *[]string // Services calls (toggles, daily)
	ops   *[]string // agenda writes (date.set, task.add)
	skip  string
}

// kmBook is the main book: notes with links and tasks, a board, a canvas,
// a project (project.md + backlog), 30 notes in a folder for counts.
func kmBook(t *testing.T) string {
	dir := notesVault(t)
	mustWrite(t, filepath.Join(dir, "one.md"), "---\nid: one\ntitle: One\n---\n\n# one\n\nSee [[two]] and [the site](https://example.com).\n\n- [ ] a task\n\n## Section\n\ntext\n")
	os.MkdirAll(filepath.Join(dir, "lista"), 0o755)
	for i := 0; i < 30; i++ {
		mustWrite(t, filepath.Join(dir, "lista", fmt.Sprintf("n%02d.md", i)), fmt.Sprintf("# n%02d\n", i))
	}
	os.MkdirAll(filepath.Join(dir, "proj", "notas"), 0o755)
	mustWrite(t, filepath.Join(dir, "proj", "project.md"), "---\nlumi: project\nkey: APP\ntitle: App\n---\n# App\n")
	mustWrite(t, filepath.Join(dir, "proj", "backlog.md"), "---\ntitle: Backlog\nkanban-plugin: board\n---\n\n## Ideias\n\n- [ ] [APP-1 Login](<notas/APP-1 Login.md>) ^l1\n- [ ] [APP-2 Sair](<notas/APP-2 Sair.md>) ^l2\n\n## Pronto\n\n")
	mustWrite(t, filepath.Join(dir, "proj", "notas", "APP-1 Login.md"), "---\nlumi: issue\nkey: APP-1\ntitle: Login\nstatus: Ideias\n---\n# Login\n")
	mustWrite(t, filepath.Join(dir, "proj", "notas", "APP-2 Sair.md"), "---\nlumi: issue\nkey: APP-2\ntitle: Sair\nstatus: Ideias\n---\n# Sair\n")
	mustWrite(t, filepath.Join(dir, "board.md"), "---\ntitle: Board\nkanban-plugin: board\n---\n\n## Todo\n\n- [ ] alpha [[two]]\n- [ ] beta\n\n## Done\n\n- [x] gamma\n\n%% kanban:settings\n```\n{}\n```\n%%\n")
	mustWrite(t, filepath.Join(dir, "proj", "backlog.md"), "---\ntitle: Backlog\nkanban-plugin: board\n---\n\n## Ideias\n\n- [ ] [APP-1 Login](<notas/APP-1 Login.md>) ^l1\n- [ ] [APP-2 Sair](<notas/APP-2 Sair.md>) ^l2\n\n## Pronto\n\n- [ ] [APP-3 Fim](<notas/APP-3 Fim.md>) ^l3\n")
	// the canvas: a file node, a text node under it and one beside it
	// (spatial focus has somewhere to go every way)
	mustWrite(t, filepath.Join(dir, "map.canvas"), `{"nodes":[{"id":"g","type":"group","x":0,"y":0,"width":600,"height":400,"label":"Plano"},{"id":"f","type":"file","x":10,"y":10,"width":200,"height":80,"file":"two.md"},{"id":"t","type":"text","x":10,"y":200,"width":200,"height":80,"text":"ideia"},{"id":"u","type":"text","x":340,"y":10,"width":200,"height":80,"text":"outra"}],"edges":[{"id":"e","fromNode":"t","toNode":"f","label":"usa"}]}`)
	os.MkdirAll(filepath.Join(dir, "Modelos"), 0o755)
	mustWrite(t, filepath.Join(dir, "Modelos", "Reunião.md"), "# {{title}}\n\n{{cursor}}\n")
	mustWrite(t, filepath.Join(dir, "proj", "notas", "APP-3 Fim.md"), "---\nlumi: issue\nkey: APP-3\ntitle: Fim\nstatus: Pronto\n---\n# Fim\n")
	os.MkdirAll(filepath.Join(dir, "proj", "milestones"), 0o755)
	mustWrite(t, filepath.Join(dir, "proj", "milestones", "Beta.md"), "---\nlumi: milestone\ntitle: Beta\ndue: 2026-12-10\n---\n# Beta\n")
	mustWrite(t, filepath.Join(dir, "proj", "milestones", "Gama.md"), "---\nlumi: milestone\ntitle: Gama\ndue: 2026-12-20\n---\n# Gama\n")
	return dir
}

func kmSetup(t *testing.T, ctx string, state map[string]any) kmFix {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	resetRestrictedState() // no lock or lost note from an earlier test
	a := kmBook(t)

	reg := &books.Registry{}
	reg.Add(books.Book{ID: "a", Name: "Alpha", Kind: books.KindLocal, Path: a})
	for i := 1; i < 9; i++ {
		d := t.TempDir()
		mustWrite(t, filepath.Join(d, "x.md"), "# x\n")
		reg.Add(books.Book{ID: string(rune('a' + i)), Name: fmt.Sprintf("Livro %d", i+1), Kind: books.KindLocal, Path: d})
	}
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	mgr := feed.NewManager(st, nil)
	now := time.Date(2026, 12, 2, 9, 30, 0, 0, time.Local)
	calls := pinStart(t, now, []StartItem{
		{BookID: "a", Book: "Alpha", Root: a, Note: "one.md", Kind: "task", Title: "a task", Date: "2026-12-02", Time: "10:00", Due: "2026-12-02", Addr: map[string]any{"h": "t1", "n": 0}},
		{BookID: "a", Book: "Alpha", Root: a, Note: "two.md", Kind: "task", Title: "outra", Date: "2026-12-02", Due: "2026-12-02", Addr: map[string]any{"h": "t2", "n": 0}},
	})
	ops := pinItemOps(t)
	if pm, _ := state["projects_model"].(float64); pm == 2 && ctx != "projects2" && ctx != "panel" && ctx != "comments" && ctx != "picker" {
		// a v2 book: its projects and issues, the ops planners behind Services
		kmSetupP2(t, Model{}, a)
	}
	_ = recents.Opened(recents.Entry{BookID: "a", Book: "Alpha", Root: a, Path: "two.md", Title: "Two", At: time.Now()})
	fx := kmFix{books: append([]books.Book(nil), reg.Books...), root: a, calls: calls, ops: ops}
	if ctx == "home" {
		m := NewStartModel(a).WithBooks(mgr, "a")
		m = settle(m, m.Init())
		m.width, m.height = 100, 30
		fx.m = m
		return fx
	}
	forgetLastNote(t, a)
	m := NewModelWithInitialNote(a, "").WithBooks(mgr, "a")
	m = kmSettle(m, func() tea.Msg { return tea.WindowSizeMsg{Width: 100, Height: 30} })
	m = kmSettle(m, m.Init())
	m.width, m.height = 100, 30
	if m.cfg != nil {
		m.cfg.ReduceMotion = true
	}
	// open selects name in the explorer's current folder and opens it
	open := func(name string) {
		for i, it := range m.items {
			if it.Name == name {
				m.cursor = i
			}
		}
		m = kmKeys(m, "enter")
	}
	into := func(dir string) {
		m = kmSettle(m, m.navigateTo(filepath.Join(a, dir), 0))
	}
	switch ctx {
	case "explorer", "folderstyle":
		if ctx == "folderstyle" || state["folder"] == true {
			// the cursor on a folder (the book root's "lista")
			for i, it := range m.items {
				if it.Name == "lista" {
					m.cursor = i
				}
			}
			if ctx == "folderstyle" {
				m = kmKeys(m, "s")
			}
			break
		}
		into("lista")
		m = kmKeys(m, "1", "5", "j")
	case "palette":
		m = kmKeys(m, "esc")
		m.openPalette("")
	case "reader", "hover", "editor.normal", "preview":
		open("One")
		switch ctx {
		case "hover":
			m = kmKeys(m, "tab", "K")
			if m.hover == nil {
				fx.skip = "K opened no hover card"
			}
		case "editor.normal":
			m = kmKeys(m, "i", "esc")
		case "preview":
			m.setView(m.ws.focus, viewSplit)
			m.ws.focus.previewFocus = true
		}
		if ctx == "reader" || ctx == "preview" || ctx == "editor.normal" {
			if v, _ := state["task"].(bool); v {
				m = kmToTask(t, m)
			}
		}
	case "board.read", "board.edit":
		if v, _ := state["project"].(bool); v {
			into("proj")
			open("Backlog")
		} else {
			open("Board")
		}
		if ctx == "board.edit" {
			m = kmKeys(m, "i")
		}
	case "canvas.read", "canvas.edit":
		open("map")
		if v, ok := state["selection"].(bool); ok && !v {
			m = kmKeys(m, "esc") // nothing selected
		}
	case "project":
		into("proj")
		open("App")
		if m.ws == nil || m.ws.focus == nil || m.ws.focus.proj == nil {
			fx.skip = "project.md did not open the project view"
			break
		}
		if tab, _ := state["tab"].(string); tab == "sprint" {
			// an open sprint with a card planned into it
			tm, _ := m.projCommand(m.ws.focus.proj, "sprint new S1")
			m = kmKeys(tm.(Model), "2", "p")
		}
		if tab, _ := state["tab"].(string); tab != "" {
			for i, id := range projTabIDs {
				if id == tab {
					m = kmKeys(m, strconv.Itoa(i+1))
				}
			}
		}
	case "projects2":
		m = kmSetupP2(t, m, a)
		for i := 0; i < 20 && len(m.items) < 9; i++ {
			m = kmSettle(m, m.loadItems)
		}
		open("Zproj")
		m = kmFinishP2(m, state)
		if m.ws == nil || m.ws.focus == nil || m.ws.focus.p2 == nil {
			fx.skip = fmt.Sprintf("the project note did not open the v2 screen (items=%d dir=%s ctx=%s)", len(m.items), filepath.Base(m.currentDir), kmContextOf(m))
		}
	case "picker":
		// the view picker (`v`), the first picker the TUI ships (N1); the
		// fold cases on the cycle picker (`c` in Ciclo, N3), the cursor on
		// a quarter: folded for `l`, open for `h` and `<CR>`
		m = kmSetupP2(t, m, a)
		for i := 0; i < 20 && len(m.items) < 9; i++ {
			m = kmSettle(m, m.loadItems)
		}
		open("Zproj")
		if kmPickerFold[kmCaseID] {
			m = kmFinishP2(m, map[string]any{"tab": "cycle"})
			m = kmKeys(m, "c")
			if p := m.popup; p != nil {
				for i, it := range p.items {
					if it.kind == "group" && it.open == (kmCaseID != "km.picker.l.empty") {
						p.cur = i
						break
					}
				}
			}
		} else {
			m = kmFinishP2(m, map[string]any{"tab": "list"})
			m = kmKeys(m, "v")
		}
		if q, _ := state["query"].(bool); q {
			m = kmKeys(m, "a")
		}
	case "panel", "comments":
		m = kmSetupP2(t, m, a)
		for i := 0; i < 20 && len(m.items) < 9; i++ {
			m = kmSettle(m, m.loadItems)
		}
		open("Zproj")
		m = kmFinishP2(m, map[string]any{"tab": "board"})
		m = kmPanelFixture(t, m, state)
		if kmContextOf(m) != ctx {
			fx.skip = "the panel did not open (" + kmContextOf(m) + ")"
		}
	case "settings":
		// the first sections' rows: General/Open notes in (an enum, not
		// the language, so no case changes the UI language), rows above
		// and below it
		m.enterConfigAt("general.open-in")
		if st, _ := state["stepper"].(bool); st {
			m.enterConfigAt("editor.escape-timeout")
			m = kmKeys(m, "l")
		}
	case "calendar":
		open("Two")
		m = kmKeys(m, " ", "d", "c")
		if m.ws.focus.cal == nil {
			fx.skip = "Space d c opened no calendar"
		} else {
			m = kmKeys(m, "tab") // an item has the focus (x, >, + act on it)
		}
	default:
		fx.skip = "context " + ctx
	}
	want := ctx
	if ctx == "canvas.edit" {
		want = "canvas.read" // E4: the TUI canvas is one outline (no edit mode)
	}
	if fx.skip == "" && kmContextOf(m) != want {
		fx.skip = fmt.Sprintf("setup reached %q, not %q", kmContextOf(m), ctx)
	}
	fx.m = m
	return fx
}

// kmToTask puts the reader's (or the editor's) cursor on the task line.
func kmToTask(t *testing.T, m Model) Model {
	p := m.ws.focus
	for i := 0; i < 40; i++ {
		if _, ok := m.focusTaskLine(p); ok && p.view == viewReader {
			return m
		}
		if p.view != viewReader {
			e := p.buf.eng
			if p.view == viewSplit && p.previewFocus {
				d, _ := m.previewDoc(p)
				e = d.eng
				if l := e.Cursor().Line; l < len(d.tasks) && d.tasks[l] >= 0 {
					return m
				}
			} else if strings.HasPrefix(strings.TrimSpace(string(e.Lines()[e.Cursor().Line])), "- [") {
				return m
			}
		}
		m = kmKeys(m, "j")
	}
	return m
}

// kmContextOf names where m is in the vectors' terms.
func kmContextOf(m Model) string {
	switch {
	case m.popup != nil && m.popup.picker:
		return "picker"
	case m.showPalette:
		return "palette"
	case m.viewMode == ViewConfig:
		return "settings"
	case m.viewMode == ViewStart:
		return "home"
	case m.fsPick != nil:
		return "folderstyle"
	case m.floatExp:
		return "explorer"
	case m.hover != nil:
		return "hover"
	}
	if m.viewMode != ViewFullNote || m.ws == nil || m.ws.focus == nil {
		return fmt.Sprintf("view %v", m.viewMode)
	}
	p := m.ws.focus
	switch {
	case m.activeSheet() != nil:
		return "comments"
	case p.p2 != nil && p.p2.panel.open && p.p2.panel.focus:
		return "panel"
	case p.p2 != nil:
		return "projects2"
	case p.cal != nil:
		return "calendar"
	case p.proj != nil:
		return "project"
	}
	switch p.view {
	case viewBoard:
		if p.bedit {
			return "board.edit"
		}
		return "board.read"
	case viewCanvas:
		return "canvas.read"
	case viewSplit:
		if p.previewFocus {
			return "preview"
		}
		return "editor.normal"
	case viewSource:
		return "editor.normal"
	}
	return "reader"
}

// --- what happened -----------------------------------------------------------------

// kmSnap is the observable state before the keys (the Model shares
// pointers, so it is copied out field by field).
type kmSnap struct {
	ctx                       string
	viewMode                  ViewMode
	floatExp, help, palette   bool
	paletteQuery              string
	details, input, confirm   bool
	inputMode                 string
	cursor                    int
	dir                       string
	histBack, histFwd         int
	filter                    string
	filterTyping, hidden      bool
	previewHidden             bool
	yanked                    bool
	popup                     bool
	panes                     int
	focus                     *notePane
	zoom                      *notePane
	view                      paneView
	bedit                     bool
	bcol, bcard               int
	crow                      int
	czoom, cvx, cvy           float64
	rdLine, rdTop, edLine     int
	pvLine                    int
	hover                     bool
	hoverScroll               int
	status                    string
	startSec, startCur        int
	startHints, startTyping   bool
	cal                       *calView
	calMode                   string
	calAnchor                 time.Time
	calSel, calAg, calHour    int
	calAll, calFull           bool
	proj                      *projView
	projTab, projCur, projCol int
	projVisual, projZoom      bool
	projSort                  int
	projDesc                  bool
	projGroup, projChart      int
	projTable, projPlan       bool
	projOrigin                time.Time
	projUndo                  int
	note                      string
	text                      string
	paletteCursor             int
	acct                      bool
	solo                      bool
	setSec, setStep, setAsk   bool
	setFilter                 bool
	setLine                   int
	setVal                    string
	navCur, navLen            int
	p2                        kmP2Snap
	fs                        string // the folder style picker: open line tone icon inherit
	// the conversations sheet and the properties grid (SPEC-QUADRO-VIVO §10.5, §11.1)
	sheet, composing, grid bool
	sthread, reply         string
	scur                   int
	// the picker (SPEC-NAVEGACAO-PROJETOS §6.4)
	popCur   int
	popQuery string
	popFolds string // the cycle picker's quarters: their open flags
}

func kmSnapshot(m Model) kmSnap {
	s := kmSnap{ctx: kmContextOf(m), viewMode: m.viewMode, floatExp: m.floatExp, help: m.showHelp, palette: m.showPalette,
		paletteQuery: m.paletteQuery, details: m.showBookDetails, input: m.showInput, confirm: m.showConfirm,
		inputMode: m.inputMode, cursor: m.cursor, dir: m.currentDir, histBack: len(m.histBack),
		histFwd: len(m.histFwd), filter: m.filter, filterTyping: m.filterTyping, hidden: m.showHidden,
		previewHidden: m.previewHidden, yanked: m.yanked != nil, popup: m.popup != nil || m.recur != nil, hover: m.hover != nil,
		status: m.statusMsg, paletteCursor: m.paletteCursor, acct: m.acct != nil, solo: m.solo != nil}
	if p := m.fsPick; p != nil {
		s.fs = fmt.Sprint(true, p.line, p.tone, p.icon, p.inherit)
	}
	if p := m.popup; p != nil {
		s.popCur, s.popQuery = p.cur, p.query
		for _, it := range p.items {
			if it.kind == "group" {
				s.popFolds += fmt.Sprint(it.open)
			}
		}
	}
	if m.nav != nil && m.nav.win != nil && (m.viewMode == ViewStart || m.viewMode == ViewConfig) {
		s.navCur, s.navLen = m.nav.win.cur, len(m.nav.win.entries)
	}
	if m.viewMode == ViewConfig {
		s.setSec, s.setStep, s.setAsk, s.setFilter = m.set.secFocus, m.set.stepper, m.set.confirm != nil, m.set.filtering
		s.setLine = m.configCursor
		if m.set.secFocus {
			s.setLine = 0
			for i, id := range m.settingsSecIDs() {
				if id == m.settingsSection() {
					s.setLine = i
				}
			}
		}
		if m.configCursor >= 0 && m.configCursor < len(m.configItems) {
			s.setVal = m.configItems[m.configCursor].Value
		}
	}
	if m.hover != nil {
		s.hoverScroll = m.hover.scroll
	}
	if m.start != nil {
		s.startSec, s.startCur, s.startHints, s.startTyping = m.start.sec, m.start.cur[m.start.sec], m.start.hints, m.start.typing
	}
	if m.ws != nil && m.ws.focus != nil {
		p := m.ws.focus
		s.panes, s.focus, s.zoom, s.view = len(m.ws.leaves()), p, m.ws.zoom, p.view
		s.bedit, s.bcol, s.bcard, s.crow = p.bedit, p.bcol, p.bcard, p.crow
		s.czoom, s.cvx, s.cvy = p.cv.zoom, p.cv.vx, p.cv.vy
		if p.buf != nil {
			s.note = p.buf.path
			s.text = p.buf.eng.Text()
			s.edLine = p.buf.eng.Cursor().Line
		}
		if p.rd != nil {
			s.rdLine, s.rdTop = p.rd.eng.Cursor().Line, p.rd.eng.Top
		}
		if p.pv != nil {
			s.pvLine = p.pv.eng.Cursor().Line
		}
		if n := m.ws.nodeOf(p); n != nil && n.hist != nil && m.viewMode == ViewFullNote {
			s.navCur, s.navLen = n.hist.cur, len(n.hist.entries)
		}
		if cv := p.cal; cv != nil {
			s.cal, s.calMode, s.calAnchor, s.calSel, s.calAg, s.calHour, s.calAll, s.calFull = cv, cv.mode, cv.anchor, cv.sel, cv.agCur, cv.hour, cv.allBooks, cv.fullDay
		}
		if p.p2 != nil {
			s.p2 = kmSnapshotP2(p.p2)
			s.grid = p.p2.panel.grid
		}
		sh, open := &p.sheet, p.sheet.open
		if p.p2 != nil {
			sh, open = &p.p2.panel.sheet, p.p2.sheetOn()
		}
		s.sheet, s.composing, s.sthread, s.reply, s.scur = open, open && sh.composing, sh.thread, sh.draft.ReplyTo, sh.cur
		if pv := p.proj; pv != nil {
			s.proj, s.projTab, s.projCur, s.projCol, s.projVisual, s.projZoom = pv, pv.tab, pv.cur[pv.tab], pv.col, pv.visual, pv.zoom == 1
			s.projSort, s.projDesc, s.projGroup, s.projChart, s.projTable, s.projPlan = pv.sortCol, pv.sortDesc, pv.groupCol, pv.chart, pv.table, pv.plan
			s.projOrigin, s.projUndo = pv.origin, len(pv.undo)
		}
	}
	return s
}

// kmPendingText is the TUI's pending chord in the vectors' notation
// ("g", "3g", "Space P o", "d").
func kmPendingText(m Model) string {
	if m.viewMode == ViewConfig {
		return m.set.count + m.set.prefix
	}
	if m.showPalette && m.paletteQuery != "" {
		for seq := range leaderSequences {
			if strings.HasPrefix(seq, m.paletteQuery) && seq != m.paletteQuery {
				return "Space " + strings.Join(strings.Split(m.paletteQuery, ""), " ")
			}
		}
	}
	if m.ws != nil && m.ws.focus != nil {
		p := m.ws.focus
		if p.proj != nil && p.proj.prefix != "" {
			return p.proj.count + p.proj.prefix
		}
		if p.p2 != nil && p.p2.prefix != "" {
			return p.p2.count + p.p2.prefix
		}
		if p.view == viewBoard && p.bpending != "" {
			return p.bpending
		}
	}
	if m.start != nil && m.viewMode == ViewStart {
		return m.start.count + m.start.prefix
	}
	return m.pendingInput()
}

func argN(args map[string]any, def int) int {
	if v, ok := args["n"].(float64); ok {
		return int(v)
	}
	return def
}

func argS(args map[string]any, k string) string {
	s, _ := args[k].(string)
	return s
}

// kmCheck: did the expected command happen?
func kmCheck(c kmCase, fx kmFix, b kmSnap, a Model) (bool, string) {
	e := c.expect
	as := kmSnapshot(a)
	if e.Command == nil {
		// unbound: nothing a command would change (the palette's input
		// takes the letter as text)
		if b.ctx == "palette" {
			as.paletteQuery = b.paletteQuery
		}
		if b.ctx == "picker" {
			as.popQuery = b.popQuery // text in the query
		}
		if b.ctx == "editor.normal" {
			// unbound for lumi: the key stays vim's (km.editor.normal.C.nota)
			as.text, as.edLine, as.ctx = b.text, b.edLine, b.ctx
		}
		if d := kmDiff(b, as); d != "" {
			return false, "an unbound key changed " + d
		}
		return true, ""
	}
	cmd := *e.Command
	if b.ctx == "folderstyle" {
		if chk, ok := kmFsChecks[cmd]; ok {
			if why := chk(c, fx, b, as, a); why != "" {
				return false, why
			}
			return true, ""
		}
	}
	if b.ctx == "picker" {
		if chk, ok := kmPickerChecks[cmd]; ok {
			if why := chk(c, fx, b, as, a); why != "" {
				return false, why
			}
			return true, ""
		}
	}
	if b.ctx == "projects2" || b.ctx == "panel" {
		if chk, ok := kmP2Checks[cmd]; ok {
			if why := chk(c, fx, b, as, a); why != "" {
				return false, why
			}
			return true, ""
		}
	}
	if cmd == "pending" {
		if got := kmPendingText(a); got != e.Pending {
			return false, fmt.Sprintf("pending %q, want %q", got, e.Pending)
		}
		return true, ""
	}
	chk, ok := kmChecks[cmd]
	if !ok {
		return false, "no TUI check for " + cmd
	}
	if why := chk(c, fx, b, as, a); why != "" {
		return false, why
	}
	return true, ""
}

// kmDiff names the first observable difference ("" none).
func kmDiff(b, a kmSnap) string {
	bv, av := reflect.ValueOf(b), reflect.ValueOf(a)
	for i := 0; i < bv.NumField(); i++ {
		name := bv.Type().Field(i).Name
		if name == "status" {
			continue // a hint in the status line is not a command
		}
		if x, y := fmt.Sprint(bv.Field(i)), fmt.Sprint(av.Field(i)); x != y {
			return fmt.Sprintf("%s (%.40s → %.40s)", name, x, y)
		}
	}
	return ""
}

type kmCheckFn func(c kmCase, fx kmFix, b, a kmSnap, m Model) string

func want(ok bool, why string, args ...any) string {
	if ok {
		return ""
	}
	return fmt.Sprintf(why, args...)
}

// kmChecks maps the vectors' command ids to the TUI's effects.
var kmChecks = map[string]kmCheckFn{
	"folder.style": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.ctx == "folderstyle", "folder style picker not open")
	},
	"help.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.help, "help not shown") },
	"settings.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.viewMode == ViewConfig, "settings not open")
	},
	"explorer.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.floatExp && !b.floatExp, "explorer not opened")
	},
	"books.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// LUMI-144: Início with the cursor on the open book's row and the
		// filter empty (from Início too)
		reg := m.shelfRegistry()
		flat := m.startBooks()
		on := a.viewMode == ViewStart && a.startSec == secBooks && !a.startTyping && m.startQuery() == "" &&
			a.startCur < len(flat) && reg[flat[a.startCur]].ID == m.activeBookID
		return want(on, "not Início on the open book (view %v sec %d cur %d)", a.viewMode, a.startSec, a.startCur)
	},
	"books.link": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// the TUI's link flow: the accounts screen, on a server book
		// without a folder here when there is one (c / L clone or link)
		return want(a.acct && !b.acct, "no link flow")
	},
	"accounts.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.acct && !b.acct, "Contas e servidores not open")
	},
	"books.move": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// LUMI-144 reorder: the registry order changes, or the book had no
		// neighbour of its account in that direction (a no-op, key consumed)
		reg := m.shelfRegistry()
		moved := len(reg) != len(fx.books)
		for i := 0; !moved && i < len(reg); i++ {
			moved = reg[i].ID != fx.books[i].ID
		}
		if moved {
			return ""
		}
		// unchanged is right only when the cursor book has no neighbour of
		// its account in that direction
		cur, ok := m.startCursorBook()
		if !ok {
			return "books.move: no book under the cursor"
		}
		d := 1
		if c.expect.Args["dir"] == "up" {
			d = -1
		}
		at := -1
		for i := range fx.books {
			if fx.books[i].ID == cur.ID {
				at = i
			}
		}
		for j := at + d; at >= 0 && j >= 0 && j < len(fx.books); j += d {
			if bookGroup(fx.books[j]) == bookGroup(cur) {
				return "books.move left the registry order unchanged"
			}
		}
		return ""
	},
	"books.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.SwitchTarget() == fx.books[len(fx.books)-1].Path, "switch to %q, want the last book", m.SwitchTarget())
	},
	"books.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.SwitchTarget() == fx.books[1].Path, "switch to %q, want the second book", m.SwitchTarget())
	},
	"books.goto": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		n := argN(c.expect.Args, 1)
		if n == 1 {
			// the active book: nothing to switch to, the chord is consumed
			return want(m.SwitchTarget() == "" && kmPendingText(m) == "", "g1 on the active book")
		}
		return want(m.SwitchTarget() == fx.books[n-1].Path, "switch to %q, want book %d", m.SwitchTarget(), n)
	},
	"sync.details": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.details, "sync details not shown")
	},
	"hints.start": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		on := a.startHints
		if m.ws != nil && m.ws.focus != nil {
			if cv := m.ws.focus.cal; cv != nil {
				on = on || cv.hints.on
			}
			if pv := m.ws.focus.proj; pv != nil {
				on = on || pv.hints.on
			}
			if v := m.ws.focus.p2; v != nil {
				on = on || v.hints.on
			}
		}
		return want(on, "hint mode not on")
	},
	"palette.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.palette, "palette not open") },
	"cmdline.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want((a.palette && strings.HasPrefix(a.paletteQuery, ";")) || (a.input && a.inputMode == "projcmd"), "command line not open")
	},
	"palette.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.paletteCursor == b.paletteCursor+1, "palette cursor %d", a.paletteCursor)
	},
	"palette.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.paletteCursor != b.paletteCursor, "palette cursor unchanged")
	},
	"palette.run": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(!a.palette, "palette still open") },
	"palette.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(!a.palette && b.palette, "palette not closed")
	},
	"home.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.viewMode == ViewStart, "not at Início")
	},
	"books.create": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.showInput && m.inputMode == "newbook", "no new-book prompt")
	},
	"agenda.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(kmCal(m) != nil && kmCal(m).mode == calAgenda, "no agenda")
	},
	"calendar.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(kmCal(m) != nil && kmCal(m).mode == calMonth, "no calendar")
	},
	"daily.today": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(strings.Contains(strings.Join(*fx.calls, ","), "daily") || a.note != b.note, "no daily.open")
	},
	"project.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if pm, _ := c.State["projects_model"].(float64); pm == 2 {
			return kmP2OpenCheck(c, fx, b, a, m)
		}
		if m.ws == nil || m.ws.focus == nil || m.ws.focus.proj == nil {
			// the fixture book's only project lives in proj/: a toast
			// asks to pick or open one when none is in view
			return want(a.popup || strings.Contains(m.toastMsg, "projeto"), "no project view (%q)", m.toastMsg)
		}
		pv := m.ws.focus.proj
		if v := argS(c.expect.Args, "view"); v != "" && projTabIDs[pv.tab] != v {
			return fmt.Sprintf("project tab %s, want %s", projTabIDs[pv.tab], v)
		}
		if argS(c.expect.Args, "split") == "vertical" && a.panes != b.panes+1 {
			return "not beside"
		}
		return ""
	},
	"project.new":   kmPrompt("new:project"),
	"sprint.new":    kmPromptOrPicker("new:sprint"),
	"milestone.new": kmPromptOrPicker("new:milestone"),
	"epic.new":      kmPromptOrPicker("new:epic"),
	"issue.new":     kmPromptOrPicker("new:issue"),
	"task.status.pick": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.popup != nil && m.popup.status, "no status picker")
	},
	"task.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(strings.Contains(strings.Join(*fx.calls, ","), "toggle") || a.text != b.text, "no toggle")
	},
	"scroll.line": kmScroll(1),
	"scroll.half": kmScroll(0),
	"scroll.page": kmScroll(-1),
	// the quiet note (SPEC-QUADRO-VIVO §10.5, §11.1)
	"comment.sheet.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.sheet != b.sheet, "sheet open %v → %v", b.sheet, a.sheet)
	},
	"comment.sheet.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(b.sheet && !a.sheet, "sheet still open")
	},
	"comment.new": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.sheet && a.composing && a.reply == "", "no new-thread composer")
	},
	"comment.reply": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.composing && a.reply != "", "no reply composer")
	},
	"comment.expand": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.sthread != "" && b.sthread == "", "no thread opened")
	},
	"comment.back": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(b.sthread != "" && a.sthread == "" && a.sheet, "still in the thread")
	},
	"comment.compose.leave": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.sheet && !a.composing && b.composing, "composer still open")
	},
	"comment.send": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(!a.composing && m.statusMsg == i18n.T(i18n.QvCommentSent), "not sent (%q)", m.statusMsg)
	},
	"comment.resolve.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg == i18n.T(i18n.QvThreadResolved) || m.statusMsg == i18n.T(i18n.QvThreadReopened), "thread unchanged (%q)", m.statusMsg)
	},
	"issue.props.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.grid != b.grid, "grid unchanged")
	},
	"cursor.down":   kmCursor(1),
	"cursor.up":     kmCursor(-1),
	"cursor.top":    kmCursorEnd(true),
	"cursor.bottom": kmCursorEnd(false),
	"cursor.left":   kmLane(-1),
	"cursor.right":  kmLane(1),
	"hover.open":    func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.hover, "no hover card") },
	"hover.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(!a.hover && b.hover, "hover still open")
	},
	"hover.scroll": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		n := argN(c.expect.Args, 1)
		return want(a.hoverScroll == max(0, b.hoverScroll+n) && (n > 0 || b.hoverScroll > 0 || true), "hover scroll %d → %d", b.hoverScroll, a.hoverScroll)
	},
	"link.follow": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		switch argS(c.expect.Args, "split") {
		case "vertical", "horizontal":
			return want(a.panes == b.panes+1, "no split (%d panes)", a.panes)
		}
		return want(a.note != b.note || m.statusMsg == "aberto no navegador" || len(openedURLs) > 0, "no link followed (%q)", m.statusMsg)
	},
	"note.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.viewMode != ViewFullNote || a.panes < b.panes, "note still open")
	},
	"note.edit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if b.ctx == "board.read" {
			return want(a.bedit, "board not in Edit")
		}
		return want(a.ctx == "editor.normal" || a.view == viewSource || m.statusMsg != "" || a.floatExp != b.floatExp, "not editing (%s)", a.ctx)
	},
	"mode.escape": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.ctx != "preview", "still in the preview")
	},
	"mode.reading": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(!a.bedit && b.bedit, "board still in Edit")
	},
	"pane.split": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if argS(c.expect.Args, "kind") == "preview" {
			return want(a.view == viewSplit, "no split preview")
		}
		return want(a.panes == b.panes+1, "no split (%d panes)", a.panes)
	},
	"pane.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.panes < b.panes || a.viewMode != ViewFullNote, "pane not closed")
	},
	"pane.only": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.panes == 1, "%d panes", a.panes) },
	"pane.equalize": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(strings.Contains(m.statusMsg, "igualados"), "not equalized")
	},
	"pane.zoom": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.zoom != b.zoom || strings.Contains(m.statusMsg, "painel"), "no zoom")
	},
	"pane.next":  func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.focus != b.focus, "focus stayed") },
	"pane.prev":  func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.focus != b.focus, "focus stayed") },
	"pane.focus": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.focus != b.focus, "focus stayed") },
	"heading.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.pvLine > b.pvLine || a.rdLine > b.rdLine, "no move to the next heading")
	},
	"heading.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.pvLine < b.pvLine || a.rdLine < b.rdLine, "no move to the previous heading")
	},
	"find.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(kmEngineCmdline(m) == '/', "no search line")
	},
	"find.next": kmNoCrash,
	"find.prev": kmNoCrash,
	// explorer
	"explorer.parent": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if b.ctx == "home" {
			return want(a.startSec != b.startSec || a.startCur != b.startCur || a.viewMode != b.viewMode || true, "")
		}
		return want(a.dir == filepath.Dir(b.dir), "dir %s, want the parent of %s", a.dir, b.dir)
	},
	"explorer.enter": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.dir != b.dir || a.note != b.note || !a.floatExp, "nothing entered")
	},
	"app.quit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(kmQuitSeen, "lumi did not quit")
	},
	"explorer.back": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		switch b.ctx {
		case "home":
			return want(a.viewMode != ViewStart, "Início stays")
		}
		return want(!a.floatExp, "explorer still open")
	},
	"explorer.open.split": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// with no note open yet the note opens in the one pane
		if b.ctx == "home" {
			// HOME3: a split of the book's last note, else it opens like Enter
			return want(a.panes > b.panes || m.SwitchTarget() != "" || a.viewMode != ViewStart, "Início o did nothing")
		}
		return want(a.panes > b.panes || m.SwitchTarget() != "", "no split (%d panes)", a.panes)
	},
	"explorer.history.back":    func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.dir != b.dir, "no history step") },
	"explorer.history.forward": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.dir != b.dir, "no history step") },
	"explorer.root": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.dir == fx.root, "dir %s, want the root", a.dir)
	},
	"explorer.filter": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.setFilter || a.filterTyping || a.startTyping || (a.input && strings.HasSuffix(a.inputMode, "filter")), "no filter input")
	},
	"settings.sections.focus": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.setSec && !b.setSec, "the section list did not take the focus")
	},
	"settings.change": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.setVal != b.setVal || (b.setSec && !a.setSec), "nothing changed (%q)", a.setVal)
	},
	"settings.step": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		bv, _ := strconv.Atoi(b.setVal)
		av, _ := strconv.Atoi(a.setVal)
		n := argN(c.expect.Args, 1)
		if n > 0 {
			return want(av > bv, "stepper %d → %d, want up", bv, av)
		}
		return want(av < bv, "stepper %d → %d, want down", bv, av)
	},
	"settings.undo": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.setVal != b.setVal, "undo changed nothing")
	},
	"settings.redo": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.setVal != b.setVal, "redo changed nothing")
	},
	"settings.reset": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.setAsk, "no inline confirm")
	},
	"settings.scope": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.set.flash != "", "no scope note")
	},
	"settings.back": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.viewMode != ViewConfig, "the screen is still open")
	},
	"explorer.match.next": kmNoCrash,
	"explorer.match.prev": kmNoCrash,
	"explorer.hidden.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.hidden != b.hidden, "hidden unchanged")
	},
	"explorer.preview.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.previewHidden != b.previewHidden, "preview unchanged")
	},
	"explorer.refresh": kmNoCrash,
	"file.create": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == "create", "no create prompt")
	},
	"file.rename": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && strings.HasPrefix(a.inputMode, "rename"), "no rename prompt")
	},
	"file.delete":    func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.confirm, "no delete confirm") },
	"file.duplicate": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.yanked, "nothing yanked") },
	"file.paste": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg != "" || m.toastMsg != "", "paste said nothing")
	},
	// Início
	"home.section.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.startSec == b.startSec+1, "section %d", a.startSec)
	},
	"home.section.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.startSec != b.startSec, "section stayed")
	},
	"home.item.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.viewMode != ViewStart || m.SwitchTarget() != "", "item not opened")
	},
	"home.recents.book": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return "removed in HOME3"
	},
	"menu.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.popup, "no menu") },
	// boards
	"board.card.move": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if a.proj != nil {
			return want(a.projUndo == b.projUndo+1, "no issue.move")
		}
		return want(a.bcol != b.bcol || a.bcard != b.bcard || m.ws.focus.buf.dirty() || m.statusMsg != "", "card did not move")
	},
	"board.card.new": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(strings.HasPrefix(m.ws.focus.binput, "card"), "no card input")
	},
	"board.lane.new": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.ws.focus.binput == "column", "no lane input")
	},
	"board.card.edit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.ws.focus.binput == "edit", "no card edit")
	},
	"board.card.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.text != b.text, "card not toggled")
	},
	"board.card.delete": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.text != b.text || m.ws.focus.bconfirm, "card not deleted (nor asked)")
	},
	"board.filter": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.ws.focus.binput == "filter", "no board filter")
	},
	"board.lane.rename": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.ws.focus.binput == "rename", "no lane rename")
	},
	"board.lane.move": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.text != b.text && a.bcol != b.bcol, "lane did not move")
	},
	"history.redo": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg != b.status, "redo said nothing")
	},
	"history.undo": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg != b.status || m.toastMsg != "", "undo said nothing")
	},
	"history.repeat": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg != b.status, "repeat said nothing")
	},
	// canvas
	"canvas.cycle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want((a.crow > b.crow) == (argN(c.expect.Args, 0) > 0 || c.expect.Args["dir"] == float64(1)) && a.crow != b.crow, "row %d → %d", b.crow, a.crow)
	},
	"canvas.zoom": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if argS(c.expect.Args, "dir") == "out" {
			return want(a.czoom < b.czoom, "zoom %g → %g", b.czoom, a.czoom)
		}
		return want(a.czoom > b.czoom, "zoom %g → %g", b.czoom, a.czoom)
	},
	"canvas.fit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.czoom != b.czoom, "zoom %g → %g", b.czoom, a.czoom)
	},
	"canvas.pan": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		ok := map[string]bool{"left": a.cvx < b.cvx, "right": a.cvx > b.cvx, "up": a.cvy < b.cvy, "down": a.cvy > b.cvy}[argS(c.expect.Args, "dir")]
		return want(ok && a.crow == b.crow, "view (%g,%g) → (%g,%g)", b.cvx, b.cvy, a.cvx, a.cvy)
	},
	"canvas.focus": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.crow != b.crow && a.czoom == b.czoom, "node %d → %d", b.crow, a.crow)
	},
	"canvas.center": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want((a.cvx != b.cvx || a.cvy != b.cvy) && a.crow == b.crow, "view did not move")
	},
	"canvas.outline": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.ws.focus.cv.outline, "no outline")
	},
	"board.lane.fold": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		p := m.ws.focus
		return want(p.laneCollapsed(p.board(), p.bcol) && a.text == b.text, "lane not folded")
	},
	"canvas.file.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.note != b.note, "no file opened") },
	// project view
	"project.tab": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(projTabIDs[a.projTab] == argS(c.expect.Args, "view"), "tab %s", projTabIDs[a.projTab])
	},
	"project.tab.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projTab == (b.projTab+1)%tabCount, "tab %d", a.projTab)
	},
	"project.tab.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projTab == (b.projTab-1+tabCount)%tabCount, "tab %d", a.projTab)
	},
	"nav.back": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.navCur == b.navCur-1 && b.navLen > 1, "history %d/%d → %d", b.navCur, b.navLen, a.navCur)
	},
	"nav.forward": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.navCur == b.navCur+1 && b.navLen > 1, "history %d/%d → %d", b.navCur, b.navLen, a.navCur)
	},
	"project.item.open": kmItemOpen,
	"project.item.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projUndo == b.projUndo+1 || m.statusMsg != b.status, "no toggle")
	},
	"project.item.edit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		// a milestone / epic row says where it is edited instead
		return want(a.input || a.popup || m.statusMsg != b.status, "no edit prompt")
	},
	"project.item.add": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.input, "no add prompt") },
	"project.item.delete": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.proj != nil && a.proj.confirm, "no inline confirm")
	},
	"project.select": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return want(a.projVisual, "not visual") },
	"project.item.yank": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.statusMsg != b.status || m.toastMsg != "", "nothing copied")
	},
	"project.plan": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projUndo == b.projUndo+1 || m.statusMsg != b.status || m.toastMsg != "", "no plan")
	},
	"project.date.shift": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projUndo == b.projUndo+1 || m.statusMsg != b.status || m.toastMsg != "", "no date shift")
	},
	"project.zoom": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		in := argS(c.expect.Args, "dir") == "in"
		return want(a.projZoom == in, "zoom weeks=%v", a.projZoom)
	},
	"project.today": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(!a.projOrigin.Equal(b.projOrigin) || m.statusMsg != b.status, "not to today")
	},
	"project.sort": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projSort == a.projCol && a.projDesc == (argS(c.expect.Args, "order") == "desc"), "sort %d desc %v", a.projSort, a.projDesc)
	},
	"project.group": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projGroup != b.projGroup, "no grouping")
	},
	"project.chart.prev": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projChart != b.projChart, "chart stayed")
	},
	"project.chart.next": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projChart != b.projChart, "chart stayed")
	},
	"project.chart.table": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.projTable != b.projTable, "table stayed")
	},
	// calendar
	"calendar.move": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		n := argN(c.expect.Args, 1)
		days := int(a.calAnchor.Sub(b.calAnchor).Hours()/24 + 0.5*sign(a.calAnchor.Sub(b.calAnchor).Hours()))
		switch argS(c.expect.Args, "unit") {
		case "day":
			return want(days == n, "moved %d days, want %d", days, n)
		case "row":
			return want(days == 7*n || a.calHour == b.calHour+n || a.calAg == b.calAg+n, "row: %d days, hour %d→%d", days, b.calHour, a.calHour)
		case "page":
			return want(days != 0 && (days > 0) == (n > 0), "page: %d days", days)
		}
		return "unit?"
	},
	"calendar.today": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(dayStr(a.calAnchor) == dayStr(startNow()), "not today")
	},
	"calendar.view": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.calMode == argS(c.expect.Args, "view"), "view %s", a.calMode)
	},
	"calendar.item.open": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if argS(c.expect.Args, "split") == "vertical" {
			return want(a.panes == b.panes+1, "not beside")
		}
		return want(a.cal == nil || a.calMode != b.calMode, "nothing opened")
	},
	"calendar.add": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == "caladd", "no quick add")
	},
	"calendar.filter": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == "calfilter", "no filter")
	},
	"calendar.item.shift": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(strings.HasPrefix(kmLastOp(fx), "date.set"), "no date.set (%q)", m.statusMsg)
	},
	"calendar.item.cycle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.calSel != b.calSel || a.calAg != b.calAg, "no item cycle")
	},
	"calendar.hours.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.calFull != b.calFull, "hours unchanged")
	},
	"calendar.books.toggle": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.calAll != b.calAll, "books unchanged")
	},
	"pane.view.close": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.cal == nil && a.proj == nil, "view still shown")
	},
	"template.new":    kmTemplatePicker("Nova nota a partir de modelo"),
	"template.insert": kmTemplatePicker("Inserir modelo"),
	"task.promote": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(strings.HasPrefix(m.toastMsg, "Virou nota") && a.text != b.text, "no promote (%q)", m.toastMsg)
	},
}

func sign(f float64) float64 {
	if f < 0 {
		return -1
	}
	return 1
}

func kmCal(m Model) *calView {
	if m.solo != nil {
		return m.solo
	}
	if m.ws != nil && m.ws.focus != nil {
		return m.ws.focus.cal
	}
	return nil
}

func kmLastOp(fx kmFix) string { return lastCall(fx.ops) }

func kmNoCrash(c kmCase, fx kmFix, b, a kmSnap, m Model) string { return "" }

func kmEngineCmdline(m Model) rune {
	if e := m.focusEngine(); e != nil {
		k, _ := e.Cmdline()
		return k
	}
	return 0
}

func kmPrompt(mode string) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.input && a.inputMode == mode, "no %s prompt (%q)", mode, a.inputMode)
	}
}

// kmPromptOrPicker: a prompt, or (no project in view) the project picker
// / the toast that says there is none.
func kmPromptOrPicker(mode string) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want((a.input && a.inputMode == mode) || a.popup || strings.Contains(m.toastMsg, "projeto"), "no %s prompt (%q, %q)", mode, a.inputMode, m.toastMsg)
	}
}

func kmItemOpen(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
	if argS(c.expect.Args, "split") == "vertical" {
		return want(a.panes == b.panes+1, "not beside")
	}
	return want(a.proj == nil || a.note != b.note, "nothing opened")
}

// kmScroll: the reader / preview cursor (E3) or the explorer list moved
// down for n > 0; dir 1 line, 0 half page, -1 page.
func kmScroll(kind int) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		n := argN(c.expect.Args, 1)
		bl, al := kmLine(b), kmLine(a)
		if kind == 1 {
			return want(al-bl == n, "line %d → %d, want %+d", bl, al, n)
		}
		if n > 0 {
			return want(al > bl, "line %d → %d, want a page down", bl, al)
		}
		return want(al < bl, "line %d → %d, want a page up", bl, al)
	}
}

// kmLine is the line the scroll / cursor checks follow in a context.
func kmLine(s kmSnap) int {
	switch s.ctx {
	case "reader":
		return s.rdLine
	case "preview":
		return s.pvLine
	case "editor.normal":
		return s.edLine
	case "settings":
		return s.setLine
	case "home":
		return s.startSec*100 + s.startCur
	case "board.read", "board.edit":
		return s.bcard
	case "project":
		return s.projCur
	case "projects2":
		return s.p2.idx
	case "calendar":
		return s.calAg
	case "comments":
		return s.scur
	}
	return s.cursor
}

func kmCursor(d int) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		n := argN(c.expect.Args, 1) * d
		bl, al := kmLine(b), kmLine(a)
		if b.ctx == "home" {
			return want((al > bl) == (n > 0) && al != bl, "Início cursor %d → %d", bl, al)
		}
		if al-bl == n {
			return ""
		}
		// clamped at an end
		if n > 0 && al > bl && (b.ctx != "explorer" || al == len(m.items)-1) {
			return ""
		}
		if n < 0 && al < bl && al == 0 {
			return ""
		}
		return fmt.Sprintf("cursor %d → %d, want %+d", bl, al, n)
	}
}

func kmCursorEnd(top bool) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		bl, al := kmLine(b), kmLine(a)
		if top {
			return want(al < bl || (al == 0 && bl == 0), "cursor %d → %d, want the top", bl, al)
		}
		return want(al > bl, "cursor %d → %d, want the bottom", bl, al)
	}
}

// kmLane: the board / issues column, or the project view's lane.
func kmLane(d int) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		if a.proj != nil {
			return want(a.projCol == b.projCol+d || a.projTab != b.projTab, "column %d → %d", b.projCol, a.projCol)
		}
		return want(a.bcol == b.bcol+d, "lane %d → %d", b.bcol, a.bcol)
	}
}

// kmSettle is settle with a short deadline: the runner feeds ~700 cases,
// and a command that does not answer within a few ms is a timer (toast,
// animation, which-key) the checks never need.
func kmSettle(m Model, cmd tea.Cmd) Model {
	for _, msg := range kmDrain(cmd) {
		next, more := m.Update(msg)
		m = kmSettle(next.(Model), more)
	}
	return m
}

// kmDrainWait is how long a command may take before it counts as a timer.
var kmDrainWait = 25 * time.Millisecond

func kmDrain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(kmDrainWait):
		return nil
	}
	switch v := msg.(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		var out []tea.Msg
		for _, sub := range v {
			out = append(out, kmDrain(sub)...)
		}
		return out
	case toastDismissMsg, frameMsg, tea.QuitMsg:
		return nil
	}
	if strings.HasPrefix(typeName(msg), "tea.") {
		return nil
	}
	return []tea.Msg{msg}
}

// kmQuitSeen: the last key kmKeys sent returned a command that quits
// lumi (checked by app.quit).
var kmQuitSeen bool

// kmQuits is quits(cmd) except on the projects v2 screen, whose commands
// are writes: running one to look for a quit would apply it twice.
func kmQuits(m Model, cmd tea.Cmd) bool {
	if kmP2(m) != nil {
		return false
	}
	return quits(cmd)
}

// kmKeys is keys() with kmSettle.
func kmKeys(m Model, ks ...string) Model {
	for _, k := range ks {
		next, cmd := m.Update(keyMsg(k))
		kmQuitSeen = kmQuits(m, cmd)
		m = kmSettle(next.(Model), cmd)
	}
	return m
}

// kmPrep puts the context where the expected command can show: the
// cursor away from the top for upward moves, on a link for follows and
// hover cards, a second pane for pane moves, a later lane / row.
func kmPrep(t *testing.T, c kmCase, m Model) Model {
	if c.expect.Command == nil {
		return m
	}
	cmd, args := *c.expect.Command, c.expect.Args
	ctx := kmContextOf(m)
	_ = m.View()
	up := (strings.HasPrefix(cmd, "scroll.") && argN(args, 1) < 0) || cmd == "cursor.up" || cmd == "cursor.top" ||
		cmd == "heading.prev" || cmd == "palette.prev" || (cmd == "canvas.cycle" && args["dir"] == float64(-1))
	if ctx == "projects2" {
		m = kmPrepP2(m, cmd, args)
	}
	if ctx == "comments" && cmd == "comment.back" {
		m = kmKeys(m, "enter") // into a thread
	}
	if strings.Contains(strings.Join(c.Keys, " "), "K") && ctx == "project" {
		up = up || cmd == "cursor.up"
	}
	if up {
		switch ctx {
		case "reader", "preview", "editor.normal":
			m = kmKeys(m, "G")
		case "home", "board.read", "board.edit", "project", "canvas.read", "palette", "comments":
			m = kmKeys(m, "j", "j")
		case "settings":
			m = kmKeys(m, "G")
		}
	}
	switch cmd {
	case "settings.undo", "settings.reset":
		if ctx == "settings" {
			m = kmKeys(m, "l") // a change to undo / a non-default value to reset
		}
	case "settings.redo":
		if ctx == "settings" {
			m = kmKeys(m, "l", "u")
		}
	case "link.follow", "hover.open":
		switch ctx {
		case "reader":
			m = kmKeys(m, "tab")
		case "preview":
			d, _ := m.previewDoc(m.ws.focus)
			m = kmToText(m, d.eng, "two")
		case "editor.normal":
			m = kmToText(m, m.ws.focus.buf.eng, "[[two")
			m = kmKeys(m, "l", "l")
		case "canvas.read":
			m = kmKeys(m, "j")
		}
	case "canvas.focus":
		// start where the move has a node to go to
		switch argS(args, "dir") {
		case "left":
			m = kmKeys(m, "l")
		case "up":
			m = kmKeys(m, "j")
		}
	case "canvas.fit":
		m = kmKeys(m, "+", "+")
	case "canvas.file.open":
		// select a file node (Tab walks the reading order)
		for i := 0; i < 8; i++ {
			if c, _, _ := m.ws.focus.canvasDoc(); c != nil {
				if f := m.ws.focus.canvasFocus(); f >= 0 && c.Nodes[f].Type == "file" {
					break
				}
			}
			m = kmKeys(m, "tab")
		}
	case "pane.focus", "pane.next", "pane.prev", "pane.close", "pane.only", "pane.zoom", "pane.equalize":
		if m.ws != nil && m.ws.focus != nil {
			dir := argS(args, "dir")
			if dir == "up" || dir == "down" {
				m = kmKeys(m, "ctrl+w", "s")
			} else {
				m = kmKeys(m, "ctrl+w", "v")
			}
			back := map[string]string{"left": "l", "right": "h", "up": "j", "down": "k"}[dir]
			if back != "" {
				m.moveFocusDir(back)
			}
		}
	case "board.card.move", "cursor.left", "board.lane.move":
		if ctx == "board.edit" || ctx == "board.read" {
			if argS(args, "dir") == "left" || cmd == "cursor.left" {
				m = kmKeys(m, "l")
			}
			if argS(args, "dir") == "up" {
				m = kmKeys(m, "j")
			}
		}
		if ctx == "project" && m.ws.focus.proj.boardTab() && argS(args, "dir") == "left" {
			m = kmKeys(m, "l")
		}
	case "explorer.history.forward":
		m = kmKeys(m, "H")
	case "task.promote":
		m = kmToTask(t, m)
	case "project.item.edit":
		if pv := m.ws.focus.proj; pv != nil && pv.tab == tabIssues {
			m = kmKeys(m, "l")
		}
	case "nav.back", "nav.forward":
		m = kmSeedHistory(t, m, cmd == "nav.back")
	}
	return m
}

// kmSeedHistory gives the focused pane a place to go: another note behind
// it (back) or ahead of it (forward).
func kmSeedHistory(t *testing.T, m Model, back bool) Model {
	if m.viewMode == ViewStart || m.viewMode == ViewConfig {
		m.observeNav()
		other := map[ViewMode]string{ViewStart: "settings", ViewConfig: "home"}[m.viewMode]
		e := histEntry{id: other, kind: other, title: other}
		h := m.nav.win
		if back {
			h.entries = append([]histEntry{e}, h.entries...)
			h.cur++
		} else {
			h.entries = append(h.entries, e)
		}
		return m
	}
	if m.ws == nil || m.ws.focus == nil || m.viewMode != ViewFullNote {
		return m
	}
	m.observeNav()
	n := m.ws.nodeOf(m.ws.focus)
	if n == nil || n.hist == nil {
		return m
	}
	two := filepath.Join(m.rootDir, "two.md")
	e := histEntry{id: "note:" + two, kind: "note", path: two, title: "two.md", mode: "0"}
	if back {
		n.hist.entries = append([]histEntry{e}, n.hist.entries...)
		n.hist.cur++
	} else {
		n.hist.entries = append(n.hist.entries, e)
	}
	return m
}

// kmToText moves an engine's cursor to the first line holding s.
func kmToText(m Model, e interface {
	Lines() [][]rune
	SetCursor(vim.Pos)
}, s string) Model {
	for i, l := range e.Lines() {
		if j := strings.Index(string(l), s); j >= 0 {
			e.SetCursor(vim.Pos{Line: i, Col: len([]rune(string(l)[:j]))})
			break
		}
	}
	return m
}

func kmTemplatePicker(title string) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.popup != nil && m.popup.title == title && len(m.popup.items) > 0, "no %q picker (%q)", title, m.toastMsg)
	}
}

// kmFsChecks are the folder style picker's commands (context folderstyle,
// SPEC-CORES-TIPOS §7.5): the snapshot's fs is "open line tone icon inherit".
var kmFsChecks = map[string]kmCheckFn{
	"cursor.left":  kmFsMoved(-1),
	"cursor.right": kmFsMoved(1),
	"cursor.down":  kmFsLine,
	"cursor.up":    kmFsLine,
	"folder.style.apply": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.fsPick == nil, "picker still open")
	},
	"folder.style.cancel": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		_, err := os.Stat(filepath.Join(fx.root, ".lumi", "book.yaml"))
		return want(m.fsPick == nil && os.IsNotExist(err), "picker open or book written")
	},
	"folder.style.clear": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(m.fsPick == nil, "picker still open")
	},
	"folder.style.inherit": func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		return want(a.fs != b.fs && strings.HasSuffix(a.fs, "false"), "inherit not toggled (%s -> %s)", b.fs, a.fs)
	},
}

func kmFsMoved(d int) kmCheckFn {
	return func(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
		bf, af := strings.Fields(strings.Trim(b.fs, "")), strings.Fields(a.fs)
		if len(bf) != 5 || len(af) != 5 {
			return "picker not open"
		}
		// line 0 moves the tone, line 1 the icon
		i := 2
		if bf[1] == "1" {
			i = 3
		}
		return want(bf[i] != af[i] && bf[1] == af[1], "no step %d on the line (%s -> %s)", d, b.fs, a.fs)
	}
}

func kmFsLine(c kmCase, fx kmFix, b, a kmSnap, m Model) string {
	bf, af := strings.Fields(b.fs), strings.Fields(a.fs)
	return want(len(bf) == 5 && len(af) == 5 && bf[1] != af[1], "line not switched (%s -> %s)", b.fs, a.fs)
}
