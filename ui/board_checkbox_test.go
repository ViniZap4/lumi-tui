package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The card `[ ]` marker is hidden unless the board's own settings turn it
// on (`"show-checkboxes": true`, owner 2026-12-03); done cards stay struck.
func TestBoardViewShowCheckboxesSetting(t *testing.T) {
	dir := notesVault(t)
	p := filepath.Join(dir, "board.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	m := noteGoldenModel(t)
	m = openNamed(t, m, "Board")
	if v := stripAnsi(m.View()); strings.Contains(v, "☐") || !strings.Contains(v, "• alpha") {
		t.Fatalf("hidden by default:\n%s", v)
	}

	on := strings.Replace(string(raw), "```\n{}\n```", "```\n{\"show-checkboxes\":true}\n```", 1)
	mustWrite(t, p, on)
	m = newTreeModel(t, dir)
	m.width, m.height = 100, 24
	m.cfg.ReduceMotion = true
	m = openNamed(t, m, "Board")
	v := stripAnsi(m.View())
	if !strings.Contains(v, "☐ alpha") || !strings.Contains(v, "☑ gamma") {
		t.Fatalf("shown with show-checkboxes:\n%s", v)
	}
}

// A board without frontmatter (a mirror written before it kept the
// server's frontmatter) still opens as a board: the plugin's settings
// block names the format (owner's "Lista de compras", 2026-12-04).
func TestBoardWithoutFrontmatterOpensAsBoard(t *testing.T) {
	dir := notesVault(t)
	p := filepath.Join(dir, "board.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if i := strings.Index(body, "\n---\n"); strings.HasPrefix(body, "---\n") && i > 0 {
		body = "\n" + body[i+len("\n---\n"):]
	}
	body = strings.Replace(body, "```\n{}\n```", "```\n{\"kanban-plugin\":\"board\",\"show-checkboxes\":true}\n```", 1)
	mustWrite(t, p, body)
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 24
	m.cfg.ReduceMotion = true
	m = openNamed(t, m, "Board")
	v := stripAnsi(m.View())
	if strings.Contains(v, "kanban:settings") || !strings.Contains(v, "☐ alpha") {
		t.Fatalf("not drawn as a board:\n%s", v)
	}
}
