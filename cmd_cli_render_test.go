package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/ops"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/internal/opsreg"
)

// The text agenda files items by the planner's overdue flag: a span still
// running (a sprint from 11-30 to 12-11) is "Em andamento", not
// "Atrasadas"; a done past item (--done) is "Anteriores".
func TestWriteAgendaSpansAndOverdue(t *testing.T) {
	today := "2026-12-03"
	items := []agendaItem{
		{Book: "B", AgendaItem: ops.AgendaItem{Kind: "task", Note: "a.md", Title: "Atrasada", Date: "2026-12-01", Due: "2026-12-01", Overdue: true}},
		{Book: "B", AgendaItem: ops.AgendaItem{Kind: "note", Note: "s.md", Title: "Sprint 2", Date: "2026-11-30", Start: "2026-11-30", End: "2026-12-11"}},
		{Book: "B", AgendaItem: ops.AgendaItem{Kind: "task", Note: "a.md", Title: "Feita", Date: "2026-12-02", Due: "2026-12-02", Done: true}},
		{Book: "B", AgendaItem: ops.AgendaItem{Kind: "task", Note: "a.md", Title: "Hoje mesmo", Date: today, Due: today}},
	}
	var b bytes.Buffer
	writeAgenda(&b, items, today)
	out := b.String()
	for _, want := range []string{
		"Anteriores\n  [x] 12-02 Feita",
		"Atrasadas\n  [ ] 12-01 Atrasada",
		"Hoje\n  [ ] Hoje mesmo",
		"Em andamento\n   ·  11-30→12-11 Sprint 2",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Index(out, "Atrasadas") > strings.Index(out, "Hoje") || strings.Index(out, "Hoje") > strings.Index(out, "Em andamento") {
		t.Fatalf("section order:\n%s", out)
	}
}

// board.read and note.outline show the real status marker, not [ ].
func TestPrintBoardStatusMarkers(t *testing.T) {
	res := map[string]any{"lanes": []any{map[string]any{"title": "A fazer", "cards": []any{
		map[string]any{"addr": map[string]any{"i": 0}, "text": "Urgente", "status": map[string]any{"symbol": "!", "type": "TODO"}},
		map[string]any{"addr": map[string]any{"i": 1}, "text": "Ideia", "status": map[string]any{"symbol": "I", "type": "NON_TASK"}},
		map[string]any{"addr": map[string]any{"i": 2}, "text": "Feita", "checked": true},
		map[string]any{"addr": map[string]any{"i": 3}, "text": "Importante feita", "checked": true, "status": map[string]any{"symbol": "x", "type": "DONE", "modifier": "!"}},
		map[string]any{"addr": map[string]any{"i": 4}, "text": "Normal"},
	}}}}
	var b bytes.Buffer
	if !printBoard(&b, res) {
		t.Fatal("printBoard refused")
	}
	for _, want := range []string{"[!] Urgente", "[I] Ideia", "[x] Feita", "[x!] Importante feita", "[ ] Normal"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q:\n%s", want, b.String())
		}
	}
	b.Reset()
	printOutline(&b, map[string]any{"tasks": []any{map[string]any{"addr": map[string]any{"h": "x"}, "text": "Revisar", "line": 3, "status": map[string]any{"symbol": "/", "type": "IN_PROGRESS"}}}})
	if !strings.Contains(b.String(), "[/] Revisar") {
		t.Fatalf("outline: %s", b.String())
	}
}

