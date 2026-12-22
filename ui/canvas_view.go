package ui

// The canvas view (JSON Canvas 1.0, SPEC-PARTE2 §6, TUI): nodes drawn
// as boxes at their scaled positions (text nodes with a wrapped
// markdown snippet, file nodes with the note's title and first lines,
// link nodes with the host, groups as labelled frames), edges routed as
// box-drawing elbows with arrowheads and labels, colours from the node
// and edge colours. The view pans (arrows, hjkl with nothing selected,
// mouse drag, wheel) and zooms (+ _ zi zo, 0 / zf fits); hjkl move the
// selection to the nearest node in that direction, Tab cycles in
// reading order. Read-only: Edit is the app / web (zv shows the JSON).
//
// Drawing never touches the disk: the parse is cached per buffer
// generation, file nodes' titles and first lines are read after each
// update (warmCanvasFiles), and a frame is reused while nothing that
// shapes it changed.

import (
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"math"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/theme"
)

const (
	// canvasZoom100 is "100 %": cells per world unit across (a 250 px
	// node is 25 columns). Rows are half as dense (cells are ~2:1).
	canvasZoom100  = 0.1
	canvasZoomMin  = 0.01
	canvasZoomMax  = 0.4
	canvasZoomStep = 1.25
	// canvasFitMin: a fit that would make nodes smaller than this opens
	// at canvasOpenZoom around the first node instead.
	canvasFitMin   = 0.04
	canvasOpenZoom = 0.07
	// canvasMaxFiles caps the file nodes whose notes are read.
	canvasMaxFiles = 200
	// canvasSnippetBytes is what is read of a file node's note.
	canvasSnippetBytes = 4096
)

// canvasState is the canvas view's per-pane state.
type canvasState struct {
	zoom, vx, vy float64 // vx, vy: world point at the view's top-left
	placed       bool    // the viewport was set (fit on first draw)
	nosel        bool    // nothing selected (Esc): hjkl pan
	outline      bool    // gO: the outline instead of the drawing
	vw, vh       int     // last drawn size (cells)
	// parse cache
	buf    *noteBuffer
	gen    int
	parsed bool
	doc    *canvas.Canvas
	order  []int // reading order (node indexes); crow indexes it
	warn   string
	// file nodes: title and first lines, read in Update
	files    map[string]canvasFile
	filesVer int
	// frame cache and mouse targets
	frameKey string
	frame    []string
	snips    map[string][]snipLine // node snippets by text and size
	hits     []canvasHit
	drag     *canvasDrag
}

type canvasFile struct {
	title   string
	body    string
	missing bool
}

type canvasHit struct{ x0, y0, x1, y1, node int }

type canvasDrag struct {
	x, y   int
	vx, vy float64
}

// canvasDoc is the parsed buffer (cached per generation). Invalid JSON
// mid-edit keeps the last good parse with a warning.
func (p *notePane) canvasDoc() (*canvas.Canvas, []int, string) {
	cs := &p.cv
	g := p.buf.eng.Gen()
	if cs.parsed && cs.buf == p.buf && cs.gen == g {
		return cs.doc, cs.order, cs.warn
	}
	cs.parsed, cs.buf, cs.gen, cs.warn = true, p.buf, g, ""
	c, err := canvas.Parse([]byte(p.buf.eng.Text()))
	switch {
	case err == nil:
		p.buf.lastCanvas = c
	case p.buf.lastCanvas != nil:
		c, cs.warn = p.buf.lastCanvas, i18n.T(i18n.CanvasInvalidShowingLast)
	default:
		c, cs.warn = nil, err.Error()
	}
	cs.doc = c
	cs.order = nil
	cs.snips = nil
	if c != nil {
		cs.order = canvas.ReadingOrder(c.Nodes)
	}
	return cs.doc, cs.order, cs.warn
}

// canvasFocus is the selected node's index in Nodes (-1: none).
func (p *notePane) canvasFocus() int {
	c, order, _ := p.canvasDoc()
	if c == nil || len(order) == 0 || p.cv.nosel {
		return -1
	}
	p.crow = clamp(p.crow, 0, len(order)-1)
	return order[p.crow]
}

// focusNode selects node i (an index in Nodes).
func (p *notePane) focusNode(i int) {
	_, order, _ := p.canvasDoc()
	for k, n := range order {
		if n == i {
			p.crow = k
			p.cv.nosel = false
			p.canvasReveal(i)
			return
		}
	}
}

// canvas viewport math ------------------------------------------------

func (cs *canvasState) viewSize() (int, int) {
	w, h := cs.vw, cs.vh
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 20
	}
	return w, h
}

func (cs *canvasState) toCell(x, y float64) (int, int) {
	return int(math.Floor((x - cs.vx) * cs.zoom)), int(math.Floor((y - cs.vy) * cs.zoom / 2))
}

// cellRect is a node's box in cells, [x0, x1) × [y0, y1), at least
// 4 × 3 so a border and a line fit.
func (cs *canvasState) cellRect(n canvas.Node) (x0, y0, x1, y1 int) {
	r := n.Rect()
	x0, y0 = cs.toCell(r.X, r.Y)
	x1, y1 = cs.toCell(r.X+r.W, r.Y+r.H)
	return x0, y0, max(x1, x0+4), max(y1, y0+3)
}

