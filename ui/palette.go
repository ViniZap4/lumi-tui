package ui

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Command palette (`space`, or `:` for commands only): fuzzy over
// commands, books and every note of the book. Enter runs the pick.

type paletteKind int

const (
	palCommand paletteKind = iota
	palBook
	palNote
	palSetting // "Ajustes: <label>" (SPEC-SETTINGS §7.9)
)

type paletteEntry struct {
	kind   paletteKind
	label  string
	lk     i18n.Key // a command's label, translated by paletteResults
	alt    string   // the label in the other language (search only)
	detail string
	keys   string // shortcut shown at the right (commands)
	id     string // command id / book index / note path
	score  int
}

// paletteCommands is the command list (ids run by runCommand).
var paletteCommands = []paletteEntry{
	{kind: palCommand, lk: i18n.PalInicio, detail: "inicio home", keys: "␣gh :inicio", id: "inicio"},
	{kind: palCommand, lk: i18n.PalAgenda, detail: "agenda", keys: "␣da :agenda", id: "agenda"},
	{kind: palCommand, lk: i18n.PalCalendar, detail: "calendario calendar", keys: "␣dc :calendario", id: "calendar"},
	{kind: palCommand, lk: i18n.PalDaily, detail: "hoje daily diária", keys: "␣dh :hoje", id: "daily"},
	{kind: palCommand, lk: i18n.PalProjHome, detail: "projeto project", keys: "␣Pp :projeto", id: "proj:home"},
	{kind: palCommand, lk: i18n.PalProjBacklog, detail: "backlog projeto", keys: "␣Pb :backlog", id: "proj:backlog"},
	{kind: palCommand, lk: i18n.PalProjPlan, detail: "plan planejar sprint", keys: "␣Pl", id: "proj:plan"},
	{kind: palCommand, lk: i18n.PalProjSprint, detail: "sprint projeto", keys: "␣Ps :sprint", id: "proj:sprint"},
	{kind: palCommand, lk: i18n.PalProjRoadmap, detail: "roadmap projeto", keys: "␣Pr :roadmap", id: "proj:roadmap"},
	{kind: palCommand, lk: i18n.PalProjIssues, detail: "issues projeto", keys: "␣Pi :issues", id: "proj:issues"},
	{kind: palCommand, lk: i18n.PalProjReports, detail: "relatorios reports projeto", keys: "␣Pg :relatorios", id: "proj:reports"},
	{kind: palCommand, lk: i18n.PalNewProject, detail: "project new", keys: "␣np", id: "new:project"},
	{kind: palCommand, lk: i18n.PalNewSprint, detail: "sprint new", keys: "␣ns", id: "new:sprint"},
	{kind: palCommand, lk: i18n.PalNewMilestone, detail: "milestone new", keys: "␣nm", id: "new:milestone"},
	{kind: palCommand, lk: i18n.PalNewEpic, detail: "epic new", keys: "␣ne", id: "new:epic"},
	{kind: palCommand, lk: i18n.PalNewIssue, detail: "issue new", keys: "␣ni", id: "new:issue"},
	{kind: palCommand, lk: i18n.PalTemplateNew, detail: "template modelo new", keys: "␣nt", id: "template:new"},
	{kind: palCommand, lk: i18n.PalTemplateInsert, detail: "template modelo insert", keys: "␣it", id: "template:insert"},
	{kind: palCommand, lk: i18n.PalTaskPromote, detail: "task promote tarefa nota", keys: "␣tn", id: "task:promote"},
	{kind: palCommand, lk: i18n.PalTaskToggle, detail: "task toggle tarefa", keys: "␣tt gt", id: "task:toggle"},
	{kind: palCommand, lk: i18n.PalTaskStatus, detail: "task status", keys: "gS", id: "task:status"},
	{kind: palCommand, lk: i18n.PalCreate, keys: "a", id: "create"},
	{kind: palCommand, lk: i18n.PalRename, keys: "r", id: "rename"},
	{kind: palCommand, lk: i18n.PalDelete, keys: "d", id: "delete"},
	{kind: palCommand, lk: i18n.PalEdit, keys: "e i", id: "edit"},
	{kind: palCommand, lk: i18n.PalEditOther, keys: "E", id: "edit-other"},
	{kind: palCommand, lk: i18n.PalViewReader, keys: ":reader", id: "view-reader"},
	{kind: palCommand, lk: i18n.PalViewSource, keys: ":source", id: "view-source"},
	{kind: palCommand, lk: i18n.PalViewPreview, keys: ":preview", id: "view-preview"},
	{kind: palCommand, lk: i18n.PalViewBoard, keys: ":board", id: "view-board"},
	{kind: palCommand, lk: i18n.PalVsplit, keys: "⌃w v", id: "vsplit"},
	{kind: palCommand, lk: i18n.PalHsplit, keys: "⌃w s", id: "hsplit"},
	{kind: palCommand, lk: i18n.PalZoom, keys: "⌃w z :zoom", id: "zoom"},
	{kind: palCommand, lk: i18n.PalFloat, keys: "- :explore", id: "float"},
	{kind: palCommand, lk: i18n.PalLayout, keys: ":layout", id: "layout"},
	{kind: palCommand, lk: i18n.PalAccounts, keys: "ga", id: "accounts"},
	{kind: palCommand, lk: i18n.PalFilter, keys: "/", id: "filter"},
	{kind: palCommand, lk: i18n.PalSearch, keys: "", id: "search"},
	{kind: palCommand, lk: i18n.PalRefresh, keys: "R", id: "refresh"},
	{kind: palCommand, lk: i18n.PalPreview, keys: "zp", id: "preview"},
	{kind: palCommand, lk: i18n.PalHidden, keys: ".", id: "hidden"},
	{kind: palCommand, lk: i18n.PalLegend, keys: "", id: "legend"},
	{kind: palCommand, lk: i18n.PalZen, keys: "<leader>z :zen", id: "zen"},
	{kind: palCommand, lk: i18n.PalRoot, keys: "~", id: "root"},
	{kind: palCommand, lk: i18n.PalBooks, detail: "books livros trocar switch", keys: "gb", id: "books"},
	{kind: palCommand, lk: i18n.PalSync, keys: "gs", id: "sync"},
	{kind: palCommand, lk: i18n.PalPrevbook, keys: "[", id: "prevbook"},
	{kind: palCommand, lk: i18n.PalNextbook, keys: "]", id: "nextbook"},
	{kind: palCommand, lk: i18n.PalSettings, keys: ",", id: "settings"},
	{kind: palCommand, lk: i18n.PalHelp, keys: "?", id: "help"},
	{kind: palCommand, lk: i18n.PalQuit, keys: "q", id: "quit"},
}