// A bound book's local files never lend their synthesised ids: a canvas
// (id = file name) and a plain note go by path; only a frontmatter id: is
// sent.
func TestBoundNoteIDOnlyExplicitIDs(t *testing.T) {
	seedOpEnv(t, "")
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Projetos"), 0o755)
	os.WriteFile(filepath.Join(dir, "Projetos", "Mapa.canvas"), []byte(`{"nodes":[],"edges":[]}`), 0o644)
	os.WriteFile(filepath.Join(dir, "plain.md"), []byte("# Plain\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "com-id.md"), []byte("---\nid: srv-42\n---\n# X\n"), 0o644)
	b := books.Book{ID: "44444444-4444-4444-8444-444444444444", Name: "B", Kind: books.KindBound, Path: dir, ServerURL: "http://x", VaultID: opVault, Account: "ana"}
	for rel, want := range map[string]string{"Projetos/Mapa.canvas": "", "plain.md": "", "com-id.md": "srv-42"} {
		if got := boundNoteID(b, rel); got != want {
			t.Errorf("%s: id %q, want %q", rel, got, want)
		}
	}
}

// A stale cached id (the server answers not_found) is retried by path.
func TestExecRemoteRetriesStaleIDByPath(t *testing.T) {
	fx := newFakeExec()
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	st, err := books.Open()
	if err != nil {
		t.Fatal(err)
	}
	o, _ := opsreg.Load().Op("note.outline")
	tgt := &opTarget{book: st.Registry.Find("Work"), rel: "inbox.md", noteID: "old-id"}
	resp, cerr := execRemote(&opInvocation{op: o, args: map[string]any{}}, tgt)
	if cerr != nil || resp == nil || len(resp.Results) != 1 || !resp.Results[0].OK {
		t.Fatalf("retry by path: %v %+v", cerr, resp)
	}
	if len(fx.requests) != 2 {
		t.Fatalf("want the id then the path, got %d requests", len(fx.requests))
	}
	second := fx.requests[1]["ops"].([]any)[0].(map[string]any)["note"]
	if second != "inbox.md" {
		t.Fatalf("second request named %v", second)
	}
}

// lumi task statuses / task status read a bound book's own registry.
func TestTaskStatusesBoundBook(t *testing.T) {
	fx := newFakeExec()
	reg := append(ops.NewStatusSet(nil).List(), ops.TaskStatus{Symbol: "r", Name: "Em revisão", Type: ops.StatusInProgress, Next: "x"})
	fx.settings = map[string]any{"task_statuses": reg}
	fx.notes["inbox.md"] = "# Inbox\n\n- [ ] pão\n"
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, errOut := runDates(t, runTaskStatusesCmd, "--book", "Work")
	if code != 0 || !strings.Contains(out, "[r] Em revisão") {
		t.Fatalf("statuses: %d %s %s", code, out, errOut)
	}
	fx.override = func(req map[string]any) (int, http.Header, any) {
		op := req["ops"].([]any)[0].(map[string]any)
		if op["op"] == "task.setStatus" {
			return 200, nil, map[string]any{"changeset_id": "cs_1", "results": []any{map[string]any{"ok": true, "op": "task.setStatus",
				"result": map[string]any{"checked": false, "status": map[string]any{"symbol": "r", "type": "IN_PROGRESS"}}}}}
		}
		return 0, nil, nil
	}
	code, out, errOut = runDates(t, runTaskStatusCmd, "Work/inbox", "Em revisão", "--match", "pão")
	if code != 0 || !strings.Contains(out, "[r] Em revisão em Work/inbox.md") {
		t.Fatalf("status: %d %s %s", code, out, errOut)
	}
}

// lumi task toggle --match finds the task like task status does.
func TestTaskToggleMatch(t *testing.T) {
	local := seedOpEnv(t, "")
	if !isTaskToggle([]string{"task", "toggle", "Notas/inbox", "--match", "pão"}) || isTaskToggle([]string{"task", "toggle", "Notas/inbox", "--task", "{}"}) {
		t.Fatal("isTaskToggle")
	}
	code, out, errOut := runDates(t, runTaskToggleCmd, "Notas/inbox", "--match", "pão")
	if code != 0 || !strings.Contains(out, "[x] em Notas/inbox.md") {
		t.Fatalf("toggle: %d %s %s", code, out, errOut)
	}
	b, _ := os.ReadFile(filepath.Join(local, "inbox.md"))
	if !strings.Contains(string(b), "- [x] pão") {
		t.Fatalf("file: %q", b)
	}
	if code, _, _ := runDates(t, runTaskToggleCmd, "Notas/inbox"); code == 0 {
		t.Fatal("toggle without --match/--line succeeded")
	}
}

// lumi daily on a bound book does not print a local path that does not
// exist.
func TestDailyBoundBookNoFakePath(t *testing.T) {
	fx := newFakeExec()
	fx.override = func(req map[string]any) (int, http.Header, any) {
		return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": "daily.open",
			"result": map[string]any{"path": "Diário/2026-12-01.md", "date": "2026-12-01", "created": false}}}}
	}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	st, _ := books.Open()
	folder := t.TempDir() // a folder without the note
	for i := range st.Registry.Books {
		if st.Registry.Books[i].Name == "Work" {
			st.Registry.Books[i].Path = folder
		}
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runDates(t, runDailyCmd, "--book", "Work", "2026-12-01")
	if code != 0 || !strings.Contains(out, "nota do dia: Work/Diário/2026-12-01.md") || !strings.Contains(out, "no servidor") || strings.Contains(out, folder) {
		t.Fatalf("daily: %d %q %s", code, out, errOut)
	}
}
