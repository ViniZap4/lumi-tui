package ui

import (
	"path/filepath"
	"strings"
	"testing"
)

// Space t r in the editor: the rule editor writes canonical SPEC-DATES §4
// rules (weekday toggles, every N, when done, every month on day N) and
// sets today as the due date when the task has none.
func TestRecurrenceEditorInEditor(t *testing.T) {
	dir := notesVault(t)
	mustWrite(t, filepath.Join(dir, "rec.md"), "---\ntitle: Rec\n---\n\n- [ ] regar\n- [ ] pagar 📅 2026-12-20\n")
	oldToday := opsToday
	opsToday = func() string { return "2026-12-10" }
	t.Cleanup(func() { opsToday = oldToday })
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 34
	m = openNamed(t, m, "Rec")
	m = keys(t, m, "i", "esc", "g", "g")
	buf := m.ws.focus.buf
	line := func(prefix string) string {
		for _, l := range strings.Split(buf.eng.Text(), "\n") {
			if strings.Contains(l, prefix) {
				return l
			}
		}
		return ""
	}
	for !strings.Contains(strings.Split(buf.eng.Text(), "\n")[buf.eng.Cursor().Line], "regar") {
		m = keys(t, m, "j")
	}
	m = keys(t, m, " ", "t", "r")
	if m.recur == nil {
		t.Fatal("Space t r opens the rule editor")
	}
	// Toda semana em… → seg + sex
	m = keys(t, m, "j", "j", "l", " ", "j", "j", "j", "j", " ")
	v := stripAnsi(m.View())
	if !strings.Contains(v, "every monday, friday") || !strings.Contains(v, "próximas:") {
		t.Fatalf("preview:\n%s", v)
	}
	m = keys(t, m, "enter")
	if l := line("regar"); !strings.Contains(l, "🔁 every monday, friday") || !strings.Contains(l, "📅 2026-12-10") {
		t.Fatalf("weekdays: %q", l)
	}
	// reopening reads the rule back; A cada N: 3 semanas, a partir da conclusão
	m = keys(t, m, " ", "t", "r")
	if m.recur == nil || m.recur.row != reWeekOn {
		t.Fatalf("prefill %+v", m.recur)
	}
	m = keys(t, m, "j", "j", "j", "j", "j", " ")          // the when-done toggle
	m = keys(t, m, "k", "k", "k", "k", "l", "3", "enter") // A cada N (unit: weeks)
	if l := line("regar"); !strings.Contains(l, "🔁 every 3 weeks when done") || strings.Contains(l, "monday") {
		t.Fatalf("every N: %q", l)
	}
	// Todo mês no dia 15 on the task with a due date: every month + due moves to the 15th
	m = keys(t, m, "j")
	m = keys(t, m, " ", "t", "r", "G", "k", "k", "k") // reMonthDay
	if m.recur.row != reMonthDay {
		t.Fatalf("row %d", m.recur.row)
	}
	m = keys(t, m, "l", "1", "5", "enter")
	if l := line("pagar"); !strings.Contains(l, "🔁 every month") || !strings.Contains(l, "📅 2026-12-15") {
		t.Fatalf("month day: %q", l)
	}
	// Não repetir clears
	m = keys(t, m, " ", "t", "r", "G", "enter")
	if l := line("pagar"); strings.Contains(l, "🔁") {
		t.Fatalf("clear: %q", l)
	}
	// Esc cancels without writing
	before := buf.eng.Text()
	m = keys(t, m, " ", "t", "r", "enter", "esc")
	_ = m
	if buf.eng.Text() == before {
		// enter on Todo dia wrote (expected); now Esc on a fresh box writes nothing
		t.Fatal("Todo dia should have written")
	}
	before = buf.eng.Text()
	m = keys(t, m, " ", "t", "r", "esc")
	if buf.eng.Text() != before || m.recur != nil {
		t.Fatal("Esc cancels")
	}
}
