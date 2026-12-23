package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/theme"
)

// renderTree paints the three-column file browser. The widths adapt to
// terminal size so the preview column gets the most room for content,
// the active list is comfortable, and the parent breadcrumb is slim.
//
// Width allocation (when m.width >= 80):
//
//	parent  ≈ 18% (slim breadcrumb)
//	center  ≈ 35% (active list)
//	preview ≈ 47% (note metadata + excerpt)
//
// Below 80 columns the parent column collapses to give the active list
// and preview equal share. Below 50 columns the preview is hidden too;
// the user gets a single-column file list that still works.
//
// The preview column can also be hidden explicitly with `zp` (yazi
// parity); the freed width goes to the active list.
func (m Model) renderTree() string {
	leftWidth, centerWidth, rightWidth, sepWidth := treeColumnWidths(m.width, m.previewHidden)

	var s strings.Builder

	// Header bar: lumi · <vault-name> · <path> · N items
	s.WriteString(m.renderTreeHeader())
	s.WriteByte('\n')

	// Thin separator under the header.
	sepLine := lipgloss.NewStyle().
		Foreground(theme.Current.Separator).
		Render(strings.Repeat("─", m.width))
	s.WriteString(sepLine)
	s.WriteByte('\n')

	// Three columns under the header + separator; the legend and the
	// status line are screen chrome (chrome.go).
	colHeight := m.contentHeight() - treeTop
	if colHeight < 1 {
		colHeight = 1
	}

	// one separator cell per row (a single-line separator only drew
	// the first row)
	sepCell := lipgloss.NewStyle().
		Foreground(theme.Current.Separator).
		Render(" │ ")
	sep := strings.TrimSuffix(strings.Repeat(sepCell+"\n", colHeight), "\n")
	_ = sepWidth // separator visual width baked into the layout maths

	if leftWidth == 0 && rightWidth == 0 {
		// Single-column mode (very narrow terminals).
		s.WriteString(m.renderCenterCol(centerWidth, colHeight))
		return s.String()
	}

	if leftWidth == 0 {
		// Two-column mode (medium-narrow terminals): list + preview.
		columns := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderCenterCol(centerWidth, colHeight),
			sep,
			m.renderPreviewCol(rightWidth, colHeight),
		)
		s.WriteString(columns)
		return s.String()
	}

	if rightWidth == 0 {
		// Preview hidden (`zp`): parent breadcrumb + active list only.
		columns := lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderParentCol(leftWidth, colHeight),
			sep,
			m.renderCenterCol(centerWidth, colHeight),
		)
		s.WriteString(columns)
		return s.String()
	}

	columns := lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.renderParentCol(leftWidth, colHeight),
		sep,
		m.renderCenterCol(centerWidth, colHeight),
		sep,
		m.renderPreviewCol(rightWidth, colHeight),
	)
	s.WriteString(columns)
	return s.String()
}

// treeColumnWidths returns (left, center, right, sepEach) for a given
// terminal width. The function is the single source of truth for the
// responsive layout breakpoints; callers stay declarative.
//
// hidePreview forces right = 0 (the `zp` toggle); the reclaimed width
// goes to the active list so long titles stop truncating.
func treeColumnWidths(total int, hidePreview bool) (left, center, right, sep int) {
	const sepEach = 3 // " │ "
	switch {
	case total < 50:
		// Single column: just the center list.
		return 0, total, 0, 0
	case total < 80:
		if hidePreview {
			// Preview toggled off: single full-width list.
			return 0, total, 0, 0
		}
		// Two columns: list + preview, even split.
		right = (total - sepEach) / 2
		center = total - sepEach - right
		return 0, center, right, sepEach
	case hidePreview:
		// Preview toggled off: slim parent breadcrumb + wide list.
		left = total * 18 / 100
		if left < 14 {
			left = 14
		}
		center = total - left - sepEach
		return left, center, 0, sepEach
	default:
		// Three columns. Bias preview wider so notes have room to show.
		left = total * 18 / 100
		if left < 14 {
			left = 14
		}
		right = total * 42 / 100
		if right < 30 {
			right = 30
		}
		center = total - left - right - 2*sepEach
		// Make sure the active list never collapses below readable.
		if center < 24 {
			center = 24
			right = total - left - center - 2*sepEach
			if right < 0 {
				right = 0
			}
		}
		return left, center, right, sepEach
	}
}