// fit frames every node (or the rect r) in the view.
func (cs *canvasState) fit(r canvas.Rect, capZoom float64) {
	w, h := cs.viewSize()
	zx := float64(max(1, w-4)) / math.Max(1, r.W)
	zy := float64(max(1, h-2)) * 2 / math.Max(1, r.H)
	cs.zoom = math.Max(canvasZoomMin, math.Min(capZoom, math.Min(zx, zy)))
	cx, cy := r.Center()
	cs.centerOn(cx, cy)
}

// centerOn puts world point (x, y) at the view's centre.
func (cs *canvasState) centerOn(x, y float64) {
	w, h := cs.viewSize()
	cs.vx = x - float64(w)/2/cs.zoom
	cs.vy = y - float64(h)/2*2/cs.zoom
}

func (cs *canvasState) zoomBy(f float64) {
	w, h := cs.viewSize()
	cx := cs.vx + float64(w)/2/cs.zoom
	cy := cs.vy + float64(h)/2*2/cs.zoom
	cs.zoom = math.Max(canvasZoomMin, math.Min(canvasZoomMax, cs.zoom*f))
	cs.centerOn(cx, cy)
}

// panCells moves the view by (dx, dy) cells.
func (cs *canvasState) panCells(dx, dy int) {
	cs.vx += float64(dx) / cs.zoom
	cs.vy += float64(dy) * 2 / cs.zoom
}

// canvasPlace sets the first viewport: everything when it fits at a
// readable size, else the first node at the opening zoom.
func (p *notePane) canvasPlace() {
	cs := &p.cv
	if cs.placed {
		return
	}
	c, order, _ := p.canvasDoc()
	if c == nil {
		return
	}
	cs.placed = true
	cs.zoom = canvasZoom100
	r, ok := canvas.Bounds(c.Nodes)
	if !ok {
		cs.vx, cs.vy = 0, 0
		return
	}
	cs.fit(r, canvasZoom100)
	if cs.zoom < canvasFitMin && len(order) > 0 {
		cs.zoom = canvasOpenZoom
		x, y := c.Nodes[order[0]].Rect().Center()
		cs.centerOn(x, y)
		p.canvasReveal(order[0])
	}
}

// canvasFit frames the whole canvas (0, zf).
func (p *notePane) canvasFit() {
	c, _, _ := p.canvasDoc()
	if c == nil {
		return
	}
	p.cv.placed = true
	if r, ok := canvas.Bounds(c.Nodes); ok {
		p.cv.fit(r, canvasZoom100)
	}
}

// canvasReveal pans the least needed to show node i (its top-left when
// it is larger than the view).
func (p *notePane) canvasReveal(i int) {
	c, _, _ := p.canvasDoc()
	cs := &p.cv
	if c == nil || i < 0 || i >= len(c.Nodes) || !cs.placed {
		return
	}
	w, h := cs.viewSize()
	h-- // the info line
	x0, y0, x1, y1 := cs.cellRect(c.Nodes[i])
	dx, dy := 0, 0
	switch {
	case x1-x0 > w-2 || x0 < 1:
		dx = x0 - 1
	case x1 > w-1:
		dx = x1 - (w - 1)
	}
	switch {
	case y1-y0 > h-1 || y0 < 0:
		dy = y0
	case y1 > h:
		dy = y1 - h
	}
	if dx != 0 || dy != 0 {
		cs.panCells(dx, dy)
	}
}

// markdown snippets ---------------------------------------------------

var (
	reSnipWiki  = regexp.MustCompile(`!?\[\[([^\]|#]*)(?:#[^\]|]*)?(?:\|([^\]]*))?\]\]`)
	reSnipLink  = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	reSnipEmph  = regexp.MustCompile(`(\*\*|__|==|~~|` + "`" + `)`)
	reSnipList  = regexp.MustCompile(`^(\s*)([-*+]) (\[(.)\] )?`)
	reSnipHead  = regexp.MustCompile(`^(#{1,6})\s+`)
	reSnipQuote = regexp.MustCompile(`^>\s?(\[![^\]]*\][+-]?\s*)?`)
)

// snipLine is one line of a node snippet.
type snipLine struct {
	text string
	kind byte // 'h' heading, 'c' code, 'q' quote, 0 text
}

// mdInline strips inline markdown down to what it reads as.
func mdInline(s string) string {
	s = reSnipWiki.ReplaceAllStringFunc(s, func(m string) string {
		sm := reSnipWiki.FindStringSubmatch(m)
		if sm[2] != "" {
			return sm[2]
		}
		return strings.TrimSuffix(path.Base(sm[1]), ".md")
	})
	s = reSnipLink.ReplaceAllString(s, "$1")
	return reSnipEmph.ReplaceAllString(s, "")
}

