package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// keymapSection is one block of the `?` overlay. The map mirrors the
// web client's keymap-help.ts and the Apple KeymapHelp (same keys,
// terminal glyphs).
type keymapSection struct {
	title i18n.Key
	rows  []helpRow
}

// helpRow is one line: the keys (literal, or kk when the keys column
// has words to translate) and the description.
type helpRow struct {
	keys string
	kk   i18n.Key
	desc i18n.Key
}

func h(keys string, desc i18n.Key) helpRow    { return helpRow{keys: keys, desc: desc} }
func hk(keys i18n.Key, desc i18n.Key) helpRow { return helpRow{kk: keys, desc: desc} }

// Keys is the keys column in the current language.
func (r helpRow) Keys() string {
	if r.kk != "" {
		return i18n.T(r.kk)
	}
	return r.keys
}

var keymapHelpTable = []keymapSection{
	{i18n.HelpSecHome, []helpRow{
		h("␣gh  :inicio", i18n.HelpHome1),
		h("j k  5j  gg G", i18n.HelpHome2),
		h("⌃d ⌃u  Tab ⇧Tab", i18n.HelpHome3),
		h("⏎ l  x", i18n.HelpHome4),
		h("/  n N  Esc", i18n.HelpHome5),
		h("b  o", i18n.HelpHome6),
		h("h  Esc", i18n.HelpHome7),
		h("Esc  q", i18n.HelpHome8),
		h("e i", i18n.HelpHome9),
		h("f  F", i18n.HelpHome10),
		h("m", i18n.HelpHome11),
		h("gS", i18n.HelpHome12),
	}},
	{i18n.HelpSecLeader, []helpRow{
		h("␣da ␣dc ␣dh ␣nd", i18n.HelpLeader1),
		h("␣Pp ␣Pb ␣Pl ␣Ps", i18n.HelpLeader2),
		h("␣Pr ␣Pi ␣Pg  ␣Po…", i18n.HelpLeader3),
		h("␣np ␣ns ␣nm ␣ne ␣ni", i18n.HelpLeader4),
		h("␣nt", i18n.HelpLeader5),
		h("␣it  ␣tn  ␣tt", i18n.HelpLeader6),
		h(":agenda :calendario :hoje", i18n.HelpLeader7),
	}},
	{i18n.HelpSecCal, []helpRow{
		h("h l  3l", i18n.HelpCal1),
		h("j k", i18n.HelpCal2),
		h("H L  t", i18n.HelpCal3),
		h("m w d", i18n.HelpCal4),
		h("Tab ⇧Tab", i18n.HelpCal5),
		h("⏎  o", i18n.HelpCal6),
		h("a  x", i18n.HelpCal7),
		h("> <  2>", i18n.HelpCal8),
		h("+ -", i18n.HelpCal9),
		h("/  b  z", i18n.HelpCal10),
		h("f  F", i18n.HelpCal11),
	}},
	{i18n.HelpSecProj, []helpRow{
		h("1–6  ]v [v", i18n.HelpProj1),
		h("j k  7j 71j  gg G", i18n.HelpProj2),
		h("⏎ o  yy", i18n.HelpProj3),
		h("x  e  a  dd", i18n.HelpProj4),
		h("V  gS", i18n.HelpProj5),
		h("u ⌃r .", i18n.HelpProj6),
		h(":", i18n.HelpProj7),
		hk(i18n.HelpProj8Keys, i18n.HelpProj8),
		hk(i18n.HelpProj9Keys, i18n.HelpProj9),
		hk(i18n.HelpProj10Keys, i18n.HelpProj10),
		hk(i18n.HelpProj11Keys, i18n.HelpProj11),
		h("f  F", i18n.HelpProj12),
		h("q", i18n.HelpProj13),
		h("Tab ⇧Tab ⌃w", i18n.HelpProj14),
	}},
	{i18n.HelpSecNav, []helpRow{
		h("- <leader>e :explore", i18n.HelpNav1),
		h("⏎  ⌃v  ⌃s", i18n.HelpNav2),
		h("Esc  q", i18n.HelpNav3),
		hk(i18n.HelpNav4Keys, i18n.HelpNav4),
		hk(i18n.HelpNav5Keys, i18n.HelpNav5),
		hk(i18n.HelpNav6Keys, i18n.HelpNav6),
		h("[  ]", i18n.HelpNav7),
		h("<leader>z  :zen", i18n.HelpNav8),
	}},
	{i18n.HelpSecExplore, []helpRow{
		h("j k  ↓ ↑", i18n.HelpExplore1),
		hk(i18n.HelpExplore2Keys, i18n.HelpExplore2),
		h("l  →  ⏎", i18n.HelpExplore3),
		h("gg  G", i18n.HelpExplore4),
		h("⌃d ⌃u", i18n.HelpExplore5),
		h("5j  12k", i18n.HelpExplore6),
		h("H  L", i18n.HelpExplore7),
		h("~  gh  zh", i18n.HelpExplore8),
		h("/", i18n.HelpExplore9),
		h("n  N", i18n.HelpExplore10),
		h("Esc", i18n.HelpExplore11),
	}},
	{i18n.HelpSecFiles, []helpRow{
		h("a", i18n.HelpFiles1),
		h("r", i18n.HelpFiles2),
		h("d", i18n.HelpFiles3),
		h("s", i18n.HelpFilesStyle),
		h("y  p", i18n.HelpFiles4),
		h("m", i18n.HelpFiles5),
		h(".", i18n.HelpFiles6),
		h("zp", i18n.HelpFiles7),
		h("R", i18n.HelpFiles8),
	}},
	{i18n.HelpSecPanes, []helpRow{
		h("⌃h  ⌃l", i18n.HelpPanes1),
		h("⌃j  ⌃k", i18n.HelpPanes2),
		hk(i18n.HelpPanes3Keys, i18n.HelpPanes3),
	}},
	{i18n.HelpSecNote, []helpRow{
		h("h j k l  w b e  0 ^ $", i18n.HelpNote1),
		h("gg  G  { }  ⌃e ⌃y", i18n.HelpNote2),
		h("⌃d ⌃u  d u  ⌃f ⌃b", i18n.HelpNote3),
		h("/ ?  n N  * #", i18n.HelpNote4),
		h("v  V  ⌃v", i18n.HelpNote5),
		h("y  yy  yw  Y", i18n.HelpNote6),
		h("p x d c …", i18n.HelpNote7),
		h("⏎  gf", i18n.HelpNote8),
		h("⌃w f  ⌃w F  S s", i18n.HelpNote9),
		h("gx", i18n.HelpNote10),
		h("Tab ⇧Tab", i18n.HelpNote11),
		h("K", i18n.HelpNote12),
		hk(i18n.HelpNote13Keys, i18n.HelpNote13),
		h("i  E", i18n.HelpNote14),
		h("zv", i18n.HelpNote15),
		h("q", i18n.HelpNote16),
		h("-", i18n.HelpNote17),
		hk(i18n.HelpNote18Keys, i18n.HelpNote18),
	}},
	{i18n.HelpSecEditor, []helpRow{
		h("gt  gS", i18n.HelpEditor1),
		h("i a o I A O  R", i18n.HelpEditor2),
		h("v V ⌃v", i18n.HelpEditor3),
		h("d c y > < g~ gu gU", i18n.HelpEditor4),
		h("iw aw i\" a( ip …", i18n.HelpEditor5),
		h("\"a \"+ ⌃r", i18n.HelpEditor6),
		h(".  u  ⌃r  q @", i18n.HelpEditor7),
		h("/ ? n N * #", i18n.HelpEditor8),
		h(":w :q :wq :x", i18n.HelpEditor9),
		h(":s/a/b/g  :%s", i18n.HelpEditor10),
		h(":edit!  :ext", i18n.HelpEditor11),
		h(":preview :reader", i18n.HelpEditor12),
		hk(i18n.HelpEditor13Keys, i18n.HelpEditor13),
	}},
	{i18n.HelpSecSplit, []helpRow{
		h("⌃w v  ⌃w s", i18n.HelpSplit1),
		h("⌃w q  ⌃w o  ⌃w =", i18n.HelpSplit2),
		h("⌃h ⌃j ⌃k ⌃l  ⌃w hjkl", i18n.HelpSplit3),
		h("⌃w w  ⌃w p", i18n.HelpSplit4),
		h("⌃w f  ⌃w F", i18n.HelpSplit5),
		h("⌃w z  :zoom", i18n.HelpSplit6),
		hk(i18n.HelpSplit7Keys, i18n.HelpSplit7),
		hk(i18n.HelpSplit8Keys, i18n.HelpSplit8),
		hk(i18n.HelpSplit9Keys, i18n.HelpSplit9),
	}},
	{i18n.HelpSecBoard, []helpRow{
		hk(i18n.HelpBoard1Keys, i18n.HelpBoard1),
		h("i e  ·  Esc q", i18n.HelpBoard2),
		h("zv  :reader :board :source", i18n.HelpBoard3),
		hk(i18n.HelpBoard4Keys, i18n.HelpBoard4),
		h("h l  j k", i18n.HelpBoard5),
		h("H L  J K", i18n.HelpBoard6),
		h("a o O  A", i18n.HelpBoard7),
		h("⏎ i  x  dd  /", i18n.HelpBoard8),
		h("r  < >  za", i18n.HelpBoard9),
		h("gh  u ⌃r", i18n.HelpBoard10),
		hk(i18n.HelpBoard11Keys, i18n.HelpBoard11),
		hk(i18n.HelpBoard12Keys, i18n.HelpBoard12),
		hk(i18n.HelpBoard13Keys, i18n.HelpBoard13),
		hk(i18n.HelpBoard14Keys, i18n.HelpBoard14),
		hk(i18n.HelpBoard15Keys, i18n.HelpBoard15),
	}},
	{i18n.HelpSecApp, []helpRow{
		h("space", i18n.HelpApp1),
		h("space ;", i18n.HelpApp2),
		h("[  ]", i18n.HelpApp3),
		h("g1–9", i18n.HelpApp4),
		h("gb", i18n.HelpApp5),
		h("gs", i18n.HelpApp6),
		h("ga", i18n.HelpApp7),
		h(",", i18n.HelpApp8),
		h("?", i18n.HelpApp9),
		h("q", i18n.HelpApp10),
		hk(i18n.HelpApp11Keys, i18n.HelpApp11),
		h("⌃c", i18n.HelpApp12),
		h(":sair :qa", i18n.HelpApp13),
	}},
}

