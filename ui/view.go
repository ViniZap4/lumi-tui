package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

func (m Model) View() string {
	if m.width == 0 {
		return i18n.T(i18n.CoreLoading)
	}
	setKindRoot(m.rootDir)
	m.syncKindState()

	h := m.contentHeight()
	var body string
	switch {
	case m.acct != nil:
		body = m.renderAccounts()
	case m.showBookDetails && m.bookMgr != nil:
		body = m.renderBookDetails()
	default:
		switch m.viewMode {
		case ViewConfig:
			body = m.renderConfig()
		case ViewFullNote:
			body = m.renderWorkspace()
		case ViewStart:
			body = m.renderStart()
		case ViewSolo:
			body = m.renderSolo()
		default:
			body = m.renderHome()
		}
		body = fitHeight(body, h)
		if m.viewMode != ViewConfig {
			// the overlay draws while open and while it shrinks away
			body = m.renderFloatExplorer(body)
		}
		if m.showNav {
			body = m.renderWithNavModal(body)
		}
		if m.showSearch {
			body = m.renderWithSearchModal(body)
		}
		if m.clone != nil {
			body = m.cloneCard().over(m, fitHeight(body, h))
		}
	}
	body = fitHeight(body, h)
	if m.hover != nil && m.viewMode == ViewFullNote {
		body = fitHeight(m.renderHover(body), h)
	}
	if m.showPalette {
		body = m.overlayCenter(body, m.renderPalette(), true)
	} else if m.showHelp {
		body = m.overlayCenter(body, m.renderHelp(), false)
	}
	if m.popup != nil {
		body = m.overlayCenter(body, m.renderPopup(), false)
	}
	if m.recur != nil {
		body = m.overlayCenter(body, m.renderRecur(), false)
	}
	if m.propEd != nil {
		body = m.overlayCenter(body, m.renderPropEditor(), false)
	}

	var rows []string
	if m.legendVisible() {
		rows = append(rows, m.renderLegendRow())
	}
	if m.statusVisible() {
		rows = append(rows, m.renderStatusLine())
	}
	content := body
	if m.topRows() > 0 {
		content = m.renderChipRow() + "\n" + body
	}
	if m.zen {
		content = overlayBottom(body, rows)
	} else if len(rows) > 0 {
		content += "\n" + strings.Join(rows, "\n")
	}
	content = m.overlayToast(content)
	return compactSGR(m.fillBg(content))
}

// fillBg paints the entire terminal viewport with the theme background
// color, only when the theme or the `background` setting asks for it
// (paintBg); by default the terminal's own background shows.
//
// Strategy:
//  1. After every SGR full-reset in the content, re-emit the background colour
//     escape so it is never accidentally cleared by a foreground-only style.
//  2. For each line, measure its *visual* width (ANSI stripped), then pad with
//     background-coloured spaces to m.width — without using lipgloss Width()
//     rendering, which would truncate lines that are slightly wider than m.width.
//  3. Fill remaining rows to m.height so the bottom of the screen is covered.
func (m Model) fillBg(content string) string {
	if !paintBg {
		return content
	}
	bg := theme.Current.Background
	bgANSI := colorToAnsiBg(bg)
	if bgANSI == "" {
		// No true-color / 256-color bg available; nothing to do.
		return content
	}
	// text that sets no colour takes the theme's: the terminal's own
	// foreground only suits the background it was chosen for
	bgANSI += sgrFor(theme.Current.Text, false)

	const sgr0 = "\x1b[0m"
	const sgrM = "\x1b[m"

	// Step 1 – make background sticky after every SGR reset.
	content = strings.ReplaceAll(content, sgr0, sgr0+bgANSI)
	content = strings.ReplaceAll(content, sgrM, sgrM+bgANSI)

	// Step 2 – pad each line to m.width (never truncate).
	reset := sgrM
	empty := bgANSI + strings.Repeat(" ", m.width) + reset

	lines := strings.Split(content, "\n")
	for i, l := range lines {
		vw := lipgloss.Width(l) // visual width, ANSI-stripped
		pad := m.width - vw
		if pad < 0 {
			pad = 0
		}
		lines[i] = bgANSI + l + strings.Repeat(" ", pad) + reset
	}

	// Step 3 – fill remaining height.
	for len(lines) < m.height {
		lines = append(lines, empty)
	}
	return strings.Join(lines[:m.height], "\n")
}

// colorToAnsiBg converts a lipgloss.Color to an ANSI SGR background
// escape in the output's colour profile ("" with no colours).
func colorToAnsiBg(c lipgloss.Color) string {
	return sgrFor(c, true)
}

// sgrFor is the SGR escape for c as foreground or background, degraded
// to the output's profile (truecolor, 256, 16; "" under NO_COLOR).
func sgrFor(c lipgloss.Color, bg bool) string {
	if c == "" {
		return ""
	}
	tc := colorProfile().Color(string(c))
	if tc == nil {
		return ""
	}
	seq := tc.Sequence(bg)
	if seq == "" {
		return ""
	}
	return "\x1b[" + seq + "m"
}

// overlayToast renders a toast notification at the top-right corner of the terminal.
func (m Model) overlayToast(content string) string {
	if m.toastMsg == "" {
		return content
	}

	var style lipgloss.Style
	switch m.toastLevel {
	case ToastSuccess:
		style = ToastSuccessStyle
	case ToastError:
		style = ToastErrorStyle
	case ToastInfo:
		style = ToastInfoStyle
	default:
		style = ToastInfoStyle
	}

	toast := style.Render(m.toastMsg)
	toastW := lipgloss.Width(toast)

	if toastW+2 > m.width {
		return content
	}

	lines := strings.Split(content, "\n")
	if len(lines) < 2 {
		return content
	}

	// Place toast on the second line, right-aligned with 1-col margin
	row := 1
	lineRunes := []rune(stripAnsi(lines[row]))
	lineW := len(lineRunes)

	startCol := m.width - toastW - 1
	if startCol < 0 {
		startCol = 0
	}

	// Pad the line if it's shorter than the toast start position
	if lineW < startCol {
		lines[row] = lines[row] + strings.Repeat(" ", startCol-lineW)
	}

	// Overlay the toast onto the line
	prefix := truncateToVisualWidth(lines[row], startCol)
	lines[row] = prefix + toast

	return strings.Join(lines, "\n")
}

// stripAnsi removes ANSI escape sequences from a string.
func stripAnsi(s string) string {
	var out []rune
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEsc = false
			}
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// truncateToVisualWidth returns the prefix of an ANSI-containing string
// that occupies exactly w visual columns.
func truncateToVisualWidth(s string, w int) string {
	var out strings.Builder
	col := 0
	inEsc := false
	for _, r := range s {
		if col >= w && !inEsc {
			break
		}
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
		out.WriteRune(r)
		col++
	}
	return out.String()
}