// mdSnippet is markdown as a few wrapped lines for a node box:
// headings bold, lists with bullets and task boxes, quotes and code
// marked, blank runs collapsed. The reader / K card render the real
// prose; this is a glance.
func mdSnippet(text string, w, maxLines int) []snipLine {
	if w < 2 || maxLines < 1 {
		return nil
	}
	ascii := asciiOnly()
	var out []snipLine
	inFence, blank, cut := false, false, false
	push := func(l snipLine) bool {
		if len(out) >= maxLines {
			cut = true
			return false
		}
		out = append(out, l)
		return true
	}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		t := strings.TrimSpace(raw)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if t == "" && !inFence {
			blank = len(out) > 0
			continue
		}
		if blank {
			blank = false
			if maxLines > 3 && !push(snipLine{}) {
				break
			}
		}
		if inFence {
			if !push(snipLine{truncate(strings.ReplaceAll(raw, "\t", "  "), w), 'c'}) {
				break
			}
			continue
		}
		kind := byte(0)
		lead, cont := "", ""
		if m := reSnipHead.FindString(t); m != "" {
			t, kind = t[len(m):], 'h'
		} else if m := reSnipQuote.FindString(t); m != "" {
			t, kind = t[len(m):], 'q'
			lead, cont = pick(ascii, "| ", "│ "), pick(ascii, "| ", "│ ")
		} else if m := reSnipList.FindStringSubmatch(raw); m != nil {
			t = strings.TrimSpace(raw[len(m[0]):])
			lead = pick(ascii, "* ", "• ")
			if m[3] != "" {
				lead = pick(ascii, "[ ] ", "☐ ")
				if m[4] != " " {
					lead = pick(ascii, "[x] ", "☑ ")
				}
			}
			lead = strings.Repeat(" ", min(4, len(m[1]))) + lead
			cont = strings.Repeat(" ", runewidth.StringWidth(lead))
		} else if t == "---" || t == "***" {
			if !push(snipLine{strings.Repeat(pick(ascii, "-", "─"), min(w, 8)), 'q'}) {
				break
			}
			continue
		}
		wrapped := wrapWords(mdInline(t), max(1, w-runewidth.StringWidth(lead)))
		for i, l := range wrapped {
			pre := lead
			if i > 0 {
				pre = cont
			}
			if !push(snipLine{pre + l, kind}) {
				break
			}
		}
	}
	for len(out) > 1 && out[len(out)-1].text == "" {
		out = out[:len(out)-1]
	}
	if cut && len(out) > 0 {
		last := &out[len(out)-1]
		if !strings.HasSuffix(last.text, "…") {
			last.text = truncate(last.text, w-1) + "…"
		}
	}
	return out
}

// snippet is mdSnippet memoised per pane (text, width, lines).
func (cs *canvasState) snippet(text string, w, n int) []snipLine {
	key := fmt.Sprintf("%d/%d/%v/", w, n, asciiOnly()) + text
	if l, ok := cs.snips[key]; ok {
		return l
	}
	if cs.snips == nil || len(cs.snips) > 2048 {
		cs.snips = map[string][]snipLine{}
	}
	l := mdSnippet(text, w, n)
	cs.snips[key] = l
	return l
}

// file nodes ------------------------------------------------------------

// warmCanvasFiles reads the title and first lines of the notes that the
// visible canvases' file nodes point at, once per path (after updates,
// never while drawing).
func (m *Model) warmCanvasFiles() {
	if m.ws == nil || m.viewMode != ViewFullNote {
		return
	}
	for _, p := range m.ws.leaves() {
		if p.view != viewCanvas || p.cal != nil || p.proj != nil || p.p2 != nil {
			continue
		}
		c, _, _ := p.canvasDoc()
		if c == nil {
			continue
		}
		cs := &p.cv
		if cs.files == nil {
			cs.files = map[string]canvasFile{}
		}
		read := 0
		for _, n := range c.Nodes {
			if n.Type != "file" || n.File == "" {
				continue
			}
			if _, ok := cs.files[n.File]; ok || len(cs.files) >= canvasMaxFiles {
				continue
			}
			cs.files[n.File] = m.readCanvasFile(n.File)
			read++
		}
		if read > 0 {
			cs.filesVer++
		}
	}
}

func (m *Model) readCanvasFile(rel string) canvasFile {
	abs := filepath.Join(m.rootDir, filepath.FromSlash(rel))
	base := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	if !pathIsInsideVault(m.rootDir, abs) {
		return canvasFile{title: base, missing: true}
	}
	if !strings.EqualFold(path.Ext(rel), ".md") {
		// images, canvases, attachments: the name says it
		return canvasFile{title: path.Base(rel)}
	}
	n, err := filesystem.ReadNote(abs)
	if err != nil {
		return canvasFile{title: base, missing: true}
	}
	f := canvasFile{title: n.Title, body: n.Content}
	if f.title == "" {
		f.title = base
	}
	if len(f.body) > canvasSnippetBytes {
		f.body = f.body[:canvasSnippetBytes]
	}
	return f
}

// colours ---------------------------------------------------------------

// canvasPresets are JSON Canvas "1".."6": red, orange, yellow, green,
// cyan, purple (Obsidian's hues; termenv degrades them to 256 / 16
// colours).
var canvasPresets = map[string]string{"1": "#e93147", "2": "#ec7500", "3": "#e0ac00", "4": "#08b94e", "5": "#00bfbc", "6": "#7852ee"}

var reHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// canvasColor is a node / edge colour ("" when none or NO_COLOR).
func canvasColor(c string) lipgloss.Color {
	if mono || c == "" {
		return ""
	}
	if h, ok := canvasPresets[c]; ok {
		return lipgloss.Color(h)
	}
	if reHexColor.MatchString(c) {
		return lipgloss.Color(c)
	}
	return ""
}

// the cell grid -----------------------------------------------------------

const (
	dirL = 1 << iota
	dirR
	dirU
	dirD
)

type gcell struct {
	r    rune // 0: blank (or the tail of a wide rune when skip)
	skip bool
	dirs uint8 // edge strokes through the cell
	st   int   // style index
	node bool  // inside a node box (labels go around it)
}

type cgrid struct {
	w, h   int
	cells  []gcell
	styles []lipgloss.Style
	keys   map[string]int
}

func newGrid(w, h int) *cgrid {
	g := &cgrid{w: w, h: h, cells: make([]gcell, w*h), keys: map[string]int{}}
	g.styles = append(g.styles, lipgloss.NewStyle())
	return g
}

