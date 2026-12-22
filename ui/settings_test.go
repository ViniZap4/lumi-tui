package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/settings"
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
			m.set.secFocus = false
			m.set.filter = ""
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
		golden(t, name("aparencia"), keys(t, m, "j", "l", "j").View())
		golden(t, name("livros"), keys(t, m, "j", "j", "j", "j").View())
		golden(t, name("filtro"), keys(t, m, "/", "v", "i", "m").View())
		e := focusKey(t, m, "escape")
		e = keys(t, e, "enter", "ctrl+u", "j", "k", ",", "x", "enter")
		golden(t, name("editar-erro"), e.View())
		golden(t, name("reset"), keys(t, focusKey(t, keys(t, m, "l"), "autosave"), "l", "R").View())
		golden(t, name("stepper"), keys(t, focusKey(t, m, "escape_timeout_ms"), "l", "L").View())
	}
}

func TestSettingsSectionsAndMoves(t *testing.T) {
	m := settingsAt(t, 80, 24)
	if m.settingsSection() != "general" || !m.set.secFocus {
		t.Fatalf("opens on %s (sections focused: %v)", m.settingsSection(), m.set.secFocus)
	}
	if got := strings.Join(m.settingsSecIDs(), " "); got != "general appearance editor keyboard books accounts ai sync about" {
		t.Fatalf("sections: %s", got)
	}
	m = keys(t, m, "j")
	if m.settingsSection() != "appearance" {
		t.Fatalf("j → %s", m.settingsSection())
	}
	m = keys(t, m, "l")
	if m.set.secFocus || focused(m).ID != "appearance.theme-mode" {
		t.Fatalf("l enters the section: %v %s", m.set.secFocus, focused(m).ID)
	}
	m = keys(t, m, "G")
	if focused(m).ID != "appearance.reading.confirm-resume" {
		t.Fatalf("G → %s", focused(m).ID)
	}
	m = keys(t, m, "j", "j")
	if focused(m).ID != "appearance.reading.confirm-resume" || m.settingsSection() != "appearance" {
		t.Fatal("rows stop at the section's end")
	}
	m = keys(t, m, "g", "g")
	if focused(m).ID != "appearance.theme-mode" {
		t.Fatalf("gg → %s", focused(m).ID)
	}
	m = keys(t, m, "3", "j")
	if focused(m).ID != "appearance.background" {
		t.Fatalf("3j → %s", focused(m).ID)
	}
	m = keys(t, m, "h")
	if !m.set.secFocus {
		t.Fatal("h returns to the sections")
	}
	m = keys(t, m, "h")
	if !m.set.secFocus || m.viewMode != ViewConfig {
		t.Fatal("h on the sections does nothing")
	}
	// no section-jump digits, Tab is the scope
	m = keys(t, m, "tab")
	if m.settingsSection() != "appearance" || !strings.Contains(m.set.flash, "dispositivo") {
		t.Fatalf("tab: %s %q", m.settingsSection(), m.set.flash)
	}
	m.enterConfigAt("ia")
	if m.settingsSection() != "ai" {
		t.Fatal(":settings ia")
	}
	m.enterConfigAt("teclado")
	if m.settingsSection() != "keyboard" {
		t.Fatal(":settings teclado")
	}
}

func TestSettingsDeepLinks(t *testing.T) {
	m := settingsAt(t, 100, 30)
	m.enterConfigAt("editor.vim")
	if focused(m).ID != "editor.vim" || m.set.hl != "editor.vim" || m.set.secFocus {
		t.Fatalf("row link: %s hl=%q", focused(m).ID, m.set.hl)
	}
	m.enterConfigAt("vim")
	if focused(m).ID != "editor.vim" {
		t.Fatalf("suffix link: %s", focused(m).ID)
	}
	m.enterConfigAt("editor.nope")
	if m.settingsSection() != "editor" || m.set.flash != i18n.T(i18n.SetUnknownSetting) {
		t.Fatalf("unknown id: %s %q", m.settingsSection(), m.set.flash)
	}
	m.enterConfigAt("zzz")
	if m.settingsSection() != "general" || m.set.flash == "" {
		t.Fatalf("unknown: %s %q", m.settingsSection(), m.set.flash)
	}
	// an invalid argument opens nothing: the screen stays as it was
	m.enterConfigAt("editor.vim")
	m.enterConfigAt("a/b")
	if focused(m).ID != "editor.vim" || m.set.flash != "" {
		t.Fatalf("invalid link changed the screen: %s %q", focused(m).ID, m.set.flash)
	}
	// the highlight goes at the first key
	m = keys(t, m, "j")
	if m.set.hl != "" {
		t.Fatal("highlight stays")
	}
	// a link never changes a value
	if strings.Contains(savedConfig2(), "default_editor") {
		t.Fatal("a link wrote a value")
	}
}

