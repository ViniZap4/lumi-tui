package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/theme"
)

// keymapSection is one block of the `?` overlay. The map mirrors the
// web client's keymap-help.ts and the Apple KeymapHelp (same keys,
// terminal glyphs).
type keymapSection struct {
	title string
	rows  [][2]string
}

var keymapHelp = []keymapSection{
	{"Início", [][2]string{
		{"␣gh  :inicio", "go to Início (books, recent notes, today)"},
		{"j k  5j  gg G", "move across Hoje, Recentes, Livros, Ações"},
		{"⌃d ⌃u  Tab ⇧Tab", "half page / next / previous section"},
		{"⏎ l  x", "open / check a Hoje item"},
		{"/  n N  Esc", "filter / next, previous match / clear"},
		{"b  o", "Recentes of one book (cycle; on Livros: that book) / open in a vsplit"},
		{"h  Esc", "clear the filter, then the book (Esc then leaves)"},
		{"Esc  q", "back to the book (its empty view: Esc comes back here)"},
		{"e i", "open (like ⏎)"},
		{"f  F", "hints: a label on every row (F: beside)"},
		{"m", "the row's menu (⏎ o n x s h a w t b, one letter each; n: the promoted note, t: into a note)"},
		{"gS", "status of a Hoje task / card (picker: symbol, ! ? * mark, 0 clears)"},
	}},
	{"Space leader (Space opens the palette; these run at once)", [][2]string{
		{"␣da ␣dc ␣dh ␣nd", "Agenda / Calendário / today's daily note"},
		{"␣Pp ␣Pb ␣Pl ␣Ps", "project: Projeto / Backlog / plan sprint / Sprint"},
		{"␣Pr ␣Pi ␣Pg  ␣Po…", "Roadmap / Issues / Relatórios · beside (vsplit)"},
		{"␣np ␣ns ␣nm ␣ne ␣ni", "new project / sprint / milestone / epic / issue"},
		{"␣nt", "new note from a template (picker with preview, then pasta/nome; the folder rule names it)"},
		{"␣it  ␣tn  ␣tt", "insert a template at the caret · the task on the line becomes a note · toggle it"},
		{":agenda :calendario :hoje", "also :projeto :backlog :sprint :roadmap :issues :relatorios"},
	}},
	{"Calendário / Agenda (in the pane; q shows the note again)", [][2]string{
		{"h l  3l", "previous / next day"},
		{"j k", "week (month) · hour (week, day) · item (agenda)"},
		{"H L  t", "month / week / day back, forward · today"},
		{"m w d", "month · week · day"},
		{"Tab ⇧Tab", "the cursor day's items"},
		{"⏎  o", "open the item (here / beside) · no item: the day, then its daily note"},
		{"a  x", "new task on the day (and hour) · done"},
		{"> <  2>", "reschedule ±1 day (date.set)"},
		{"+ -", "±15 min"},
		{"/  b  z", "filter · every book · 24 h"},
		{"f  F", "hints: a label on every item (F: beside)"},
	}},
	{"Project view (project.md in Reading)", [][2]string{
		{"1–6  ]v [v", "Projeto · Backlog · Sprint · Roadmap · Issues · Relatórios"},
		{"j k  7j 71j  gg G", "rows (a count starts with 7–9)"},
		{"⏎ o  yy", "open here / beside · copy a link"},
		{"x  e  a  dd", "done (Complete lane / back) · edit · add · archive (y/n)"},
		{"V  gS", "select · status (the workflow lanes)"},
		{"u ⌃r .", "undo · redo · repeat"},
		{":", "sprint close · sprint new [nome] · issue new <título> · plan · roadmap months|weeks"},
		{"Backlog / Sprint", "h l lane · H J K L move (issue.move) · p P plan into active / next sprint"},
		{"Roadmap", "h l move dates · H L the end · + - zoom · t today"},
		{"Issues", "h l column · ⏎ e edit cell · s S sort · gr group"},
		{"Relatórios", "h l chart · t table"},
		{"f  F", "hints: a label on every row / card (F: beside)"},
		{"q", "show the note (zv / :reader too)"},
	}},
	{"Navigate (floating explorer)", [][2]string{
		{"- <leader>e :explore", "open it (also ≡ notas, palette)"},
		{"⏎  ⌃v  ⌃s", "open here / vertical / horizontal split"},
		{"Esc  q", "close (click outside too)"},
		{"gb  h at book root", "book switcher: drops from the chip (first row; a click too)"},
		{"switcher: type  ⏎  Tab", "filter books or accounts · open · go to the list"},
		{"switcher list: q a c L f", "close · Novo livro · clone / link a folder · hints"},
		{"[  ]", "previous / next book"},
		{"<leader>z  :zen", "Modo zen: no legend / status line (shown while a key is pending)"},
	}},
	{"Explore", [][2]string{
		{"j k  ↓ ↑", "move"},
		{"h  ←  backspace", "up a folder"},
		{"l  →  ⏎", "open / enter"},
		{"gg  G", "top / bottom"},
		{"⌃d ⌃u", "half page"},
		{"5j  12k", "count"},
		{"H  L", "folder history"},
		{"~  gh  zh", "book root"},
		{"/", "filter in place"},
		{"n  N", "next / prev match"},
		{"Esc", "clear filter / close"},
	}},
	{"Files", [][2]string{
		{"a", "new note (a/b/name, dir/)"},
		{"r", "rename / move (dir/name, file.md)"},
		{"d", "delete (confirm y)"},
		{"y  p", "yank / paste copy"},
		{"m", "move with picker"},
		{".", "show hidden"},
		{"zp", "preview column"},
		{"R", "refresh"},
	}},
	{"Panes", [][2]string{
		{"⌃h  ⌃l", "focus parent / list / preview"},
		{"⌃j  ⌃k", "scroll the preview"},
		{"mouse", "click select · double-click open · wheel scroll"},
	}},
	{"Note (reader: read-only vim cursor)", [][2]string{
		{"h j k l  w b e  0 ^ $", "move the cursor (counts: 5j 3w)"},
		{"gg  G  { }  ⌃e ⌃y", "top / bottom · paragraph · scroll a line"},
		{"⌃d ⌃u  d u  ⌃f ⌃b", "half / full page"},
		{"/ ?  n N  * #", "search (moves the cursor)"},
		{"v  V  ⌃v", "select characters / lines / block"},
		{"y  yy  yw  Y", "copy to the clipboard (OSC 52 fallback)"},
		{"p x d c …", "refused: the reader is read-only (E21)"},
		{"⏎  gf", "follow the link under the cursor"},
		{"⌃w f  ⌃w F  S s", "follow it in a vertical / horizontal split"},
		{"gx", "open the external link in the browser · on a mermaid diagram: the note in the app / web"},
		{"Tab ⇧Tab", "cursor to the next / previous link"},
		{"K", "link card (j/k scroll, ⏎ open, ⌃w f split)"},
		{"⏎  x on a task", "toggle the checkbox (saved)"},
		{"i  E", "edit (default editor / the other one)"},
		{"zv", "next view: reader → source → source+preview"},
		{"q", "close the pane (the last one: home)"},
		{"-", "floating explorer"},
		{"mouse", "click: cursor · on a link: follow (ctrl: split)"},
	}},
	{"Editor (built-in vim)", [][2]string{
		{"gt  gS", "toggle the task on the line · its status picker"},
		{"i a o I A O  R", "insert / replace"},
		{"v V ⌃v", "visual char / line / block (I A c r)"},
		{"d c y > < g~ gu gU", "operators + motions / text objects"},
		{"iw aw i\" a( ip …", "text objects"},
		{"\"a \"+ ⌃r", "registers (+ = clipboard, OSC 52)"},
		{".  u  ⌃r  q @", "repeat · undo / redo · macros"},
		{"/ ? n N * #", "search"},
		{":w :q :wq :x", "save (also autosaves) · leave"},
		{":s/a/b/g  :%s", "substitute with ranges"},
		{":edit!  :ext", "open in $EDITOR"},
		{":preview :reader", "views · :vs :sp :only"},
		{"jj (Settings)", "escape sequences · ~/.config/lumi/vimrc"},
	}},
	{"Panes and links", [][2]string{
		{"⌃w v  ⌃w s", "split vertical / horizontal"},
		{"⌃w q  ⌃w o  ⌃w =", "close · only · equalise"},
		{"⌃h ⌃j ⌃k ⌃l  ⌃w hjkl", "move between panes"},
		{"⌃w w  ⌃w p", "next / previous pane"},
		{"⌃w f  ⌃w F", "open link in a vertical / horizontal split"},
		{"⌃w z  :zoom", "zoom the pane / restore the layout"},
		{"⤢ · double-click header", "zoom with the mouse"},
		{"ctrl/alt-click", "open link in a split"},
		{"⌃l (source+preview)", "read the preview with a cursor (Esc back)"},
	}},
	{"Board and canvas (Reading | Edit | Source)", [][2]string{
		{"Reading (default)", "h l j k Tab, / filter, ⏎ K details or the card's link; H L J and Shift-arrows move, x done"},
		{"i e  ·  Esc q", "board Edit · back to Reading"},
		{"zv  :reader :board :source", "Reading → Edit → Source"},
		{"canvas i", "Edit is in the app / web (zv: JSON source)"},
		{"h l  j k", "column / card"},
		{"H L  J K", "move card"},
		{"a o O  A", "new card (end · below · above) · new column"},
		{"⏎ i  x  dd  /", "edit · done · delete · filter"},
		{"r  < >  za", "rename · move · fold the column"},
		{"gh  u ⌃r", "card details · undo / redo"},
		{"o (Reading)", "card link in a vsplit"},
		{"project boards", "a o new issue · H L J K issue.move (status follows) · ⏎ opens the issue · gp project"},
		{"canvas: Tab  h j k l", "next node · nearest node that way (Esc: hjkl pan)"},
		{"canvas: arrows  + _  0", "pan · zoom (zi zo) · fit (zf); zz centres the node"},
		{"canvas: ⏎ K gO", "open / frame the group · node card · outline"},
	}},
	{"App", [][2]string{
		{"space", "command palette"},
		{"space ;", "command line (: is vim only)"},
		{"[  ]", "previous / next book"},
		{"g1–9", "book by number"},
		{"gb", "book switcher (the chip, first row)"},
		{"gs", "sync details"},
		{"ga", "accounts and servers"},
		{",", "settings"},
		{"?", "this help"},
		{"q", "back one level: note → explorer → book → Início"},
		{"q (Início)", "quit lumi (saves everything)"},
		{"⌃c", "quit from anywhere (saves everything)"},
		{":sair :qa", "quit lumi"},
	}},
}

func helpLines(width int) []string {
	t := theme.Current
	head := lipgloss.NewStyle().Foreground(t.Primary).Bold(true)
	key := lipgloss.NewStyle().Foreground(t.Secondary).Bold(true)
	desc := lipgloss.NewStyle().Foreground(t.Text)
	var out []string
	for i, sec := range keymapHelp {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, head.Render(sec.title))
		for _, r := range sec.rows {
			out = append(out, "  "+key.Render(padRight(r[0], 22))+desc.Render(truncate(r[1], max(4, width-26))))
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
		Render(lipgloss.NewStyle().Foreground(t.TextDim).Render("keys") + "\n" + body)
}