// style registers a style under key (styles repeat per node / edge).
func (g *cgrid) style(key string, mk func() lipgloss.Style) int {
	if i, ok := g.keys[key]; ok {
		return i
	}
	g.styles = append(g.styles, mk())
	g.keys[key] = len(g.styles) - 1
	return len(g.styles) - 1
}

func (g *cgrid) at(x, y int) *gcell {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return nil
	}
	return &g.cells[y*g.w+x]
}

func (g *cgrid) put(x, y int, r rune, st int) {
	c := g.at(x, y)
	if c == nil {
		return
	}
	if c.skip && x > 0 {
		// overwriting the tail of a wide rune blanks its head
		if h := g.at(x-1, y); h != nil {
			h.r = ' '
		}
	}
	*c = gcell{r: r, st: st}
	if runewidth.RuneWidth(r) == 2 {
		if t := g.at(x+1, y); t != nil {
			*t = gcell{skip: true, st: st}
		} else {
			c.r = ' '
		}
	}
}

// text writes s from (x, y), at most w columns.
func (g *cgrid) text(x, y int, s string, st, w int) {
	s = truncate(s, w)
	used := 0
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if used+rw > w {
			break
		}
		g.put(x+used, y, r, st)
		used += rw
	}
}

// stroke adds edge strokes to a cell (box-drawing joins them).
func (g *cgrid) stroke(x, y int, d uint8, st int) {
	c := g.at(x, y)
	if c == nil {
		return
	}
	if c.r != 0 && c.dirs == 0 {
		return // text (a label) stays on top
	}
	c.dirs |= d
	c.st = st
}

var boxJoin = func() [16]rune {
	var t [16]rune
	t[dirL], t[dirR], t[dirL|dirR] = '─', '─', '─'
	t[dirU], t[dirD], t[dirU|dirD] = '│', '│', '│'
	t[dirD|dirR], t[dirD|dirL], t[dirU|dirR], t[dirU|dirL] = '╭', '╮', '╰', '╯'
	t[dirU|dirD|dirR], t[dirU|dirD|dirL] = '├', '┤'
	t[dirL|dirR|dirD], t[dirL|dirR|dirU] = '┬', '┴'
	t[dirL|dirR|dirU|dirD] = '┼'
	return t
}()

var boxJoinASCII = func() [16]rune {
	var t [16]rune
	for i := range t {
		t[i] = '+'
	}
	t[dirL], t[dirR], t[dirL|dirR] = '-', '-', '-'
	t[dirU], t[dirD], t[dirU|dirD] = '|', '|', '|'
	return t
}()

// lines renders the grid, one ANSI string per row (runs of one style
// share an escape).
func (g *cgrid) lines() []string {
	join := boxJoin
	if asciiOnly() {
		join = boxJoinASCII
	}
	out := make([]string, g.h)
	var b, run strings.Builder
	for y := 0; y < g.h; y++ {
		b.Reset()
		cur := -1
		flush := func() {
			if run.Len() == 0 {
				return
			}
			if cur <= 0 {
				b.WriteString(run.String())
			} else {
				b.WriteString(g.styles[cur].Render(run.String()))
			}
			run.Reset()
		}
		for x := 0; x < g.w; x++ {
			c := g.cells[y*g.w+x]
			if c.skip {
				continue
			}
			r := c.r
			if r == 0 {
				r = ' '
				if c.dirs != 0 {
					r = join[c.dirs]
				}
			}
			st := c.st
			if r == ' ' {
				st = 0
			}
			if st != cur {
				flush()
				cur = st
			}
			run.WriteRune(r)
		}
		flush()
		out[y] = b.String()
	}
	return out
}

// borders -----------------------------------------------------------------

type borderSet struct{ tl, tr, bl, br, h, v rune }

var (
	borderRound  = borderSet{'╭', '╮', '╰', '╯', '─', '│'}
	borderHeavy  = borderSet{'┏', '┓', '┗', '┛', '━', '┃'}
	borderDashed = borderSet{'╭', '╮', '╰', '╯', '┄', '┆'}
	borderASCII  = borderSet{'+', '+', '+', '+', '-', '|'}
	borderASCIIF = borderSet{'#', '#', '#', '#', '=', '#'}
)

func (g *cgrid) box(x0, y0, x1, y1 int, b borderSet, st int, fill bool) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			edge := y == y0 || y == y1-1 || x == x0 || x == x1-1
			if !edge {
				if fill {
					if c := g.at(x, y); c != nil {
						*c = gcell{r: ' ', node: true}
					}
				}
				continue
			}
			r := b.h
			switch {
			case y == y0 && x == x0:
				r = b.tl
			case y == y0 && x == x1-1:
				r = b.tr
			case y == y1-1 && x == x0:
				r = b.bl
			case y == y1-1 && x == x1-1:
				r = b.br
			case x == x0 || x == x1-1:
				r = b.v
			}
			g.put(x, y, r, st)
			if c := g.at(x, y); c != nil && fill {
				c.node = true
			}
		}
	}
}

// free reports whether a label may take [x, x+w) on row y: on the view,
// over nothing but blank cells and horizontal edge strokes.
func (g *cgrid) free(x, y, w int) bool {
	for i := x; i < x+w; i++ {
		c := g.at(i, y)
		if c == nil || c.node || (c.r != 0 && c.r != ' ') || c.skip || c.dirs&(dirU|dirD) != 0 {
			return false // a node, an arrowhead, a frame or another label
		}
	}
	return true
}