// collectNotes walks the book for the palette (skipping dot dirs).
func collectNotes(root string) []paletteEntry {
	var out []paletteEntry
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || !filesystem.IsNoteFile(d.Name()) {
			return nil
		}
		n, _ := filesystem.ReadNote(p)
		if n == nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		out = append(out, paletteEntry{kind: palNote, label: n.Title, detail: filepath.ToSlash(filepath.Dir(rel)), id: p})
		return nil
	})
	return out
}

// paletteResults ranks every entry against the query. A query starting
// with ":" lists commands only.
func (m Model) paletteResults() []paletteEntry {
	q := m.paletteQuery
	cmdsOnly := strings.HasPrefix(q, ":")
	q = strings.TrimSpace(strings.TrimPrefix(q, ":"))
	var all []paletteEntry
	for _, c := range paletteCommands {
		c.label = i18n.T(c.lk)
		// the other language's label stays searchable
		c.alt = i18n.TIn(i18n.PtBR, c.lk)
		if i18n.IsPT() {
			c.alt = i18n.TIn(i18n.En, c.lk)
		}
		all = append(all, c)
	}
	if !cmdsOnly {
		if m.bookMgr != nil {
			for i, b := range m.bookMgr.Registry() {
				all = append(all, paletteEntry{kind: palBook, label: b.Name, detail: i18n.T(i18n.PalTagBook), id: strconv.Itoa(i)})
			}
		}
		all = append(all, m.paletteNotes...)
		all = append(all, m.paletteSettings...)
	}
	var out []paletteEntry
	for _, e := range all {
		s := fuzzyScore(q, e.label)
		if d := fuzzyScore(q, e.detail+"/"+e.label); d-5 > s {
			s = d - 5
		}
		if e.alt != "" {
			if a := fuzzyScore(q, e.alt); a-5 > s {
				s = a - 5
			}
		}
		if s < 0 {
			continue
		}
		e.score = s
		out = append(out, e)
	}
	if q != "" {
		sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	}
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}

func (m *Model) openPalette(prefix string) {
	m.showPalette = true
	m.paletteQuery = prefix
	m.paletteCursor = 0
	m.paletteSettings = m.settingsPaletteEntries()
	if prefix == "" {
		m.paletteNotes = collectNotes(m.rootDir)
	}
}

