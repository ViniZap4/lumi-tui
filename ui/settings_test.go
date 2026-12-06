package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// settingsAt opens settings on a fresh explorer at w×h with its own HOME
// (config.yaml lands in a temp dir) and the default theme restored after.
func settingsAt(t *testing.T, w, h int) Model {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Cleanup(func() {
		theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
		SetBackgroundMode(config.BackgroundAuto)
		ApplyTheme()
	})
	m, _ := explorer(t)
	nx, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m = keys(t, nx.(Model), ",")
	if m.viewMode != ViewConfig {
		t.Fatal("settings did not open")
	}
	return m
}

func savedConfig(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(config.Path())
	if err != nil {
		t.Fatalf("config.yaml not saved: %v", err)
	}
	return string(data)
}

func focusKey(t *testing.T, m Model, key string) Model {
	t.Helper()
	for i, it := range m.configItems {
		if it.Key == key {
			m.configCursor = i
			return m
		}
	}
	t.Fatalf("no setting %q", key)
	return m
}

func focused(m Model) ConfigItem { return m.configItems[m.configCursor] }

func TestSettingsGoldens(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {160, 45}} {
		name := func(s string) string { return "settings-" + s + "-" + itoa(sz[0]) + "x" + itoa(sz[1]) }
		m := settingsAt(t, sz[0], sz[1])
		golden(t, name("geral"), m.View())
		golden(t, name("aparencia"), keys(t, m, "2").View())
		golden(t, name("livros"), keys(t, m, "6").View())
		golden(t, name("filtro"), keys(t, m, "/", "v", "i", "m").View())
		e := keys(t, m, "5", "enter", "ctrl+u", "j", "k", ",", "x", "enter")
		golden(t, name("editar-erro"), e.View())
	}
}

func TestSettingsSectionsAndMoves(t *testing.T) {
	m := settingsAt(t, 80, 24)
	if m.settingsSection() != "geral" || focused(m).Key != "on_launch" {
		t.Fatalf("opens on %s/%s", m.settingsSection(), focused(m).Key)
	}
	m = keys(t, m, "tab")
	if m.settingsSection() != "aparencia" {
		t.Fatalf("tab → %s", m.settingsSection())
	}
	m = keys(t, m, "shift+tab", "shift+tab")
	if m.settingsSection() != "sobre" {
		t.Fatalf("shift+tab wraps → %s", m.settingsSection())
	}
	m = keys(t, m, "3")
	if focused(m).Key != "default_editor" {
		t.Fatalf("3 → %s", focused(m).Key)
	}
	m = keys(t, m, "k")
	if m.settingsSection() != "aparencia" {
		t.Fatal("k at a section's top moves into the previous section")
	}
	m = keys(t, m, "G")
	if focused(m).Key != "zen" {
		t.Fatalf("G → %s", focused(m).Key)
	}
	m.enterConfigAt("ia")
	if m.settingsSection() != "ia" {
		t.Fatal(":settings ia")
	}
	m.enterConfigAt("teclado")
	if m.settingsSection() != "teclado" {
		t.Fatal(":settings teclado")
	}
}

func TestSettingsToggleCycleAndReset(t *testing.T) {
	m := settingsAt(t, 80, 24)
	m = focusKey(t, m, "autosave")
	m = keys(t, m, " ")
	if focused(m).Value != "off" || !strings.Contains(savedConfig(t), "autosave: false") {
		t.Fatal("space should switch autosave off and save")
	}
	if !strings.Contains(stripAnsi(m.View()), "salvo · Salvar sozinho: desligado") {
		t.Fatalf("no salvo line:\n%s", stripAnsi(m.View()))
	}
	m = keys(t, m, "j")
	if strings.Contains(stripAnsi(m.View()), "salvo ·") {
		t.Fatal("the salvo line should clear on the next move")
	}
	m = keys(t, m, "k", "r")
	if focused(m).Value != "on" || !strings.Contains(savedConfig(t), "autosave: true") {
		t.Fatal("r restores the default")
	}
	m = keys(t, m, "r")
	if !strings.Contains(m.set.flash, "já está no padrão") {
		t.Fatalf("r on a default: %q", m.set.flash)
	}

	// themes apply as you move through them
	m = focusKey(t, m, "dark_theme")
	before := theme.Current.Name
	m = keys(t, m, "l")
	if theme.Current.Name == before || !strings.Contains(savedConfig(t), "dark_theme: "+focused(m).Value) {
		t.Fatalf("theme did not change live: %s → %s", before, theme.Current.Name)
	}
	m = keys(t, m, "h")
	if focused(m).Value != "tokyo-night" || theme.Current.Name != before {
		t.Fatal("h goes back")
	}

	// the mode list keeps the cursor on the mode row
	m = focusKey(t, m, "theme_mode")
	m = keys(t, m, "l")
	if focused(m).Key != "theme_mode" || focused(m).Value != "dark" {
		t.Fatalf("theme mode → %s=%s", focused(m).Key, focused(m).Value)
	}
	m = keys(t, m, "r")
	if focused(m).Value != "automatic" && focused(m).Value != "auto" {
		t.Fatalf("reset theme mode: %q", focused(m).Value)
	}

	// the shared preference names: link_format and reduce_motion keys
	m = focusKey(t, m, "link_format")
	m = keys(t, m, "l")
	m = focusKey(t, m, "reduce_motion")
	m = keys(t, m, "enter")
	c := savedConfig(t)
	if !strings.Contains(c, "link_format: wiki") || !strings.Contains(c, "reduce_motion: true") {
		t.Fatalf("saved:\n%s", c)
	}
}