// label writes an edge label near (x, y): centred on the line, else
// just above or below it; never over a node (a label with no room is
// cut to the free run at the centre).
func (g *cgrid) label(x, y int, s string, st int) {
	w := runewidth.StringWidth(s)
	for _, dy := range []int{0, -1, 1} {
		for k := 0; k <= w; k++ {
			dx := (k + 1) / 2
			if k%2 == 1 {
				dx = -dx
			}
			if g.free(x-w/2+dx, y+dy, w) {
				g.text(x-w/2+dx, y+dy, s, st, w)
				return
			}
		}
	}
	lo, hi := x, x
	for lo-1 >= 0 && g.free(lo-1, y, 1) && x-lo < w/2 {
		lo--
	}
	for g.free(hi, y, 1) && hi-lo < w {
		hi++
	}
	if hi-lo >= 4 {
		g.text(lo, y, truncate(s, hi-lo), st, hi-lo)
	}
}

// edges ---------------------------------------------------------------------

type cpt struct{ x, y int }

// anchor is the cell just outside node box r on side s.
func anchor(x0, y0, x1, y1 int, s string) cpt {
	mx, my := (x0+x1-1)/2, (y0+y1-1)/2
	switch s {
	case "left":
		return cpt{x0 - 1, my}
	case "right":
		return cpt{x1, my}
	case "top":
		return cpt{mx, y0 - 1}
	}
	return cpt{mx, y1}
}

// inward is the stroke from an anchor into its node.
func inward(s string) uint8 {
	switch s {
	case "left":
		return dirR
	case "right":
		return dirL
	case "top":
		return dirD
	}
	return dirU
}

func horizontal(s string) bool { return s == "left" || s == "right" }

// route is an elbow path from a to b: out of a along its side's axis,
// across, then into b along its side's axis.
func route(a cpt, as string, b cpt, bs string) []cpt {
	switch {
	case horizontal(as) && horizontal(bs):
		mx := (a.x + b.x) / 2
		return []cpt{a, {mx, a.y}, {mx, b.y}, b}
	case !horizontal(as) && !horizontal(bs):
		my := (a.y + b.y) / 2
		return []cpt{a, {a.x, my}, {b.x, my}, b}
	case horizontal(as):
		return []cpt{a, {b.x, a.y}, b}
	}
	return []cpt{a, {a.x, b.y}, b}
}

// strokePath draws the polyline (consecutive points share an axis).
func (g *cgrid) strokePath(pts []cpt, st int) {
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		switch {
		case a.y == b.y && a.x != b.x:
			lo, hi := min(a.x, b.x), max(a.x, b.x)
			for x := lo; x <= hi; x++ {
				var d uint8
				if x > lo {
					d |= dirL
				}
				if x < hi {
					d |= dirR
				}
				g.stroke(x, a.y, d, st)
			}
		case a.x == b.x && a.y != b.y:
			lo, hi := min(a.y, b.y), max(a.y, b.y)
			for y := lo; y <= hi; y++ {
				var d uint8
				if y > lo {
					d |= dirU
				}
				if y < hi {
					d |= dirD
				}
				g.stroke(a.x, y, d, st)
			}
		}
	}
}

// arrowGlyph is the arrowhead pointing into a node through side s.
func arrowGlyph(s string) rune {
	if asciiOnly() {
		return map[string]rune{"left": '>', "right": '<', "top": 'v', "bottom": '^'}[s]
	}
	return map[string]rune{"left": '▶', "right": '◀', "top": '▼', "bottom": '▲'}[s]
}

// longestSegment is the midpoint of the path's longest segment and
// whether it runs across (for the label).
func longestSegment(pts []cpt) (cpt, bool) {
	best, bl, across := cpt{}, -1, true
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		l := abs(a.x-b.x) + abs(a.y-b.y)
		if l > bl {
			bl, best, across = l, cpt{(a.x + b.x) / 2, (a.y + b.y) / 2}, a.y == b.y
		}
	}
	return best, across
}

// drawing -------------------------------------------------------------------

func nodeGlyph(n canvas.Node) string {
	ascii := asciiOnly()
	switch n.Type {
	case "file":
		switch strings.ToLower(path.Ext(n.File)) {
		case ".canvas":
			return pick(ascii, "%", "◈")
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".avif":
			return pick(ascii, "img", "▣")
		case ".md":
			return pick(ascii, "-", "▤")
		}
		return pick(ascii, "-", "◇")
	case "link":
		return pick(ascii, "->", "↗")
	case "group":
		return pick(ascii, "[]", "▢")
	}
	return pick(ascii, "~", "¶")
}

func nodeKindName(n canvas.Node) string {
	switch n.Type {
	case "file":
		return i18n.T(i18n.CanvasKindNote)
	case "link":
		return i18n.T(i18n.CanvasKindLink)
	case "group":
		return i18n.T(i18n.CanvasKindGroup)
	}
	return i18n.T(i18n.CanvasKindText)
}

// canvasNodeTitle is a node's one-line name (file nodes: the note's
// title when read).
func (p *notePane) canvasNodeTitle(n canvas.Node) string {
	switch n.Type {
	case "file":
		if f, ok := p.cv.files[n.File]; ok && f.title != "" {
			if n.Subpath != "" {
				return f.title + " " + n.Subpath
			}
			return f.title
		}
		return strings.TrimSuffix(path.Base(n.File), ".md") + n.Subpath
	case "link":
		return canvas.Host(n.URL)
	}
	return n.Title()
}

