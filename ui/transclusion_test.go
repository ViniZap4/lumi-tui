package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func transVault(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "host.md"), "---\ntitle: Host\n---\n\n# Host\n\nantes\n\n"+
		"![[fonte#Ação Rápida]]\n\n"+
		"![[fonte#^bloco]]\n\n"+
		"![[#Local]]\n\n"+
		"![[fonte#Nada]]\n\n"+
		"![[sumida]]\n\n"+
		"![[ciclo]]\n\n"+
		"texto ![[fonte#Ação Rápida]] inline\n\n"+
		"Veja [[fonte#Outra]] e [aqui](fonte.md#acao-rapida) e [[#Local]].\n\n"+
		"## Local\n\nconteúdo local ^loc\n")
	mustWrite(t, filepath.Join(dir, "fonte.md"), "---\ntitle: Fonte\n---\n\n# Fonte\n\nintro da fonte\n\n"+
		"## Ação Rápida\n\ncorpo da ação\n\n### Sub\n\nsub corpo\n\n"+
		"## Outra\n\nparágrafo marcado ^bloco\n\nfim\n")
	mustWrite(t, filepath.Join(dir, "ciclo.md"), "---\ntitle: Ciclo\n---\n\nciclo um\n\n![[ciclo2]]\n")
	mustWrite(t, filepath.Join(dir, "ciclo2.md"), "---\ntitle: Ciclo2\n---\n\nciclo dois\n\n![[ciclo]]\n")
	return dir
}

func openTrans(t *testing.T) (Model, string) {
	t.Helper()
	dir := transVault(t)
	m := newTreeModel(t, dir)
	m.width, m.height = 120, 60
	m = openNamed(t, m, "Host")
	if m.ws.focus.view != viewReader {
		t.Fatalf("opened in %v", m.ws.focus.view)
	}
	return m, dir
}

func readerText(m Model) string {
	d, _ := m.readerDoc(m.ws.focus)
	var b strings.Builder
	for _, l := range d.plain {
		b.WriteString(string(l))
		b.WriteByte('\n')
	}
	return b.String()
}

func TestTransclusionRendersFragments(t *testing.T) {
	m, _ := openTrans(t)
	got := readerText(m)
	for _, want := range []string{
		"│ fonte › Ação Rápida",
		"│ corpo da ação",
		"│ sub corpo",
		"│ fonte › ^bloco",
		"│ parágrafo marcado",
		"│ host › Local",
		"│ conteúdo local",
		"não encontrado: fonte#Nada",
		"não encontrado: sumida",
		// A → ciclo → ciclo2 → ciclo: the second visit is a chip
		"│ ciclo",
		"│ │ ciclo dois",
		"│ │ ⟲ ciclo",
		// inline, a note embed stays a chip (LFM §3.16)
		"texto ↪ fonte › Ação Rápida inline",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, bad := range []string{"marcado ^bloco", "^loc", "Outra\n│", "intro da fonte", "fim\n"} {
		if strings.Contains(got, bad) {
			t.Errorf("unexpected %q in\n%s", bad, got)
		}
	}
}

// The frame: a dim header and a `│` gutter, chips for missing/cycles.
func TestTransclusionGolden(t *testing.T) {
	dir := transVault(t)
	m := newTreeModel(t, dir)
	host := filepath.Join(dir, "host.md")
	body, _ := readBody(host)
	golden(t, "transclusion-60", strings.Join(m.renderNoteBody(body, host, 60), "\n"))
}

// Editing the embedded note (an open buffer or the file) re-renders
// the host.
func TestTransclusionFollowsTheSource(t *testing.T) {
	m, dir := openTrans(t)
	if !strings.Contains(readerText(m), "corpo da ação") {
		t.Fatal("setup")
	}
	time.Sleep(10 * time.Millisecond)
	mustWrite(t, filepath.Join(dir, "fonte.md"), "---\ntitle: Fonte\n---\n\n## Ação Rápida\n\ncorpo novo\n")
	if got := readerText(m); !strings.Contains(got, "corpo novo") {
		t.Fatalf("not refreshed:\n%s", got)
	}
}

func TestTransclusionDepthLimit(t *testing.T) {
	dir := t.TempDir()
	for i, next := range []string{"n1", "n2", "n3", "n4", "n5"} {
		body := "---\ntitle: N" + string(rune('0'+i)) + "\n---\n\nnível " + string(rune('0'+i)) + "\n\n![[" + next + "]]\n"
		mustWrite(t, filepath.Join(dir, "n"+string(rune('0'+i))+".md"), body)
	}
	mustWrite(t, filepath.Join(dir, "n5.md"), "---\ntitle: N5\n---\n\nnível 5\n")
	m := newTreeModel(t, dir)
	m.width, m.height = 120, 60
	m = openNamed(t, m, "N0")
	got := readerText(m)
	for _, want := range []string{"│ nível 1", "│ │ nível 2", "│ │ │ nível 3", "│ │ │ ⟲ n4"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "nível 4") {
		t.Errorf("deeper than 3:\n%s", got)
	}
}

func TestHeadingLinksParse(t *testing.T) {
	ls := findLinks("[[nota#Título|alias]] [[#Local]] [[#^abc]] [x](n.md#slug-x) [y](#so) [[plain]]")
	want := []struct{ target, anchor, text string }{
		{"nota", "Título", "alias"}, {"", "Local", "Local"}, {"", "^abc", "^abc"},
		{"n.md", "slug-x", "x"}, {"", "so", "y"}, {"plain", "", "plain"},
	}
	if len(ls) != len(want) {
		t.Fatalf("links %+v", ls)
	}
	for i, w := range want {
		if ls[i].target != w.target || ls[i].anchor != w.anchor || ls[i].text != w.text {
			t.Errorf("%d: %+v, want %+v", i, ls[i], w)
		}
	}
}

// gf on a heading link opens the note at that heading; a same-note
// link moves the reader there.
func TestHeadingLinkFollowScrolls(t *testing.T) {
	m, _ := openTrans(t)
	m = moveToText(t, m, "Local.")
	m = keys(t, m, "enter")
	if c, l := readerCursor(m); headingText(l) != "Local" || c.Line < 10 {
		t.Fatalf("same-note jump → line %d %q", c.Line, l)
	}
	m = moveToText(t, m, "fonte › Outra")
	m = keys(t, m, "enter")
	if m.ws.focus.buf.note.Title != "Fonte" {
		t.Fatalf("opened %q", m.ws.focus.buf.note.Title)
	}
	if _, l := readerCursor(m); headingText(l) != "Outra" {
		t.Fatalf("cursor on %q", l)
	}
	if c := m.ws.focus.buf.eng.Cursor(); !strings.Contains(strings.Split(m.ws.focus.buf.eng.Text(), "\n")[c.Line], "## Outra") {
		t.Fatalf("source cursor line %d", c.Line)
	}
}
