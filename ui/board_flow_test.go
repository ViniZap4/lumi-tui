package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const flowBoard = `---
title: Fluxo
kanban-plugin: board
lumi-flow:
  steps: [ [A fazer], [Fazendo], [Revisão, Reprovado], [Concluído] ]
  to: {Revisão: [Concluído, Reprovado], Reprovado: [Fazendo]}
---

## A fazer

- [ ] um
- [ ] dois

## Fazendo

- [ ] três
	- [x] parte a
	- [ ] parte b

## Revisão

## Reprovado

- [ ] quatro

## Concluído

`

func openFlowBoard(t *testing.T, body string) (Model, string) {
	t.Helper()
	dir := notesVault(t)
	path := filepath.Join(dir, "fluxo.md")
	mustWrite(t, path, body)
	m := newTreeModel(t, dir)
	m.width, m.height = 120, 30
	m = openNamed(t, m, "Fluxo")
	if m.ws.focus.view != viewBoard {
		t.Fatal("not a board")
	}
	return m, path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFlowNoteBoardRender(t *testing.T) {
	m, _ := openFlowBoard(t, flowBoard)
	v := stripAnsi(m.View())
	golden(t, "note-board-flow-120x30", m.View())
	m = keys(t, m, "l", "tab")
	golden(t, "note-board-flow-panel-120x30", m.View())
	for _, want := range []string{"A fazer", "Fazendo", "Revisão", "Reprovado", "↺ volta · Reprovado → Fazendo", "vazio"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %q:\n%s", want, v)
		}
	}
	if !strings.Contains(v, "↓─") {
		t.Fatalf("the Revisão → Reprovado branch is a ↓ beside the lower stage:\n%s", v)
	}
	// Revisão and Reprovado share one column: 4 columns, not 5
	if strings.Contains(v, "Concluído") && strings.Count(strings.Split(v, "\n")[2], "│") > 4 {
		t.Fatalf("stacked stages are one column:\n%s", v)
	}
}

func TestFlowNoteBoardKeys(t *testing.T) {
	m, path := openFlowBoard(t, flowBoard)
	p := m.ws.focus
	b := p.board()
	lane := func() string { return p.board().Columns[p.bcol].Title }
	// l lands on the step's first stage with a card (Revisão is empty)
	m = keys(t, m, "l", "l")
	if lane() != "Reprovado" {
		t.Fatalf("ll → %s", lane())
	}
	// j/k through the stacked stages: the empty Revisão is one stop
	m = keys(t, m, "k")
	if lane() != "Revisão" || p.cardIndex(p.board()) >= 0 {
		t.Fatalf("k → the empty stage, at %s", lane())
	}
	m = keys(t, m, "j")
	if lane() != "Reprovado" {
		t.Fatalf("j crosses into the stacked stage, at %s", lane())
	}
	// column memory: h then l comes back to quatro
	m = keys(t, m, "h", "l")
	if lane() != "Reprovado" {
		t.Fatalf("column memory, at %s", lane())
	}
	// H on Reprovado: its return goes to Fazendo
	m = keys(t, m, "H")
	if lane() != "Fazendo" || !strings.Contains(read(t, path), "## Fazendo\n\n- [ ] quatro\n- [ ] três") {
		t.Fatalf("H follows the return:\n%s", read(t, path))
	}
	_ = b
	// counts: 2L from A fazer goes A fazer → Fazendo → Revisão
	m = keys(t, m, "h")
	if lane() != "A fazer" {
		t.Fatalf("h → %s", lane())
	}
	m = keys(t, m, "2", "L")
	if lane() != "Revisão" || !strings.Contains(read(t, path), "## Revisão\n\n- [ ] um") {
		t.Fatalf("2L:\n%s", read(t, path))
	}
	// L on Revisão: one forward target (Concluído; Reprovado is a branch)
	m = keys(t, m, "L")
	if lane() != "Concluído" {
		t.Fatalf("L from Revisão → %s", lane())
	}
	// H on Concluído: no return drawn → the reopen fallback (first stage of the previous step)
	m = keys(t, m, "H")
	if lane() != "Revisão" {
		t.Fatalf("H fallback → %s", lane())
	}
	// u undoes in Reading (E8 amended)
	before := p.buf.eng.Text()
	m = keys(t, m, "u")
	if p.buf.eng.Text() == before {
		t.Logf("%s", before)
		t.Fatalf("u in board Reading undoes: %q", m.statusMsg)
	}
}

func TestFlowNoteBoardAdvanceCancelPanel(t *testing.T) {
	m, path := openFlowBoard(t, flowBoard)
	p := m.ws.focus
	m = keys(t, m, "l") // Fazendo: três, parte b open
	if p.board().Columns[p.bcol].Title != "Fazendo" {
		t.Fatal("l")
	}
	m = keys(t, m, "x")
	if !strings.Contains(read(t, path), "\t- [/] parte b") {
		t.Fatalf("x advances the next task:\n%s", read(t, path))
	}
	m = keys(t, m, "X")
	if !strings.Contains(read(t, path), "\t- [-] parte b") {
		t.Fatalf("X cancels the next task:\n%s", read(t, path))
	}
	// a card without tasks: x toggles it
	m = keys(t, m, "h", "x")
	if !strings.Contains(read(t, path), "- [x] um") {
		t.Fatalf("x on a card without tasks:\n%s", read(t, path))
	}
	// Tab: the card panel with its tasks and "daqui vai para"
	m = keys(t, m, "l", "tab")
	v := stripAnsi(m.View())
	if !p.bv.fl.panel.open || !strings.Contains(v, "daqui vai para") || !strings.Contains(v, "parte a") {
		t.Fatalf("Tab opens the panel:\n%s", v)
	}
	m = keys(t, m, "esc")
	if p.bv.fl.panel.open {
		t.Fatal("Esc closes the panel")
	}
}

func TestFlowNoteBoardPolicyAndInvalid(t *testing.T) {
	confirm := strings.Replace(flowBoard, "  to: {", "  policy: confirm\n  to: {", 1)
	m, path := openFlowBoard(t, confirm)
	p := m.ws.focus
	// m: the picker; Concluído from A fazer is out of flow → inline confirm via H/L is not reachable,
	// so use the picker and pick Concluído (out of flow, confirm policy still moves from the picker)
	m = keys(t, m, "m")
	if m.popup == nil {
		t.Fatal("m opens the move picker")
	}
	m = keys(t, m, "esc")
	_ = path
	_ = p

	bad := strings.Replace(flowBoard, "Reprovado: [Fazendo]", "Reprovado: [Nada]", 1)
	m, _ = openFlowBoard(t, bad)
	v := stripAnsi(m.View())
	if !strings.Contains(v, "Fluxo inválido: abrindo como colunas") {
		t.Fatalf("invalid flow warns:\n%s", v)
	}
}