// renderCanvas draws the canvas body (w × h under the pane header).
func (m Model) renderCanvas(p *notePane, w, h int) []string {
	t := theme.Current
	c, order, warn := p.canvasDoc()
	cs := &p.cv
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	var head []string
	if warn != "" {
		head = append(head, lipgloss.NewStyle().Foreground(t.Warning).Render(" ⚠ "+truncate(warn, w-4)))
	}
	if c == nil || len(c.Nodes) == 0 {
		cs.hits = nil
		msg := i18n.T(i18n.CanvasEmpty)
		sub := i18n.T(i18n.CanvasEditInAppWeb)
		if c == nil {
			msg = i18n.T(i18n.CanvasUnreadable)
		}
		return append(head, "", "  "+lipgloss.NewStyle().Bold(true).Render(msg), "  "+dim.Render(sub))
	}
	if cs.outline || w < 30 || h < 8 {
		return append(head, m.renderCanvasOutline(p, w, h-len(head))...)
	}
	bodyH := h - len(head) - 1
	cs.vw, cs.vh = w, bodyH+1
	p.canvasPlace()
	focus := p.canvasFocus()
	key := fmt.Sprintf("%p/%d/%d/%d/%g/%g/%g/%d/%d/%s/%v/%v/%d", p.buf, cs.gen, w, h, cs.zoom, cs.vx, cs.vy, focus, len(order), t.Key(), mono, asciiOnly(), cs.filesVer)
	if key == cs.frameKey && cs.frame != nil {
		return cs.frame
	}
	g := newGrid(w, bodyH)
	cs.hits = cs.hits[:0]
	m.drawCanvas(p, g, c, order, focus)
	out := append(head, g.lines()...)
	out = append(out, m.canvasInfo(p, c, order, focus, w, bodyH))
	cs.frameKey, cs.frame = key, out
	return out
}

// drawCanvas fills the grid: groups, then edges, then nodes, the
// selected node last.
func (m Model) drawCanvas(p *notePane, g *cgrid, c *canvas.Canvas, order []int, focus int) {
	t := theme.Current
	cs := &p.cv
	rects := make([][4]int, len(c.Nodes))
	for i, n := range c.Nodes {
		x0, y0, x1, y1 := cs.cellRect(n)
		rects[i] = [4]int{x0, y0, x1, y1}
	}
	visible := func(i int) bool {
		r := rects[i]
		return r[2] > 0 && r[3] > 0 && r[0] < g.w && r[1] < g.h
	}
	colorOr := func(c string, def lipgloss.Color) lipgloss.Color {
		if col := canvasColor(c); col != "" {
			return col
		}
		return def
	}
	focusSt := g.style("focus", func() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.Accent).Bold(true) })
	// groups, largest first (nested frames stay visible)
	groups := []int{}
	for i, n := range c.Nodes {
		if n.Type == "group" && visible(i) {
			groups = append(groups, i)
		}
	}
	for a := 1; a < len(groups); a++ {
		for b := a; b > 0; b-- {
			ra, rb := c.Nodes[groups[b]].Rect(), c.Nodes[groups[b-1]].Rect()
			if ra.W*ra.H > rb.W*rb.H {
				groups[b], groups[b-1] = groups[b-1], groups[b]
			}
		}
	}
	for _, i := range groups {
		m.drawGroup(p, g, c.Nodes[i], rects[i], i == focus, focusSt, colorOr)
		r := rects[i]
		cs.hits = append(cs.hits, canvasHit{r[0], r[1], r[2], r[3], i})
	}
	// edges
	byID := map[string]int{}
	for i, n := range c.Nodes {
		byID[n.ID] = i
	}
	type pending struct {
		at  cpt
		s   string
		st  int
		acr bool
	}
	var labels []pending
	for _, e := range c.Edges {
		a, okA := byID[e.FromNode]
		b, okB := byID[e.ToNode]
		if !okA || !okB || a == b {
			continue
		}
		fs, ts := canvas.EdgeSides(e, c.Nodes[a].Rect(), c.Nodes[b].Rect())
		ra, rb := rects[a], rects[b]
		pa, pb := anchor(ra[0], ra[1], ra[2], ra[3], fs), anchor(rb[0], rb[1], rb[2], rb[3], ts)
		hot := a == focus || b == focus
		key := "edge/" + e.Color
		mk := func() lipgloss.Style { return lipgloss.NewStyle().Foreground(colorOr(e.Color, t.TextDim)) }
		if hot {
			key, mk = "edge/hot", func() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.Accent) }
		}
		st := g.style(key, mk)
		pts := route(pa, fs, pb, ts)
		g.strokePath(pts, st)
		g.stroke(pa.x, pa.y, inward(fs), st)
		g.stroke(pb.x, pb.y, inward(ts), st)
		if e.ArrowAtEnd() {
			g.put(pb.x, pb.y, arrowGlyph(ts), st)
		}
		if e.ArrowAtStart() {
			g.put(pa.x, pa.y, arrowGlyph(fs), st)
		}
		if e.Label != "" {
			mid, across := longestSegment(pts)
			lbl := " " + truncate(e.Label, 24) + " "
			lw := runewidth.StringWidth(lbl)
			lst := g.style(key+"/label", func() lipgloss.Style { return mk().Italic(true) })
			if !across {
				mid.x += lw / 2
				lbl = strings.TrimLeft(lbl, " ")
			}
			labels = append(labels, pending{mid, lbl, lst, across})
		}
	}
	// nodes in reading order, the selection last
	for _, i := range order {
		if c.Nodes[i].Type == "group" || i == focus || !visible(i) {
			continue
		}
		m.drawNode(p, g, c.Nodes[i], rects[i], false, focusSt, colorOr)
		r := rects[i]
		cs.hits = append(cs.hits, canvasHit{r[0], r[1], r[2], r[3], i})
	}
	if focus >= 0 && c.Nodes[focus].Type != "group" && visible(focus) {
		m.drawNode(p, g, c.Nodes[focus], rects[focus], true, focusSt, colorOr)
		r := rects[focus]
		cs.hits = append(cs.hits, canvasHit{r[0], r[1], r[2], r[3], focus})
	}
	for _, l := range labels {
		g.label(l.at.x, l.at.y, l.s, l.st)
	}
}

