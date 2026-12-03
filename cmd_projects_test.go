package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

func pmRead(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The project verbs on a local book plan in-process with go/ops
// (docs/SPEC-PROJECTS.md §6): files land where the spec says, issue cards
// follow `issue set sprint`, and the reads summarise the project.
func TestProjectCommandsLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local))
	steps := []struct {
		fn   func([]string, io.Writer, io.Writer) int
		argv []string
	}{
		{runProjectCmd, []string{"create", "--book", "Notas", "--path", "proj/app", "--key", "APP", "--name", "App", "--cadence", "1w"}},
		{runMilestoneCmd, []string{"create", "Notas/proj/app", "Beta", "--due", "20/12"}},
		{runEpicCmd, []string{"create", "Notas/proj/app", "Auth", "--milestone", "Beta", "--start", "hoje", "--target", "+15d"}},
	}
	for _, s := range steps[:3] {
		if code, out, errOut := runDates(t, s.fn, s.argv...); code != 0 {
			t.Fatalf("%v: %d %s %s", s.argv, code, out, errOut)
		}
	}
	if code, out, errOut := runDates(t, runSugarCmd, "sprint", "create", "--book", "Notas", "--project", "proj/app", "--start", "2026-11-30", "--name", "S1"); code != 0 {
		t.Fatalf("sprint: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runDates(t, runIssueCmd, "create", "Notas/proj/app", "Login", "--est", "3", "--epic", "Auth", "--label", "web,auth", "--assignee", "@ana"); code != 0 || !strings.Contains(out, "APP-1") {
		t.Fatalf("issue create: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(pmRead(t, local, "proj/app/backlog.md"), "[APP-1 Login](<notas/APP-1 Login.md>) ^") {
		t.Fatalf("backlog: %s", pmRead(t, local, "proj/app/backlog.md"))
	}
	issue := pmRead(t, local, "proj/app/notas/APP-1 Login.md")
	for _, want := range []string{"lumi: issue", "est: 3", `epic: "[Auth](../epicos/Auth.md)"`, "assignee: ana", "  - auth"} {
		if !strings.Contains(issue, want) {
			t.Fatalf("issue file lacks %q:\n%s", want, issue)
		}
	}
	if code, out, errOut := runDates(t, runIssueCmd, "set", "Notas/proj/app/notas/APP-1 Login", "sprint", "S1"); code != 0 {
		t.Fatalf("issue set sprint: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runDates(t, runIssueCmd, "set", "Notas/proj/app/notas/APP-1 Login", "status", "feito"); code != 0 {
		t.Fatalf("issue set status: %d %s %s", code, out, errOut)
	}
	sprint := pmRead(t, local, "proj/app/sprints/S1.md")
	if !strings.Contains(sprint, "**Complete**\n- [x] [APP-1 Login](<../notas/APP-1 Login.md>)") {
		t.Fatalf("sprint after the moves:\n%s", sprint)
	}
	if code, out, errOut := runDates(t, runIssueCmd, "set", "Notas/proj/app/notas/APP-1 Login", "cor", "4"); code != 2 {
		t.Fatalf("unknown field: %d %s %s", code, out, errOut)
	}

	code, out, errOut := runDates(t, runProjectCmd, "status", "Notas/proj/app", "--json")
	if code != 0 {
		t.Fatalf("status: %d %s %s", code, out, errOut)
	}
	var env struct {
		OK   bool
		Data pmStatus
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || env.Data.Issues.Closed != 1 || len(env.Data.Milestones) != 1 || env.Data.Milestones[0].Percent != 100 {
		t.Fatalf("status json: %v %s", err, out)
	}
	if code, out, _ := runDates(t, runProjectCmd, "status", "Notas/proj/app"); code != 0 || !strings.Contains(out, "◆ Beta") || !strings.Contains(out, "Sprint atual: S1") {
		t.Fatalf("status text: %s", out)
	}
	if code, out, _ := runDates(t, runRoadmapCmd, "Notas/proj/app"); code != 0 || !strings.Contains(out, "⟳ S1") || !strings.Contains(out, "▬ Auth") {
		t.Fatalf("roadmap: %s", out)
	}
	if code, out, _ := runDates(t, runIssueCmd, "list", "Notas/proj/app", "--closed"); code != 0 || !strings.Contains(out, "APP-1") {
		t.Fatalf("issue list: %s", out)
	}
	if code, out, _ := runDates(t, runIssueCmd, "list", "Notas/proj/app", "--open"); code != 0 || strings.Contains(out, "APP-1") {
		t.Fatalf("issue list --open: %s", out)
	}
	if code, out, _ := runDates(t, runProjectList, "--book", "Notas"); code != 0 || !strings.Contains(out, "APP") {
		t.Fatalf("project list: %s", out)
	}
}

// lumi task status on a markdown note and on a board (task.setStatus /
// card.setStatus), names and cycle included, with the book's registry.
func TestTaskStatusCommand(t *testing.T) {
	local := seedOpEnv(t, "")
	writeFiles(t, local, map[string]string{"lista.md": "- [ ] escrever\n- [x!] publicar\n"})
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"Notas/lista", "em andamento", "--match", "escrever"}, "- [/] escrever\n"},
		{[]string{"Notas/lista", "próximo", "--match", "escrever"}, "- [x] escrever\n"},
		{[]string{"Notas/lista", "--modifier", "nenhum", "--match", "publicar"}, "- [x] publicar\n"},
		{[]string{"Notas/lista", "cancelado", "--line", "2", "--modifier", "!"}, "- [-!] publicar\n"},
	}
	for _, c := range cases {
		if code, out, errOut := runDates(t, runTaskStatusCmd, c.argv...); code != 0 {
			t.Fatalf("%v: %d %s %s", c.argv, code, out, errOut)
		}
		if got := pmRead(t, local, "lista.md"); !strings.Contains(got, c.want) {
			t.Fatalf("%v: %q, want %q", c.argv, got, c.want)
		}
	}
	if code, _, _ := runDates(t, runTaskStatusCmd, "Notas/lista", "inexistente", "--match", "escrever"); code != 2 {
		t.Fatalf("unknown status: %d", code)
	}
	// a card on a board
	if code, out, errOut := runDates(t, runTaskStatusCmd, "Notas/quadro", "/", "--match", "revisar"); code != 0 || !strings.Contains(pmRead(t, local, "quadro.md"), "- [/] revisar") {
		t.Fatalf("board: %d %s %s", code, out, errOut)
	}
	// the book's registry (.lumi/book.yaml) names the statuses
	writeFiles(t, local, map[string]string{".lumi/book.yaml": "task_statuses:\n  - {symbol: ' ', name: Aberta, type: TODO, next: r}\n  - {symbol: r, name: Revisão, type: IN_PROGRESS, next: x}\n  - {symbol: x, name: Feita, type: DONE, next: ' '}\n",
		"outra.md": "- [ ] item\n"})
	if code, out, errOut := runDates(t, runTaskStatusCmd, "Notas/outra", "próximo", "--match", "item"); code != 0 || pmRead(t, local, "outra.md") != "- [r] item\n" {
		t.Fatalf("custom registry: %d %s %s %q", code, out, errOut, pmRead(t, local, "outra.md"))
	}
	if code, out, _ := runDates(t, runTaskStatusesCmd, "--book", "Notas"); code != 0 || !strings.Contains(out, "[r] Revisão") {
		t.Fatalf("statuses: %s", out)
	}
}

