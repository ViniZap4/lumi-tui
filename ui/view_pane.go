package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/image"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/vim"
)

type rect struct{ x, y, w, h int }

// layoutRects places every pane in the note area.
func (m Model) layoutRects() map[*notePane]rect {
	out := map[*notePane]rect{}
	if m.ws == nil || m.ws.root == nil {
		return out
	}
	if z := m.zoomed(); z != nil {
		out[z] = rect{0, 0, m.width, m.contentHeight()}
		return out
	}
	var place func(n *layoutNode, r rect)
	place = func(n *layoutNode, r rect) {
		if n.dir == 0 {
			out[n.pane] = r
			return
		}
		for i, cr := range m.childRects(n, r) {
			place(n.kids[i], cr)
		}
	}
	place(m.ws.root, rect{0, 0, m.width, m.contentHeight()})
	return out
}

// childRects splits r between n's children in equal shares. Side by
// side children leave a 1-column separator.
func (m Model) childRects(n *layoutNode, r rect) []rect {
	k := len(n.kids)
	weights := make([]float64, k)
	total := 0.0
	for i := range n.kids {
		weights[i] = 1
		total += weights[i]
	}
	out := make([]rect, k)
	if n.dir == 'v' {
		avail := r.w - (k - 1)
		x := r.x
		for i := range n.kids {
			w := int(float64(avail) * weights[i] / total)
			if i == k-1 {
				w = r.x + r.w - x
			}
			out[i] = rect{x, r.y, max(1, w), r.h}
			x += w + 1
		}
		return out
	}
	y := r.y
	for i := range n.kids {
		h := int(float64(r.h) * weights[i] / total)
		if i == k-1 {
			h = r.y + r.h - y
		}
		out[i] = rect{r.x, y, r.w, max(2, h)}
		y += h
	}
	return out
}

// paneRect is p's rectangle (and its width and height).
func (m Model) paneRect(p *notePane) (rect, int, int) {
	r, ok := m.layoutRects()[p]
	if !ok {
		r = rect{0, 0, m.width, m.contentHeight()}
	}
	return r, r.w, r.h
}

// renderWorkspace draws the pane tree.
func (m Model) renderWorkspace() string {
	if m.ws == nil || m.ws.root == nil {
		return ""
	}
	full := rect{0, 0, m.width, m.contentHeight()}
	if z := m.zoomed(); z != nil {
		return strings.Join(m.renderPane(z, full.w, full.h, true), "\n")
	}
	lines := m.renderNode(m.ws.root, full)
	return strings.Join(lines, "\n")
}

func (m Model) renderNode(n *layoutNode, r rect) []string {
	if n.dir == 0 {
		return m.renderPane(n.pane, r.w, r.h, r.x == 0 && r.y == 0)
	}
	rects := m.childRects(n, r)
	if n.dir == 'v' {
		out := make([]string, r.h)
		// Pane focus (DESIGN-LANGUAGE §8 row 7): the divider beside the
		// focused pane is its border, heavy and accent; every other
		// divider rests thin in the separator ink. Not colour alone: the
		// glyph changes too.
		sep := lipgloss.NewStyle().Foreground(theme.Current.Separator).Render("│")
		lit := lipgloss.NewStyle().Foreground(theme.Current.Accent).Render("┃")
		fr, hasFocus := m.layoutRects()[m.ws.focus]
		for i, c := range n.kids {
			block := m.renderNode(c, rects[i])
			sx := rects[i].x - 1
			beside := hasFocus && (fr.x+fr.w == sx || fr.x == sx+1)
			for row := 0; row < r.h; row++ {
				if i > 0 {
					if y := r.y + row; beside && y >= fr.y && y < fr.y+fr.h {
						out[row] += lit
					} else {
						out[row] += sep
					}
				}
				l := ""
				if row < len(block) {
					l = block[row]
				}
				out[row] += padVisual(l, rects[i].w)
			}
		}
		return out
	}
	var out []string
	for i, c := range n.kids {
		out = append(out, m.renderNode(c, rects[i])...)
	}
	return out
}

func fitBlock(lines []string, w, h int) []string {
	out := make([]string, h)
	for i := 0; i < h; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		if lipgloss.Width(l) > w {
			l = cutVisual(l, 0, w)
		}
		out[i] = padVisual(l, w)
	}
	return out
}