func (m Model) drawGroup(p *notePane, g *cgrid, n canvas.Node, r [4]int, focused bool, focusSt int, colorOr func(string, lipgloss.Color) lipgloss.Color) {
	t := theme.Current
	col := colorOr(n.Color, t.Border)
	st := g.style("group/"+n.Color, func() lipgloss.Style { return lipgloss.NewStyle().Foreground(col) })
	b := borderDashed
	if asciiOnly() {
		b = borderASCII
	}
	if focused {
		st, b = focusSt, borderHeavy
		if asciiOnly() {
			b = borderASCIIF
		}
	}
	g.box(r[0], r[1], r[2], r[3], b, st, false)
	label := n.Label
	if label == "" {
		label = i18n.T(i18n.CanvasKindGroup)
	}
	lst := g.style("grouplabel/"+n.Color, func() lipgloss.Style {
		return lipgloss.NewStyle().Foreground(colorOr(n.Color, t.Secondary)).Bold(true)
	})
	if focused {
		lst = focusSt
	}
	// the label sits over the frame's top-left corner (as in Obsidian),
	// on the border when the frame touches the view's top
	if r[1] > 0 {
		g.text(max(0, r[0]), r[1]-1, label, lst, max(4, r[2]-max(0, r[0])))
	} else {
		g.text(r[0]+2, r[1], " "+label+" ", lst, max(0, r[2]-r[0]-4))
	}
}

func (m Model) drawNode(p *notePane, g *cgrid, n canvas.Node, r [4]int, focused bool, focusSt int, colorOr func(string, lipgloss.Color) lipgloss.Color) {
	t := theme.Current
	ascii := asciiOnly()
	col := colorOr(n.Color, t.Border)
	st := g.style("node/"+n.Color, func() lipgloss.Style { return lipgloss.NewStyle().Foreground(col) })
	b := borderRound
	if ascii {
		b = borderASCII
	}
	if focused {
		st, b = focusSt, borderHeavy
		if ascii {
			b = borderASCIIF
		}
	}
	g.box(r[0], r[1], r[2], r[3], b, st, true)
	x, y := r[0]+2, r[1]+1
	iw, ih := r[2]-r[0]-4, r[3]-r[1]-2
	if iw < 1 {
		x, iw = r[0]+1, r[2]-r[0]-2
	}
	if iw < 1 || ih < 1 {
		return
	}
	titleSt := g.style("title/"+n.Color, func() lipgloss.Style {
		return lipgloss.NewStyle().Bold(true).Foreground(colorOr(n.Color, t.Primary))
	})
	dimSt := g.style("dim", func() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.TextDim) })
	textSt := g.style("text", func() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.Text) })
	headSt := g.style("head", func() lipgloss.Style { return lipgloss.NewStyle().Bold(true).Foreground(t.Text) })
	codeSt := g.style("code", func() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.Accent) })
	errSt := g.style("err", func() lipgloss.Style { return lipgloss.NewStyle().Foreground(t.Error) })
	snip := func(lines []snipLine, y0 int, base int) {
		for i, l := range lines {
			s := base
			switch l.kind {
			case 'h':
				s = headSt
			case 'c':
				s = codeSt
			case 'q':
				s = dimSt
			}
			g.text(x, y0+i, l.text, s, iw)
		}
	}
	switch n.Type {
	case "file":
		f, ok := p.cv.files[n.File]
		g.text(x, y, nodeGlyph(n)+" "+p.canvasNodeTitle(n), titleSt, iw)
		switch {
		case ok && f.missing && ih > 1:
			g.text(x, y+1, i18n.T(i18n.CanvasFileMissing), errSt, iw)
		case ok && f.body != "" && ih > 1:
			snip(p.cv.snippet(f.body, iw, ih-1), y+1, dimSt)
		case ih > 1 && path.Dir(n.File) != ".":
			g.text(x, y+1, path.Dir(n.File)+"/", dimSt, iw)
		}
	case "link":
		g.text(x, y, nodeGlyph(n)+" "+canvas.Host(n.URL), titleSt, iw)
		if ih > 1 {
			for i, l := range strings.Split(wrapHard(n.URL, iw), "\n") {
				if i >= ih-1 {
					break
				}
				g.text(x, y+1+i, l, dimSt, iw)
			}
		}
	default:
		lines := p.cv.snippet(n.Text, iw, ih)
		if len(lines) == 0 {
			g.text(x, y, i18n.T(i18n.CanvasEmptyText), dimSt, iw)
		}
		snip(lines, y, textSt)
	}
}