// keymapHelp is the reference card in the current language.
func keymapHelp() []keymapSection { return keymapHelpTable }

func helpLines(width int) []string {
	t := theme.Current
	head := lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	key := lipgloss.NewStyle().Foreground(t.Secondary).Bold(true)
	desc := lipgloss.NewStyle().Foreground(t.Text)
	var out []string
	for i, sec := range keymapHelp() {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, head.Render(i18n.T(sec.title)))
		for _, r := range sec.rows {
			out = append(out, "  "+key.Render(padRight(r.Keys(), 22))+desc.Render(truncate(i18n.T(r.desc), max(4, width-26))))
		}
	}
	return out
}

func (m Model) updateHelp(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := len(helpLines(60))
	switch msg.String() {
	case "q", "esc", "?", "ctrl+c":
		m.showHelp = false
	case "j", "down":
		m.helpScroll = clamp(m.helpScroll+1, 0, n-1)
	case "k", "up":
		m.helpScroll = clamp(m.helpScroll-1, 0, n-1)
	case "ctrl+d":
		m.helpScroll = clamp(m.helpScroll+10, 0, n-1)
	case "ctrl+u":
		m.helpScroll = clamp(m.helpScroll-10, 0, n-1)
	case "g":
		m.helpScroll = 0
	case "G":
		m.helpScroll = n - 1
	}
	return m, nil
}

func (m Model) renderHelp() string {
	t := theme.Current
	width := min(m.width-4, 64)
	lines := helpLines(width - 4)
	rows := max(4, m.contentHeight()-4)
	start := clamp(m.helpScroll, 0, max(0, len(lines)-rows))
	end := min(len(lines), start+rows)
	body := strings.Join(lines[start:end], "\n")
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Padding(0, 1).
		Width(width).
		Render(lipgloss.NewStyle().Foreground(t.TextDim).Render(i18n.T(i18n.HelpTitle)) + "\n" + body)
}
