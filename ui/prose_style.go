package ui

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Prose styles: one small comparable struct per text run, turned into
// one SGR sequence (cached per style and colour profile). Colours are
// theme tokens converted to the output's profile (truecolor, 256, 16);
// under NO_COLOR the theme's colours are blank, so only attributes stay;
// with no colour profile at all (pipes, tests) nothing is emitted.

type pstyle struct {
	fg, bg                                      lipgloss.Color
	bold, italic, under, strike, faint, reverse bool
}

func (s pstyle) merge(o pstyle) pstyle {
	if o.fg != "" {
		s.fg = o.fg
	}
	if o.bg != "" {
		s.bg = o.bg
	}
	s.bold = s.bold || o.bold
	s.italic = s.italic || o.italic
	s.under = s.under || o.under
	s.strike = s.strike || o.strike
	s.faint = s.faint || o.faint
	s.reverse = s.reverse || o.reverse
	return s
}

// visibleOnBlank: a space in this style shows something (a background,
// a line, reverse video).
func (s pstyle) visibleOnBlank() bool { return s.bg != "" || s.under || s.strike || s.reverse }

type sgrKey struct {
	s pstyle
	p termenv.Profile
}

var sgrCache sync.Map // sgrKey → string

// sgr is the escape that sets s from the default rendition ("" when s
// sets nothing in the current profile).
func (s pstyle) sgr() string {
	p := colorProfile()
	if p == termenv.Ascii || s == (pstyle{}) {
		return ""
	}
	k := sgrKey{s, p}
	if v, ok := sgrCache.Load(k); ok {
		return v.(string)
	}
	var ps []string
	if s.bold {
		ps = append(ps, "1")
	}
	if s.faint {
		ps = append(ps, "2")
	}
	if s.italic {
		ps = append(ps, "3")
	}
	if s.under {
		ps = append(ps, "4")
	}
	if s.reverse {
		ps = append(ps, "7")
	}
	if s.strike {
		ps = append(ps, "9")
	}
	for _, c := range []struct {
		c  lipgloss.Color
		bg bool
	}{{s.fg, false}, {s.bg, true}} {
		if c.c == "" {
			continue
		}
		if tc := p.Color(string(c.c)); tc != nil {
			if seq := tc.Sequence(c.bg); seq != "" {
				ps = append(ps, seq)
			}
		}
	}
	out := ""
	if len(ps) > 0 {
		out = "\x1b[" + strings.Join(ps, ";") + "m"
	}
	sgrCache.Store(k, out)
	return out
}

// paint writes text in style s to b.
func (s pstyle) paint(b *strings.Builder, text string) {
	if text == "" {
		return
	}
	if q := s.sgr(); q != "" {
		b.WriteString(q)
		b.WriteString(text)
		b.WriteString("\x1b[0m")
		return
	}
	b.WriteString(text)
}

func (s pstyle) render(text string) string {
	var b strings.Builder
	s.paint(&b, text)
	return b.String()
}

// --- the palette -------------------------------------------------------

// prosePalette is the reader's look for the active theme and profile.
// It follows DESIGN-LANGUAGE §2.5 "calma": ink for text and headings,
// colour on links, code, callout titles, marks, tags and the heading
// rules that carry the hierarchy.
type prosePalette struct {
	// theme, mono and look are what the palette was built from. A palette
	// never changes once built, so a render that holds one keeps a single
	// look on any goroutine while the theme in use is swapped.
	theme                      theme.Theme
	mono                       bool
	look                       string
	body                       pstyle
	h                          [7]pstyle // 1..6
	h1Rule, h2Rule             pstyle
	marker                     pstyle // list markers, quote bars, hr
	dim                        pstyle
	link, linkTarget           pstyle
	code                       pstyle // inline code
	codeBlock                  pstyle // block background (bg only)
	codeGutter                 pstyle
	codeLabel                  pstyle
	mark                       pstyle
	strike                     pstyle
	kbd                        pstyle
	tableRule                  pstyle
	tableHead                  pstyle
	taskOpen, taskDone, doneTx pstyle
	tags                       [5]pstyle
	// bgBlocks: code blocks get a background box (else a gutter);
	// codeTicks: inline code keeps its backticks (no colour to show it).
	bgBlocks, codeTicks bool
	colours, ascii      bool
}

var (
	paletteMu  sync.Mutex
	paletteKey string
	paletteVal *prosePalette
)

// palette is the palette of the current theme/profile (rebuilt when
// proseLook changes). Only the interface's goroutine calls it: a render in
// the background takes the palette with it (proseCache.snapshot).
func palette() *prosePalette {
	k := proseLook()
	paletteMu.Lock()
	defer paletteMu.Unlock()
	if paletteVal != nil && paletteKey == k {
		return paletteVal
	}
	paletteVal, paletteKey = buildPalette(), k
	paletteVal.look = k
	return paletteVal
}