func (m Model) updatePalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	res := m.paletteResults()
	switch msg.String() {
	case "esc", "ctrl+c":
		m.showPalette = false
		return m, nil
	case "down", "ctrl+n", "ctrl+j", "tab":
		if len(res) > 0 {
			m.paletteCursor = (m.paletteCursor + 1) % len(res)
		}
		return m, nil
	case "up", "ctrl+p", "ctrl+k", "shift+tab":
		if len(res) > 0 {
			m.paletteCursor = (m.paletteCursor - 1 + len(res)) % len(res)
		}
		return m, nil
	case "enter":
		m.showPalette = false
		if m.paletteCursor >= len(res) {
			return m, nil
		}
		return m.runPaletteEntry(res[m.paletteCursor])
	}
	if v, ok := editLine(m.paletteQuery, msg); ok {
		if v == m.paletteQuery {
			return m, nil
		}
		if strings.HasPrefix(m.paletteQuery, ":") && !strings.HasPrefix(v, ":") && m.paletteNotes == nil {
			m.paletteNotes = collectNotes(m.rootDir)
		}
		// `Space ;`: a leading ";" turns the palette into lumi's command
		// line (":" is vim only, owner 2026-12-01).
		if m.paletteQuery == "" && v == ";" {
			v = ":"
		}
		// The Space leader tree (SPEC-KEYMAP §3.1): a fresh query that is
		// exactly a sequence runs it (`Space g h` → Início).
		if id, ok := leaderSequences[v]; ok {
			m.showPalette = false
			return m.runCommand(id)
		}
		m.paletteQuery = v
		m.paletteCursor = 0
	}
	return m, nil
}

func (m Model) runPaletteEntry(e paletteEntry) (tea.Model, tea.Cmd) {
	switch e.kind {
	case palBook:
		i, _ := strconv.Atoi(e.id)
		return m.switchToBook(i)
	case palSetting:
		return m.runSettingEntry(strings.TrimPrefix(e.id, "set:"))
	case palNote:
		dir := filepath.Dir(e.id)
		cmd := m.navigateTo(dir, 0)
		m.clearFilter()
		m.pendingSelect = e.id
		if n, _ := filesystem.ReadNote(e.id); n != nil {
			if m.floatExp {
				m.closeOverlay()
			}
			m.openNote(n)
		}
		return m, tea.Batch(cmd, m.shapeCmd())
	}
	return m.runCommand(e.id)
}

func (m Model) renderPalette() string {
	t := theme.Current
	width := min(m.width-4, 84)
	if width < 20 {
		width = m.width
	}
	inner := width - 4
	res := m.paletteResults()
	prompt := lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render("› ")
	q := lipgloss.NewStyle().Foreground(t.Text).Render(m.paletteQuery) + lipgloss.NewStyle().Foreground(t.Accent).Render("▏")
	var s strings.Builder
	s.WriteString(prompt + q + "\n")
	s.WriteString(lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", inner)) + "\n")
	rows := max(3, min(14, m.height-10))
	start := 0
	if m.paletteCursor >= rows {
		start = m.paletteCursor - rows + 1
	}
	tagW := 4
	for _, k := range []i18n.Key{i18n.PalTagCmd, i18n.PalTagBook, i18n.PalTagNote, i18n.PalTagSet} {
		tagW = max(tagW, lipgloss.Width(i18n.T(k)))
	}
	if len(res) == 0 {
		s.WriteString(lipgloss.NewStyle().Foreground(t.TextDim).Render("  " + i18n.T(i18n.PalNothing)))
	}
	for i := start; i < len(res) && i < start+rows; i++ {
		e := res[i]
		tag := padRight(i18n.T(map[paletteKind]i18n.Key{palCommand: i18n.PalTagCmd, palBook: i18n.PalTagBook, palNote: i18n.PalTagNote, palSetting: i18n.PalTagSet}[e.kind]), tagW)
		if e.kind == palNote {
			tag = padRight(kindOf(e.id).glyph()+" ", tagW)
		}
		right := e.keys
		if e.kind != palCommand {
			right = e.detail
			if right == "." {
				right = ""
			}
		}
		left := lipgloss.NewStyle().Foreground(t.TextDim).Render(tag) + "  " + e.label
		lw := tagW + 2 + lipgloss.Width(e.label)
		rw := lipgloss.Width(right)
		var line string
		if lw+rw+2 <= inner {
			line = left + strings.Repeat(" ", inner-lw-rw) + lipgloss.NewStyle().Foreground(t.TextDim).Render(right)
		} else {
			line = truncate(stripAnsi(left), inner)
		}
		if i == m.paletteCursor {
			line = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Bold(true).Render(padRight(stripAnsi(line), inner))
		}
		s.WriteString(line + "\n")
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Padding(0, 1).
		Width(width).
		Render(strings.TrimRight(s.String(), "\n"))
	return box
}