func TestSettingsInlineEditValidates(t *testing.T) {
	m := settingsAt(t, 80, 24)
	m = focusKey(t, m, "escape")
	m = keys(t, m, "enter")
	if !m.set.editing || m.legendContext() != CtxSettingsEdit {
		t.Fatal("⏎ on a text setting edits it inline")
	}
	m = keys(t, m, "j", "k", ",", "x", "enter")
	if !m.set.editing || m.set.editErr == "" {
		t.Fatal("an invalid sequence keeps the field open with the reason")
	}
	m = keys(t, m, "backspace", "backspace", "enter")
	if m.set.editing || focused(m).Value != "jk" || !strings.Contains(savedConfig(t), "escape_sequences: jk") {
		t.Fatalf("jk not saved: editing=%v value=%q err=%q", m.set.editing, focused(m).Value, m.set.editErr)
	}
	// Esc cancels without saving
	m = keys(t, m, "enter", "ctrl+u", "j", "j", "esc")
	if m.set.editing || focused(m).Value != "jk" || m.viewMode != ViewConfig {
		t.Fatal("Esc cancels the edit and stays in settings")
	}

	// numbers: h/l step, ⏎ types, the range is checked
	m = focusKey(t, m, "escape_timeout_ms")
	m = keys(t, m, "l")
	if focused(m).Value != "250" || !strings.Contains(savedConfig(t), "escape_timeout_ms: 250") {
		t.Fatalf("l steps by 50: %s", focused(m).Value)
	}
	m = keys(t, m, "enter", "ctrl+u", "5", "0", "0", "0", "enter")
	if !m.set.editing || !strings.Contains(m.set.editErr, "100 a 1000") {
		t.Fatalf("5000 accepted: %q", m.set.editErr)
	}
	m = keys(t, m, "ctrl+u", "2", "5", "0", "enter")
	if focused(m).Value != "250" {
		t.Fatalf("250 → %s", focused(m).Value)
	}

	// the editor command must exist
	m = focusKey(t, m, "editor")
	m = keys(t, m, "enter", "ctrl+u")
	for _, r := range "no-such-editor-xyz" {
		m = keys(t, m, string(r))
	}
	m = keys(t, m, "enter")
	if !m.set.editing || !strings.Contains(m.set.editErr, "PATH") {
		t.Fatalf("missing editor accepted: %q", m.set.editErr)
	}
	m = keys(t, m, "ctrl+u", "s", "h", " ", "-", "c", "enter")
	if m.set.editing || !strings.Contains(savedConfig(t), "editor: sh -c") {
		t.Fatalf("sh -c not saved: %q", m.set.editErr)
	}
}

func TestSettingsFilter(t *testing.T) {
	m := settingsAt(t, 80, 24)
	m = keys(t, m, "/", "v", "i", "m", "r", "c")
	if m.legendContext() != CtxSettingsFind {
		t.Fatal("/ types the filter")
	}
	var ks []string
	for _, i := range m.settingsVisible() {
		ks = append(ks, m.configItems[i].Key)
	}
	if got := strings.Join(ks, " "); !strings.Contains(got, "vimrc vimrc_edit") || strings.Contains(got, "mouse") {
		t.Fatalf("vimrc filter → %v", ks)
	}
	m = keys(t, m, "enter", "G", "k")
	if focused(m).Key != "vimrc" || m.set.filter == "" {
		t.Fatal("⏎ keeps the filter; j/k move among the matches")
	}
	// accents do not matter: "aparencia" finds the section's rows
	m = keys(t, m, "esc", "/", "a", "p", "a", "r", "e", "n", "c", "i", "a", "enter")
	if len(m.settingsVisible()) < 5 {
		t.Fatalf("aparencia → %d rows", len(m.settingsVisible()))
	}
	m = keys(t, m, "esc")
	if m.set.filter != "" || m.viewMode != ViewConfig {
		t.Fatal("Esc clears the filter first")
	}
	m = keys(t, m, "esc")
	if m.viewMode == ViewConfig {
		t.Fatal("then Esc closes")
	}
}

