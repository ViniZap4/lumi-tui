package kanban

import (
	"reflect"
	"strings"
	"testing"
)

func TestCardViewLiftsTokensIntoChips(t *testing.T) {
	v := View("Revisar login @{2026-12-03} @@{14:00} #p1 #auth @ana.souza [est:: 3] 🔁 every week ^abc\n  - [ ] sub", false, "2026-12-04")
	if v.Title != "Revisar login" {
		t.Fatalf("title %q", v.Title)
	}
	var got []string
	for _, c := range v.Chips {
		got = append(got, c.Kind+"="+c.Label+"/"+c.Tone)
	}
	want := []string{"due=ontem · 14:00/overdue", "recur=toda semana/", "priority=P1/", "tag=auth/", "est=3 pts/", "assignee=AS/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("chips\n got %v\nwant %v", got, want)
	}
	if len(v.Rest) != 1 || !strings.Contains(v.Rest[0], "sub") {
		t.Fatalf("rest %v", v.Rest)
	}
}

func TestDueLabelsAndTones(t *testing.T) {
	for _, c := range []struct{ date, label, tone string }{
		{"2026-12-04", "hoje", "soon"}, {"2026-12-05", "amanhã", "soon"}, {"2026-12-03", "ontem", "overdue"},
		{"2026-12-12", "12 dez", ""}, {"2027-01-02", "2 jan 2027", ""},
	} {
		if l := DueLabel("2026-12-04", c.date); l != c.label {
			t.Errorf("%s: %q", c.date, l)
		}
		if tn := DueTone("2026-12-04", c.date, false); tn != c.tone {
			t.Errorf("%s tone %q", c.date, tn)
		}
	}
	if DueTone("2026-12-04", "2026-12-01", true) != ToneDone {
		t.Error("done wins")
	}
	if Initials("vinizap") != "VI" || Initials("ana.souza") != "AS" {
		t.Error("initials")
	}
}

func TestBoardWIPArchiveAndLaneOps(t *testing.T) {
	text := "---\nkanban-plugin: board\nlumi-wip:\n  Doing: 1\n---\n\n## Todo\n\n- [ ] a\n\n## Doing\n\n- [ ] b\n- [ ] c\n\n***\n\n## Archive\n\n- [x] old\n- [x] older\n\n%% kanban:settings\n```\n{}\n```\n%%\n"
	b := Parse(text)
	if b.Columns[1].WIP != 1 || b.Columns[0].WIP != 0 {
		t.Fatalf("wip %+v", b.Columns)
	}
	if b.Archived != 2 {
		t.Fatalf("archived %d", b.Archived)
	}
	out := Apply(text, b.RenameColumn(0, "A fazer"))
	if !strings.Contains(out, "## A fazer\n") || !strings.Contains(out, "## Doing") {
		t.Fatalf("rename:\n%s", out)
	}
	out = Apply(text, b.MoveColumn(1, 0))
	if strings.Index(out, "## Doing") > strings.Index(out, "## Todo") {
		t.Fatalf("move:\n%s", out)
	}
	if b.MoveColumn(0, 5) != nil || b.RenameColumn(0, "Todo") != nil {
		t.Fatal("no-ops plan nothing")
	}
}