// renderTreeHeader paints the top bar:
//
//	lumi · <vault-name> · <relative-path> · 22 items
//
// where:
//
//   - vault-name is the basename of the workspace root (so users can
//     tell which vault they're in even when several look similar).
//   - relative-path collapses the workspace prefix to "~"; only shown
//     when the user has navigated below the root.
//   - the item count reflects the active list, not the whole tree, so
//     the user can confirm pagination expectations at a glance.
//
// At narrow widths the segments are dropped right-to-left (count first,
// then path) so the workspace name is the last thing to disappear.
func (m Model) renderTreeHeader() string {
	logo := lipgloss.NewStyle().
		Bold(true).
		Foreground(primaryColor).
		Render("lumi")

	vaultName := filepath.Base(m.rootDir)
	if vaultName == "" || vaultName == "." || vaultName == "/" {
		vaultName = i18n.T(i18n.CoreRootParen)
	}
	vault := lipgloss.NewStyle().
		Foreground(accentColor).
		Bold(true).
		Render(termsafe.Name(vaultName))

	pathRel := strings.TrimPrefix(m.currentDir, m.rootDir)
	pathRel = strings.TrimPrefix(pathRel, string(filepath.Separator))

	itemCount := i18n.N(i18n.CoreNItems, len(m.items))
	count := lipgloss.NewStyle().
		Foreground(mutedColor).
		Render(itemCount)

	dot := lipgloss.NewStyle().
		Foreground(theme.Current.Separator).
		Render(" · ")

	// Build the segments; drop right-to-left as width shrinks.
	parts := []string{logo, vault}
	if pathRel != "" {
		path := lipgloss.NewStyle().
			Foreground(theme.Current.TextDim).
			Render("~/" + termsafe.Name(pathRel))
		parts = append(parts, path)
	}
	parts = append(parts, count)

	join := func(p []string) string {
		return strings.Join(p, dot)
	}

	header := join(parts)
	if lipgloss.Width(header) <= m.width-2 {
		return " " + header
	}
	// Drop the count, then the path, until it fits.
	for len(parts) > 2 {
		parts = parts[:len(parts)-1]
		header = join(parts)
		if lipgloss.Width(header) <= m.width-2 {
			return " " + header
		}
	}
	return " " + truncate(header, m.width-2)
}

func (m Model) displayPath() string {
	pathDisplay := strings.TrimPrefix(m.currentDir, m.rootDir)
	if pathDisplay == "" {
		return "~"
	}
	return "~" + pathDisplay
}

// renderParentCol paints the slim breadcrumb-style column on the left
// showing the parent directory's contents. The current dir is marked
// with a `▸` and accent colour so the user can see where they are in
// the parent at a glance.
//
// All names are truncated (not wrapped) at the column width — this
// avoids the mid-word wrap the previous lipgloss-Width approach
// produced on long folder names like "Major Conferences & Venues
// (publish-or-perish guide)".
func (m Model) renderParentCol(width, height int) string {
	items := m.parentItems()
	if len(items) == 0 || width < 4 {
		return lipgloss.NewStyle().Width(width).Height(height).Render("")
	}
	var s strings.Builder
	sel := m.parentSel(items)
	start, rows := listWindow(sel, len(items), height)
	innerWidth := width - 1
	focused := m.pane == PaneParent
	for i := start; i < len(items) && i < start+rows; i++ {
		it := items[i]
		isCurrent := it.Path == m.currentDir
		name := termsafe.Name(it.Name)
		if it.IsFolder {
			name += "/"
		} else {
			name = iconFor(styleOfItem(it)) + " " + name
		}
		prefix := "  "
		if isCurrent {
			prefix = "▸ "
		}
		line := " " + prefix + truncate(name, innerWidth-3)
		style := lipgloss.NewStyle().Foreground(theme.Current.TextDim)
		if it.IsFolder {
			style = style.Foreground(secondaryColor)
		}
		if isCurrent {
			style = style.Bold(true).Foreground(accentColor)
		}
		if focused && i == sel {
			style = lipgloss.NewStyle().Foreground(theme.Current.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true).Width(innerWidth + 1)
		}
		s.WriteString(style.Render(line))
		s.WriteByte('\n')
	}
	return lipgloss.NewStyle().Width(width).Height(height).Render(s.String())
}

