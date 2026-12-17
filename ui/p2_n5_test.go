package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/projnav"
)

// N5 polish of the v2 project view (SPEC-NAVEGACAO-PROJETOS §7, §8, §2):
// the grouping picker, `s s`, Lista folds, the one-release `v` notice and
// the Roadmap's shared cursor.

func TestP2GroupPicker(t *testing.T) {
	m, _, _ := p2Book(t, 4)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	// on the Quadro the picker opens and says grouping is Lista's
	m = keys(t, m, "s", "g")
	if m.popup == nil || len(m.popup.items) != p2GroupCount || m.statusMsg != "agrupar: só na Lista" {
		t.Fatalf("s g on the Quadro: popup %v status %q", m.popup != nil, m.statusMsg)
	}
	var labels []string
	for _, it := range m.popup.items {
		labels = append(labels, it.label)
	}
	if got := strings.Join(labels, " · "); got != "categoria · nenhum · projeto · tipo · ciclo · pai" {
		t.Fatalf("groupings: %s", got)
	}
	m = keys(t, m, "esc", "esc")
	m = p2Settle(t, keys(t, m, "2"), nil)
	// pick "pai" (the last row) in Lista
	m = keys(t, m, "s", "g", "G", "enter")
	if m.popup != nil || v.group != p2ByParent || m.statusMsg != "agrupado por pai" {
		t.Fatalf("pick pai: popup %v group %d %q", m.popup != nil, v.group, m.statusMsg)
	}
	if out := stripAnsi(m.View()); !strings.Contains(out, "sem pai (4)") || !strings.Contains(out, "agrupar: pai") {
		t.Fatalf("Lista by parent:\n%s", out)
	}
	if e := v.histEntry(); e.Group != "parent" {
		t.Fatalf("history group %q", e.Group)
	}
}

func TestP2ListFolds(t *testing.T) {
	m, _, _ := p2Book(t, 4)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	m = p2Settle(t, keys(t, m, "2"), nil)
	m = keys(t, m, "j", "k") // the person's cursor issue: the first row
	first := v.focus
	// h folds the cursor's group (Backlog: WEB-1, WEB-2) onto its header
	m = keys(t, m, "h")
	if !isGroupStop(v.focus) || len(v.gfold) != 1 || v.shared != first {
		t.Fatalf("h: focus %q folds %v shared %q", v.focus, v.gfold, v.shared)
	}
	out := stripAnsi(m.View())
	if !strings.Contains(out, "▸ Backlog (2)") || strings.Contains(out, "Tarefa 1") || !strings.Contains(out, "Tarefa 3") {
		t.Fatalf("folded Lista:\n%s", out)
	}
	golden(t, "p2-list-folded-100x30", m.View())
	// h on a folded header is the top level; j leaves the header, k returns
	m = keys(t, m, "h")
	if m.statusMsg != "primeiro nível" {
		t.Fatalf("h on a header: %q", m.statusMsg)
	}
	hdr := v.focus
	m = keys(t, m, "j")
	if isGroupStop(v.focus) || v.shared != v.focus {
		t.Fatalf("j from the header: %q", v.focus)
	}
	m = keys(t, m, "k")
	if v.focus != hdr {
		t.Fatalf("k back to the header: %q", v.focus)
	}
	// a filter with text opens every group (LUMI-166); clearing it folds again
	v.query = "Tarefa"
	if l := v.layout(); slicesContains(l.stops, hdr) {
		t.Fatal("a folded group stayed folded while filtering")
	}
	v.query = ""
	// l opens it, the cursor on its first issue
	m = keys(t, m, "l")
	if v.focus != first || len(v.gfold) != 0 {
		t.Fatalf("l: focus %q, want %q (folds %v)", v.focus, first, v.gfold)
	}
	// no groups: h is the top level
	v.group = p2Flat
	m = keys(t, m, "h")
	if m.statusMsg != "primeiro nível" {
		t.Fatalf("h without groups: %q", m.statusMsg)
	}
}

func TestP2SaveFilter(t *testing.T) {
	m, f, dir := p2Book(t, 4)
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	v.query = "type:task"
	m = p2Settle(t, keys(t, m, "s", "s"), nil)
	if got := noteFilterKey(filepath.Join(dir, "App.md")); got != "type:task" {
		b, _ := os.ReadFile(filepath.Join(dir, "App.md"))
		t.Fatalf("saved filter %q (calls %v):\n%s", got, f.calls, b)
	}
	if !strings.Contains(strings.Join(f.calls, "\n"), "note.meta.set") {
		t.Fatalf("no note.meta.set: %v", f.calls)
	}
	// an empty filter removes the default
	v.query = ""
	m = p2Settle(t, keys(t, m, "s", "s"), nil)
	if got := noteFilterKey(filepath.Join(dir, "App.md")); got != "" {
		t.Fatalf("filter not removed: %q", got)
	}
	_ = m
}