// canvasInfo is the line under the drawing: the selection (kind,
// title, links) and, on the right, nodes off screen per direction,
// the zoom and the position.
func (m Model) canvasInfo(p *notePane, c *canvas.Canvas, order []int, focus, w, h int) string {
	t := theme.Current
	cs := &p.cv
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	left := ""
	if focus >= 0 {
		n := c.Nodes[focus]
		left = " " + lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render(nodeGlyph(n)+" "+truncate(p.canvasNodeTitle(n), max(8, w/3))) +
			dim.Render(" · "+nodeKindName(n))
		if d := c.Degree(n.ID); d > 0 {
			left += dim.Render(" · " + i18n.N(i18n.CanvasEdgesN, d))
		}
		switch n.Type {
		case "file":
			left += dim.Render(i18n.T(i18n.CanvasFootFile))
		case "link":
			left += dim.Render(i18n.T(i18n.CanvasFootLink))
		case "group":
			left += dim.Render(i18n.T(i18n.CanvasFootGroup))
		default:
			left += dim.Render(i18n.T(i18n.CanvasFootText))
		}
	} else {
		left = dim.Render(" " + i18n.T(i18n.CanvasNoSelection))
	}
	// off-screen counts
	var l, r, u, d int
	for _, n := range c.Nodes {
		x0, y0, x1, y1 := cs.cellRect(n)
		switch {
		case x1 <= 0:
			l++
		case x0 >= w:
			r++
		case y1 <= 0:
			u++
		case y0 >= h:
			d++
		}
	}
	ascii := asciiOnly()
	var parts []string
	for _, x := range []struct {
		n int
		g string
	}{{l, pick(ascii, "<", "◂")}, {u, pick(ascii, "^", "▴")}, {d, pick(ascii, "v", "▾")}, {r, pick(ascii, ">", "▸")}} {
		if x.n > 0 {
			parts = append(parts, fmt.Sprintf("%s%d", x.g, x.n))
		}
	}
	right := strings.Join(parts, " ")
	if right != "" {
		right = lipgloss.NewStyle().Foreground(t.Accent).Render(right) + dim.Render(" · ")
	}
	pos := ""
	if focus >= 0 {
		pos = fmt.Sprintf(" · %d/%d", p.crow+1, len(order))
	}
	right += dim.Render(fmt.Sprintf("zoom %d%%%s ", int(math.Round(cs.zoom/canvasZoom100*100)), pos))
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		left = truncateToVisualWidth(left, max(0, w-lipgloss.Width(right)-1))
		gap = max(1, w-lipgloss.Width(left)-lipgloss.Width(right))
	}
	return left + strings.Repeat(" ", gap) + right
}

// canvasHitAt is the node under body cell (x, y), -1 when none (the
// smallest box wins, so a node inside a group beats the group).
func (p *notePane) canvasHitAt(x, y int) int {
	best, area := -1, 1<<30
	for _, h := range p.cv.hits {
		if x >= h.x0 && x < h.x1 && y >= h.y0 && y < h.y1 {
			if a := (h.x1 - h.x0) * (h.y1 - h.y0); a < area {
				best, area = h.node, a
			}
		}
	}
	return best
}

// --- the outline (gO, and panes too small to draw in) ------------------

// canvasRows is the outline of the parsed buffer (the last good parse
// while the JSON is invalid).
func (m Model) canvasRows(p *notePane) ([]canvas.Row, *canvas.Canvas, string) {
	c, _, warn := p.canvasDoc()
	if c == nil {
		return nil, nil, warn
	}
	return c.Outline(), c, warn
}

// outlineNodes are the outline's node rows in order (node indexes).
func outlineNodes(c *canvas.Canvas, rows []canvas.Row) []int {
	var out []int
	for _, r := range rows {
		if r.Kind == canvas.RowHeader || r.Kind == canvas.RowEdge {
			continue
		}
		if i := c.Index(r.NodeID); i >= 0 {
			out = append(out, i)
		}
	}
	return out
}

func (m Model) renderCanvasOutline(p *notePane, w, h int) []string {
	t := theme.Current
	rows, c, _ := m.canvasRows(p)
	focus := p.canvasFocus()
	focusRow := 0
	for i, r := range rows {
		if r.Kind != canvas.RowHeader && r.Kind != canvas.RowEdge && c.Index(r.NodeID) == focus {
			focusRow = i
		}
	}
	listH := max(1, h)
	start := 0
	if focusRow >= listH {
		start = focusRow - listH + 1
	}
	glyph := map[canvas.RowKind]string{canvas.RowGroup: "▣ ", canvas.RowText: "¶ ", canvas.RowFile: "◇ ", canvas.RowLink: "↗ "}
	var out []string
	for i := start; i < len(rows) && len(out) < listH; i++ {
		r := rows[i]
		st := lipgloss.NewStyle().Foreground(t.Text)
		switch r.Kind {
		case canvas.RowGroup:
			st = st.Bold(true).Foreground(t.Secondary)
		case canvas.RowFile:
			st = st.Foreground(t.Accent)
		case canvas.RowHeader:
			st = st.Bold(true).Foreground(t.Primary)
		case canvas.RowEdge:
			st = st.Foreground(t.TextDim)
		}
		text := strings.Repeat("  ", r.Depth) + glyph[r.Kind] + r.Label
		line := " " + st.Render(truncate(text, w-2))
		if i == focusRow && focus >= 0 {
			line = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render(pick(asciiOnly(), ">", "▌")) +
				lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Bold(true).Render(padRight(truncate(text, w-2), w-2))
		}
		out = append(out, line)
	}
	return out
}
