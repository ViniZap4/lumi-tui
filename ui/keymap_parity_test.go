package ui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Keymap parity with the web and the Mac (SPEC-KEYMAP Início keyboard
// pass, §3.1 leader tree, §4.5 calendar): the TUI rows the vectors used
// to exclude.

// pinItemOps records the agenda writes (ItemOp, AddTask, DailyAt).
func pinItemOps(t testing.TB) *[]string {
	t.Helper()
	var calls []string
	old := Services
	Services.ItemOp = func(it StartItem, op string, args map[string]any) error {
		raw, _ := json.Marshal(args)
		calls = append(calls, op+" "+it.Title+" "+string(raw))
		return nil
	}
	Services.AddTask = func(root, date, text string) error {
		calls = append(calls, "add "+date+" "+text)
		return nil
	}
	Services.DailyAt = func(root, date string) (string, error) {
		calls = append(calls, "daily "+date)
		return "two.md", nil
	}
	t.Cleanup(func() { Services = old })
	return &calls
}

func lastCall(calls *[]string) string {
	if len(*calls) == 0 {
		return ""
	}
	return (*calls)[len(*calls)-1]
}

func TestStartKeyboardPass(t *testing.T) {
	m, _, _, calls := newStartModel(t)
	ops := pinItemOps(t)
	// Esc goes back to the open book; q with nothing to clear quits lumi
	// (Início is the top of the TUI; SPEC-KEYMAP TUI exception)
	if e := keys(t, m, "esc"); e.viewMode == ViewStart {
		t.Fatalf("Esc stays on Início")
	}
	if _, cmd := m.Update(keyMsg("q")); !quits(cmd) {
		t.Fatal("q on Início should quit")
	}
	if q := keys(t, m, "/", "x", "enter", "q"); q.viewMode != ViewStart || q.start.query != "" {
		t.Fatal("q clears the filter first")
	}
	// e / i open like ⏎ (Hoje's first item is another book's: a switch)
	m.start.sec, m.start.cur = secToday, [secCount]int{}
	for _, k := range []string{"e", "i"} {
		if o := keys(t, m, k); o.SwitchTarget() == "" {
			t.Fatalf("%s did not open the Hoje item", k)
		}
	}
	// f labels every row; typing a label opens it (Recentes' "One": in place)
	h := keys(t, m, "f")
	if !h.start.hints || !strings.Contains(stripAnsi(h.View()), "d ▤ One") {
		t.Fatalf("hint labels:\n%s", stripAnsi(h.View()))
	}
	h = keys(t, h, "d")
	if h.viewMode != ViewFullNote || h.ws.focus.buf.note.Title != "One" || h.start.hints {
		t.Fatalf("hint d: %v", h.viewMode)
	}
	if e := keys(t, m, "f", "esc"); e.start.hints || e.viewMode != ViewStart {
		t.Fatal("Esc leaves hint mode")
	}
	// m: the row menu; a reschedules the Hoje item to tomorrow (date.set)
	m.start.sec, m.start.cur = secToday, [secCount]int{}
	mm := keys(t, m, "m")
	if mm.popup == nil || !strings.Contains(stripAnsi(mm.View()), "reagendar para hoje") {
		t.Fatalf("row menu:\n%s", stripAnsi(mm.View()))
	}
	mm = keys(t, mm, "a")
	if mm.popup != nil || !strings.Contains(lastCall(ops), `date.set Revisar plano {"field":"due","target":{"note":true},"value":"2026-12-03"}`) {
		t.Fatalf("menu a → %q", lastCall(ops))
	}
	// g S: the status picker; "/" picks em andamento (task.setStatus)
	m.start.sec, m.start.cur = secToday, [secCount]int{}
	gs := keys(t, m, "g", "S")
	if gs.popup == nil || !gs.popup.status {
		t.Fatal("gS opens the status picker")
	}
	gs = keys(t, gs, "!", "/")
	if !strings.Contains(lastCall(ops), `task.setStatus Revisar plano {"modifier":"!","symbol":"/"`) {
		t.Fatalf("gS / → %q", lastCall(ops))
	}
	// S alone stays unbound
	if s := keys(t, m, "S"); s.popup != nil || s.viewMode != ViewStart {
		t.Fatal("S alone does nothing")
	}
	_ = calls
}

func TestLeaderSequences(t *testing.T) {
	m, _, _, _ := newStartModel(t)
	pinItemOps(t)
	// Space d a: the agenda (no note open: on its own)
	ag := keys(t, m, " ", "d", "a")
	if ag.viewMode != ViewSolo || ag.solo.mode != calAgenda || ag.showPalette {
		t.Fatalf("Space d a: %v", ag.viewMode)
	}
	// Space d c from there turns it into the month grid
	if c := keys(t, ag, " ", "d", "c"); c.solo == nil || c.solo.mode != calMonth {
		t.Fatal("Space d c")
	}
	// the editor's <Space> host maps reach the same commands
	o := editorHostMaps()
	for _, k := range []string{"<Space>gh", "<Space>da", "<Space>dc", "<Space>dh", "<Space>Pp", "<Space>Pob", "<Space>ni"} {
		if o[k] == "" {
			t.Errorf("editor host map %s missing", k)
		}
	}
	for ex, id := range map[string]string{"agenda": "agenda", "calendario": "calendar", "hoje": "daily", "projeto": "proj:home", "relatorios": "proj:reports"} {
		if got := exAliasCommand(ex); got != id {
			t.Errorf(":%s → %q", ex, got)
		}
	}
}

// calModel opens Two and the calendar in its pane (Space d c).
func calModel(t testing.TB) (Model, *[]string, *[]string) {
	t.Helper()
	dir := notesVault(t)
	now := time.Date(2026, 12, 2, 9, 30, 0, 0, time.Local)
	calls := pinStart(t, now, []StartItem{
		{Root: dir, Book: "Notas", Note: "two.md", Kind: "task", Title: "Pagar conta", Date: "2026-12-02", Time: "10:00", Due: "2026-12-02", Addr: map[string]any{"h": "abc", "n": 0}},
		{Root: dir, Book: "Notas", Note: "two.md", Kind: "task", Title: "Ligar", Date: "2026-12-02", Due: "2026-12-02", Addr: map[string]any{"h": "def", "n": 0}},
		{Root: dir, Book: "Notas", Note: "board.md", Kind: "card", Title: "Entrega", Date: "2026-12-04", Lane: "Todo", Due: "2026-12-04", Addr: map[string]any{"lane": "Todo", "h": "x", "i": 0}},
		{Root: "/elsewhere", Book: "Outro", Note: "x.md", Kind: "task", Title: "De outro livro", Date: "2026-12-02"},
	})
	ops := pinItemOps(t)
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 30
	m.cfg.ReduceMotion = true
	m = openNamed(t, m, "Two")
	m = keys(t, m, " ", "d", "c")
	if m.ws.focus.cal == nil || m.legendContext() != CtxCalendar || m.modeName() != i18n.T(i18n.CoreModeCalendar) {
		t.Fatalf("Space d c did not open the calendar in the pane: %v", m.legendContext())
	}
	return m, calls, ops
}

func TestCalendarPaneKeys(t *testing.T) {
	m, calls, ops := calModel(t)
	cv := m.ws.focus.cal
	if cv.mode != calMonth || dayStr(cv.anchor) != "2026-12-02" || cv.allBooks {
		t.Fatalf("start: %+v", cv)
	}
	v := stripAnsi(m.View())
	for _, want := range []string{"Calendário · dezembro de 2026", "livro", "Pagar conta", "Entrega"} {
		if !strings.Contains(v, want) {
			t.Errorf("month view missing %q", want)
		}
	}
	if strings.Contains(v, "De outro livro") {
		t.Error("another book's item shows without b")
	}
	golden(t, "calendar-month-100x30", m.View())
	// b: every book
	m = keys(t, m, "b")
	if !cv.allBooks || !strings.Contains(stripAnsi(m.View()), "De outro livro") {
		t.Fatal("b shows every book")
	}
	m = keys(t, m, "b")
	// motions: h l (counts) j k H L t
	steps := []struct {
		keys []string
		want string
	}{
		{[]string{"l"}, "2026-12-03"}, {[]string{"3", "h"}, "2026-11-30"}, {[]string{"j"}, "2026-12-07"},
		{[]string{"k"}, "2026-11-30"}, {[]string{"L"}, "2026-12-28"}, {[]string{"H"}, "2026-11-28"}, {[]string{"t"}, "2026-12-02"},
	}
	for _, s := range steps {
		m = keys(t, m, s.keys...)
		if got := dayStr(cv.anchor); got != s.want {
			t.Fatalf("%v → %s, want %s", s.keys, got, s.want)
		}
	}
	// Tab cycles the day's items (untimed first); x toggles the focused one
	m = keys(t, m, "tab")
	if it, ok := cv.selItem(); !ok || it.Title != "Ligar" {
		t.Fatalf("tab → %+v", it)
	}
	m = keys(t, m, "tab")
	if it, _ := cv.selItem(); it.Title != "Pagar conta" {
		t.Fatalf("tab tab → %+v", it)
	}
	m = keys(t, m, "x")
	if !strings.Contains(strings.Join(*calls, ","), "toggle Pagar conta") {
		t.Fatalf("x → %v", *calls)
	}
	// > reschedules by a day (date.set due), 2> by two; + moves 15 min
	m = keys(t, m, ">")
	if !strings.Contains(lastCall(ops), `date.set Pagar conta {"field":"due","target":{"h":"abc","n":0},"value":"2026-12-03"}`) {
		t.Fatalf("> → %q", lastCall(ops))
	}
	m = keys(t, m, "t", "tab", "tab", "+")
	if !strings.Contains(lastCall(ops), `"field":"time"`) || !strings.Contains(lastCall(ops), `"value":"10:15"`) {
		t.Fatalf("+ → %q", lastCall(ops))
	}
	// week / day views, z (24 h)
	m = keys(t, m, "w")
	if cv.mode != calWeek || !strings.Contains(stripAnsi(m.View()), "Semana · 29 nov – 5 dez 2026") {
		t.Fatalf("w:\n%s", stripAnsi(m.View()))
	}
	m = keys(t, m, "z")
	if !cv.fullDay || !strings.Contains(stripAnsi(m.View()), " 00 ") {
		t.Fatal("z shows the whole day")
	}
	m = keys(t, m, "d")
	if cv.mode != calDay || !strings.Contains(stripAnsi(m.View()), "Dia · quarta-feira, 2 de dezembro") {
		t.Fatal("d: the day")
	}
	// a: quick add at the cursor hour (a task line in the daily note)
	cv.hour = 14
	m = keys(t, m, "a")
	m = typeText(t, m, "Dentista")
	m = keys(t, m, "enter")
	if lastCall(ops) != "add 2026-12-02 Dentista 📅 2026-12-02 (@2026-12-02 14:00)" {
		t.Fatalf("a → %q", lastCall(ops))
	}
	// / filters
	m = keys(t, m, "m", "/")
	m = typeText(t, m, "entrega")
	m = keys(t, m, "enter")
	if v := stripAnsi(m.View()); strings.Contains(v, "Pagar conta") || !strings.Contains(v, "Entrega") {
		t.Fatal("/ filters the items")
	}
	// q: the pane shows its note again
	m = keys(t, m, "q")
	if m.ws.focus.cal != nil || m.legendContext() != CtxReader || !strings.Contains(stripAnsi(m.View()), "second note body") {
		t.Fatal("q closes the calendar view")
	}
}

func TestCalendarEnterOpensItemAndDay(t *testing.T) {
	m, _, ops := calModel(t)
	// ⏎ without an item: the day view; again: the day's daily note
	m = keys(t, m, "enter")
	if m.ws.focus.cal == nil || m.ws.focus.cal.mode != calDay {
		t.Fatal("⏎ on a month day opens the day")
	}
	m = keys(t, m, "enter")
	if lastCall(ops) != "daily 2026-12-02" || m.ws.focus.cal != nil || m.ws.focus.buf.note.Title != "Two" {
		t.Fatalf("⏎ on the day: %q", lastCall(ops))
	}
	// o on an item: beside (a vsplit; the calendar stays)
	m = keys(t, m, " ", "d", "a")
	if m.ws.focus.cal == nil || m.ws.focus.cal.mode != calAgenda {
		t.Fatal("Space d a in the pane")
	}
	golden(t, "calendar-agenda-pane-100x30", m.View())
	m = keys(t, m, "o")
	if len(m.ws.leaves()) != 2 || m.ws.focus.cal != nil {
		t.Fatalf("o: %d panes", len(m.ws.leaves()))
	}
	found := false
	for _, p := range m.ws.leaves() {
		found = found || p.cal != nil
	}
	if !found {
		t.Fatal("the calendar pane stays beside")
	}
}

func TestHintLabels(t *testing.T) {
	if got := hintLabels(3); fmt.Sprint(got) != "[a s d]" {
		t.Fatalf("3 → %v", got)
	}
	got := hintLabels(30)
	if len(got) != 30 || got[0] != "aa" || got[29] != "sf" {
		t.Fatalf("30 → %v", got)
	}
	if d, ok := dateWord("25/12", time.Date(2026, 12, 2, 0, 0, 0, 0, time.Local)); !ok || d != "2026-12-25" {
		t.Fatalf("25/12 → %s", d)
	}
	if _, ok := dateWord("31/02", time.Now()); ok {
		t.Fatal("31/02 is not a date")
	}
}

// gS on a task in the reader and on a board card: the status picker
// (task.setStatus / card.setStatus), saved like x.
func TestStatusPickerReaderAndBoard(t *testing.T) {
	m, dir := openReader(t, "Tasks")
	m = moveToText(t, m, "open task")
	m = keys(t, m, "g", "S")
	if m.popup == nil || !m.popup.status {
		t.Fatal("gS on a task opens the picker")
	}
	m = keys(t, m, "/")
	if got := readFile(t, filepath.Join(dir, "tasks.md")); !strings.Contains(got, "- [/] open task") {
		t.Fatalf("gS /:\n%s", got)
	}
	if m2 := keys(t, moveToText(t, m, "alpha beta"), "g", "S"); m2.popup != nil {
		t.Fatal("gS off a task does nothing")
	}

	bm := noteGoldenModel(t)
	bm = openNamed(t, bm, "Board")
	bm = keys(t, bm, "g", "S")
	if bm.popup == nil {
		t.Fatal("gS on a card (Reading) opens the picker")
	}
	bm = keys(t, bm, "-")
	if got := bm.ws.focus.buf.eng.Text(); !strings.Contains(got, "- [-] alpha") {
		t.Fatalf("card.setStatus -:\n%s", got)
	}
}

// Início's row menu: n abre a nota de uma tarefa promovida (linked_note),
// t transforma a tarefa em nota (task.promote through Services.BookOp).
func TestStartMenuLinkedNoteAndPromote(t *testing.T) {
	m, a, _, _ := newStartModel(t)
	var got []string
	Services.BookOp = func(bookID, root, note, op string, args map[string]any) (any, error) {
		raw, _ := json.Marshal(args)
		got = append(got, bookID+" "+op+" "+string(raw))
		return map[string]any{"note": "Reunião.md"}, nil
	}
	m.start.items[0].LinkedNote = "one.md"                    // Pagar conta (book a)
	m.start.items[1].Addr = map[string]any{"h": "r1", "n": 0} // Revisar plano
	// the overdue Revisar plano is first: t, no n
	m.start.sec, m.start.cur = secToday, [secCount]int{}
	mm := keys(t, m, "m")
	v := stripAnsi(mm.View())
	if !strings.Contains(v, "transformar em nota") || strings.Contains(v, "abrir nota") {
		t.Fatalf("menu of an unlinked task:\n%s", v)
	}
	mm = keys(t, mm, "t")
	if len(got) != 1 || got[0] != `b task.promote {"note":"plano.md","task":{"h":"r1","n":0}}` {
		t.Fatalf("t → %v", got)
	}
	// Pagar conta links one.md: n opens it, t is not offered; ↗ marks the row
	if !strings.Contains(stripAnsi(m.View()), "Pagar conta ↗") {
		t.Fatal("the linked item shows ↗")
	}
	m.start.cur[secToday] = 1
	mm = keys(t, m, "m")
	v = stripAnsi(mm.View())
	if !strings.Contains(v, "abrir nota") || strings.Contains(v, "transformar em nota") {
		t.Fatalf("menu of a linked task:\n%s", v)
	}
	mm = keys(t, mm, "n")
	if mm.viewMode != ViewFullNote || mm.ws.focus.buf.note.Title != "One" {
		t.Fatalf("n did not open the linked note: %v", mm.viewMode)
	}
	_ = a
}

// Explorer chords keep their count (3g is pending "3g") and expire after
// 800 ms (keymap vectors' chord_timeout_ms); board Edit's d x does
// nothing; Space is the leader on a board in Reading.
func TestChordTimeoutCountAndBoardKeys(t *testing.T) {
	dir := notesVault(t)
	m := newTreeModel(t, dir)
	clock := time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)
	old := nowFn
	nowFn = func() time.Time { return clock }
	t.Cleanup(func() { nowFn = old })
	if p := keys(t, m, "3", "g").pendingInput(); p != "3g" {
		t.Fatalf("3g pending %q", p)
	}
	m = keys(t, m, "j", "g")
	clock = clock.Add(800 * time.Millisecond)
	m = keys(t, m, "g")
	if m.cursor == 0 || m.pendingInput() != "g" {
		t.Fatalf("g <800 ms> g: cursor %d pending %q", m.cursor, m.pendingInput())
	}
	clock = clock.Add(799 * time.Millisecond)
	if m = keys(t, m, "g"); m.cursor != 0 {
		t.Fatal("g <799 ms> g is gg")
	}
	b := openNamed(t, newTreeModel(t, dir), "Board")
	if p := keys(t, b, " "); !p.showPalette {
		t.Fatal("Space in Reading opens the palette")
	}
	b = keys(t, b, "i")
	before := b.ws.focus.buf.eng.Text()
	if e := keys(t, b, "d", "x"); e.ws.focus.buf.eng.Text() != before {
		t.Fatal("d x changed the board")
	}
}