func TestStatusSymbolWords(t *testing.T) {
	set := ops.NewStatusSet(nil)
	for in, want := range map[string]string{"/": "/", "x": "x", "Em andamento": "/", "feito": "x", "cancelado": "-", "espaço": " ", "Dúvida": "?"} {
		if got, cycle, ok := statusSymbol(in, set); !ok || cycle || got != want {
			t.Errorf("%q → %q %v %v, want %q", in, got, cycle, ok, want)
		}
	}
	if _, cycle, ok := statusSymbol("próximo", set); !ok || !cycle {
		t.Error("próximo is the cycle")
	}
	if _, _, ok := statusSymbol("talvez depois", set); ok {
		t.Error("an unknown word was accepted")
	}
}

// Bound books send the project folder and the issue path as book paths
// to POST /ops (the executor reads the whole project folder).
func TestProjectCommandsRemote(t *testing.T) {
	fx := newFakeExec()
	var got []map[string]any
	fx.override = func(req map[string]any) (int, http.Header, any) {
		op := req["ops"].([]any)[0].(map[string]any)
		got = append(got, op)
		switch op["op"] {
		case "project.status":
			return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": "project.status", "result": map[string]any{
				"project": "proj/app/project.md", "title": "App", "key": "APP", "issues": map[string]any{"total": 1, "open": 1, "closed": 0}}}}}
		default:
			return 200, nil, map[string]any{"changeset_id": "cs_1", "results": []any{map[string]any{"ok": true, "op": op["op"], "result": map[string]any{"issue": "x"}}}}
		}
	}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	if code, out, errOut := runDates(t, runProjectCmd, "status", "Work/proj/app"); code != 0 || !strings.Contains(out, "App (APP)") {
		t.Fatalf("status: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runDates(t, runIssueCmd, "set", "Work/proj/app/notas/APP-1 Login", "prazo", "2026-12-24"); code != 0 {
		t.Fatalf("issue set: %d %s %s", code, out, errOut)
	}
	a0 := got[0]["args"].(map[string]any)
	a1 := got[1]["args"].(map[string]any)
	if a0["project"] != "proj/app" || a1["issue"] != "proj/app/notas/APP-1 Login.md" || a1["field"] != "due" || a1["value"] != "2026-12-24" {
		t.Fatalf("requests: %v", got)
	}
}
