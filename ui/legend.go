package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// Command legend (which-key style): one line above the status line with
// the keys that matter in the current context, and the completions
// while a chord (`g…`, `z…`) or a count is pending. Same item lists and
// priority order as the web client's legend.ts, terminal glyphs.
// Pure: legendFor decides what to show, fitLegend what fits.

// LegendContext is where the user is.
type LegendContext string

const (
	CtxPreview  LegendContext = "preview" // explorer: preview column focused
	CtxParent   LegendContext = "parent"  // explorer: parent column focused
	CtxReader   LegendContext = "reader"
	CtxVisual   LegendContext = "visual"
	CtxFilter   LegendContext = "filter"
	CtxPrompt   LegendContext = "prompt"
	CtxConfirm  LegendContext = "confirm"
	CtxPalette  LegendContext = "palette"
	CtxBooks    LegendContext = "books"
	CtxSettings LegendContext = "settings"
	// CtxSettingsEdit / CtxSettingsFind: typing a value / the `/` filter
	// on the settings screen.
	CtxSettingsEdit LegendContext = "settingsedit"
	CtxSettingsFind LegendContext = "settingsfind"
	// CtxSettingsStep / CtxSettingsAsk: the number stepper / a reset confirm.
	CtxSettingsStep LegendContext = "settingsstep"
	CtxSettingsAsk  LegendContext = "settingsask"
	CtxHelp         LegendContext = "help"
	CtxDetails      LegendContext = "details"
	CtxHome         LegendContext = "home"
	CtxStart        LegendContext = "start" // Início
	// Part 2 (notes workspace)
	CtxEditor  LegendContext = "editor" // built-in editor, normal mode
	CtxInsert  LegendContext = "insert"
	CtxCmdline LegendContext = "cmdline"
	CtxBoard   LegendContext = "board" // board Edit mode
	// CtxBoardRead: a board in Reading (read-only).
	CtxBoardRead LegendContext = "boardread"
	CtxCanvas    LegendContext = "canvas"
	CtxWindow    LegendContext = "window" // Ctrl-w pending
	CtxFloat     LegendContext = "float"  // floating explorer (list column)
	CtxHover     LegendContext = "hover"
	CtxCard      LegendContext = "card" // a board card's / canvas node's detail card
	CtxAccounts  LegendContext = "accounts"
	CtxLogin     LegendContext = "login" // sign-in card
	CtxClone     LegendContext = "clone" // clone / link-folder card
	CtxSplitPre  LegendContext = "splitpreview"
	// CtxReadVisual: a visual selection in the reader / preview.
	CtxReadVisual LegendContext = "readvisual"
	// CtxCalendar: the Calendário / Agenda pane; CtxProject: the project
	// note view (SPEC-KEYMAP §4.4, §4.5).
	CtxCalendar LegendContext = "calendar"
	CtxProject  LegendContext = "project"
	// CtxFolderStyle: the folder style picker (SPEC-CORES-TIPOS §7.5).
	CtxFolderStyle LegendContext = "folderstyle"
)

var legendNoteG = []LegendItem{
	{"gg", i18n.LgTop}, {"gf", i18n.LgFollowLink}, {"gx", i18n.LgOpenURLDiagram}, {"gb", i18n.LgBooks}, {"gs", i18n.LgSyncDetails}, {"ga", i18n.LgAccounts},
}

var legendNoteZ = []LegendItem{{"zv", i18n.LgNextView}}

// legendWindow is the Ctrl-w which-key list (SPEC-PARTE2 §3).
var legendWindow = []LegendItem{
	{"v", i18n.LgVSplit}, {"s", i18n.LgHSplit}, {"q", i18n.LgClosePane}, {"o", i18n.LgOnlyThis},
	{"h j k l", i18n.LgMove}, {"w p", i18n.LgNextPrev}, {"f F", i18n.LgLinkInSplit}, {"z", i18n.LgZoom}, {"=", i18n.LgEqualise},
}

// LegendItem is one "keys label" pair.
type LegendItem struct {
	Keys  string
	Label i18n.Key // translated at display time (Text)
}

// Text is the label in the current language.
func (it LegendItem) Text() string { return i18n.T(it.Label) }

var legendG = []LegendItem{
	{"gg", i18n.LgTop}, {"ge", i18n.LgBottom}, {"gh", i18n.LgBookRoot}, {"gb", i18n.LgBooks},
	{"gs", i18n.LgSyncDetails}, {"ga", i18n.LgAccounts}, {"g1–9", i18n.LgBookN},
}

