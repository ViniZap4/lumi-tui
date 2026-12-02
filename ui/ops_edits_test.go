package ui

import (
	"testing"

	"github.com/vinizap/lumi/tui-client/kanban"
)

func TestPlanTaskToggleCanonical(t *testing.T) {
	old := opsToday
	opsToday = func() string { return "2026-12-01" }
	defer func() { opsToday = old }()

	body := "# x\n\n- [ ] one\n- [ ] one\n> - [ ] quoted\n"
	// the second of two identical lines: addressed by occurrence
	got, ok := planTaskToggle(body, 3, nil)
	if !ok || got != "# x\n\n- [ ] one\n- [x] one\n> - [ ] quoted\n" {
		t.Fatalf("toggle: %v %q", ok, got)
	}
	// a quoted task is not a lumi-ops task line: the caller flips it
	if _, ok := planTaskToggle(body, 4, nil); ok {
		t.Fatal("quoted task planned")
	}
	// sprint notes get the ✅ stamp like every other client
	got, ok = planTaskToggle("- [ ] a\n", 0, map[string]any{"lumi": "sprint"})
	if !ok || got != "- [x] a ✅ 2026-12-01\n" {
		t.Fatalf("stamp: %q", got)
	}
}

func TestBoardStampsOnSprintBoards(t *testing.T) {
	old := kanban.Today
	kanban.Today = func() string { return "2026-12-01" }
	defer func() { kanban.Today = old }()
	body := "\n## A fazer\n\n- [ ] a\n\n## Feito\n\n**Complete**\n"
	b := kanban.Parse(body, map[string]any{"lumi": "sprint", "kanban-plugin": "board"})
	out := kanban.Apply(body, b.Move(0, 0, 1, 0))
	if out != "\n## A fazer\n\n\n## Feito\n\n**Complete**\n- [x] a ✅ 2026-12-01\n" {
		t.Fatalf("%q", out)
	}
}