func TestP2VNoticeOncePerDevice(t *testing.T) {
	m, _, _ := p2Book(t, 2)
	m.cfg.NoticesSeen = nil
	m = p2Open(t, m, "App")
	m = keys(t, m, "v")
	if m.popup == nil || m.statusMsg != "v agora abre as visões; 1–6 vão direto" {
		t.Fatalf("first v: popup %v %q", m.popup != nil, m.statusMsg)
	}
	m = keys(t, m, "esc")
	m.statusMsg = ""
	m = keys(t, m, "v")
	if m.popup == nil || m.statusMsg != "" {
		t.Fatalf("second v spoke again: %q", m.statusMsg)
	}
	if !m.cfg.NoticeSeen("pnav.v") {
		t.Fatal("the notice was not remembered")
	}
}

// TestP2RoadmapSharedCursor: N4 on the TUI, the Roadmap lands on the
// cursor issue's bar (else its nearest ancestor's, else the first bar),
// and moving onto an issue bar makes it the pane's cursor issue.
func TestP2RoadmapSharedCursor(t *testing.T) {
	m, _, dir := p2Book(t, 0)
	_ = os.MkdirAll(filepath.Join(dir, "Issues"), 0o755)
	mustWrite(t, filepath.Join(dir, "Issues", "WEB-1 Epico.md"), "---\nlumi: issue\nkey: WEB-1\ntitle: Epico\nstatus: todo\ntype: epic\nprojects:\n  - \"[[App]]\"\nrank: ba\nstart: 2026-12-01\ndue: 2026-12-20\n---\n# E\n")
	mustWrite(t, filepath.Join(dir, "Issues", "WEB-2 Filho.md"), "---\nlumi: issue\nkey: WEB-2\ntitle: Filho\nstatus: todo\ntype: task\nprojects:\n  - \"[[App]]\"\nrank: bb\nparent: \"[[WEB-1 Epico]]\"\n---\n# F\n")
	mustWrite(t, filepath.Join(dir, "Issues", "WEB-3 Datado.md"), "---\nlumi: issue\nkey: WEB-3\ntitle: Datado\nstatus: todo\ntype: task\nprojects:\n  - \"[[App]]\"\nrank: bc\nstart: 2026-12-02\ndue: 2026-12-09\n---\n# D\n")
	m = p2Open(t, m, "App")
	v := m.ws.focus.p2
	m = p2Settle(t, keys(t, m, "2"), nil)
	pathOf := func(key string) string {
		for _, r := range v.rows {
			if r.Key == key {
				return r.Path
			}
		}
		t.Fatalf("no %s", key)
		return ""
	}
	// the cursor issue WEB-2 has no bar: Roadmap shows its epic's
	v.focus, v.shared = pathOf("WEB-2"), pathOf("WEB-2")
	m = p2Settle(t, keys(t, m, "5"), nil)
	if v.viewID() != projnav.ViewRoadmap || v.roadPath() != pathOf("WEB-1") {
		t.Fatalf("Roadmap landed on %q, want the epic", v.roadPath())
	}
	if v.shared != pathOf("WEB-2") {
		t.Fatalf("the view switch changed the cursor issue: %q", v.shared)
	}
	// moving onto WEB-3's bar makes it the cursor issue; Lista shows it
	items := v.roadItems()
	for i, it := range items {
		if it.path == pathOf("WEB-3") {
			v.rcur = i - 1
		}
	}
	m = keys(t, m, "j")
	if v.shared != pathOf("WEB-3") {
		t.Fatalf("j onto WEB-3: shared %q", v.shared)
	}
	m = p2Settle(t, keys(t, m, "2"), nil)
	if v.focus != pathOf("WEB-3") {
		t.Fatalf("Lista cursor %q, want WEB-3", v.focus)
	}
	// and back on Roadmap the bar is WEB-3's
	m = p2Settle(t, keys(t, m, "5"), nil)
	if v.roadPath() != pathOf("WEB-3") {
		t.Fatalf("Roadmap back on %q", v.roadPath())
	}
}