func buildPalette() *prosePalette {
	t := theme.Current
	prof := colorProfile()
	colours := !mono && prof != termenv.Ascii
	rich := colours && prof != termenv.ANSI // 256 / truecolor: backgrounds read well
	p := &prosePalette{theme: t, mono: mono, ascii: asciiOnly(), colours: colours}
	p.body = pstyle{fg: t.Text}
	p.h[1] = pstyle{fg: t.Primary, bold: true}
	p.h[2] = pstyle{fg: t.Primary, bold: true}
	p.h[3] = pstyle{fg: t.Text, bold: true}
	p.h[4] = pstyle{fg: t.Secondary, bold: true}
	p.h[5] = pstyle{fg: t.TextDim, bold: true}
	p.h[6] = pstyle{fg: t.TextDim, italic: true}
	p.h1Rule = pstyle{fg: t.Primary}
	p.h2Rule = pstyle{fg: t.Border}
	p.marker = pstyle{fg: t.TextDim}
	p.dim = pstyle{fg: t.TextDim}
	p.link = pstyle{fg: t.Accent, under: true}
	p.linkTarget = pstyle{fg: t.TextDim}
	p.strike = pstyle{fg: t.TextDim, strike: true}
	p.tableRule = pstyle{fg: t.Border}
	p.tableHead = pstyle{fg: t.Text, bold: true}
	p.taskOpen = pstyle{fg: t.TextDim}
	p.taskDone = pstyle{fg: t.Accent}
	p.doneTx = pstyle{fg: t.TextDim}
	p.codeLabel = pstyle{fg: t.TextDim, italic: true}
	p.codeGutter = pstyle{fg: t.Border}
	for i, c := range []lipgloss.Color{t.Primary, t.Secondary, t.Accent, t.Info, t.Warning} {
		p.tags[i] = pstyle{fg: c}
	}
	surface := t.SelectedBg
	switch {
	case rich:
		p.code = pstyle{fg: t.Accent, bg: surface}
		p.codeBlock = pstyle{bg: surface}
		p.bgBlocks = true
		p.mark = pstyle{fg: t.Ink, bg: blend(t.Warning, t.Background, 0.32)}
		p.kbd = pstyle{fg: t.Ink, bg: surface, bold: true}
	case colours: // 16 colours: no tinted backgrounds
		p.code = pstyle{fg: t.Accent}
		p.mark = pstyle{fg: t.Background, bg: t.Warning}
		p.kbd = pstyle{bold: true, reverse: true}
	default: // NO_COLOR or no profile: attributes only
		p.code = pstyle{}
		p.codeTicks = mono
		p.mark = pstyle{reverse: true}
		p.kbd = pstyle{bold: true}
	}
	return p
}

// blend mixes a over b (hex colours) at alpha a; a non-hex colour is
// returned as is.
func blend(a, b lipgloss.Color, alpha float64) lipgloss.Color {
	ra, ga, ba, ok1 := hexRGB(string(a))
	rb, gb, bb, ok2 := hexRGB(string(b))
	if !ok1 {
		return a
	}
	if !ok2 {
		return a
	}
	mix := func(x, y int) int { return int(float64(x)*alpha + float64(y)*(1-alpha) + 0.5) }
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", mix(ra, rb), mix(ga, gb), mix(ba, bb)))
}

func hexRGB(s string) (int, int, int, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff), true
}

// --- glyphs ------------------------------------------------------------

// proseGlyphs are the reader's drawing characters, with ASCII
// fallbacks (LUMI_ASCII, TERM=linux, non-UTF-8 locales).
type proseGlyphs struct {
	bullets                    [3]string
	quote, callout             string
	hr, h1, h2                 string
	tblV, tblH, tblX           string
	taskOpen, taskDone         string
	foldOpen, foldClosed       string
	codeBar, codeCont, ellipse string
	codeContBar                string
	img                        string
}

var unicodeGlyphs = proseGlyphs{
	bullets: [3]string{"•", "◦", "▪"},
	quote:   "│", callout: "┃",
	hr: "─", h1: "━", h2: "─",
	tblV: "│", tblH: "─", tblX: "┼",
	taskOpen: "☐", taskDone: "☑",
	foldOpen: "▾", foldClosed: "▸",
	codeBar: "│", codeCont: "↪", ellipse: "…", codeContBar: "┆",
	img: "▣",
}

var asciiProseGlyphs = proseGlyphs{
	bullets: [3]string{"*", "-", "+"},
	quote:   "|", callout: "|",
	hr: "-", h1: "=", h2: "-",
	tblV: "|", tblH: "-", tblX: "+",
	taskOpen: "☐", taskDone: "☑", // task lines are found by these (reader.go mapTasks)
	foldOpen: "v", foldClosed: ">",
	codeBar: "|", codeCont: ">", ellipse: "...", codeContBar: ":",
	img: "#",
}

func (p *prosePalette) g() *proseGlyphs {
	if p.ascii {
		return &asciiProseGlyphs
	}
	return &unicodeGlyphs
}