func TestSettingsCloseKeysAndBookYAML(t *testing.T) {
	m := settingsAt(t, 80, 24)
	m = keys(t, m, "q")
	if m.viewMode != ViewHome || !m.floatExp {
		t.Fatal("q closes back to the explorer")
	}
	m = keys(t, m, ",", "6")
	var keysIn []string
	for _, i := range m.settingsVisible() {
		keysIn = append(keysIn, m.configItems[i].Key)
	}
	got := strings.Join(keysIn, " ")
	for _, want := range []string{"accounts", "books_dir", "templates_folder", "folder_rules", "task_statuses", "book_yaml"} {
		if !strings.Contains(got, want) {
			t.Fatalf("Livros e contas lacks %s: %s", want, got)
		}
	}
}

func TestSettingsLocalBookRules(t *testing.T) {
	m := settingsAt(t, 100, 30)
	root := m.rootDir
	if err := os.MkdirAll(filepath.Join(root, ".lumi"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "templates:\n  folder: Modelos\nrules:\n  - folder: Diário\n    template: Modelos/Dia.md\n"
	if err := os.WriteFile(filepath.Join(root, ".lumi", "book.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	m = keys(t, m, "esc", ",")
	m = focusKey(t, m, "folder_rules")
	if focused(m).Value != "1 regra" || !strings.Contains(focused(m).Desc, "Diário → Modelos/Dia.md") {
		t.Fatalf("rules row: %q / %q", focused(m).Value, focused(m).Desc)
	}
}

func TestSettingsMonoKeepsTheCursor(t *testing.T) {
	m := settingsAt(t, 80, 24)
	mono = true
	defer func() { mono = false }()
	if !strings.Contains(stripAnsi(m.View()), "▸ Ao abrir o lumi") {
		t.Fatal("the focused row needs its marker without colour")
	}
}

func TestSettingsMouseAndNarrow(t *testing.T) {
	m := settingsAt(t, 80, 24)
	nx, _ := m.Update(tea.MouseMsg{X: 3, Y: 2 + 4 + m.topRows(), Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = nx.(Model)
	if m.settingsSection() != "teclado" {
		t.Fatalf("click on section 5 → %s", m.settingsSection())
	}
	for _, w := range []int{50, 64, 80, 120} {
		nx, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: 24})
		v := stripAnsi(nx.(Model).View())
		lines := strings.Split(v, "\n")
		if len(lines) != 24 {
			t.Errorf("%d cols: %d lines", w, len(lines))
		}
		for i, l := range lines {
			if lw := lipgloss.Width(l); lw > w {
				t.Errorf("%d cols: line %d is %d wide: %q", w, i, lw, l)
			}
		}
	}
}

// TestSettingsLanguageLive: Idioma / Language cycles Automático →
// Português (Brasil) → English, saves `language:` and the screen
// switches language at once.
func TestSettingsLanguageLive(t *testing.T) {
	t.Cleanup(func() {
		i18n.Set(i18n.PtBR)
		c := config.Load()
		c.Language = config.LanguageAuto
		_ = c.Save()
	})
	m := settingsAt(t, 100, 30)
	m = keys(t, m, "j", "j")
	if focused(m).Key != "language" {
		t.Fatalf("row %s", focused(m).Key)
	}
	m = keys(t, m, "l")
	if config.Load().Language != config.LanguagePtBR || !strings.Contains(stripAnsi(m.View()), "Ajustes") {
		t.Fatalf("pt-BR: %q", config.Load().Language)
	}
	m = keys(t, m, "l")
	v := stripAnsi(m.View())
	if config.Load().Language != config.LanguageEn || i18n.Current() != i18n.En {
		t.Fatalf("en not saved/applied: %q", config.Load().Language)
	}
	for _, want := range []string{"Settings", "General", "When lumi opens", "saved · Idioma / Language: English"} {
		if !strings.Contains(v, want) {
			t.Fatalf("English screen lacks %q:\n%s", want, v)
		}
	}
	if focused(m).Key != "language" {
		t.Fatal("the cursor stays on the row")
	}
}

func TestSettingsEnglishGoldens(t *testing.T) {
	withLang(t, i18n.En)
	m := settingsAt(t, 100, 30)
	golden(t, "settings-en-geral-100x30", m.View())
	golden(t, "settings-en-aparencia-100x30", keys(t, m, "2").View())
}