func savedConfig2() string {
	b, _ := os.ReadFile(config.Path())
	return string(b)
}

func TestSettingsEveryRegistryRowIsReachable(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.PtBR, i18n.En} {
		withLang(t, lang)
		m := settingsAt(t, 100, 30)
		tag := settingsLang()
		for _, row := range settings.Default().Rows {
			if row.Hidden || !row.OnPlatform("tui") {
				continue
			}
			i := -1
			for j, it := range m.configItems {
				if it.ID == row.ID {
					i = j
				}
			}
			if i < 0 {
				t.Errorf("%s: no row on the screen", row.ID)
				continue
			}
			it := m.configItems[i]
			if it.Label != row.Label[tag] || it.Section != row.Section {
				t.Errorf("%s: label %q section %q, registry %q/%q", row.ID, it.Label, it.Section, row.Label[tag], row.Section)
			}
			if it.Help != row.Help[tag] {
				t.Errorf("%s: help %q, registry %q", row.ID, it.Help, row.Help[tag])
			}
		}
		// the rows without a registry id stay reachable in their sections
		for _, k := range []string{"accounts", "task_statuses", "sync_how", "version", "license", "open_editor", "help"} {
			if m.itemIndex(k) < 0 {
				t.Errorf("row %s vanished", k)
			}
		}
	}
}

func TestSettingsSearchUsesTheSpecRule(t *testing.T) {
	m := settingsAt(t, 100, 30)
	m = keys(t, m, "/", "a", "u", "t", "o", "s", "a", "v", "e", "enter")
	var ids []string
	for _, i := range m.settingsVisible() {
		ids = append(ids, m.configItems[i].ID)
	}
	if got := strings.Join(ids, " "); got != "editor.autosave editor.autosave-ms" {
		t.Fatalf("autosave → %s", got)
	}
	m = keys(t, m, "g", "g")
	m = keys(t, m, "n")
	if focused(m).ID != "editor.autosave-ms" {
		t.Fatalf("n → %s", focused(m).ID)
	}
	m = keys(t, m, "n")
	if focused(m).ID != "editor.autosave" {
		t.Fatalf("n wraps → %s", focused(m).ID)
	}
	m = keys(t, m, "N")
	if focused(m).ID != "editor.autosave-ms" {
		t.Fatalf("N → %s", focused(m).ID)
	}
	if v := stripAnsi(m.View()); !strings.Contains(v, "Editor") || !strings.Contains(v, "2 resultado") {
		t.Fatalf("results view:\n%s", v)
	}
	// the help is searched in the active language only
	m = keys(t, m, "esc", "/", "d", "e", "s", "l", "i", "g", "a", " ", "a", "n", "i", "m", "enter")
	if len(m.settingsVisible()) == 0 || m.configItems[m.settingsVisible()[0]].ID != "appearance.reduce-motion" {
		t.Fatal("help search (pt-BR) failed")
	}
}

