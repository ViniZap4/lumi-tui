package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func pinDatesNow(t *testing.T, at time.Time) {
	old := datesNow
	datesNow = func() time.Time { return at }
	t.Cleanup(func() { datesNow = old })
}

func runDates(t *testing.T, fn func([]string, io.Writer, io.Writer) int, argv ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := fn(argv, &out, &errb)
	return code, out.String(), errb.String()
}

func TestParseDateWord(t *testing.T) {
	today := time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	for in, want := range map[string]string{
		"hoje": "2026-12-02", "amanhã": "2026-12-03", "Amanha": "2026-12-03", "ontem": "2026-12-01",
		"+3d": "2026-12-05", "-2d": "2026-11-30", "25/12": "2026-12-25", "1/2/2027": "2027-02-01", "2026-12-31": "2026-12-31",
	} {
		if got, ok := parseDateWord(in, today); !ok || got != want {
			t.Errorf("%q → %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "30/02", "2026-13-01", "semana", "+d"} {
		if _, ok := parseDateWord(bad, today); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestAgendaLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local))
	writeFiles(t, local, map[string]string{
		"semana.md":   "- [ ] Pagar 📅 2026-12-02\n- [ ] Atrasada 📅 2026-11-20 #casa\n- [ ] Ligar (@2026-12-03 09:30)\n- [x] Feita 📅 2026-12-02\n- [ ] Sem data\n",
		"viagem.md":   "---\ntitle: Viagem\nstart: 2026-12-05\nend: 2026-12-07\n---\n# V\n",
		"mapa.canvas": `{"nodes":[{"id":"n1","type":"text","text":"Kickoff 📅 2026-12-04","x":0,"y":0,"width":250,"height":60}],"edges":[]}`,
	})
	code, out, errOut := runDates(t, runAgendaCmd, "--book", "Notas", "--json")
	if code != 0 {
		t.Fatalf("agenda %d %s %s", code, out, errOut)
	}
	var data struct {
		From, To string
		Items    []agendaItem
	}
	if err := json.Unmarshal(mustEnvelope(t, out).Data, &data); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range data.Items {
		got = append(got, it.Date+" "+it.Title)
	}
	want := "2026-11-20 Atrasada|2026-12-02 Pagar|2026-12-03 Ligar|2026-12-04 Kickoff|2026-12-05 Viagem"
	if strings.Join(got, "|") != want || data.From != "2026-12-02" || data.To != "2026-12-08" || data.Items[0].Book != "Notas" {
		t.Fatalf("items %v (from %s to %s)", got, data.From, data.To)
	}
	code, out, _ = runDates(t, runAgendaCmd, "--book", "Notas", "--days", "3", "--undated")
	for _, s := range []string{"Atrasadas\n  [ ] 11-20 Atrasada  #casa  — Notas › semana", "Hoje\n  [ ] Pagar", "Amanhã\n  [ ] 09:30 Ligar  🔔 2026-12-03 09:30", "Sem data\n  [ ] pão  — Notas › inbox", "[ ] Sem data  — Notas › semana"} {
		if code != 0 || !strings.Contains(out, s) {
			t.Fatalf("human output misses %q:\n%s", s, out)
		}
	}
	if strings.Contains(out, "Viagem") {
		t.Fatalf("--days 3 shows the trip:\n%s", out)
	}
	if code, _, _ := runDates(t, runAgendaCmd, "--days", "0"); code != 2 {
		t.Fatalf("bad --days exit %d", code)
	}
}

func TestDailyLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local))
	writeFiles(t, local, map[string]string{
		".lumi/book.yaml": "timezone: America/Sao_Paulo\ndaily:\n  folder: Dias\n  format: YYYY/MM-DD\n  template: Modelos/Dia.md\n",
		"Modelos/Dia.md":  "---\ndate: {{date:YYYY-MM-DD}}\n---\n# {{date:DD/MM}}\n",
	})
	code, out, errOut := runDates(t, runDailyCmd, "amanhã", "--book", "Notas")
	if code != 0 || !strings.Contains(out, "nota do dia criada: Notas/Dias/2026/12-03.md") {
		t.Fatalf("daily %d %s %s", code, out, errOut)
	}
	if got := readFile(t, local, "Dias/2026/12-03.md"); got != "---\ndate: 2026-12-03\n---\n# 03/12\n" {
		t.Fatalf("daily note %q", got)
	}
	code, out, _ = runDates(t, runDailyCmd, "amanhã", "--book", "Notas", "--json")
	var d struct {
		Created bool   `json:"created"`
		Path    string `json:"path"`
	}
	json.Unmarshal(mustEnvelope(t, out).Data, &d)
	if code != 0 || d.Created || d.Path != "Dias/2026/12-03.md" {
		t.Fatalf("second open %d %s", code, out)
	}
	if code, _, _ := runDates(t, runDailyCmd, "dia 32", "--book", "Notas"); code != 2 {
		t.Fatalf("bad date exit %d", code)
	}
}

func TestDateSetLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local))
	code, out, errOut := runDates(t, runDateCmd, "set", "Notas/inbox", "due", "amanhã", "--match", "PÃO")
	if code != 0 || readFile(t, local, "inbox.md") != "---\nid: inbox\n---\n# Inbox\n\n- [ ] pão 📅 2026-12-03\n" {
		t.Fatalf("set due %d %s %s\n%s", code, out, errOut, readFile(t, local, "inbox.md"))
	}
	if code, _, e := runDates(t, runDateCmd, "set", "Notas/inbox", "lembrete", "amanhã", "08:00", "--line", "6"); code != 0 {
		t.Fatalf("remind %d %s", code, e)
	}
	if code, _, e := runDates(t, runDateCmd, "set", "Notas/inbox", "start", "2026-12-01", "--note"); code != 0 {
		t.Fatalf("note start %d %s", code, e)
	}
	if got := readFile(t, local, "inbox.md"); got != "---\nid: inbox\nstart: 2026-12-01\n---\n# Inbox\n\n- [ ] pão 📅 2026-12-03 (@2026-12-03 08:00)\n" {
		t.Fatalf("got %q", got)
	}
	// boards: cards by text
	if code, _, e := runDates(t, runDateCmd, "set", "Notas/quadro", "due", "25/12", "--match", "revisar"); code != 0 {
		t.Fatalf("card %d %s", code, e)
	}
	if !strings.Contains(readFile(t, local, "quadro.md"), "- [ ] revisar @{2026-12-25}") {
		t.Fatalf("board %q", readFile(t, local, "quadro.md"))
	}
	if code, _, e := runDates(t, runDateCmd, "set", "Notas/inbox", "due", "amanhã", "--match", "nada"); code != 5 {
		t.Fatalf("no match exit %d %s", code, e)
	}
	if code, _, _ := runDates(t, runDateCmd, "set", "Notas/inbox", "cor", "azul", "--note"); code != 2 {
		t.Fatalf("bad field exit %d", code)
	}
}

func TestRemindersDue(t *testing.T) {
	loc := time.UTC
	items := []agendaItem{}
	for _, r := range []string{"2026-12-02 09:00", "2026-12-02 10:00", "2026-12-02", "2026-12-03 09:00"} {
		it := agendaItem{Book: "Notas"}
		it.Title, it.Remind = r, r
		items = append(items, it)
	}
	done := agendaItem{}
	done.Title, done.Remind, done.Done = "feita", "2026-12-02 09:30", true
	items = append(items, done)
	got := dueReminders(items, time.Date(2026, 12, 2, 8, 59, 0, 0, loc), time.Date(2026, 12, 2, 9, 30, 0, 0, loc))
	if len(got) != 2 || got[0].Title != "2026-12-02 09:00" || got[1].Title != "2026-12-02" {
		t.Fatalf("due %+v", got)
	}
}

// fakeDates is a bound book's server: /ops (agenda.read) and the
// calendar token routes.
type fakeDates struct {
	mu       sync.Mutex
	requests []map[string]any
	paths    []string
	auth     []string
}

