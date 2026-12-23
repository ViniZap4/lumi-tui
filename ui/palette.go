package ui

import (
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
)

// Command palette (`Space Space`; `Space ;` for commands only): fuzzy
// over commands, books and every note of the book. Enter runs the pick.
// The prefix grammar, scopes, paths and full-text search live in bar.go.

type paletteKind int

const (
	palCommand paletteKind = iota
	palBook
	palNote
	palSetting // "Ajustes: <label>" (SPEC-SETTINGS §7.9)
	// the smart command bar (bar.go)
	palScope    // a scope row of `:`
	palFolder   // a folder row of `/`
	palHit      // a full-text hit of `"`
	palTheme    // a theme of the `tema` scope
	palJumpText // "Buscar «x» no texto" (§14.2)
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
	// bar rows: rel the book-relative path (`/`), line/text/ranges a hit
	rel    string
	line   int
	text   string
	ranges [][2]int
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
	{kind: palCommand, lk: i18n.PalIssueLinkAdd, detail: "issue link url commit pr vincular", id: "issue:link"},
	{kind: palCommand, lk: i18n.PalCreate, keys: "a", id: "create"},
	{kind: palCommand, lk: i18n.PalRename, keys: "r", id: "rename"},
	{kind: palCommand, lk: i18n.PalDelete, keys: "d", id: "delete"},
	{kind: palCommand, lk: i18n.PalFolderStyle, detail: "folder style estilo pasta cor ícone", keys: "s", id: "folder-style"},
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
	{kind: palCommand, lk: i18n.PalBooks, detail: "books livros trocar switch inicio", keys: "gb", id: "books"},
	{kind: palCommand, lk: i18n.PalNewBook, detail: "books.create new book livro criar", keys: "", id: "newbook"},
	{kind: palCommand, lk: i18n.PalLinkBook, detail: "books.link link server ligar servidor", keys: "", id: "linkbook"},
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
		out = append(out, paletteEntry{kind: palNote, label: termsafe.Name(n.Title), detail: termsafe.Name(filepath.ToSlash(filepath.Dir(rel))), id: p})
		return nil
	})
	return out
}

func (m Model) runPaletteEntry(e paletteEntry) (tea.Model, tea.Cmd) {
	switch e.kind {
	case palBook:
		i, _ := strconv.Atoi(e.id)
		return m.switchToBook(i)
	case palSetting:
		return m.runSettingEntry(strings.TrimPrefix(e.id, "set:"))
	case palFolder:
		return m.barOpenFolder(e.id)
	case palHit:
		return m.barOpenNote(e.id, e.line, "")
	case palTheme:
		return m.barApplyTheme(e.id)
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