// parentSel is the highlighted parent row: the focused cursor, or the
// folder we are in.
func (m Model) parentSel(items []Item) int {
	if m.pane == PaneParent {
		return clamp(m.parentCursor, 0, len(items)-1)
	}
	for i, it := range items {
		if it.Path == m.currentDir {
			return i
		}
	}
	return 0
}

// renderCenterCol paints the active list. Folders get a `▸` arrow,
// notes get a subtle bullet so the eye can scan the two sets without
// reading every name. The selected row inverts the background.
//
// A small "k/N" position indicator appears at the bottom when the list
// is taller than the viewport — without it, it's easy to miss that
// there are more items below.
func (m Model) renderCenterCol(width, height int) string {
	var s strings.Builder

	// Reserve one row at the bottom for the position indicator (only
	// rendered when the list overflows the viewport).
	pick := m.folderPickLines(max(4, width-1))
	overflow := len(m.items)+len(pick) > height-1
	rowsForList := height - 1 - len(pick)
	if overflow {
		rowsForList--
	}
	if rowsForList < 1 {
		rowsForList = 1
	}

	start := 0
	if m.cursor >= rowsForList {
		start = m.cursor - rowsForList + 1
	}

	innerWidth := width - 1 // 1-col left padding
	if innerWidth < 4 {
		innerWidth = 4
	}

	end := start + rowsForList
	if end > len(m.items) {
		end = len(m.items)
	}

	dups := m.vc.dups(m.items)
	for i := start; i < end; i++ {
		item := m.items[i]
		s.WriteString(m.renderCenterRow(item, innerWidth, i == m.cursor, dups[i]))
		s.WriteByte('\n')
		if i == m.cursor {
			for _, l := range pick {
				s.WriteString(l)
				s.WriteByte('\n')
			}
		}
	}

	if len(m.items) == 0 {
		s.WriteString(DimItemStyle.Render("  " + i18n.T(i18n.CoreEmptyParen)))
		s.WriteByte('\n')
	}

	if overflow {
		pos := fmt.Sprintf("%d / %d", m.cursor+1, len(m.items))
		marker := lipgloss.NewStyle().
			Foreground(mutedColor).
			Italic(true).
			Render(" " + pos)
		s.WriteString(marker)
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		Render(s.String())
}

// renderCenterRow returns a single styled row for the active list. The
// folder/note distinction is carried by both the prefix character and
// the colour so it survives in monochrome terminals.
func (m Model) renderCenterRow(item Item, innerWidth int, selected, dup bool) string {
	const prefixWidth = 4 // " >" + kind glyph + space
	textWidth := innerWidth - prefixWidth
	actions := ""
	if selected && !item.IsFolder && item.Note != nil && m.pane == PaneList && rowActionsShown(innerWidth) {
		actions, _ = rowActionsText(innerWidth)
		textWidth -= lipgloss.Width(actions) + 1
	}
	if textWidth < 4 {
		textWidth = 4
	}

	name := termsafe.Name(item.Name)
	suffix := ""
	if item.IsFolder {
		name = name + "/"
	} else if dup {
		suffix = kindSuffix(item)
	}
	if !item.IsFolder && isLostNote(m.rootDir, item.Path) {
		// a note a folder rule took from this account (SPEC-ENTERPRISE §8.8)
		suffix += " · " + i18n.T(i18n.EntNoAccessMark)
	}
	name = truncate(name, max(1, textWidth-lipgloss.Width(suffix)))

	mark := " "
	if selected {
		mark = ">"
	}
	// The icon cell carries the kind (shape) and its tone (SPEC-CORES-TIPOS
	// §6); the name stays ink. A selected row keeps the plain glyph: the
	// tone would not hold contrast on the highlight (§9).
	kst := styleOfItem(item)
	glyph := iconFor(kst)
	prefix := " " + mark + glyph + " "

	row := prefix + name + suffix
	if actions != "" {
		row = padRight(row, innerWidth+1-lipgloss.Width(actions)) + actions
	}
	if !selected {
		text := lipgloss.NewStyle().Foreground(theme.Current.Text)
		body := name + suffix
		if actions != "" {
			body = padRight(body, innerWidth+1-lipgloss.Width(actions)-lipgloss.Width(prefix)) + actions
		}
		line := text.Render(" "+mark) + kindIcon(kst) + text.Render(" "+body)
		return padVisual(line, innerWidth+1)
	}

	switch {
	case selected && m.pane != PaneList:
		// Another pane has focus: keep the selection visible but quiet.
		return selStyle().
			Width(innerWidth + 1).
			Render(row)
	case selected:
		// Inverted highlight (accent bg + theme-bg fg). The
		// foreground=accent + background=selectedBg pattern was
		// unreadable on catppuccin / tokyo-night where the two sit
		// in the same palette region. See styles.go comment.
		return lipgloss.NewStyle().
			Foreground(theme.Current.On(accentColor)).
			Background(accentColor).Reverse(mono).
			Bold(true).
			Width(innerWidth + 1).
			Render(row)
	case item.IsFolder:
		return lipgloss.NewStyle().
			Foreground(secondaryColor).
			Width(innerWidth + 1).
			Render(row)
	default:
		return lipgloss.NewStyle().
			Foreground(theme.Current.Text).
			Width(innerWidth + 1).
			Render(row)
	}
}

// renderPreviewCol paints the right column. For folders, it shows the
// child listing. For notes, it shows title + date + tags + a wrapped
// excerpt of the body so the user can see what's inside before opening
// the note. The previous version truncated each line individually, which
// produced a column full of "..."; the new version word-wraps at the
// column width and clamps to the available height.
func (m Model) renderPreviewCol(width, height int) string {
	if width < 10 {
		// Too narrow to be useful — render nothing.
		return lipgloss.NewStyle().Width(width).Height(height).Render("")
	}
	if m.cursor >= len(m.items) {
		return lipgloss.NewStyle().Width(width).Height(height).Render("")
	}

	item := m.items[m.cursor]
	innerWidth := width - 2

	if item.IsFolder {
		return m.renderFolderPreview(item, width, height, innerWidth)
	}
	if item.Note != nil {
		return m.renderNotePreview(item, width, height, innerWidth)
	}
	return lipgloss.NewStyle().Width(width).Height(height).Render("")
}

func (m Model) renderFolderPreview(item Item, width, height, innerWidth int) string {
	var s strings.Builder

	// Header
	header := truncate("▸ "+termsafe.Name(item.Name)+"/", innerWidth)
	s.WriteString(lipgloss.NewStyle().
		Foreground(secondaryColor).
		Bold(true).
		Render(" " + header))
	s.WriteString("\n\n")

	subFolders, folderNotes := m.vc.folderPeek(item.Path)
	total := len(subFolders) + len(folderNotes)

	if total == 0 {
		s.WriteString(DimItemStyle.Render("  " + i18n.T(i18n.CoreEmptyParen)))
		return lipgloss.NewStyle().Width(width).Height(height).Render(s.String())
	}

	s.WriteString(lipgloss.NewStyle().
		Foreground(mutedColor).
		Render(" " + i18n.N(i18n.CoreNItems, total)))
	s.WriteString("\n\n")

	maxPreview := height - 5
	if maxPreview < 1 {
		maxPreview = 1
	}
	count := 0
	for _, f := range subFolders {
		if count >= maxPreview {
			break
		}
		name := truncate("▸ "+termsafe.Name(f)+"/", innerWidth-2)
		s.WriteString(lipgloss.NewStyle().
			Foreground(secondaryColor).
			Render("  " + name))
		s.WriteByte('\n')
		count++
	}
	for _, p := range folderNotes {
		if count >= maxPreview {
			break
		}
		name := truncate(iconFor(styleOfPath(p, false))+" "+termsafe.Name(m.vc.noteTitle(item.Path, p)), innerWidth-2)
		s.WriteString(lipgloss.NewStyle().
			Foreground(theme.Current.TextDim).
			Render("  " + name))
		s.WriteByte('\n')
		count++
	}
	if total > maxPreview {
		s.WriteString(lipgloss.NewStyle().
			Foreground(mutedColor).
			Italic(true).
			Render(i18n.T(i18n.CoreNMore, total-maxPreview)))
		s.WriteByte('\n')
	}
	return lipgloss.NewStyle().Width(width).Height(height).Render(s.String())
}

func (m Model) renderNotePreview(item Item, width, height, innerWidth int) string {
	var s strings.Builder

	// Title — bold + accent, with the kind glyph.
	title := truncate(iconFor(styleOfItem(item))+" "+termsafe.Name(item.Note.Title), innerWidth)
	s.WriteString(lipgloss.NewStyle().
		Foreground(primaryColor).
		Bold(true).
		Render(" " + title))
	s.WriteByte('\n')

	// Updated-at line.
	meta := lipgloss.NewStyle().
		Foreground(mutedColor).
		Render(" " + noteDate(item.Note.UpdatedAt))
	s.WriteString(meta)
	s.WriteByte('\n')

	// Thin rule.
	if innerWidth >= 4 {
		s.WriteString(lipgloss.NewStyle().
			Foreground(theme.Current.Separator).
			Render(" " + strings.Repeat("─", innerWidth-1)))
	}
	s.WriteByte('\n')

	// Tags.
	if len(item.Note.Tags) > 0 {
		var tagParts []string
		for _, tag := range item.Note.Tags {
			tagParts = append(tagParts, lipgloss.NewStyle().
				Foreground(theme.Current.Accent).
				Render("#"+tag))
		}
		tagLine := truncate(strings.Join(tagParts, " "), innerWidth)
		s.WriteString(" " + tagLine)
		s.WriteString("\n\n")
	} else {
		s.WriteByte('\n')
	}

	// Body: prose rendering (glamour + callouts + footnotes), scrolled
	// by previewScroll (⌃j/⌃k, or j/k with the preview focused).
	rows := height - 5 // title, date, rule, blank, position marker
	if len(item.Note.Tags) > 0 {
		rows--
	}
	if rows < 1 {
		rows = 1
	}
	var lines []string
	switch itemKind(item) {
	case kindCanvas:
		// never the raw JSON: the outline
		lines = renderCanvasPreview(item.Path, innerWidth, 1<<20)
	case kindKanban:
		lines = renderBoardPreview(item.Path, innerWidth, rows)
	default:
		lines = m.renderNoteBody(item.Note.Content, item.Path, innerWidth)
	}
	off := clamp(m.previewScroll, 0, max(0, len(lines)-rows))
	end := min(len(lines), off+rows)
	for _, line := range lines[off:end] {
		s.WriteString(" " + line + "\x1b[0m")
		s.WriteByte('\n')
	}
	if off > 0 || end < len(lines) {
		s.WriteString(lipgloss.NewStyle().Foreground(mutedColor).Italic(true).
			Render(fmt.Sprintf(" %d–%d / %d", off+1, end, len(lines))))
	}

	return lipgloss.NewStyle().Width(width).Height(height).MaxHeight(height).Render(s.String())
}