// renderPane draws one pane: a header line and the view. The pane at
// the top-left corner carries the "≡ notas" explorer button.
func (m Model) renderPane(p *notePane, w, h int, origin bool) []string {
	t := theme.Current
	focused := m.ws.focus == p
	title := p.buf.note.Title
	if title == "" {
		title = filepath.Base(p.buf.path)
	}
	title = termsafe.Name(title)
	marks := ""
	if p.buf.dirty() {
		marks = " ●"
	}
	if p.buf.saveErr != "" {
		marks += " ⚠"
	}
	if isLostNote(m.rootDir, p.buf.path) {
		marks += " " + i18n.T(i18n.EntNoAccessMark) // SPEC-ENTERPRISE §8.8
	}
	view := p.modeLabel()
	if p.view == viewSplit && p.previewFocus {
		view += i18n.T(i18n.CorePreviewSuffix)
	}
	switch {
	case p.cal != nil:
		view = i18n.T(map[string]i18n.Key{calMonth: i18n.CorePaneCalMonth, calWeek: i18n.CorePaneCalWeek, calDay: i18n.CorePaneCalDay, calAgenda: i18n.CorePaneAgenda}[p.cal.mode])
	case p.proj != nil:
		view = i18n.T(i18n.CorePaneProject)
		if p.proj.tab != tabHome {
			view += " · " + strings.ToLower(projTabLabel(p.proj.tab))
		}
	case p.p2 != nil:
		view = i18n.T(i18n.CorePaneProject) + " · " + p2ViewLabel(p.p2.viewID())
	}
	right := lipgloss.NewStyle().Foreground(t.TextDim).Render(view + " ")
	if p.buf.note.HadFrontmatter && !p.buf.note.UpdatedAt.IsZero() && w > 60 {
		right = lipgloss.NewStyle().Foreground(t.TextDim).Render(noteDate(p.buf.note.UpdatedAt)+" · ") + right
	}
	ts := lipgloss.NewStyle().Bold(true).Foreground(t.TextDim)
	if focused {
		ts = ts.Foreground(t.Primary)
		if m.mo.lit(beatTitle) {
			ts = ts.Foreground(t.Accent) // just opened from the explorer
		}
	}
	left := " " + kindIcon(styleOfPath(p.buf.path, false)) + ts.Render(" "+truncate(title, max(4, w-lipgloss.Width(right)-8-notesButtonWidth))) + lipgloss.NewStyle().Foreground(t.Warning).Render(marks)
	if len(p.buf.note.Tags) > 0 && w > 70 {
		var tags []string
		for _, tg := range p.buf.note.Tags {
			tags = append(tags, "#"+tg)
		}
		left += "  " + lipgloss.NewStyle().Foreground(t.Accent).Render(truncate(strings.Join(tags, " "), w/4))
	}
	if m.zoomed() == p {
		right = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("zoom ") + right
	}
	if m.zoomButtonShown(p) && w > 30 {
		right += m.renderZoomButton(p)
	}
	btn := ""
	if origin && w > notesButtonWidth+12 {
		btn = m.renderNotesButton()
	}
	gap := max(1, w-lipgloss.Width(btn)-lipgloss.Width(left)-lipgloss.Width(right))
	header := left + strings.Repeat(" ", gap) + right
	if focused && len(m.ws.leaves()) > 1 {
		header = lipgloss.NewStyle().Underline(true).Render(stripAnsi(header))
		header = lipgloss.NewStyle().Foreground(t.Accent).Render(header)
	}
	header = btn + header
	bodyH := max(1, h-1)
	var body []string
	switch {
	case p.cal != nil:
		return fitBlock(append([]string{header}, m.renderCal(p.cal, w, bodyH, focused)...), w, h)
	case p.proj != nil:
		return fitBlock(append([]string{header}, m.renderProj(p.proj, w, bodyH)...), w, h)
	case p.p2 != nil:
		return fitBlock(append([]string{header}, m.renderP2(p.p2, w, bodyH)...), w, h)
	}
	switch p.view {
	case viewReader:
		body = m.renderReader(p, w, bodyH)
	case viewSource:
		body = m.renderEditor(p, w, bodyH, focused)
	case viewSplit:
		lw := w / 2
		rw := w - lw - 1
		left := fitBlock(m.renderEditor(p, lw, bodyH, focused && !p.previewFocus), lw, bodyH)
		right := fitBlock(m.renderPreview(p, rw, bodyH), rw, bodyH)
		sepStyle := lipgloss.NewStyle().Foreground(t.Separator)
		if p.previewFocus {
			sepStyle = sepStyle.Foreground(t.Accent)
		}
		for i := range left {
			body = append(body, left[i]+sepStyle.Render("│")+right[i])
		}
	case viewBoard:
		body = m.renderBoard(p, w, bodyH)
	case viewCanvas:
		body = m.renderCanvas(p, w, bodyH)
	}
	body = m.sheetOver(p, body, w, bodyH)
	return fitBlock(append([]string{header}, body...), w, h)
}

