package ui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/config"
)

// spec/vectors/icons/icons.json: the registry covers exactly the ids, with
// the same glyph codepoints and ASCII forms, and maps the extensions the
// same; every icon is 2 cells wide in every mode (SPEC-NAVEGACAO §6).
func TestIconVectors(t *testing.T) {
	var file struct {
		Icons []struct {
			ID    string `json:"id"`
			Nerd  string `json:"nerd"`
			ASCII string `json:"ascii"`
		} `json:"icons"`
		Exts    map[string][]string `json:"attachment_extensions"`
		Default string              `json:"attachment_default"`
	}
	specVectorJSON(t, "icons/icons.json", &file)
	if len(file.Icons) != len(iconRegistry) {
		t.Fatalf("%d icons, vectors have %d", len(iconRegistry), len(file.Icons))
	}
	for i, v := range file.Icons {
		d := iconRegistry[i]
		cp, err := strconv.ParseInt(v.Nerd, 16, 32)
		if err != nil || d.id != v.ID || int(d.nerd) != int(cp) || d.ascii != v.ASCII {
			t.Errorf("icon %d: %+v, vectors %+v", i, d, v)
		}
	}
	for kind, exts := range file.Exts {
		for _, e := range exts {
			for _, name := range []string{"x." + e, "X." + upper(e)} {
				if got := attachmentIconID(name); got != "attachment."+kind {
					t.Errorf("%s → %s, want attachment.%s", name, got, kind)
				}
			}
		}
	}
	if got := attachmentIconID("x.unknownext"); got != file.Default {
		t.Errorf("unknown → %s, want %s", got, file.Default)
	}
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func TestIconsTwoCells(t *testing.T) {
	defer setIcons(config.IconsAuto)
	for _, set := range []string{config.IconsNerd, config.IconsASCII} {
		setIcons(set)
		for _, d := range iconRegistry {
			if w := lipgloss.Width(iconCells(d.id)); w != 2 {
				t.Errorf("%s %s: %d cells (%q)", set, d.id, w, iconCells(d.id))
			}
		}
	}
	setIcons(config.IconsNerd)
	if iconGlyph("folder") != fmt.Sprint("") {
		t.Errorf("folder glyph %q", iconGlyph("folder"))
	}
	t.Setenv("LUMI_NERD_FONT", "")
	setIcons(config.IconsAuto)
	if iconsExplicit() {
		t.Error("auto without LUMI_NERD_FONT keeps the built-in glyphs")
	}
	t.Setenv("LUMI_NERD_FONT", "1")
	setIcons(config.IconsAuto)
	if iconSet.Load() != iconsNerd {
		t.Error("auto with LUMI_NERD_FONT=1 is nerd")
	}
}

// The explorer rows draw the registry's icons once the set is explicit,
// and the built-in glyphs otherwise.
func TestIconsInExplorerRows(t *testing.T) {
	defer setIcons(config.IconsAuto)
	t.Setenv("HOME", t.TempDir())
	root := notesVault(t)
	os.MkdirAll(root+"/Modelos", 0o755)
	mustWrite(t, root+"/Modelos/Reuniao.md", "# {{title}}\n")
	mustWrite(t, root+"/scan.pdf", "x")
	m := NewModelWithInitialNote(root, "")
	m = kmSettle(m, func() tea.Msg { return tea.WindowSizeMsg{Width: 100, Height: 30} })
	m = kmSettle(m, m.Init())
	m.width, m.height = 100, 30
	for _, c := range []struct{ set, want string }{
		{config.IconsASCII, "/ Modelos"},
		{config.IconsNerd, " Modelos"},
	} {
		setIcons(c.set)
		m = kmSettle(m, m.loadItems)
		if v := stripAnsi(m.View()); !strings.Contains(v, c.want) {
			t.Errorf("%s: no %q in\n%s", c.set, c.want, v)
		}
	}
	setIcons(config.IconsAuto)
	m = kmSettle(m, m.loadItems)
	if v := stripAnsi(m.View()); !strings.Contains(v, "▸ Modelos") {
		t.Errorf("auto keeps the built-in folder glyph:\n%s", v)
	}
}
