package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/kanban"
)

// richBoard is a board with every card feature: long titles, chips
// (dates, priority, tags, estimate, assignees), statuses, subtasks, a
// WIP limit over its count, an empty lane, the Complete lane and an
// archive.
const richBoard = "---\ntitle: Sprint\nkanban-plugin: board\nlumi-wip:\n  Fazendo: 2\n---\n\n" +
	"## Backlog\n\n" +
	"- [ ] Revisar o fluxo de login com contas em vários servidores @{2026-12-03} #p1 #auth @ana.souza\n" +
	"- [ ] Escrever a documentação do protocolo de sincronização offline e dos vetores #docs [est:: 3]\n" +
	"- [ ] Corrigir o atalho [[two]] no explorador @{2026-12-05}\n" +
	"\t- [x] reproduzir\n\t- [ ] corrigir\n\t- [ ] testar\n" +
	"- [ ] Ideia solta\n" +
	"- [ ] Pesquisar temas de terminal 🔁 every week #design\n\n" +
	"## Fazendo\n\n" +
	"- [/] Canvas no terminal #p2 @vini\n" +
	"- [ ] Quadro legível em 80 colunas\n" +
	"- [!] Bug urgente do servidor #p1\n\n" +
	"## Revisão\n\n" +
	"## Feito\n\n**Complete**\n\n" +
	"- [x] Tema escuro ✅ 2026-12-01\n" +
	"- [-] Cancelado por escopo\n\n" +
	"***\n\n## Archive\n\n- [x] velho 1\n- [x] velho 2\n\n" +
	"%% kanban:settings\n```\n{\"kanban-plugin\":\"board\"}\n```\n%%\n"

// richCanvas has text, file, link and group nodes, colours, labelled
// edges and a two-way arrow.
const richCanvas = `{"nodes":[
{"id":"g1","type":"group","x":-40,"y":-60,"width":760,"height":420,"label":"Planejamento","color":"4"},
{"id":"t1","type":"text","x":0,"y":0,"width":300,"height":160,"text":"# Objetivo\n\nUm canvas **legível** no terminal:\n- caixas nas posições\n- [ ] setas\n- [x] cores","color":"1"},
{"id":"f1","type":"file","x":400,"y":0,"width":280,"height":120,"file":"two.md"},
{"id":"l1","type":"link","x":400,"y":200,"width":280,"height":100,"url":"https://jsoncanvas.org/spec/1.0/"},
{"id":"t2","type":"text","x":0,"y":220,"width":300,"height":100,"text":"Notas soltas sobre o [[one]] e a ideia"},
{"id":"g2","type":"group","x":900,"y":-60,"width":420,"height":420,"label":"Depois"},
{"id":"t3","type":"text","x":940,"y":20,"width":340,"height":120,"text":"## Próximos passos\n1. editar\n2. arrastar","color":"#3366ff"},
{"id":"f2","type":"file","x":940,"y":220,"width":340,"height":100,"file":"missing.md"}
],"edges":[
{"id":"e1","fromNode":"t1","fromSide":"right","toNode":"f1","toSide":"left","label":"detalha"},
{"id":"e2","fromNode":"f1","toNode":"l1","fromEnd":"arrow","label":"spec"},
{"id":"e3","fromNode":"t1","toNode":"t2","toEnd":"none"},
{"id":"e4","fromNode":"f1","fromSide":"right","toNode":"t3","toSide":"left","color":"2"}
]}`

func richVault(t *testing.T) string {
	t.Helper()
	dir := notesVault(t)
	mustWrite(t, filepath.Join(dir, "sprint.md"), richBoard)
	mustWrite(t, filepath.Join(dir, "plan.canvas"), richCanvas)
	return dir
}

func pinToday(t *testing.T) {
	t.Helper()
	old := kanban.Today
	kanban.Today = func() string { return "2026-12-04" }
	t.Cleanup(func() { kanban.Today = old })
}

func sizedModel(t *testing.T, dir string, w, h int) Model {
	t.Helper()
	m := newTreeModel(t, dir)
	m.width, m.height = w, h
	m.cfg.ReduceMotion = true
	return m
}

func TestBoardGoldens(t *testing.T) {
	pinToday(t)
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 80, 24), "Sprint")
	golden(t, "board-reading-80x24", m.View())
	m = keys(t, m, "j", "j")
	golden(t, "board-focus-subtasks-80x24", m.View())
	m = keys(t, m, "l", "l", "l")
	golden(t, "board-scrolled-80x24", m.View())
	m = keys(t, m, "K")
	golden(t, "board-card-detail-80x24", m.View())
	m = keys(t, m, "esc", "h", "z", "a")
	golden(t, "board-folded-80x24", m.View())

	m = openNamed(t, sizedModel(t, dir, 160, 45), "Sprint")
	m = keys(t, m, "l", "i")
	golden(t, "board-edit-160x45", m.View())
	m = keys(t, m, "h", "j", "j", "j", "g", "h")
	golden(t, "board-card-detail-160x45", m.View())
}

func TestCanvasGoldens(t *testing.T) {
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 80, 24), "plan")
	golden(t, "canvas-open-80x24", m.View())
	m = keys(t, m, "0")
	golden(t, "canvas-fit-80x24", m.View())
	m = keys(t, m, "l", "+")
	golden(t, "canvas-focus-zoom-80x24", m.View())

	m = openNamed(t, sizedModel(t, dir, 160, 45), "plan")
	golden(t, "canvas-open-160x45", m.View())
	m = keys(t, m, "l", "l")
	golden(t, "canvas-focus-right-160x45", m.View())
	m = keys(t, m, "esc")
	golden(t, "canvas-nosel-160x45", m.View())
	m = keys(t, m, "g", "O")
	golden(t, "canvas-outline-160x45", m.View())
}

// The views never read the disk while drawing and reuse the canvas
// frame while nothing changed.
func TestCanvasFrameCached(t *testing.T) {
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 120, 30), "plan")
	a := m.View()
	p := m.ws.focus
	f := p.cv.frame
	if b := m.View(); a != b || &p.cv.frame[0] != &f[0] {
		t.Fatal("frame not reused")
	}
	if f, ok := p.cv.files["two.md"]; !ok || f.title != "Two" {
		t.Fatalf("file node title read after update: %+v", p.cv.files)
	}
	if f := p.cv.files["missing.md"]; !f.missing {
		t.Fatal("missing file flagged")
	}
	if !strings.Contains(stripAnsi(a), "▤ Two") || !strings.Contains(stripAnsi(a), "arquivo não encontrado") {
		t.Fatalf("file nodes:\n%s", stripAnsi(a))
	}
}