// --- reader ----------------------------------------------------------

type linkPos struct{ line, col, w int }

// readerMeasure is the reader's widest line (DESIGN-LANGUAGE §4: the
// web's "média" measure is 84ch; a few more columns suit monospace).
const readerMeasure = 88

func readerWidth(w int) int { return max(20, min(w-4, readerMeasure)) }

// readerMargin is the reader's left margin in a pane w columns wide: the
// measure centred on a wide pane, readerIndent otherwise.
func readerMargin(w int) int { return max(readerIndent, (w-readerWidth(w))/2) }

func runeIndex(hay, needle []rune, from int) int {
	for i := from; i+len(needle) <= len(hay); i++ {
		match := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// renderReader draws the reader: the properties line, the prose with
// its read-only cursor, then the conversation line or the sheet.
func (m Model) renderReader(p *notePane, w, h int) []string {
	top, foot := m.readerChrome(p, w, h)
	d, ph := m.readerDoc(p)
	out := append(top, m.renderProse(d, ph, readerMargin(w), m.ws.focus == p && !p.sheet.open)...)
	p.scroll = d.eng.Top
	return append(windowRows(out, h-len(foot), -1), foot...)
}

// renderPreview is the rendered side of source+preview. Unfocused it
// follows the editor cursor (proportional scroll sync); focused it is
// a reader with its own cursor.
func (m Model) renderPreview(p *notePane, w, h int) []string {
	d, _ := m.previewDoc(p)
	if !p.previewFocus {
		e := p.buf.eng
		n := len(d.lines)
		top := clamp(e.Cursor().Line*n/max(1, e.LineCount())-h/3, 0, max(0, n-h))
		d.eng.Top = top
		if c := d.eng.Cursor(); c.Line < top || c.Line >= top+h {
			d.eng.SetCursor(vim.Pos{Line: top})
		}
	}
	return m.renderProse(d, h, previewIndent, m.ws.focus == p && p.previewFocus)
}

// --- editor ----------------------------------------------------------

// yankFlashFor is how long the yank highlight lasts.
const yankFlashFor = 200 * time.Millisecond

func (m Model) renderEditor(p *notePane, w, h int, focused bool) []string {
	e := p.buf.eng
	t := theme.Current
	cur := e.Cursor()
	top := e.Top
	if !focused {
		cur, top = p.cur, p.top
	}
	ls := e.Lines()
	strs := make([]string, len(ls))
	for i, l := range ls {
		strs[i] = string(l)
	}
	code := codeBlockLines(strs)
	gutter := 0
	if e.Opts.Number || e.Opts.RelativeNumber {
		gutter = len(fmt.Sprint(len(ls))) + 2
	}
	tw := max(4, w-gutter-1)
	ts := e.Opts.TabStop
	// rows each line takes (soft wrap)
	rowsOf := func(l []rune) int {
		if !e.Opts.Wrap {
			return 1
		}
		dw := vim.DisplayCol(l, len(l), ts) + 1
		return max(1, (dw+tw-1)/tw)
	}
	// keep the cursor's row visible with wrapped lines
	if top > cur.Line {
		top = cur.Line
	}
	for {
		rows := 0
		for l := top; l <= cur.Line && l < len(ls); l++ {
			rows += rowsOf(ls[l])
		}
		if rows <= h || top >= cur.Line {
			break
		}
		top++
	}
	if focused {
		e.Top = top
	} else {
		p.top = top
	}
	// the mode mark (DESIGN-LANGUAGE §8 row 16, "gutter colour = mode
	// colour"): in the focused editor the cursor line's left margin is a
	// bar in the mode colour, and so is its line number. Other rows and
	// unfocused editors keep a plain margin.
	edge, edgeColor := " ", t.Accent
	if focused {
		edgeColor = modeColor(e.Mode())
		edge = lipgloss.NewStyle().Foreground(edgeColor).Render("▎")
	}
	selS, selE, selMode, toEOL, selOK := vim.Pos{}, vim.Pos{}, vim.ModeNormal, false, false
	if focused {
		selS, selE, selMode, toEOL, selOK = e.Selection()
	}
	flS, flE, flMode, flOK := e.Flash(yankFlashFor)
	shape := e.Shape(m.normalShape())
	selBg := visualSelBg
	var out []string
	for l := top; l < len(ls) && len(out) < h; l++ {
		line := ls[l]
		str := strs[l]
		base := mdLineStyle(str, code[l])
		var cls []int
		if shouldClassifyInline(str, code[l]) {
			cls = classifyInline(str)
		}
		matches := e.MatchesInLine(l)
		inSel := func(c int, s, en vim.Pos, mode vim.Mode, eol bool) bool {
			if l < s.Line || l > en.Line {
				return false
			}
			switch mode {
			case vim.ModeVisualLine:
				return true
			case vim.ModeVisualBlock:
				a := vim.DisplayCol(ls[s.Line], s.Col, ts)
				b := vim.DisplayCol(ls[en.Line], en.Col, ts)
				if a > b {
					a, b = b, a
				}
				if mode == vim.ModeVisualBlock && !selOK {
					// flash of a block yank uses the stored corners
				}
				dc := vim.DisplayCol(line, c, ts)
				return dc >= a && (eol || dc <= b)
			}
			if l == s.Line && c < s.Col {
				return false
			}
			if l == en.Line && c > en.Col {
				return false
			}
			return true
		}
		type cell struct {
			text string
			st   lipgloss.Style
		}
		var cells []cell
		for c := 0; c <= len(line); c++ {
			atEnd := c == len(line)
			var ch string
			st := base
			if !atEnd {
				r := line[c]
				switch {
				case r == '\t':
					dc := vim.DisplayCol(line, c, ts)
					ch = strings.Repeat(" ", ts-dc%ts)
				case r < ' ':
					ch = "^" + string(rune(r+'@'))
				default:
					ch = string(r)
				}
				if cls != nil && c < len(cls) {
					st = resolveInlineStyle(cls[c], base)
				}
			}
			for _, mt := range matches {
				if c >= mt[0] && c < mt[1] {
					st = st.Background(t.Warning).Reverse(mono).Foreground(t.On(t.Warning))
				}
			}
			if flOK && !atEnd && inSel(c, flS, flE, flMode, false) {
				st = washed(st, yankFlashBg)
			}
			if selOK && (!atEnd || (len(line) == 0 && selMode != vim.ModeVisualBlock)) && inSel(c, selS, selE, selMode, toEOL) {
				st = washed(st, selBg)
				if atEnd {
					ch = " "
				}
			}
			if l == cur.Line && c == cur.Col {
				switch {
				case !focused:
					st = st.Underline(true)
				case e.Mode() == vim.ModeCmdline:
					st = st.Reverse(true)
				case shape == vim.ShapeBar:
					if atEnd || ch == "" {
						ch = "▏"
						st = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
					} else {
						st = st.Background(barCursorBg).Foreground(t.Ink)
					}
				case shape == vim.ShapeUnderline:
					if atEnd || ch == "" {
						ch = " "
					}
					st = st.Underline(true).Foreground(t.Accent).Bold(true)
				default:
					if atEnd || ch == "" {
						ch = " "
					}
					st = lipgloss.NewStyle().Background(primaryColor).Reverse(mono).Foreground(t.On(primaryColor))
				}
			}
			if atEnd && ch == "" {
				break
			}
			cells = append(cells, cell{ch, st})
		}
		// wrap cells into rows of tw columns
		var rows []string
		var row strings.Builder
		rw := 0
		flush := func() {
			rows = append(rows, row.String())
			row.Reset()
			rw = 0
		}
		for _, c := range cells {
			cw := lipgloss.Width(c.text)
			if e.Opts.Wrap && rw+cw > tw && rw > 0 {
				flush()
			}
			row.WriteString(c.st.Render(c.text))
			rw += cw
		}
		flush()
		if !e.Opts.Wrap && len(rows) > 0 {
			rows = rows[:1]
		}
		for ri, r := range rows {
			g := ""
			if gutter > 0 {
				num := ""
				if ri == 0 {
					n := l + 1
					if e.Opts.RelativeNumber && l != cur.Line {
						n = abs(l - cur.Line)
					}
					num = fmt.Sprint(n)
				}
				gs := lipgloss.NewStyle().Foreground(t.TextDim)
				if l == cur.Line {
					gs = gs.Foreground(edgeColor)
				}
				g = gs.Render(fmt.Sprintf("%*s ", gutter-1, num))
			}
			mark := " "
			if l == cur.Line {
				mark = edge
			}
			out = append(out, mark+g+r)
			if len(out) >= h {
				break
			}
		}
	}
	for len(out) < h {
		out = append(out, lipgloss.NewStyle().Foreground(t.TextDim).Render(" ~"))
	}
	return out
}

// --- block embeds: images, media, sizes (reader / preview) -----------

// mediaBlock is one whole-line embed taken out of the markdown before
// glamour: a local image drawn inline (when a text renderer exists), or
// a one-line caption (`▣ foto.png · 400px · centro`). Size and alignment
// (`![[foto.png|400|center]]`) place it within the measure.
type mediaBlock struct {
	embed image.Embed
	path  string // local image to draw; "" = caption only
}

// mediaPlaceholders swaps whole-line embeds (outside code fences) for
// tokens the prose renderer keeps intact; expandImages puts the image or
// the caption there. Images are drawn only with renderImages (ANSI-text
// renderers: timg/chafa/viu, which can be laid out inside panes). root
// is the book's folder ("" when unknown).
func mediaPlaceholders(body, root, notePath string, renderImages bool) (string, []mediaBlock) {
	if !strings.Contains(body, "![") {
		return body, nil
	}
	var blocks []mediaBlock
	lines := strings.Split(body, "\n")
	inFence := false
	for i, l := range lines {
		if fenceLine.MatchString(l) {
			inFence = !inFence
			continue
		}
		if inFence || !strings.Contains(l, "![") {
			continue
		}
		e, ok := image.ParseEmbed(l)
		if !ok {
			continue
		}
		b := mediaBlock{embed: e}
		if renderImages && e.Kind == image.KindImage {
			// the shared resolver: note folder, book root, unique suffix
			b.path = resolveEmbedFile(root, notePath, e.Src, strings.HasPrefix(strings.TrimSpace(l), "![["))
		}
		lines[i] = fmt.Sprintf("LUMIIMG%dX", len(blocks))
		blocks = append(blocks, b)
	}
	return strings.Join(lines, "\n"), blocks
}

func expandImages(p *prosePalette, lines []string, blocks []mediaBlock, w int) []string {
	var out []string
	for _, l := range lines {
		plain := stripAnsi(l)
		idx := -1
		if i := strings.Index(plain, "LUMIIMG"); i >= 0 {
			fmt.Sscanf(plain[i:], "LUMIIMG%dX", &idx)
		}
		if idx < 0 || idx >= len(blocks) {
			out = append(out, l)
			continue
		}
		b := blocks[idx]
		margin := len(plain) - len(strings.TrimLeft(plain, " "))
		measure := max(1, w-margin)
		var rows []string
		loading := false
		if b.path != "" {
			cw, ch := measure, 0
			if s := b.embed.Size; s != nil {
				if s.Width != nil {
					cw = s.Width.Cells(measure)
				}
				if s.Height != nil {
					ch = s.Height.Rows(measure)
				}
			}
			// drawn in the background on a miss (imageasync.go)
			rows, _ = imageRows(b.path, cw, ch, b.embed.Size != nil)
			loading = rows == nil
		}
		chip := rows == nil
		if chip {
			// a chip while the image is drawn in the background, or
			// when it cannot be drawn at all
			rows = []string{mediaChip(p, b.embed, measure, loading)}
		}
		width := 0
		for _, r := range rows {
			width = max(width, lipgloss.Width(r))
		}
		off := 0
		if !chip { // chips start at the margin (mediaChip)
			off = b.embed.Offset(width, measure)
		}
		pad := strings.Repeat(" ", margin+off)
		for _, r := range rows {
			out = append(out, pad+r)
		}
	}
	return out
}
