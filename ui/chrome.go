package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/vim"
)

// Screen chrome shared by every view:
//
//	┌ body (contentHeight rows) ─────────────────────────────┐
//	│ legend: context keys / which-key / prompt / confirm    │  (optional)
//	│ status: mode · path · position        book state · n   │
//	└────────────────────────────────────────────────────────┘

// legendVisible: the legend row is shown when enabled, and always while
// a prompt, a confirmation or the filter needs the line. In zen it shows
// only while input is in flight (zen.go).
func (m Model) legendVisible() bool {
	if m.zen {
		return m.zenReveal()
	}
	if m.sheetCarriesLegend() {
		return false // the full-height sheet takes the row instead
	}
	return m.legendOn || m.showInput || m.showConfirm || m.filterTyping || m.legendContext() == CtxFilter
}

// sheetCarriesLegend: the explorer is the full-height sheet (a small
// terminal) and its footer carries the legend, so the legend row would
// be blank: the sheet grows over it instead of wasting a row.
func (m Model) sheetCarriesLegend() bool {
	return m.floatExp && m.isSheet() && m.viewMode != ViewConfig && m.acct == nil && !m.showPalette && !m.showHelp &&
		!m.showInput && !m.showConfirm && !m.filterTyping && m.legendContext() != CtxCmdline
}

func (m Model) statusVisible() bool { return !m.zen || m.zenReveal() }

// bottomRows is how many rows the chrome takes (none in zen: revealed
// chrome is drawn over the body, so the text never reflows).
func (m Model) bottomRows() int {
	if m.zen {
		return 0
	}
	n := 0
	if m.legendVisible() {
		n++
	}
	if m.statusVisible() {
		n++
	}
	return n
}

// contentHeight is the body height.
func (m Model) contentHeight() int { return max(1, m.height-m.bottomRows()-m.topRows()) }

// legendContext resolves where the user is for the legend.
func (m Model) legendContext() LegendContext {
	switch {
	case m.showConfirm:
		return CtxConfirm
	case m.showInput:
		return CtxPrompt
	case m.showPalette:
		return CtxPalette
	case m.showHelp:
		return CtxHelp
	case m.showBookDetails:
		return CtxDetails
	case m.acct != nil && m.acct.form != nil:
		return CtxLogin
	case m.acct != nil:
		return CtxAccounts
	case m.clone != nil:
		return CtxClone
	case m.fsPick != nil:
		return CtxFolderStyle
	case m.filterTyping,
		!m.floatExp && m.viewMode == ViewStart && m.start != nil && m.start.typing:
		return CtxFilter
	case m.viewMode == ViewConfig && m.set.editing:
		return CtxSettingsEdit
	case m.viewMode == ViewConfig && m.set.filtering:
		return CtxSettingsFind
	case m.viewMode == ViewConfig && m.set.stepper:
		return CtxSettingsStep
	case m.viewMode == ViewConfig && m.set.confirm != nil:
		return CtxSettingsAsk
	case m.viewMode == ViewConfig:
		return CtxSettings
	case m.floatExp:
		switch m.pane {
		case PaneParent:
			return CtxParent
		case PanePreview:
			return CtxPreview
		}
		return CtxFloat
	}
	if m.viewMode == ViewSolo {
		return CtxCalendar
	}
	if m.viewMode == ViewFullNote && m.ws != nil && m.ws.focus != nil {
		p := m.ws.focus
		switch {
		case m.hover != nil && m.hover.inline != nil:
			return CtxCard
		case m.hover != nil:
			return CtxHover
		case m.winPending:
			return CtxWindow
		case p.cal != nil:
			return CtxCalendar
		case p.proj != nil || p.p2 != nil:
			return CtxProject
		}
		switch p.view {
		case viewBoard:
			if !p.bedit {
				return CtxBoardRead
			}
			return CtxBoard
		case viewCanvas:
			return CtxCanvas
		case viewSource, viewSplit:
			if p.view == viewSplit && p.previewFocus {
				return proseCtx(m.focusEngine(), CtxSplitPre)
			}
			switch e := p.buf.eng; {
			case e.Mode() == vim.ModeInsert || e.Mode() == vim.ModeReplace:
				return CtxInsert
			case e.Mode() == vim.ModeCmdline:
				return CtxCmdline
			case e.Mode().IsVisual():
				return CtxVisual
			}
			return CtxEditor
		}
		return proseCtx(m.focusEngine(), CtxReader)
	}
	if m.viewMode == ViewStart {
		return CtxStart
	}
	return CtxHome
}