var legendZ = []LegendItem{
	{"zp", i18n.LgPreview}, {"zh", i18n.LgBookRoot},
}

// legendFor returns the items for ctx with pending input (a chord
// prefix and/or a count), in priority order.
func legendFor(ctx LegendContext, pending string) []LegendItem {
	count, chord := splitCount(pending)
	switch ctx {
	case CtxFloat, CtxPreview, CtxParent:
		switch chord {
		case "g":
			return legendG
		case "z":
			return legendZ
		}
		if count != "" {
			return []LegendItem{{count + "j", i18n.LgDown}, {count + "k", i18n.LgUp}, {"Esc", i18n.LgCancel}}
		}
	}
	switch ctx {
	case CtxReader, CtxBoard, CtxBoardRead, CtxCanvas:
		switch chord {
		case "g":
			return legendNoteG
		case "z":
			return legendNoteZ
		}
	}
	switch ctx {
	case CtxFolderStyle:
		return folderPickLegend
	case CtxWindow:
		return legendWindow
	case CtxEditor:
		return []LegendItem{
			{"i a o", i18n.LgInsert}, {"v V ⌃v", i18n.LgVisual}, {":w", i18n.LgSave}, {":q", i18n.LgReader}, {"u ⌃r", i18n.LgUndoRedo},
			{"gf ⏎", i18n.LgFollowLink}, {"K", i18n.LgLinkCard}, {"-", i18n.LgExplorer}, {"⌃w", i18n.LgPanes}, {":edit!", i18n.LgEditorEnv},
			{":preview", i18n.LgSplitPreview}, {"zv", i18n.LgNextView}, {"/ n", i18n.LgSearch}, {". ", i18n.LgRepeat},
		}
	case CtxInsert:
		return []LegendItem{{"Esc", i18n.LgNormal}, {"⌃w", i18n.LgDeleteWord}, {"⌃r x", i18n.LgInsertRegister}, {"⌃t ⌃d", i18n.LgIndent}}
	case CtxCmdline:
		return []LegendItem{{"⏎", i18n.LgRun}, {"Esc", i18n.LgCancel}, {"↑ ↓", i18n.LgHistory}, {"⌃r x", i18n.LgRegister}}
	case CtxBoard:
		return []LegendItem{
			{"h l", i18n.LgLane}, {"j k", i18n.LgCard}, {"H L", i18n.LgMoveLR}, {"J K", i18n.LgMoveUD}, {"a o O", i18n.LgNewCard},
			{"⏎ i", i18n.LgEditCard}, {"x", i18n.QvLgAdvance}, {"dd", i18n.LgDelete}, {"A", i18n.LgNewLane}, {"r", i18n.LgRenameLane},
			{"< >", i18n.LgMoveLane}, {"gh", i18n.LgDetails}, {"za", i18n.LgFoldLane}, {"/", i18n.LgFilter}, {"u ⌃r", i18n.LgUndoRedo},
			{"Esc q", i18n.LgReading}, {"zv", i18n.LgSource}, {"-", i18n.LgExplorer}, {"⌃w", i18n.LgPanes},
		}
	case CtxBoardRead:
		return []LegendItem{
			{"h l", i18n.LgLane}, {"j k", i18n.LgCard}, {"⏎ gh", i18n.LgDetailsLink}, {"H L J K", i18n.LgMoveCard},
			{"x", i18n.QvLgAdvance}, {"X", i18n.QvLgCancelTask}, {"Tab", i18n.QvLgPanel}, {"u ⌃r", i18n.LgUndoRedo}, {"i e", i18n.LgEditBoard}, {"za", i18n.LgFoldLane}, {"/", i18n.LgFilter}, {"zv", i18n.LgEditSource},
			{"-", i18n.LgExplorer}, {"⌃w", i18n.LgPanes}, {"q", i18n.LgClose},
		}
	case CtxCanvas:
		return []LegendItem{
			{"Tab hjkl", i18n.LgNode}, {"←↓↑→", i18n.LgPan}, {"+ _", i18n.LgZoom}, {"0", i18n.LgFit}, {"⏎ gf", i18n.LgOpen},
			{"K", i18n.LgCard}, {"Esc", i18n.LgDeselect}, {"gO", i18n.LgOutline}, {"⌃w f", i18n.LgInSplit}, {"gx", i18n.LgOpenLink},
			{"zv", i18n.LgJSONSource}, {"i", i18n.LgEditAppWeb}, {"-", i18n.LgExplorer}, {"⌃w", i18n.LgPanes}, {"q", i18n.LgClose},
		}
	case CtxFloat:
		return []LegendItem{
			{"⏎", i18n.LgOpenHere}, {"⌃v ⌃s", i18n.LgOpenInSplit}, {"j k", i18n.LgMove}, {"h l", i18n.LgFolder},
			{"Esc q", i18n.LgClose}, {"/", i18n.LgFilter}, {"a", i18n.LgNew}, {"r", i18n.LgRename}, {"d", i18n.LgDelete},
			{"e i", i18n.LgEdit}, {"y p", i18n.LgCopy}, {"m", i18n.LgMove}, {"gb", i18n.LgBooks}, {"space", i18n.LgCommands},
			{"?", i18n.LgKeys}, {"gg G", i18n.LgTopEnd}, {"H L", i18n.LgHistory}, {"zp", i18n.LgPreviewCol},
			{"⌃d ⌃u", i18n.LgHalfPage}, {".", i18n.LgHidden}, {"R", i18n.LgRefresh}, {"[ ]", i18n.LgPrevNextBook},
			{"⌃h ⌃l", i18n.LgPanes}, {"gs", i18n.LgSync}, {",", i18n.LgSettings},
		}
	case CtxCard:
		return []LegendItem{{"x", i18n.LgDone}, {"i", i18n.LgEdit}, {"⏎ o", i18n.LgOpenLink}, {"j k", i18n.LgScroll}, {"Esc q", i18n.LgClose}}
	case CtxHover:
		return []LegendItem{{"⏎", i18n.LgOpen}, {"⌃w f", i18n.LgOpenInSplit}, {"j k", i18n.LgScroll}, {"Esc", i18n.LgClose}}
	case CtxAccounts:
		return []LegendItem{{"j k", i18n.LgMove}, {"⏎", i18n.LgSignInOpen}, {"a", i18n.LgAddServer}, {"n", i18n.LgNewAccount},
			{"s", i18n.LgSignOutHere}, {"S", i18n.LgSignOutMac}, {"v", i18n.LgLinkLumiApp},
			{"d D", i18n.LgRemoveAccountServer}, {"c L", i18n.LgCloneLinkBookFolder}, {"r", i18n.LgCheckServer},
			{"w", i18n.LgWebAddress}, {"b", i18n.LgBooks}, {"Esc", i18n.LgBack}}
	case CtxLogin:
		return []LegendItem{{"⏎", i18n.LgSignIn}, {"Tab ⇧Tab", i18n.LgField}, {"⌃t", i18n.LgShowHidePassword}, {"Esc", i18n.LgCancel}}
	case CtxClone:
		return []LegendItem{{"⏎", i18n.LgConfirm}, {"Esc", i18n.LgCancel}, {"⌃u", i18n.LgClear}}
	case CtxSplitPre:
		return []LegendItem{
			{"h j k l", i18n.LgCursor}, {"w b e", i18n.LgWord}, {"v V", i18n.LgSelect}, {"y yy", i18n.LgCopy}, {"⏎ gf", i18n.LgFollowLink},
			{"Tab", i18n.LgNextLink}, {"/ n", i18n.LgSearch}, {"q Esc ⌃h", i18n.LgBackToEditor},
		}
	case CtxParent:
		return []LegendItem{
			{"j k", i18n.LgMove}, {"l ⏎", i18n.LgEnter}, {"h", i18n.LgUp}, {"⌃l Esc", i18n.LgList},
			{"space", i18n.LgCommands}, {"?", i18n.LgKeys},
		}
	case CtxPreview:
		return []LegendItem{
			{"j k", i18n.LgScroll}, {"⌃d ⌃u", i18n.LgHalfPage}, {"gg G", i18n.LgTopEnd}, {"⏎ l", i18n.LgOpen},
			{"e i", i18n.LgEdit}, {"⌃h Esc", i18n.LgList}, {"space", i18n.LgCommands}, {"?", i18n.LgKeys},
		}
	case CtxReader:
		return []LegendItem{
			{"h j k l", i18n.LgCursor}, {"v V ⌃v", i18n.LgSelect}, {"y yy", i18n.LgCopy}, {"⏎ gf", i18n.LgFollowLink},
			{"Tab", i18n.LgNextLink}, {"K", i18n.LgLinkCard}, {"x", i18n.LgToggleTask}, {"i", i18n.LgEdit}, {"-", i18n.LgExplorer},
			{"/ n", i18n.LgSearch}, {"w b e", i18n.LgWord}, {"gg G", i18n.LgTopEnd}, {"d u", i18n.LgHalfPage}, {"q", i18n.LgClose},
			{"⌃w f F", i18n.LgLinkInSplit}, {"gx", i18n.LgOpenURL}, {"E", i18n.LgOtherEditor}, {"zv", i18n.LgNextView},
			{"⌃w", i18n.LgPanes}, {"space", i18n.LgCommands}, {"?", i18n.LgKeys}, {"[ ]", i18n.LgPrevNextBook}, {",", i18n.LgSettings},
		}
	case CtxReadVisual:
		return []LegendItem{{"y", i18n.LgCopy}, {"h j k l", i18n.LgExtend}, {"w b e", i18n.LgWord}, {"o", i18n.LgOtherEnd}, {"Esc", i18n.LgCancel}}
	case CtxVisual:
		return []LegendItem{{"y", i18n.LgCopy}, {"h j k l", i18n.LgExtend}, {"w b e", i18n.LgWord}, {"Esc", i18n.LgNormal}}
	case CtxFilter:
		return []LegendItem{{"⏎", i18n.LgKeepFilter}, {"↑ ↓", i18n.LgMove}, {"Esc", i18n.LgClear}, {"n N", i18n.LgNextPrevAfterEnter}}
	case CtxPrompt:
		return []LegendItem{{"⏎", i18n.LgConfirm}, {"Esc", i18n.LgCancel}, {"a/b/name", i18n.LgInFolders}, {"dir/", i18n.LgFolder}, {"/x", i18n.LgFromRoot}}
	case CtxConfirm:
		return []LegendItem{{"y ⏎", i18n.LgConfirm}, {"n Esc", i18n.LgCancel}}
	case CtxPalette:
		return []LegendItem{{"↑ ↓ ⌃n ⌃p", i18n.LgSelect}, {"⏎", i18n.LgRun}, {"Esc", i18n.LgClose}, {`: / "`, i18n.LgBarPrefixes}, {"Tab", i18n.LgBarComplete}, {"⌫", i18n.LgBarLeave}}
	case CtxBooks:
		// the book switcher (switcher.go), pt-BR like the web's
		return []LegendItem{
			{"j k", i18n.LgMove}, {"⏎", i18n.LgOpen}, {"Tab", i18n.LgListTab}, {"/", i18n.LgFilter}, {"Esc", i18n.LgClose},
			{"g1–9", i18n.LgBookN}, {"[ ]", i18n.LgPrevNext}, {"a", i18n.LgNewBook}, {"f F", i18n.LgHints},
			{"c L", i18n.LgCloneLinkFolder}, {"J K", i18n.LgOrder}, {"gg G", i18n.LgTopEnd}, {"q", i18n.LgCloseList},
		}
	case CtxSettings:
		return []LegendItem{
			{"l", i18n.LgSetChange}, {"u", i18n.LgUndo}, {"R", i18n.LgDefault}, {"/", i18n.LgSearch}, {"Tab", i18n.LgScope},
			{"j k", i18n.LgMove}, {"h", i18n.LgSection}, {"Esc", i18n.LgClose},
		}
	case CtxSettingsStep:
		return []LegendItem{{"h l - +", i18n.LgSetStep}, {"H L", i18n.LgSetStep}, {"⏎ Esc", i18n.LgClose}}
	case CtxSettingsAsk:
		return []LegendItem{{"y ⏎", i18n.LgSetConfirmReset}, {"n Esc", i18n.LgCancel}}
	case CtxSettingsEdit:
		return []LegendItem{{"⏎", i18n.LgSave}, {"Esc", i18n.LgCancel}, {"⌃u", i18n.LgClearAll}, {"⌃w", i18n.LgDeleteWord}}
	case CtxSettingsFind:
		return []LegendItem{{"⏎", i18n.LgKeepFilter}, {"↑ ↓", i18n.LgMove}, {"Esc", i18n.LgClear}}
	case CtxHelp:
		return []LegendItem{{"j k", i18n.LgScroll}, {"q Esc ?", i18n.LgClose}}
	case CtxDetails:
		return []LegendItem{{"any key", i18n.LgClose}}
	case CtxStart:
		return []LegendItem{
			{"q", i18n.LgQuit}, {"Esc", i18n.LgBook},
			{"j k", i18n.LgMove}, {"Tab", i18n.LgSection}, {"⏎ l", i18n.LgOpen}, {"x", i18n.LgCheck}, {"/", i18n.LgFilter},
			{"b", i18n.LgBookRecents}, {"o", i18n.LgOpenInSplit}, {"f F", i18n.LgHints}, {"m", i18n.LgMenu}, {"gS", i18n.LgStatus},
			{"gb", i18n.LgBooks}, {"gg G", i18n.LgTopEnd}, {"⌃d ⌃u", i18n.LgHalfPage},
			{"a", i18n.LgNewNote}, {"space", i18n.LgCommands},
		}
	case CtxCalendar:
		return []LegendItem{
			{"h l", i18n.LgDay}, {"j k", i18n.LgWeekHour}, {"H L", i18n.LgMonthWeek}, {"t", i18n.LgToday}, {"m w d", i18n.LgMonthWeekDay},
			{"Tab", i18n.LgItem}, {"⏎", i18n.LgOpen}, {"o", i18n.LgBeside}, {"a", i18n.LgNewTask}, {"x", i18n.LgDone},
			{"> <", i18n.LgPlusMinusDay}, {"+ -", i18n.LgPlusMinus15}, {"/", i18n.LgFilter}, {"b", i18n.LgAllBooks}, {"z", i18n.Lg24h},
			{"f F", i18n.LgHints}, {"q", i18n.LgClose}, {"?", i18n.LgKeys},
		}
	case CtxProject:
		return []LegendItem{
			{"1–6", i18n.LgTabs}, {"]v [v", i18n.LgTab}, {"j k", i18n.LgMove}, {"⏎ o", i18n.LgOpen}, {"x", i18n.LgDone}, {"e", i18n.LgEdit},
			{"a", i18n.LgAdd}, {"dd", i18n.LgArchive}, {"H L J K", i18n.LgMoveCard}, {"p P", i18n.LgPlan}, {"gS", i18n.LgStatus},
			{"u ⌃r .", i18n.LgUndoRedoRepeat}, {":", i18n.LgCommands}, {"/", i18n.LgFilter}, {"V", i18n.LgSelect},
			{"yy", i18n.LgCopyLink}, {"q", i18n.LgNote}, {"?", i18n.LgKeys},
		}
	case CtxHome:
		return []LegendItem{
			{"-", i18n.LgExplorer}, {"q", i18n.LgHomeQQuits}, {"gb", i18n.LgBooks}, {"/", i18n.LgSearch},
			{"space", i18n.LgCommands}, {"?", i18n.LgKeys}, {",", i18n.LgSettings},
		}
	}
	return nil
}

