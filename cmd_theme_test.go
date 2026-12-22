package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/ui"
)

const cmdPitanga = "lumi-theme: 1\nname: Pitanga\ncolors:\n  background: \"#1b1416\"\n  text: \"#f0e4e1\"\n  primary: \"#ff7a6b\"\n"

// themeHome is an empty home with these theme files.
func themeHome(t *testing.T, files map[string]string) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	if err := os.MkdirAll(theme.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, s := range files {
		if err := os.WriteFile(filepath.Join(theme.Dir(), n), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func runTheme(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := runThemeCmd(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestThemeCheck(t *testing.T) {
	themeHome(t, map[string]string{"ok.yaml": cmdPitanga, "bad.yaml": strings.Replace(cmdPitanga, "#ff7a6b", "salmon", 1),
		"ctl.yaml": "name: \"Velho\x1b[31m\"\n",
		"old.yaml": "name: Velho\nis_dark: true\nbackground: #101010\ntext: #303030\n"})
	p := func(n string) string { return filepath.Join(theme.Dir(), n) }
	if code, out, _ := runTheme("check", p("ok.yaml")); code != 0 || out != "ok.yaml: ok, tema “Pitanga” (ok)\n" {
		t.Errorf("%d %q", code, out)
	}
	if code, out, _ := runTheme("check", p("bad.yaml")); code != 1 || out != "bad.yaml\n  ✗ Linha 6: \"salmon\" não é uma cor para primary. Use #rrggbb.\n" {
		t.Errorf("%d %q", code, out)
	}
	code, out, _ := runTheme("check", p("old.yaml"))
	if code != 0 || strings.Contains(out, "\x1b") || !strings.Contains(out, "formato antigo do terminal") || !strings.Contains(out, i18n.T(i18n.ThemeOldDrawn)) {
		t.Errorf("%d %q", code, out)
	}
	if code, out, _ := runTheme("check", p("ctl.yaml")); code != 1 || strings.Contains(out, "\x1b") || !strings.Contains(out, "caracteres de controle") {
		t.Errorf("%d %q", code, out)
	}
	if code, out, _ := runTheme("check", p("nope.yaml")); code != 1 || !strings.Contains(out, "Não foi possível ler") {
		t.Errorf("%d %q", code, out)
	}
	withLang(t, i18n.En)
	if _, out, _ := runTheme("check", p("bad.yaml")); !strings.Contains(out, "Line 6: \"salmon\" is not a colour for primary.") {
		t.Errorf("%q", out)
	}
}

// Piped and --json lists are the same in every language.
func TestThemeListOutput(t *testing.T) {
	themeHome(t, map[string]string{"a.yaml": cmdPitanga, "b.yaml": strings.Replace(cmdPitanga, "name:", "id: a\nname:", 1), "c.yaml": "lumi-theme: 2\n"})
	old := stdoutIsTerminal
	t.Cleanup(func() { stdoutIsTerminal = old })
	stdoutIsTerminal = func() bool { return false }
	_, pt, _ := runTheme("list")
	_, ptJSON, _ := runTheme("list", "--json")
	if i18n.Current() != i18n.PtBR {
		t.Fatal("the language was not restored")
	}
	if l := strings.Split(pt, "\n"); len(l) != 75 || l[0] != "a\tdark\tyours\tPitanga\tb.yaml" || l[1] != "lumi-noite\tdark\tlumi\tLumi Night\t" {
		t.Errorf("%d lines, %q %q", len(l), l[0], l[1])
	}
	var env struct {
		OK   bool
		Data struct {
			Themes []themeRow
			Files  []themeFileRow
		}
	}
	if err := json.Unmarshal([]byte(ptJSON), &env); err != nil || !env.OK || len(env.Data.Themes) != 74 || len(env.Data.Files) != 3 ||
		env.Data.Files[0].Shadowed != "b.yaml" || env.Data.Files[2].Errors[0].Code != "version" {
		t.Errorf("%v %+v", err, env.Data.Files)
	}
	i18n.Set(i18n.En)
	_, en, _ := runTheme("list")
	_, enJSON, _ := runTheme("list", "--json")
	i18n.Set(i18n.PtBR)
	if en != pt || enJSON != ptJSON {
		t.Error("the output follows the language")
	}
	stdoutIsTerminal = func() bool { return true }
	_, out, _ := runTheme("list")
	for _, want := range []string{"Seus temas\n  Pitanga ", "\nOrgulho\n", "\na.yaml (não usado)\n  b.yaml tem o mesmo id", "c.yaml (não usado)\n  ✗ Este tema precisa de um lumi mais novo (formato 2)."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestThemeExportCreditsAndUsage(t *testing.T) {
	themeHome(t, nil)
	if code, out, _ := runTheme("export", "nord"); code != 0 || !strings.HasPrefix(out, "lumi-theme: 1\nid: nord\nname: \"Nord\"\n") {
		t.Errorf("%d %q", code, out)
	}
	if code, out, errs := runTheme("export", "x\x1b[2J"); code != 4 || out != "" || strings.Contains(errs, "\x1b") {
		t.Errorf("%d %q %q", code, out, errs)
	}
	if code, out, _ := runTheme("credits"); code != 0 || !strings.Contains(out, "Ethan Schoonover") || !strings.Contains(out, "Permission is hereby granted") {
		t.Errorf("%d", code)
	}
	if code, _, errs := runTheme("paint"); code != 2 || !strings.Contains(errs, "lumi theme check") {
		t.Errorf("%d %q", code, errs)
	}
	if code, out, _ := runTheme("--help"); code != 0 || !strings.Contains(out, "lumi theme list") {
		t.Errorf("%d", code)
	}
}

// Saving a theme file reaches the open interface within the one-second
// loop, once per change.
func TestThemeFileReachesTheInterface(t *testing.T) {
	themeHome(t, map[string]string{"p.yaml": cmdPitanga})
	theme.Resolve("dark", "p", "")
	defer func(old time.Duration) { syncEvery = old }(syncEvery)
	syncEvery = 20 * time.Millisecond
	ch, err := account.NewLinkChannel()
	if err != nil {
		t.Fatal(err)
	}
	s := &accountSync{ch: ch, known: map[string]account.Account{}, asked: map[string]bool{}}
	got := make(chan struct{}, 100)
	s.setSend(func(m tea.Msg) {
		if _, ok := m.(ui.ThemesChangedMsg); ok {
			got <- struct{}{}
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.loop(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(200 * time.Millisecond)
	if len(got) != 0 {
		t.Fatal("a message without a change")
	}
	if err := os.WriteFile(filepath.Join(theme.Dir(), "p.yaml"), []byte(cmdPitanga+"# edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-got:
	case <-time.After(10 * time.Second):
		t.Fatal("the change did not arrive")
	}
}