func promptLabel(mode string) string {
	switch mode {
	case "create":
		return i18n.T(i18n.CorePromptNew)
	case "rename":
		return i18n.T(i18n.CorePromptRename)
	case "rename_folder":
		return i18n.T(i18n.CorePromptRenameFolder)
	case "find":
		return i18n.T(i18n.CorePromptFind)
	case "caladd":
		return i18n.T(i18n.CorePromptNewTask)
	case "calfilter", "projfilter":
		return i18n.T(i18n.CorePromptFilter)
	case "projcmd", "p2cmd":
		return ":"
	case "p2filter":
		return i18n.T(i18n.PromptP2Filter)
	case "p2add":
		return i18n.T(i18n.PromptP2Add)
	case "p2addchild":
		return i18n.T(i18n.PromptP2AddChild)
	case "p2edit":
		return i18n.T(i18n.PromptP2Edit)
	case "p2cycnew":
		return i18n.T(i18n.PnavCycPromptNew)
	case "projnew:issue", "new:issue":
		return i18n.T(i18n.CorePromptNewIssue)
	case "projnew:milestone", "new:milestone":
		return i18n.T(i18n.CorePromptNewMilestone)
	case "new:epic":
		return i18n.T(i18n.CorePromptNewEpic)
	case "new:sprint":
		return i18n.T(i18n.CorePromptNewSprint)
	case "new:project":
		return i18n.T(i18n.CorePromptNewProject)
	case "tplnew":
		return i18n.T(i18n.CorePromptNewNote)
	case "newbook":
		return i18n.T(i18n.CorePromptNewBook)
	}
	if mode == "p2link:add" {
		return i18n.T(i18n.LinkPromptAdd)
	}
	if strings.HasPrefix(mode, "p2link:title:") {
		return i18n.T(i18n.LinkPromptTitle)
	}
	if f, ok := strings.CutPrefix(mode, "p2set:"); ok {
		return i18n.T(i18n.PromptP2Set, f)
	}
	if strings.HasPrefix(mode, "projedit:") {
		_, f, _ := strings.Cut(mode, "\x00")
		return i18n.T(i18n.CorePromptEdit, f)
	}
	return mode
}

// renderLegendRow is the legend line, or the prompt / confirmation /
// filter input when one is open.
func (m Model) renderLegendRow() string {
	t := theme.Current
	caret := lipgloss.NewStyle().Foreground(t.Accent).Render("▏")
	switch {
	case m.showConfirm:
		q := lipgloss.NewStyle().Foreground(t.Warning).Bold(true).Render(" " + m.confirmMsg)
		h := i18n.T(i18n.CoreConfirmHint)
		if m.confirmHint != "" {
			h = "  " + m.confirmHint
		}
		hint := lipgloss.NewStyle().Foreground(mutedColor).Render(h)
		return padVisual(q+hint, m.width)
	case m.showInput:
		label := lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(" " + promptLabel(m.inputMode) + " › ")
		val := lipgloss.NewStyle().Foreground(t.Text).Render(m.inputValue)
		hint := ""
		if m.inputMode == "create" {
			hint = lipgloss.NewStyle().Foreground(mutedColor).Render(i18n.T(i18n.CoreCreateHint))
		}
		return padVisual(label+val+caret+hint, m.width)
	case m.legendContext() == CtxCmdline:
		kind, text := m.focusEngine().Cmdline()
		return padVisual(lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(" "+string(kind))+
			lipgloss.NewStyle().Foreground(t.Text).Render(text)+caret, m.width)
	case m.filterTyping:
		label := lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(" / ")
		val := lipgloss.NewStyle().Foreground(t.Text).Render(m.filter)
		n := lipgloss.NewStyle().Foreground(mutedColor).Render(i18n.T(i18n.CoreFilterCount, len(m.items), len(m.allItems)))
		return padVisual(label+val+caret+n, m.width)
	}
	if m.floatExp && m.viewMode != ViewConfig && m.acct == nil && !m.showPalette && !m.showHelp {
		// the overlay's own footer carries the legend (float_mouse.go)
		return padVisual("", m.width)
	}
	hintLegend := []LegendItem{{"a–z", i18n.LgLabelOpens}, {"⌫", i18n.LgDeleteLetter}, {"Esc", i18n.LgLeaveHints}}
	if pv := m.focusedProj(); pv != nil && m.legendContext() == CtxProject {
		if pv.hints.on {
			return renderLegendLine(hintLegend, m.width)
		}
		return renderLegendLine(projLegend(pv.tab, pv.plan), m.width)
	}
	if s := m.activeSheet(); s != nil && m.legendContext() != CtxPalette && !m.showHelp {
		return renderLegendLine(sheetLegend(s), m.width)
	}
	if v := m.focusedP2(); v != nil && m.legendContext() == CtxProject {
		if v.hints.on {
			return renderLegendLine(hintLegend, m.width)
		}
		return renderLegendLine(p2Legend(v), m.width)
	}
	if cv := m.focusedCal(); cv != nil && cv.hints.on && m.legendContext() == CtxCalendar {
		return renderLegendLine(hintLegend, m.width)
	}
	return renderLegendLine(legendFor(m.legendContext(), m.pendingInput()), m.width)
}

