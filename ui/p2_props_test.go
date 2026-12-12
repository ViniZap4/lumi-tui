package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Typed properties in the issue panel (docs/SPEC-PROPRIEDADES.md) over
// the flow book, written by the real planners.

func propsBook(t *testing.T) (Model, *p2View, string) {
	t.Helper()
	m, _, dir := flowBook(t, 120, 40)
	if err := os.MkdirAll(filepath.Join(dir, "Notas"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "Notas", "Contrato Acme.md"), "# Contrato\n")
	mustWrite(t, filepath.Join(dir, "Issues", "WEB-6 Fatura.md"),
		"---\nlumi: issue\nkey: WEB-6\ntitle: Fatura\nstatus: todo\ntype: task\nprojects:\n  - \"Fluxo.md\"\nrank: "+rankOf(6)+
			"\nlabels:\n  - web\ncliente: Acme\nrevisao: 2026-12-01\naprovado: false\nareas:\n  - web\nfase: ideia\nlumi-wip: 3\n---\n# Fatura\n")
	old := PropsInfo
	PropsInfo = func(_, _ string) (map[string]any, []string) {
		return map[string]any{"fase": map[string]any{"type": "select", "options": []any{"ideia", "feito"}}, "contrato": "note", "horas": "number"},
			[]string{"ana", "bia"}
	}
	t.Cleanup(func() { PropsInfo = old })
	v := m.ws.focus.p2
	// the files above were written behind the view's back (no feed event)
	v.propsStale, v.notesStale = true, true
	m = p2Settle(t, m, m.loadP2(v))
	flowFocus(t, v, "WEB-6")
	m = flowKeys(t, m, "tab", "enter") // Enter on the properties line opens the grid
	if !v.panel.grid {
		t.Fatal("Enter on the line did not open the grid")
	}
	return m, v, dir
}

func propRow(t *testing.T, v *p2View, key string) {
	t.Helper()
	for i, r := range v.panelRows() {
		if r.kind == "field" && r.field == key {
			v.panel.row = i
			return
		}
	}
	t.Fatalf("no property row %s in %v", key, v.panelRows())
}