func (f *fakeDates) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, r.Method+" "+r.URL.Path)
	f.auth = append(f.auth, r.Header.Get("Authorization")+r.Header.Get("X-Lumi-Token"))
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.requests = append(f.requests, body)
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == "POST" && r.URL.Path == "/api/vaults/"+opVault+"/ops":
		json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"ok": true, "op": "agenda.read", "result": map[string]any{
			"from": "2026-12-02", "to": "2026-12-08", "today": "2026-12-02",
			"items": []any{
				map[string]any{"kind": "card", "note": "quadro.md", "note_id": "n1", "title": "Revisar PR", "date": "2026-12-03", "due": "2026-12-03", "time": "14:00", "lane": "A fazer", "done": false, "order": 0},
				// a promoted task: the server folded its note into it (linked_note)
				map[string]any{"kind": "task", "note": "semana.md", "note_id": "n2", "title": "[Ligar](Inbox/Ligar.md)", "date": "2026-12-04", "due": "2026-12-04", "done": false, "order": 0, "linked_note": "Inbox/Ligar.md", "linked_note_id": "n3"},
			},
		}}}})
	case r.Method == "POST" && r.URL.Path == "/api/calendars":
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"token": "lpc_" + strings.Repeat("x", 43), "path": "/api/calendars/lpc_" + strings.Repeat("x", 43) + ".ics",
			"calendar": map[string]any{"id": "c1", "name": "Agenda", "prefix": "lpc_xxxxxx", "books": body["books"], "created_at": "2026-12-02T10:00:00Z"}})
	case r.Method == "GET" && r.URL.Path == "/api/calendars":
		json.NewEncoder(w).Encode(map[string]any{"calendars": []any{map[string]any{"id": "c1", "name": "Agenda", "prefix": "lpc_xxxxxx", "books": []any{opVault}, "created_at": "2026-12-02T10:00:00Z"}}})
	case r.Method == "DELETE" && r.URL.Path == "/api/calendars/c1":
		w.WriteHeader(204)
	default:
		w.WriteHeader(404)
		w.Write([]byte(`{"error":"not_found"}`))
	}
}

func TestAgendaAndCalendarRemote(t *testing.T) {
	fx := &fakeDates{}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	pinDatesNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local))

	code, out, errOut := runDates(t, runAgendaCmd, "--book", "Work")
	if code != 0 || !strings.Contains(out, "Amanhã\n  [ ] 14:00 Revisar PR  — Work › quadro › A fazer") {
		t.Fatalf("remote agenda %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "[ ] 12-04 [Ligar](Inbox/Ligar.md)  — Work › semana  ↗ Inbox/Ligar\n") {
		t.Fatalf("linked note not shown:\n%s", out)
	}
	code, out, _ = runDates(t, runAgendaCmd, "--book", "Work", "--json")
	if code != 0 || !strings.Contains(out, `"linked_note":"Inbox/Ligar.md"`) || !strings.Contains(out, `"linked_note_id":"n3"`) {
		t.Fatalf("json lacks linked_note: %s", out)
	}
	ops0 := fx.requests[0]["ops"].([]any)[0].(map[string]any)
	if ops0["op"] != "agenda.read" || ops0["note"] != nil || ops0["args"].(map[string]any)["to"] != "2026-12-08" {
		t.Fatalf("request %v", fx.requests[0])
	}

	code, out, errOut = runDates(t, runCalendarCmd, "token", "create", "--book", "Work", "--name", "Agenda", "--json")
	if code != 0 {
		t.Fatalf("create %d %s %s", code, out, errOut)
	}
	var c struct {
		URL    string `json:"url"`
		Webcal string `json:"webcal"`
	}
	json.Unmarshal(mustEnvelope(t, out).Data, &c)
	if c.URL != srv.URL+"/api/calendars/lpc_"+strings.Repeat("x", 43)+".ics" || !strings.HasPrefix(c.Webcal, "webcal://") {
		t.Fatalf("create %s", out)
	}
	last := fx.requests[len(fx.requests)-1]
	if bs, _ := last["books"].([]any); len(bs) != 1 || bs[0] != opVault || last["name"] != "Agenda" || fx.auth[len(fx.auth)-1] == "" {
		t.Fatalf("create request %v", last)
	}
	if code, out, _ = runDates(t, runCalendarCmd, "token", "list", "--book", "Work"); code != 0 || !strings.Contains(out, "c1  Agenda  lpc_xxxxxx…  ativo  [Work]") {
		t.Fatalf("list %d %s", code, out)
	}
	if code, out, _ = runDates(t, runCalendarCmd, "token", "revoke", "c1", "--book", "Work"); code != 0 || fx.paths[len(fx.paths)-1] != "DELETE /api/calendars/c1" {
		t.Fatalf("revoke %d %s", code, out)
	}
	if code, _, _ = runDates(t, runCalendarCmd, "token", "create", "--book", "Notas"); code != 2 {
		t.Fatalf("local book calendar exit %d", code)
	}
}
