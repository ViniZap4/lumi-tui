package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Templates in the TUI (SPEC-TEMPLATES §6.2, SPEC-KEYMAP §3.1): Space n t,
// Space i t, Space t n, Space t t / gt and gS in the built-in editor.

func tplVault(t *testing.T) string {
	t.Helper()
	dir := notesVault(t)
	os.MkdirAll(filepath.Join(dir, "Modelos"), 0o755)
	os.MkdirAll(filepath.Join(dir, ".lumi"), 0o755)
	mustWrite(t, filepath.Join(dir, "Modelos", "Reunião.md"), "---\ntags:\n  - reuniao\n---\n# {{title}}\n\nData: {{date}}\n{{cursor}}\n")
	mustWrite(t, filepath.Join(dir, "Modelos", "Mapa.canvas"), `{"nodes":[],"edges":[]}`)
	mustWrite(t, filepath.Join(dir, ".lumi", "book.yaml"), "rules:\n  - folder: Atas\n    name: \"{{date:YYYY-MM-DD}} {{title}}\"\n  - folder: Inbox\n    promote_target: true\n")
	mustWrite(t, filepath.Join(dir, "tasks.md"), "---\ntitle: Tasks\n---\n\n# Tasks\n\n- [ ] Comprar café 📅 2026-12-04\n  - detalhe\n- [ ] Outra\n")
	oldNow, oldToday := rulesNow, opsToday
	rulesNow = func() time.Time { return time.Date(2026, 12, 2, 9, 30, 0, 0, time.Local) }
	opsToday = func() string { return "2026-12-02" }
	t.Cleanup(func() { rulesNow, opsToday = oldNow, oldToday })
	return dir
}

func TestTemplateNewFromPicker(t *testing.T) {
	dir := tplVault(t)
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 30
	m = openNamed(t, m, "Two")
	m = keys(t, m, " ", "n", "t")
	if m.popup == nil {
		t.Fatal("Space n t opens the template picker")
	}
	m = keys(t, m, "j") // Reunião: its preview shows
	v := stripAnsi(m.View())
	for _, want := range []string{"Nova nota a partir de modelo", "Reunião", "Mapa  (canvas)", "Data: {{date}}"} {
		if !strings.Contains(v, want) {
			t.Fatalf("picker missing %q:\n%s", want, v)
		}
	}
	// the picker's order is by path: Mapa.canvas, Reunião.md
	m = keys(t, m, "2")
	if !m.showInput || m.inputMode != "tplnew" || m.inputValue != "" {
		t.Fatalf("name prompt: %v %q %q", m.showInput, m.inputMode, m.inputValue)
	}
	m.inputValue = "Atas/"
	m = typeText(t, m, "Planejamento")
	m = keys(t, m, "enter")
	want := filepath.Join(dir, "Atas", "2026-12-02 Planejamento.md")
	b, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("the rule names the note: %v", err)
	}
	for _, s := range []string{"# Planejamento", "Data: 2026-12-02", "reuniao"} {
		if !strings.Contains(string(b), s) {
			t.Fatalf("new note missing %q:\n%s", s, b)
		}
	}
	if m.ws.focus.buf == nil || m.ws.focus.buf.path != want {
		t.Fatalf("the new note opens: %v", m.ws.focus.buf)
	}
}

func TestTemplateInsertAtCaret(t *testing.T) {
	dir := tplVault(t)
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 30
	m = openNamed(t, m, "Two")
	m = keys(t, m, "i", "esc", "G")
	buf := m.ws.focus.buf
	before := buf.eng.Text()
	m = keys(t, m, " ", "i", "t")
	if m.popup == nil || strings.Contains(stripAnsi(m.View()), "Mapa") {
		t.Fatal("Space i t: a picker of markdown templates")
	}
	m = keys(t, m, "1")
	got := buf.eng.Text()
	if !strings.Contains(got, "# Two\n") || !strings.Contains(got, "Data: 2026-12-02") || strings.Contains(got, "{{cursor}}") {
		t.Fatalf("inserted:\n%s", got)
	}
	disk, _ := os.ReadFile(filepath.Join(dir, "two.md"))
	if !strings.Contains(string(disk), "reuniao") || !strings.Contains(string(disk), "Data: 2026-12-02") {
		t.Fatalf("written with the template's tags:\n%s", disk)
	}
	// the caret sits on {{cursor}}: the line after "Data: …"
	lines := strings.Split(got, "\n")
	if c := buf.eng.Cursor(); c.Line < 1 || !strings.HasPrefix(lines[c.Line-1], "Data: ") {
		t.Fatalf("caret at %+v", c)
	}
	// one undo step
	m = keys(t, m, "u")
	if buf.eng.Text() != before {
		t.Fatalf("u:\n%s", buf.eng.Text())
	}
}

func TestTaskPromoteToggleAndStatusInEditor(t *testing.T) {
	dir := tplVault(t)
	m := newTreeModel(t, dir)
	m.width, m.height = 100, 30
	m = openNamed(t, m, "Tasks")
	m = keys(t, m, "i", "esc", "g", "g")
	buf := m.ws.focus.buf
	// to the task line
	for !strings.HasPrefix(strings.Split(buf.eng.Text(), "\n")[buf.eng.Cursor().Line], "- [ ] Comprar") {
		m = keys(t, m, "j")
	}
	// gt toggles it, gt again reopens
	m = keys(t, m, "g", "t")
	if !strings.Contains(buf.eng.Text(), "- [x] Comprar café") {
		t.Fatalf("gt:\n%s", buf.eng.Text())
	}
	m = keys(t, m, " ", "t", "t")
	if !strings.Contains(buf.eng.Text(), "- [ ] Comprar café") {
		t.Fatalf("Space t t:\n%s", buf.eng.Text())
	}
	// gS: the status picker; / = em andamento
	m = keys(t, m, "g", "S")
	if m.popup == nil || !m.popup.status {
		t.Fatal("gS in the editor opens the status picker")
	}
	m = keys(t, m, "/")
	if !strings.Contains(buf.eng.Text(), "- [/] Comprar café") {
		t.Fatalf("gS /:\n%s", buf.eng.Text())
	}
	// Space t n: the task becomes a note in the promote_target folder
	m = keys(t, m, " ", "t", "n")
	entries, _ := os.ReadDir(filepath.Join(dir, "Inbox"))
	if len(entries) != 1 {
		t.Fatalf("Inbox: %v", entries)
	}
	note, _ := os.ReadFile(filepath.Join(dir, "Inbox", entries[0].Name()))
	if !strings.Contains(string(note), "due: 2026-12-04") || !strings.Contains(string(note), "detalhe") {
		t.Fatalf("promoted note:\n%s", note)
	}
	if txt := buf.eng.Text(); !strings.Contains(txt, "Inbox/") || strings.Contains(txt, "  - detalhe") {
		t.Fatalf("the task line links the note:\n%s", txt)
	}
	// gg is still gg (the g host maps are a prefix only)
	m = keys(t, m, "G", "g", "g")
	if buf.eng.Cursor().Line != 0 {
		t.Fatal("gg")
	}
}