func propKey(t *testing.T, m Model, ks ...string) Model {
	t.Helper()
	for _, k := range ks {
		var msg tea.KeyMsg
		switch k {
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "backspace":
			msg = tea.KeyMsg{Type: tea.KeyBackspace}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "ctrl+u":
			msg = tea.KeyMsg{Type: tea.KeyCtrlU}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		tm, cmd := m.Update(msg)
		m = p2Settle(t, tm.(Model), cmd)
	}
	return m
}

func web6(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "Issues", "WEB-6 Fatura.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPropsRowsAreTypedInFileOrder(t *testing.T) {
	m, v, _ := propsBook(t)
	r, _ := v.cur()
	// set rows only: the built-ins in their order, then the file's keys
	if got := strings.Join(v.propKeys(r), ","); got != "status,type,projects,labels,cliente,revisao,aprovado,areas,fase" {
		t.Fatalf("rows %s", got)
	}
	for k, want := range map[string]string{"cliente": ops.PropText, "revisao": ops.PropDate, "aprovado": ops.PropCheckbox, "areas": ops.PropList, "fase": ops.PropSelect, "labels": ops.PropTags} {
		if d := v.propDesc(r, k); d.Type != want {
			t.Errorf("%s: %s, want %s", k, d.Type, want)
		}
	}
	out := stripAnsi(m.View())
	for _, want := range []string{"cliente    Acme", "revisao    2026-12-01", "aprovado   ✗", "labels     #web", "fase       ideia"} {
		if !strings.Contains(out, want) {
			t.Errorf("panel lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "lumi-wip") {
		t.Error("a lumi-* key shows as a row")
	}
}

func TestPropsDateBoxPreviewAndWrite(t *testing.T) {
	m, v, dir := propsBook(t)
	propRow(t, v, "revisao")
	m = propKey(t, m, "e", "ctrl+u", "sex")
	if m.propEd == nil || m.propEd.kind != peDate {
		t.Fatalf("editor %+v", m.propEd)
	}
	if pv, ok := propDatePreview(m.propEd.box, false); !ok || !strings.Contains(pv, "2026-12-11") {
		t.Fatalf("preview %q", pv)
	}
	if out := stripAnsi(m.View()); !strings.Contains(out, "2026-12-11") {
		t.Fatalf("the editor shows no preview:\n%s", out)
	}
	// a word the reader refuses stays inline: nothing written
	m = propKey(t, m, "ctrl+u", "logo", "enter")
	if m.propEd == nil || m.propEd.err == "" || !strings.Contains(web6(t, dir), "revisao: 2026-12-01") {
		t.Fatalf("refused %+v\n%s", m.propEd, web6(t, dir))
	}
	m = propKey(t, m, "ctrl+u", "amanhã", "enter")
	if m.propEd != nil || !strings.Contains(web6(t, dir), "revisao: 2026-12-09") {
		t.Fatalf("write:\n%s", web6(t, dir))
	}
}

func TestPropsListTagsSelectNoteAndRemove(t *testing.T) {
	m, v, dir := propsBook(t)
	// list: Tab adds a chip and stays open, Enter writes the whole list
	propRow(t, v, "areas")
	m = propKey(t, m, "e", "mac", "tab")
	if m.propEd == nil || strings.Join(m.propEd.chips, ",") != "web,mac" {
		t.Fatalf("chips %+v", m.propEd)
	}
	m = propKey(t, m, "backspace", "ios", "enter")
	if f := web6(t, dir); !strings.Contains(f, "areas:\n  - web\n  - ios\n") {
		t.Fatalf("list:\n%s", f)
	}
	// labels (a built-in): issue.set with a delta
	propRow(t, v, "labels")
	m = propKey(t, m, "e", "api", "enter")
	if f := web6(t, dir); !strings.Contains(f, "  - web\n  - api\n") {
		t.Fatalf("labels:\n%s", f)
	}
	// select with schema options: only those
	propRow(t, v, "fase")
	m = propKey(t, m, "e", "zzz", "enter")
	if m.propEd == nil || m.propEd.err == "" {
		t.Fatalf("strict select accepted a free value: %+v", m.propEd)
	}
	m = propKey(t, m, "ctrl+u", "fei", "enter")
	if f := web6(t, dir); !strings.Contains(f, "fase: feito") {
		t.Fatalf("select:\n%s", f)
	}
	// a checkbox toggles
	propRow(t, v, "aprovado")
	m = propKey(t, m, "enter")
	if f := web6(t, dir); !strings.Contains(f, "aprovado: true") {
		t.Fatalf("checkbox:\n%s", f)
	}
	// a: a schema key, then its note picker writes a .md path
	m = propKey(t, m, "a", "contrato", "enter")
	if m.propEd == nil || m.propEd.kind != pePick {
		t.Fatalf("add → %+v", m.propEd)
	}
	m = propKey(t, m, "acme", "enter")
	f := web6(t, dir)
	if !strings.Contains(f, `contrato: "Notas/Contrato Acme.md"`) || strings.Contains(f, "[[") {
		t.Fatalf("note:\n%s", f)
	}
	// d d removes the property under the cursor
	propRow(t, v, "cliente")
	m = propKey(t, m, "d", "d")
	if f := web6(t, dir); strings.Contains(f, "cliente:") {
		t.Fatalf("remove:\n%s", f)
	}
	if !strings.Contains(m.statusMsg, "cliente") {
		t.Fatalf("status %q", m.statusMsg)
	}
	// a built-in that cannot be unset refuses
	propRow(t, v, "type")
	m = propKey(t, m, "d", "d")
	if f := web6(t, dir); !strings.Contains(f, "type: task") {
		t.Fatalf("type removed:\n%s", f)
	}
	// Esc cancels: nothing written
	propRow(t, v, "fase")
	m = propKey(t, m, "e", "ideia", "esc")
	if m.propEd != nil || !strings.Contains(web6(t, dir), "fase: feito") {
		t.Fatal("Esc wrote")
	}
}

func TestPropsNumberAndBadKey(t *testing.T) {
	m, _, dir := propsBook(t)
	m = propKey(t, m, "a", "horas", "enter")
	if m.propEd == nil || !m.propEd.number {
		t.Fatalf("number editor %+v", m.propEd)
	}
	m = propKey(t, m, "dez", "enter")
	if m.propEd == nil || m.propEd.err == "" {
		t.Fatal("a word was accepted as a number")
	}
	m = propKey(t, m, "ctrl+u", "12,5", "enter")
	if f := web6(t, dir); !strings.Contains(f, "horas: 12.5") {
		t.Fatalf("number:\n%s", f)
	}
	m = propKey(t, m, "a", "lumi-x", "enter")
	if m.propEd != nil || !strings.Contains(m.statusMsg, "lumi-x") {
		t.Fatalf("lumi-x: %+v %q", m.propEd, m.statusMsg)
	}
}

func TestPropsEditorGolden(t *testing.T) {
	m, v, _ := propsBook(t)
	propRow(t, v, "revisao")
	m = propKey(t, m, "e", "ctrl+u", "amanhã")
	golden(t, "p2-props-date-120x40", m.View())
	m = propKey(t, m, "esc")
	propRow(t, v, "areas")
	m = propKey(t, m, "e")
	withLang(t, i18n.En)
	golden(t, "p2-props-list-en-120x40", m.View())
}

// target and epic resolve as built-ins but issue.set refuses them
// (projects.model 1): they are written through note.meta.set
// (ops.PropRoute), never as a failing issue.set.
func TestPropsTargetGoesThroughNoteMetaSet(t *testing.T) {
	m, _, dir := propsBook(t)
	m = propKey(t, m, "a", "target", "enter")
	if m.propEd == nil || m.propEd.kind != peDate {
		t.Fatalf("target editor %+v", m.propEd)
	}
	m = propKey(t, m, "24/12", "enter")
	if f := web6(t, dir); !strings.Contains(f, "target: 2026-12-24") {
		t.Fatalf("target:\n%s\nstatus %q", f, m.statusMsg)
	}
}

// A new key with no type gets inline text typed on save (ops.PropCoerce,
// SPEC-PROPRIEDADES §9): a number stays a number, a bool a bool.
func TestPropsNewKeyIsTypedOnSave(t *testing.T) {
	m, v, dir := propsBook(t)
	m = propKey(t, m, "a", "pontos", "enter")
	if m.propEd == nil || m.propEd.kind != peText {
		t.Fatalf("pontos editor %+v", m.propEd)
	}
	m = propKey(t, m, "3", "enter")
	m = propKey(t, m, "a", "pago", "enter", "true", "enter")
	m = propKey(t, m, "a", "versao", "enter", "0042", "enter")
	f := web6(t, dir)
	for _, want := range []string{"pontos: 3\n", "pago: true\n", `versao: "0042"`} {
		if !strings.Contains(f, want) {
			t.Fatalf("missing %q:\n%s", want, f)
		}
	}
	// an existing text value stays text
	propRow(t, v, "cliente")
	m = propKey(t, m, "e", "ctrl+u", "42", "enter")
	if f := web6(t, dir); !strings.Contains(f, `cliente: "42"`) {
		t.Fatalf("cliente:\n%s", f)
	}
}

// An editor writes to the issue it opened on: the cursor moving
// meanwhile does not redirect the write, and an issue a reload took out
// of the view gets nothing (with a quiet notice).
func TestPropsEditorKeepsItsIssue(t *testing.T) {
	m, v, dir := propsBook(t)
	propRow(t, v, "cliente")
	m = propKey(t, m, "e", "ctrl+u", "Globex")
	flowFocus(t, v, "WEB-1")
	m = propKey(t, m, "enter")
	if f := web6(t, dir); !strings.Contains(f, "cliente: Globex") {
		t.Fatalf("WEB-6:\n%s", f)
	}
	if f := fileOf(t, dir, v, "WEB-1"); strings.Contains(f, "cliente") {
		t.Fatalf("the write went to WEB-1:\n%s", f)
	}
	flowFocus(t, v, "WEB-6")
	propRow(t, v, "cliente")
	m = propKey(t, m, "e", "ctrl+u", "Initech")
	var kept []p2Row
	for _, r := range v.rows {
		if r.Key != "WEB-6" {
			kept = append(kept, r)
		}
	}
	v.rows = kept
	m = propKey(t, m, "enter")
	if f := web6(t, dir); strings.Contains(f, "Initech") {
		t.Fatalf("wrote to an issue that left the view:\n%s", f)
	}
	if m.statusMsg != i18n.T(i18n.PropRowGone) {
		t.Fatalf("status %q", m.statusMsg)
	}
}

// The property sources load once per view: a write's reload does not
// fetch them again, a settings event does, and a failed read keeps what
// the view had.
func TestPropsSourcesLoadOnceAndSurviveFailures(t *testing.T) {
	m, v, dir := propsBook(t)
	calls := 0
	ok := true
	PropsInfo = func(_, _ string) (map[string]any, []string) {
		calls++
		if !ok {
			return nil, nil
		}
		return map[string]any{"horas": "number"}, []string{"ana"}
	}
	propRow(t, v, "cliente")
	m = propKey(t, m, "e", "ctrl+u", "Globex", "enter")
	if !strings.Contains(web6(t, dir), "cliente: Globex") || calls != 0 {
		t.Fatalf("a write re-read the sources (%d calls)", calls)
	}
	ok = false
	m = p2Settle(t, m, m.staleP2Props(true, false))
	if calls != 1 || v.propSchema["fase"] == nil || len(v.members) != 2 {
		t.Fatalf("a failed read replaced the sources: %d %v %v", calls, v.propSchema, v.members)
	}
	ok = true
	m = p2Settle(t, m, m.staleP2Props(true, false))
	if calls != 2 || v.propSchema["horas"] == nil || v.propSchema["fase"] != nil || strings.Join(v.members, ",") != "ana" {
		t.Fatalf("settings event: %d %v %v", calls, v.propSchema, v.members)
	}
	_ = m
}
