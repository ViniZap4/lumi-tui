package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Projects v2 on a local book: issue create lands the card where it was
// asked (--board/--index), issue move moves it and sets the status (one
// local changeset), and card promote --all converts the legacy cards of a
// project board into issues with sequential keys in one changeset.
func TestIssueMoveAndPromoteAllLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local))
	if code, out, errOut := runDates(t, runProjectCmd, "create", "--book", "Notas", "--path", "proj/app", "--key", "APP", "--name", "App", "--cadence", "1w"); code != 0 {
		t.Fatalf("project: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runDates(t, runSugarCmd, "sprint", "create", "--book", "Notas", "--project", "proj/app", "--start", "2026-11-30", "--name", "S1"); code != 0 {
		t.Fatalf("sprint: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runDates(t, runIssueCmd, "create", "Notas/proj/app", "Login", "--board", "S1"); code != 0 {
		t.Fatalf("issue create: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runDates(t, runIssueCmd, "create", "Notas/proj/app", "Logout", "--board", "S1", "--index", "0"); code != 0 {
		t.Fatalf("issue create --index: %d %s %s", code, out, errOut)
	}
	sprint := pmRead(t, local, "proj/app/sprints/S1.md")
	if i, j := strings.Index(sprint, "APP-2 Logout"), strings.Index(sprint, "APP-1 Login"); i < 0 || j < 0 || i > j {
		t.Fatalf("--index 0 did not land first:\n%s", sprint)
	}
	lanes := []string{}
	for _, l := range strings.Split(sprint, "\n") {
		if strings.HasPrefix(l, "## ") {
			lanes = append(lanes, l[3:])
		}
	}
	code, out, errOut := runDates(t, runIssueCmd, "move", "Notas/proj/app/notas/APP-2 Logout", lanes[1])
	if code != 0 || !strings.Contains(out, "status = "+lanes[1]) || !strings.Contains(out, "lumi undo lcs_") {
		t.Fatalf("issue move: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(pmRead(t, local, "proj/app/notas/APP-2 Logout.md"), "status: "+lanes[1]) {
		t.Fatalf("status not set:\n%s", pmRead(t, local, "proj/app/notas/APP-2 Logout.md"))
	}
	// across boards, to the backlog
	if code, out, errOut := runDates(t, runIssueCmd, "move", "Notas/proj/app/notas/APP-1 Login", "Pronto", "--board", "backlog"); code != 0 {
		t.Fatalf("issue move --board: %d %s %s", code, out, errOut)
	}
	backlog := pmRead(t, local, "proj/app/backlog.md")
	if !strings.Contains(backlog, "## Pronto\n\n- [ ] [APP-1 Login](<notas/APP-1 Login.md>) ^") || strings.Contains(pmRead(t, local, "proj/app/sprints/S1.md"), "APP-1") {
		t.Fatalf("cross-board move:\n%s", backlog)
	}

	// two legacy cards on the backlog: --dry-run counts, then one changeset
	if code, out, errOut := runDates(t, runSugarCmd, "card", "add", "--book", "Notas", "--note", "proj/app/backlog", "--lane", "Ideias", "--text", "Busca"); code != 0 {
		t.Fatalf("card add: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runDates(t, runSugarCmd, "card", "add", "--book", "Notas", "--note", "proj/app/backlog", "--lane", "Ideias", "--text", "Cache [Docs](https://example.com)"); code != 0 {
		t.Fatalf("card add: %d %s %s", code, out, errOut)
	}
	if code, out, _ := runDates(t, runCardPromoteAll, "--all", "Notas/proj/app/backlog", "--dry-run"); code != 0 || !strings.Contains(out, "2 cartões viram issues") {
		t.Fatalf("dry run: %d %s", code, out)
	}
	code, out, errOut = runDates(t, runCardPromoteAll, "--all", "Notas/proj/app/backlog")
	if code != 0 || !strings.Contains(out, "2 cartões convertidos") || strings.Count(out, "lumi undo") != 1 {
		t.Fatalf("promote --all: %d %s %s", code, out, errOut)
	}
	for _, p := range []string{"proj/app/notas/APP-3 Busca.md", "proj/app/notas/APP-4 Cache Docs (https example.com).md"} {
		if !strings.Contains(pmRead(t, local, p), "lumi: issue") {
			t.Fatalf("%s is not an issue", p)
		}
	}
	if code, out, _ := runDates(t, runCardPromoteAll, "--all", "Notas/proj/app/backlog"); code != 0 || !strings.Contains(out, "nenhum cartão") {
		t.Fatalf("second promote --all: %d %s", code, out)
	}
	if !isCardPromoteAll([]string{"card", "promote", "--all", "x"}) || isCardPromoteAll([]string{"card", "promote", "--card", "x"}) {
		t.Fatal("isCardPromoteAll")
	}
}

// Bound books: issue move sends one issue.move; card promote --all reads
// the board and sends every card.promote in ONE request (one changeset).
func TestIssueMoveAndPromoteAllRemote(t *testing.T) {
	fx := newFakeExec()
	var reqs [][]any
	fx.override = func(req map[string]any) (int, http.Header, any) {
		calls := req["ops"].([]any)
		reqs = append(reqs, calls)
		first := calls[0].(map[string]any)
		switch first["op"] {
		case "board.read":
			return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": "board.read", "result": map[string]any{"lanes": []any{
				map[string]any{"title": "Ideias", "cards": []any{
					map[string]any{"addr": map[string]any{"lane": "Ideias", "h": "aaaaaaaa", "i": 0}, "text": "Busca"},
					map[string]any{"addr": map[string]any{"id": "d5"}, "text": "[APP-5 Docs](<notas/APP-5 Docs.md>) ^d5"},
					map[string]any{"addr": map[string]any{"lane": "Ideias", "h": "bbbbbbbb", "i": 2}, "text": "Cache"},
				}}}}}}}
		default:
			var results []any
			for _, c := range calls {
				results = append(results, map[string]any{"ok": true, "op": c.(map[string]any)["op"], "result": map[string]any{"note": "proj/app/notas/X.md", "board": "proj/app/backlog.md", "issue": "proj/app/notas/APP-1 Login.md", "status": "Pronto"}})
			}
			return 200, nil, map[string]any{"changeset_id": "cs_1", "results": results}
		}
	}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	if code, out, errOut := runDates(t, runIssueCmd, "move", "Work/proj/app/notas/APP-1 Login", "Pronto", "--board", "backlog", "--index", "0"); code != 0 || !strings.Contains(out, "status = Pronto") {
		t.Fatalf("issue move: %d %s %s", code, out, errOut)
	}
	a := reqs[0][0].(map[string]any)["args"].(map[string]any)
	if a["issue"] != "proj/app/notas/APP-1 Login.md" || a["to_lane"] != "Pronto" || a["board"] != "backlog.md" || a["to_index"] != float64(0) {
		t.Fatalf("issue.move args: %v", a)
	}
	if code, out, errOut := runDates(t, runCardPromoteAll, "--all", "Work/proj/app/backlog"); code != 0 || !strings.Contains(out, "2 cartões convertidos") {
		t.Fatalf("promote --all: %d %s %s", code, out, errOut)
	}
	last := reqs[len(reqs)-1]
	if len(last) != 2 {
		t.Fatalf("one request with two card.promote ops, got %v", last)
	}
	for _, c := range last {
		m := c.(map[string]any)
		if m["op"] != "card.promote" || m["args"].(map[string]any)["board"] != "proj/app/backlog.md" {
			t.Fatalf("call %v", m)
		}
	}
}