func TestSettingsToggleCycleAndReset(t *testing.T) {
	m := settingsAt(t, 80, 24)
	m = focusKey(t, m, "autosave")
	m = keys(t, m, "l")
	if focused(m).Value != "off" || !strings.Contains(savedConfig(t), "autosave: false") {
		t.Fatal("l should switch autosave off and save")
	}
	if v := stripAnsi(m.View()); !strings.Contains(v, "salvo · Salvar automático: desligado") || !strings.Contains(v, "•Salvar") {
		t.Fatalf("no salvo line or non-default dot:\n%s", v)
	}
	m = keys(t, m, "j")
	if strings.Contains(stripAnsi(m.View()), "salvo ·") {
		t.Fatal("the salvo line should clear on the next move")
	}
	// R asks first, y resets
	m = keys(t, m, "k", "R")
	if m.set.confirm == nil || m.legendContext() != CtxSettingsAsk || focused(m).Value != "off" {
		t.Fatal("R opens the inline confirm and changes nothing")
	}
	m = keys(t, m, "n")
	if m.set.confirm != nil || focused(m).Value != "off" {
		t.Fatal("n cancels")
	}
	m = keys(t, m, "R", "y")
	if focused(m).Value != "on" || !strings.Contains(savedConfig(t), "autosave: true") {
		t.Fatal("y restores the default")
	}
	m = keys(t, m, "R")
	if !strings.Contains(m.set.flash, "já está no padrão") || m.set.confirm != nil {
		t.Fatalf("R on a default: %q", m.set.flash)
	}
	// u and ctrl+r walk the session's changes
	m = keys(t, m, "u")
	if focused(m).Value != "off" {
		t.Fatal("u undoes the reset")
	}
	m = keys(t, m, "u")
	if focused(m).Value != "on" {
		t.Fatal("u undoes the toggle")
	}
	m = keys(t, m, "u")
	if !strings.Contains(m.set.flash, "nada a desfazer") {
		t.Fatalf("empty undo: %q", m.set.flash)
	}
	m = keys(t, m, "ctrl+r", "ctrl+r")
	if focused(m).Value != "on" {
		t.Fatal("ctrl+r redoes both")
	}

	// themes apply as you move through them
	m = focusKey(t, m, "dark_theme")
	before, was := theme.Current.ID, focused(m).Value
	m = keys(t, m, "l")
	if theme.Current.ID == before || !strings.Contains(savedConfig(t), "dark_theme: "+focused(m).Value) {
		t.Fatalf("theme did not change live: %s → %s", before, theme.Current.ID)
	}
	m = keys(t, m, "u")
	if focused(m).Value != was || theme.Current.ID != before {
		t.Fatal("u goes back")
	}

	// the mode list keeps the cursor on the mode row
	m = focusKey(t, m, "theme_mode")
	m = keys(t, m, "l")
	if focused(m).Key != "theme_mode" || focused(m).Value != "dark" {
		t.Fatalf("theme mode → %s=%s", focused(m).Key, focused(m).Value)
	}
	m = keys(t, m, "R", "y")
	if focused(m).Value != "auto" {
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

func TestSettingsResetSectionAsksWithTheCount(t *testing.T) {
	m := settingsAt(t, 100, 30)
	m = focusKey(t, m, "autosave")
	m = keys(t, m, "l")
	m = focusKey(t, m, "show_line_numbers")
	m = keys(t, m, "l")
	if m.settingsModified("editor") != 2 {
		t.Fatalf("modified: %d", m.settingsModified("editor"))
	}
	m = keys(t, m, "h", "R")
	if m.set.confirm == nil || len(m.set.confirm.rows) != 2 || !strings.Contains(stripAnsi(m.View()), "Restaurar 2 ajustes de “Editor”") {
		t.Fatalf("section confirm: %+v\n%s", m.set.confirm, stripAnsi(m.View()))
	}
	if !strings.Contains(stripAnsi(m.View()), "Editor · 2") {
		t.Fatal("the section list shows the count")
	}
	m = keys(t, m, "y")
	if m.settingsModified("editor") != 0 {
		t.Fatal("section reset")
	}
	m = keys(t, m, "u")
	if m.settingsModified("editor") != 2 {
		t.Fatal("a section reset is one undo unit")
	}
	m = keys(t, m, "esc")
	if m.viewMode == ViewConfig {
		t.Fatal("esc leaves")
	}
}

func TestSettingsStepperIsOneUndoUnit(t *testing.T) {
	m := settingsAt(t, 100, 30)
	m = focusKey(t, m, "escape_timeout_ms")
	m = keys(t, m, "l")
	if !m.set.stepper || m.legendContext() != CtxSettingsStep {
		t.Fatal("l opens the stepper")
	}
	start, _ := strconv.Atoi(focused(m).Value)
	m = keys(t, m, "l", "l", "-", "L")
	if got, _ := strconv.Atoi(focused(m).Value); got != start+50+500 { // +50 +50 -50 +500
		t.Fatalf("stepper from %d → %s", start, focused(m).Value)
	}
	m = keys(t, m, "H", "H")
	if focused(m).Value != "100" {
		t.Fatalf("clamped at the minimum: %s", focused(m).Value)
	}
	m = keys(t, m, "esc")
	if m.set.stepper || m.viewMode != ViewConfig {
		t.Fatal("esc closes only the stepper")
	}
	m = keys(t, m, "u")
	if got, _ := strconv.Atoi(focused(m).Value); got != start {
		t.Fatalf("one undo for the whole stepper session: %s", focused(m).Value)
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
	if got := strings.Join(ks, " "); !strings.Contains(got, "vimrc") || !strings.Contains(got, "vimrc_edit") || strings.Contains(got, "mouse") {
		t.Fatalf("vimrc filter → %v", ks)
	}
	m = keys(t, m, "enter", "G", "k")
	if m.set.filter == "" || m.configItems[m.configCursor].ID == "" {
		t.Fatal("⏎ keeps the filter; j/k move among the matches")
	}
	// accents do not matter
	m = keys(t, m, "esc", "/")
	for _, r := range "animacoes" {
		m = keys(t, m, string(r))
	}
	m = keys(t, m, "enter")
	if len(m.settingsVisible()) != 1 {
		t.Fatalf("animacoes (help, no accent) → %d rows", len(m.settingsVisible()))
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
	if m.viewMode != ViewConfig {
		t.Fatal("q is unbound on the settings screen")
	}
	m = keys(t, m, ",")
	if m.viewMode != ViewHome || !m.floatExp {
		t.Fatal(", closes back to the explorer")
	}
	m = keys(t, m, ",")
	var keysIn []string
	for _, it := range m.configItems {
		keysIn = append(keysIn, it.Key)
	}
	got := strings.Join(keysIn, " ")
	for _, want := range []string{"accounts", "books_dir", "templates_folder", "folder_rules", "task_statuses", "book_yaml"} {
		if !strings.Contains(got, want) {
			t.Fatalf("settings lack %s: %s", want, got)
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
	m := focusKey(t, settingsAt(t, 80, 24), "language")
	mono = true
	defer func() { mono = false }()
	if !strings.Contains(stripAnsi(m.View()), "▸ Idioma") {
		t.Fatal("the focused row needs its marker without colour")
	}
}

func TestSettingsMouseAndNarrow(t *testing.T) {
	m := settingsAt(t, 80, 24)
	nx, _ := m.Update(tea.MouseMsg{X: 3, Y: 2 + 4 + m.topRows(), Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = nx.(Model)
	if m.settingsSection() != "books" {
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
	// narrow: the section list is the first level
	n := settingsAt(t, 50, 24)
	if v := stripAnsi(n.View()); !strings.Contains(v, "Aparência") || !strings.Contains(v, "Sobre") {
		t.Fatalf("narrow sections:\n%s", v)
	}
}

// TestSettingsPaletteEntries: every non-action setting is an "Ajustes: …"
// palette entry; a switch flips in place, anything else opens the screen.
func TestSettingsPaletteEntries(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m, _ := explorer(t)
	m.openPalette("")
	n := 0
	for _, e := range m.paletteSettings {
		if strings.HasPrefix(e.label, "Ajustes: ") {
			n++
		}
	}
	if n < 30 {
		t.Fatalf("%d settings entries", n)
	}
	m.paletteQuery = "Ajustes: Salvar automático"
	res := m.paletteResults()
	if len(res) == 0 || res[0].kind != palSetting || res[0].detail != "ligado" {
		t.Fatalf("palette: %+v", res)
	}
	tm, _ := m.runPaletteEntry(res[0])
	if m = tm.(Model); m.viewMode == ViewConfig || config.Load().Autosave {
		t.Fatal("a switch flips in place, without opening the screen")
	}
	m.paletteQuery = "Ajustes: Tema escuro"
	res = m.paletteResults()
	tm, _ = m.runPaletteEntry(res[0])
	if m = tm.(Model); m.viewMode != ViewConfig || focused(m).ID != "appearance.theme-dark" {
		t.Fatal("an enum opens the screen on its row")
	}
	// ids and the other language's label are searchable
	m.openPalette("")
	m.paletteQuery = "editor.autosave-ms"
	if res = m.paletteResults(); len(res) == 0 || res[0].kind != palSetting {
		t.Fatalf("id search: %+v", res)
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
	m = focusKey(t, m, "language")
	m = keys(t, m, "l")
	if config.Load().Language != config.LanguagePtBR || !strings.Contains(stripAnsi(m.View()), "Ajustes") {
		t.Fatalf("pt-BR: %q", config.Load().Language)
	}
	m = keys(t, m, "l")
	v := stripAnsi(m.View())
	if config.Load().Language != config.LanguageEn || i18n.Current() != i18n.En {
		t.Fatalf("en not saved/applied: %q", config.Load().Language)
	}
	for _, want := range []string{"Settings", "General", "On launch", "saved · Language: English"} {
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
	golden(t, "settings-en-aparencia-100x30", keys(t, m, "j", "l").View())
	golden(t, "settings-en-reset-100x30", keys(t, focusKey(t, m, "autosave"), "l", "R").View())
}