func (m Model) modeName() string {
	switch m.legendContext() {
	case CtxFilter:
		return i18n.T(i18n.CoreModeFilter)
	case CtxPrompt:
		return i18n.T(i18n.CoreModeInput)
	case CtxConfirm:
		return i18n.T(i18n.CoreModeConfirm)
	case CtxPalette:
		return i18n.T(i18n.CoreModePalette)
	case CtxHelp:
		return i18n.T(i18n.CoreModeHelp)
	case CtxDetails:
		return i18n.T(i18n.CoreModeBooks)
	case CtxSettings, CtxSettingsEdit, CtxSettingsFind, CtxSettingsStep, CtxSettingsAsk:
		return i18n.T(i18n.CoreModeSettings)
	case CtxReader:
		return i18n.T(i18n.CoreModeRead)
	case CtxHome:
		return i18n.T(i18n.CoreModeHome)
	case CtxStart:
		return i18n.T(i18n.CoreModeStart)
	case CtxCalendar:
		if c := m.focusedCal(); c != nil && c.mode == calAgenda {
			return i18n.T(i18n.CoreModeAgenda)
		}
		return i18n.T(i18n.CoreModeCalendar)
	case CtxProject:
		return i18n.T(i18n.CoreModeProject)
	case CtxVisual, CtxEditor, CtxInsert, CtxCmdline:
		if e := m.focusEngine(); e != nil {
			return e.Mode().String()
		}
		return "VISUAL"
	case CtxBoardRead:
		return i18n.T(i18n.CoreModeRead)
	case CtxBoard:
		return i18n.T(i18n.CoreModeEdit)
	case CtxCanvas:
		return i18n.T(i18n.CoreModeCanvas)
	case CtxWindow:
		return i18n.T(i18n.CoreModeWindow)
	case CtxFloat:
		return i18n.T(i18n.CoreModeExplore)
	case CtxHover:
		return i18n.T(i18n.CoreModeLink)
	case CtxCard:
		return i18n.T(i18n.CoreModeCard)
	case CtxAccounts:
		return i18n.T(i18n.CoreModeAccounts)
	case CtxLogin:
		return i18n.T(i18n.CoreModeSignIn)
	case CtxClone:
		return i18n.T(i18n.CoreModeClone)
	case CtxSplitPre:
		return i18n.T(i18n.CoreModePreview)
	case CtxParent:
		return i18n.T(i18n.CoreModeParent)
	case CtxPreview:
		return i18n.T(i18n.CoreModePreview)
	}
	return i18n.T(i18n.CoreModeExplore)
}