// splitCount separates a leading count from a chord ("12g" → "12","g").
func splitCount(p string) (count, chord string) {
	i := 0
	for i < len(p) && p[i] >= '0' && p[i] <= '9' {
		i++
	}
	return p[:i], p[i:]
}

// fitLegend picks which items fit on one line: greedy in priority
// order (a wide item that does not fit is skipped, smaller later ones
// may still fit), result in priority order. When something is left
// out, `reserve` columns stay free for the overflow marker.
func fitLegend(widths []int, available, gap, reserve int) (shown []int, overflow bool) {
	total := 0
	for i, w := range widths {
		total += w
		if i > 0 {
			total += gap
		}
	}
	if total <= available {
		for i := range widths {
			shown = append(shown, i)
		}
		return shown, false
	}
	room := available - reserve - gap
	used := 0
	for i, w := range widths {
		need := w
		if len(shown) > 0 {
			need += gap
		}
		if used+need <= room {
			shown = append(shown, i)
			used += need
		}
	}
	return shown, len(shown) < len(widths)
}

func legendItemWidth(it LegendItem) int {
	return runewidth.StringWidth(it.Keys) + 1 + runewidth.StringWidth(it.Text())
}

// renderLegendLine renders items into exactly width columns.
func renderLegendLine(items []LegendItem, width int) string {
	const gap = 3
	widths := make([]int, len(items))
	for i, it := range items {
		widths[i] = legendItemWidth(it)
	}
	avail := width - 2
	shown, overflow := fitLegend(widths, avail, gap, 2)
	keyStyle := lipgloss.NewStyle().Foreground(secondaryColor).Bold(true)
	descStyle := lipgloss.NewStyle().Foreground(mutedColor)
	var parts []string
	for _, i := range shown {
		parts = append(parts, keyStyle.Render(items[i].Keys)+" "+descStyle.Render(items[i].Text()))
	}
	line := " " + strings.Join(parts, strings.Repeat(" ", gap))
	if overflow {
		line += strings.Repeat(" ", gap) + descStyle.Render("…")
	}
	return padVisual(line, width)
}

// padVisual pads (or cuts) an ANSI string to exactly width columns.
func padVisual(s string, width int) string {
	w := lipgloss.Width(s)
	if w > width {
		return truncateToVisualWidth(s, width)
	}
	return s + strings.Repeat(" ", width-w)
}
