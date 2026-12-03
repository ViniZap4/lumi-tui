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