// renderStatusLine: mode pill, location, position, flags on the left;
// pending input, book sync state and pending pushes on the right.
func (m Model) renderStatusLine() string {
	t := theme.Current
	pill := m.renderModePill()
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var left []string
	switch {
	case m.floatExp:
		left = append(left, dim.Render(m.displayPath()))
		if len(m.items) > 0 {
			left = append(left, dim.Render(fmt.Sprintf("%d/%d", m.cursor+1, len(m.items))))
		}
		if m.filter != "" && !m.filterTyping {
			left = append(left, lipgloss.NewStyle().Foreground(t.Accent).Render("/"+m.filter))
		}
		if m.showHidden {
			left = append(left, dim.Render(i18n.T(i18n.CoreStatusHidden)))
		}
		if m.yanked != nil {
			left = append(left, dim.Render(i18n.T(i18n.CoreStatusYanked, truncate(m.yanked.Name, 20))))
		}
	case m.viewMode == ViewHome:
	case m.viewMode == ViewStart:
		left = append(left, dim.Render(i18n.T(i18n.CoreStatusStart)))
	case m.viewMode == ViewSolo:
		if m.solo != nil {
			left = append(left, dim.Render(m.solo.calTitle()))
		}
	case m.viewMode == ViewFullNote:
		if m.ws != nil && m.ws.focus != nil {
			p := m.ws.focus
			e := p.buf.eng
			left = append(left, dim.Render(iconFor(styleOfPath(p.buf.path, false))+" "+m.displayRel(p.buf.path)))
			switch {
			case p.cal != nil || p.proj != nil || p.p2 != nil:
			case p.view == viewSource || p.view == viewSplit:
				c := e.Cursor()
				left = append(left, dim.Render(i18n.T(i18n.CoreStatusLnCol, c.Line+1, c.Col+1)))
			case p.view == viewReader:
				d, h := m.readerDoc(p)
				c := d.eng.Cursor()
				pct := 100
				if n := len(d.lines) - h; n > 0 {
					pct = min(100, d.eng.Top*100/n)
				}
				left = append(left, dim.Render(i18n.T(i18n.CoreStatusLnColPct, c.Line+1, c.Col+1, pct)))
			}
			if p.buf.dirty() {
				left = append(left, lipgloss.NewStyle().Foreground(t.Warning).Render(i18n.T(i18n.CoreStatusUnsaved)))
			}
			if r := e.Recording(); r != 0 {
				left = append(left, lipgloss.NewStyle().Foreground(t.Warning).Render(i18n.T(i18n.CoreStatusRecording, string(r))))
			}
			if n := len(m.ws.leaves()); n > 1 {
				left = append(left, dim.Render(i18n.T(i18n.CoreStatusPanes, n)))
			}
			if m.zoomed() != nil {
				left = append(left, lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("zoom"))
			}
			if fe := m.focusEngine(); fe != nil && fe != e {
				e = fe
			}
			if msg, isErr := e.Message(); msg != "" && m.statusMsg == "" {
				st := lipgloss.NewStyle().Foreground(t.Info)
				if isErr {
					st = st.Foreground(t.Error)
				}
				left = append(left, st.Render(truncate(msg, max(10, m.width/2))))
			}
		}
	}
	if n := m.unsavedAway(); n > 0 {
		left = append(left, lipgloss.NewStyle().Foreground(t.Warning).Render(i18n.N(i18n.CoreUnsavedAway, n)))
	}
	if AccountsFault() != nil {
		left = append(left, lipgloss.NewStyle().Foreground(t.Warning).Render(i18n.T(i18n.AcctFileFault)))
	}
	if m.statusMsg != "" {
		left = append(left, lipgloss.NewStyle().Foreground(t.Info).Render(termsafe.Name(m.statusMsg)))
	}
	l := pill + " " + strings.Join(left, dim.Render(" · "))

	var right []string
	if p := m.pendingInput(); p != "" {
		right = append(right, lipgloss.NewStyle().Foreground(t.Warning).Bold(true).Render(p))
	}
	if m.viewMode == ViewFullNote && m.ws != nil && m.ws.focus != nil {
		pend := ""
		if m.winPending {
			pend = "⌃w"
		}
		if e := m.focusEngine(); e != nil {
			pend += e.Pending()
		}
		if pend != "" {
			right = append(right, lipgloss.NewStyle().Foreground(t.Warning).Bold(true).Render(pend))
		}
	}
	if seg := m.renderBookSegment(); seg != "" {
		right = append(right, seg)
	} else {
		right = append(right, dim.Render(i18n.T(i18n.CoreStatusLocal)))
	}
	r := strings.Join(right, "  ") + " "
	gap := m.width - lipgloss.Width(l) - lipgloss.Width(r)
	if gap < 1 {
		l = truncateToVisualWidth(l, max(0, m.width-lipgloss.Width(r)-1))
		gap = max(1, m.width-lipgloss.Width(l)-lipgloss.Width(r))
	}
	return padVisual(l+strings.Repeat(" ", gap)+r, m.width)
}

// renderModePill is the mode pill; a mode change swaps it at once.
func (m Model) renderModePill() string {
	t := theme.Current
	label := " " + m.modeName() + " "
	return lipgloss.NewStyle().Foreground(t.On(m.modeTint())).Background(m.modeTint()).Reverse(mono).Bold(true).Render(label)
}

// modeColor is a vim mode's colour (DESIGN-LANGUAGE §6.7): normal =
// primary, insert = accent, visual = secondary, replace = error. The
// pill, the editor's left edge and the current line number take it.
func modeColor(md vim.Mode) lipgloss.Color {
	t := theme.Current
	switch {
	case md == vim.ModeInsert:
		return t.Accent
	case md == vim.ModeReplace:
		return t.Error
	case md.IsVisual():
		return t.Secondary
	}
	return t.Primary
}

// modeTint is the focused editor's mode colour; primary elsewhere.
func (m Model) modeTint() lipgloss.Color {
	switch m.legendContext() {
	case CtxEditor, CtxInsert, CtxVisual, CtxCmdline:
		if e := m.focusEngine(); e != nil {
			return modeColor(e.Mode())
		}
	}
	return theme.Current.Primary
}

// displayRel shows a path relative to the book root as "~/…".
func (m Model) displayRel(p string) string {
	r, err := filepath.Rel(m.rootDir, p)
	if err != nil || strings.HasPrefix(r, "..") {
		return p
	}
	return "~/" + filepath.ToSlash(r)
}

// fitHeight pads or cuts s to exactly h lines.
func fitHeight(s string, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// cutVisual returns the part of an ANSI string between visual columns
// [from, to). Escape sequences before `from` are kept so styles carry
// over; wide runes that straddle an edge are replaced by spaces.
func cutVisual(s string, from, to int) string {
	var out strings.Builder
	col := 0
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			out.WriteRune(r)
			continue
		}
		if inEsc {
			out.WriteRune(r)
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		w := runewidth.RuneWidth(r)
		switch {
		case col >= to:
		case col >= from && col+w <= to:
			out.WriteRune(r)
		case col+w > from && col < to:
			// straddles an edge
			for i := max(col, from); i < min(col+w, to); i++ {
				out.WriteByte(' ')
			}
		}
		col += w
	}
	return out.String()
}

// overlayBox draws box over base with its top-left at (x, y).
func overlayBox(base, box string, x, y, width int) string {
	lines := strings.Split(base, "\n")
	for i, bl := range strings.Split(box, "\n") {
		row := y + i
		if row < 0 || row >= len(lines) {
			continue
		}
		bw := lipgloss.Width(bl)
		line := padVisual(lines[row], width)
		lines[row] = cutVisual(line, 0, x) + "\x1b[0m" + bl + "\x1b[0m" + cutVisual(line, x+bw, width)
	}
	return strings.Join(lines, "\n")
}

// overlayCenter centres box horizontally, near the top third.
func (m Model) overlayCenter(base, box string, top bool) string {
	bw, bh := lipgloss.Width(box), lipgloss.Height(box)
	x := max(0, (m.width-bw)/2)
	y := max(0, (m.contentHeight()-bh)/2)
	if top {
		y = min(y, 2)
	}
	return overlayBox(base, box, x, y, m.width)
}

// focusEngine is the engine that takes the focused pane's keys: the
// editor's, or the read-only prose engine of the reader / focused
// preview. nil outside the notes workspace and for board / canvas.
func (m Model) focusEngine() *vim.Engine {
	if m.viewMode != ViewFullNote || m.ws == nil || m.ws.focus == nil {
		return nil
	}
	p := m.ws.focus
	switch p.view {
	case viewReader:
		d, _ := m.readerDoc(p)
		return d.eng
	case viewSplit:
		if p.previewFocus {
			d, _ := m.previewDoc(p)
			return d.eng
		}
		return p.buf.eng
	case viewSource:
		return p.buf.eng
	}
	return nil
}

// proseCtx is the legend context of a read-only prose engine.
func proseCtx(e *vim.Engine, normal LegendContext) LegendContext {
	switch {
	case e == nil:
		return normal
	case e.Mode() == vim.ModeCmdline:
		return CtxCmdline
	case e.Mode().IsVisual():
		return CtxReadVisual
	}
	return normal
}
