package ui

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"net/url"
	"regexp"
	"strings"

	"github.com/vinizap/lumi/tui-client/image"
	gast "github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

// The prose renderer: goldmark's tree drawn straight to terminal lines.
//
// lumi used to hand the markdown to glamour and patch its output. That
// could not give hanging indents, compact inline code, content-sized
// tables or a heading ramp, and it re-wrapped soft breaks (LFM §3.1).
// Drawing the tree directly keeps every decision here: each block
// renders to lines for a given width, and containers (list items,
// quotes, callouts) prefix their children's lines, so a wrapped line
// always continues under its own text.
//
// The look (DESIGN-LANGUAGE §2.5 calma, terminal-native):
//   - H1 bold primary over a heavy rule; H2 bold primary with a light
//     rule to the measure's end; H3 bold ink; H4 secondary; H5/H6 dim.
//     Two blank rows above H1/H2, one above H3+; a heading binds to its
//     section (at most one row below).
//   - lists hang their text under the first word; markers dim; tasks
//     ☐ / ☑ (done text dimmed); ordered numbers right-aligned.
//   - quotes: a dim bar, italic; callouts: a bar in the kind's colour,
//     an icon + bold title, ▾/▸ when foldable.
//   - inline code: no padding, a tinted surface (256/truecolor), accent
//     on 16 colours, backticks under NO_COLOR; never split while it fits.
//   - code blocks: a full-measure tinted box (or a gutter), language
//     label on the right, chroma highlighting, long lines wrap with ↪.
//   - tables: columns sized to content, wrapped to fit, aligned within
//     their column, light rules.
//   - links: accent underline; an external link's host follows, dimmed.

type proseOpts struct {
	noTargets bool // inline(): kanban cards show only the link text
	// links draws the kind icon of internal link targets (SPEC-CORES-TIPOS
	// §8; nil: none).
	links *linkIconer
	pal   *prosePalette // nil: the look in use
	tasks bool          // taskSeq before every task box
}

type mdr struct {
	src  []byte
	pal  *prosePalette
	gl   *proseGlyphs
	opts proseOpts
}

// block kinds, for the spacing between blocks
type bkind int

const (
	bkPara bkind = iota
	bkHeading
	bkList
	bkCode
	bkQuote
	bkTable
	bkRule
	bkOther
)

type rblock struct {
	lines []string
	kind  bkind
	level int // headings
}

// gapBefore is the number of blank rows between prev and next.
func gapBefore(prev, next rblock) int {
	if next.kind == bkHeading {
		if next.level <= 2 {
			return 2
		}
		return 1
	}
	if prev.kind == bkHeading && prev.level >= 3 {
		return 0
	}
	return 1
}

// renderMarkdown renders md at width; first/last are its outer blocks.
func renderMarkdown(md string, width int, opts proseOpts) (string, rblock, rblock) {
	pal := opts.pal
	if pal == nil {
		pal = palette()
	}
	r := &mdr{src: []byte(md), pal: pal, opts: opts}
	r.gl = r.pal.g()
	doc := parseMD(r.src)
	blocks := r.blocks(doc, width, pstyle{}, false)
	if len(blocks) == 0 {
		return "", rblock{}, rblock{}
	}
	return strings.Join(joinBlocks(blocks, false), "\n"), blocks[0], blocks[len(blocks)-1]
}

func joinBlocks(bs []rblock, tight bool) []string {
	var out []string
	for i, b := range bs {
		if i > 0 {
			gap := gapBefore(bs[i-1], b)
			if tight && b.kind != bkHeading {
				gap = 0
			}
			for k := 0; k < gap; k++ {
				out = append(out, "")
			}
		}
		out = append(out, b.lines...)
	}
	return out
}

// blocks renders the block children of n.
func (r *mdr) blocks(n gast.Node, width int, base pstyle, tight bool) []rblock {
	var out []rblock
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if b, ok := r.block(c, width, base); ok {
			out = append(out, b)
		}
	}
	return out
}

func (r *mdr) children(n gast.Node, width int, base pstyle, tight bool) []string {
	return joinBlocks(r.blocks(n, width, base, tight), tight)
}

func (r *mdr) block(n gast.Node, width int, base pstyle) (rblock, bool) {
	width = max(4, width)
	switch n := n.(type) {
	case *gast.Paragraph, *gast.TextBlock:
		runs := r.inlines(n, base, nil)
		if len(runs) == 0 {
			return rblock{}, false
		}
		lines, _ := wrapRuns(runs, width)
		return rblock{lines: lines, kind: bkPara}, true
	case *gast.Heading:
		return r.heading(n, width, base), true
	case *gast.ThematicBreak:
		return rblock{lines: []string{r.pal.h2Rule.render(strings.Repeat(r.gl.hr, width))}, kind: bkRule}, true
	case *gast.FencedCodeBlock:
		lang := ""
		if l := n.Language(r.src); l != nil {
			lang = cleanLang(string(l))
		}
		return rblock{lines: r.codeBlock(codeText(n, r.src), lang, width), kind: bkCode}, true
	case *gast.CodeBlock:
		return rblock{lines: r.codeBlock(codeText(n, r.src), "", width), kind: bkCode}, true
	case *gast.Blockquote:
		return r.quote(n, width, base), true
	case *gast.List:
		return r.list(n, width, base), true
	case *gast.HTMLBlock:
		return r.htmlBlock(n, width, base)
	case *extast.Table:
		return rblock{lines: r.table(n, width, base), kind: bkTable}, true
	}
	if n.HasChildren() {
		lines := r.children(n, width, base, false)
		return rblock{lines: lines, kind: bkOther}, len(lines) > 0
	}
	return rblock{}, false
}

// --- headings ----------------------------------------------------------

func (r *mdr) heading(n *gast.Heading, width int, base pstyle) rblock {
	lv := min(6, max(1, n.Level))
	st := base.merge(r.pal.h[lv])
	runs := r.inlines(n, st, nil)
	lines, widths := wrapRuns(runs, width)
	if len(lines) == 0 {
		lines, widths = []string{""}, []int{0}
	}
	switch lv {
	case 1:
		lines = append(lines, r.pal.h1Rule.render(strings.Repeat(r.gl.h1, width)))
	case 2:
		last := len(lines) - 1
		if rest := width - widths[last] - 1; rest >= 3 {
			lines[last] += " " + r.pal.h2Rule.render(strings.Repeat(r.gl.h2, rest))
		}
	}
	return rblock{lines: lines, kind: bkHeading, level: lv}
}

// headingText is the text of a rendered heading line (its rule dropped):
// how the reader finds headings in the rendered text.
func headingText(plain string) string {
	s := strings.TrimSpace(plain)
	s = strings.TrimRight(s, "─━=- ")
	return strings.TrimSpace(s)
}

// --- quotes and callouts -------------------------------------------------

var reCalloutFirst = regexp.MustCompile(`^\[!([A-Za-z][\w-]*)\]([+-]?)[ \t]*(.*)$`)

func (r *mdr) quote(n *gast.Blockquote, width int, base pstyle) rblock {
	if first, ok := n.FirstChild().(*gast.Paragraph); ok && first.Lines().Len() > 0 {
		seg := first.Lines().At(0)
		if m := reCalloutFirst.FindSubmatch(bytes.TrimSpace(seg.Value(r.src))); m != nil {
			// the title is the rest of the first line; the paragraph's
			// other lines and the quote's other blocks are the body
			runs := r.inlines(first, base, nil)
			var rest []prun
			for i, ru := range runs {
				if ru.br {
					rest = trimRunsLeft(runs[i+1:])
					break
				}
			}
			var body []rblock
			if len(rest) > 0 {
				lines, _ := wrapRuns(rest, width-2)
				body = append(body, rblock{lines: lines, kind: bkPara})
			}
			for c := first.NextSibling(); c != nil; c = c.NextSibling() {
				if b, ok := r.block(c, width-2, base); ok {
					body = append(body, b)
				}
			}
			return r.callout(string(m[1]), string(m[2]), string(m[3]), joinBlocks(body, false), width, base)
		}
	}
	st := base
	st.italic = true
	inner := r.children(n, width-2, st, false)
	bar := r.pal.marker.render(r.gl.quote)
	return rblock{lines: prefixLines(inner, bar+" ", bar+" ", bar), kind: bkQuote}
}

// callout draws `> [!kind]± title` + body lines (already rendered at
// width-2).
func (r *mdr) callout(kind, fold, title string, body []string, width int, base pstyle) rblock {
	icon, _, col := calloutKind(r.pal, strings.ToLower(kind))
	if strings.TrimSpace(title) == "" {
		k := strings.ToLower(kind)
		title = strings.ToUpper(k[:1]) + k[1:]
	}
	head := base.merge(pstyle{fg: col, bold: true})
	runs := []prun{{text: icon + " ", st: pstyle{fg: col}}}
	runs = append(runs, r.inlineMD(title, head)...)
	switch fold {
	case "+":
		runs = append(runs, prun{text: " " + r.gl.foldOpen, st: r.pal.dim})
	case "-":
		runs = append(runs, prun{text: " " + r.gl.foldClosed, st: r.pal.dim})
	}
	lines, _ := wrapRuns(runs, width-2)
	lines = append(lines, body...)
	bar := pstyle{fg: col}.render(r.gl.callout)
	return rblock{lines: prefixLines(lines, bar+" ", bar+" ", bar), kind: bkQuote}
}

// inlineMD parses a line of markdown and returns its runs.
func (r *mdr) inlineMD(md string, st pstyle) []prun {
	sub := &mdr{src: []byte(md), pal: r.pal, gl: r.gl, opts: r.opts}
	doc := parseMD(sub.src)
	var runs []prun
	for c := doc.FirstChild(); c != nil; c = c.NextSibling() {
		if len(runs) > 0 {
			runs = append(runs, prun{br: true})
		}
		runs = append(runs, sub.inlines(c, st, nil)...)
	}
	return runs
}

func trimRunsLeft(runs []prun) []prun {
	for len(runs) > 0 && !runs[0].br && strings.TrimSpace(runs[0].text) == "" {
		runs = runs[1:]
	}
	if len(runs) > 0 && !runs[0].br {
		runs[0].text = strings.TrimLeft(runs[0].text, " \t")
	}
	return runs
}

// prefixLines puts first before the first line, rest before the others
// and blank before empty lines.
func prefixLines(lines []string, first, rest, blank string) []string {
	if len(lines) == 0 {
		return []string{strings.TrimRight(first, " ")}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		p := rest
		if i == 0 {
			p = first
		}
		if l == "" {
			if i == 0 {
				out[i] = strings.TrimRight(first, " ")
			} else {
				out[i] = blank
			}
			continue
		}
		out[i] = p + l
	}
	return out
}

// --- lists ---------------------------------------------------------------

func listDepth(n gast.Node) int {
	d := 0
	for p := n.Parent(); p != nil; p = p.Parent() {
		if l, ok := p.(*gast.List); ok && !l.IsOrdered() {
			d++
		}
	}
	return d
}

func (r *mdr) list(n *gast.List, width int, base pstyle) rblock {
	tight := n.IsTight
	var items []gast.Node
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		items = append(items, c)
	}
	// marker column: bullets 1 cell, numbers right-aligned to the widest
	numW := 0
	if n.IsOrdered() {
		numW = len(fmt.Sprint(n.Start+len(items)-1)) + 1
	}
	bullet := r.gl.bullets[listDepth(n)%3]
	var out []string
	for i, it := range items {
		var marker string
		mw := 1
		if n.IsOrdered() {
			num := fmt.Sprintf("%d%c", n.Start+i, n.Marker)
			marker = strings.Repeat(" ", numW-len(num)) + r.pal.marker.render(num)
			mw = numW
		} else {
			marker = r.pal.marker.render(bullet)
		}
		st := base
		task, done := r.taskOf(it)
		if task {
			if done {
				marker = r.pal.taskDone.render(r.gl.taskDone)
				st = st.merge(r.pal.doneTx)
			} else {
				marker = r.pal.taskOpen.render(r.gl.taskOpen)
			}
			if r.opts.tasks {
				marker = taskSeq + marker
			}
			mw = 1
			if n.IsOrdered() {
				// keep the column of the list's numbers
				marker = strings.Repeat(" ", numW-1) + marker
				mw = numW
			}
		}
		inner := r.children(it, width-mw-1, st, tight)
		if task && len(inner) > 0 && emptyTaskLine(inner[0]) {
			inner[0] = ""
		}
		pad := strings.Repeat(" ", mw+1)
		lines := prefixLines(inner, marker+" ", pad, "")
		if i > 0 && !tight {
			out = append(out, "")
		}
		out = append(out, lines...)
	}
	return rblock{lines: out, kind: bkList}
}

// taskOf reports whether item is a task (and done): goldmark's checkbox,
// or the empty task `- [ ]` (LFM §3.4), which goldmark reads as text.
func (r *mdr) taskOf(it gast.Node) (task, done bool) {
	fc := it.FirstChild()
	if fc == nil {
		return false, false
	}
	if cb, ok := fc.FirstChild().(*extast.TaskCheckBox); ok {
		return true, cb.IsChecked
	}
	if fc.Lines().Len() == 1 {
		seg := fc.Lines().At(0)
		switch strings.TrimSpace(string(seg.Value(r.src))) {
		case "[ ]":
			return true, false
		case "[x]", "[X]":
			return true, true
		}
	}
	return false, false
}

func emptyTaskLine(l string) bool {
	s := stripAnsi(l)
	return s == "[ ]" || s == "[x]" || s == "[X]"
}

// --- html ------------------------------------------------------------------

var reDroppedHTML = regexp.MustCompile(`(?is)^\s*(<!--|<script|<style|<iframe|<object|<embed|<template|<noscript)`)

func (r *mdr) htmlBlock(n *gast.HTMLBlock, width int, base pstyle) (rblock, bool) {
	var b strings.Builder
	for i := 0; i < n.Lines().Len(); i++ {
		s := n.Lines().At(i)
		b.Write(s.Value(r.src))
	}
	if n.HasClosure() {
		cl := n.ClosureLine
		b.Write(cl.Value(r.src))
	}
	src := strings.TrimRight(b.String(), "\n")
	if reDroppedHTML.MatchString(src) || strings.TrimSpace(src) == "" {
		return rblock{}, false
	}
	var out []string
	for _, l := range strings.Split(src, "\n") {
		lines, _ := wrapRuns([]prun{{text: l, st: base.merge(r.pal.dim)}}, width)
		out = append(out, lines...)
	}
	return rblock{lines: out, kind: bkOther}, true
}

// --- inline ----------------------------------------------------------------

func unescapeText(v []byte) string {
	if bytes.IndexByte(v, '\\') >= 0 {
		v = util.UnescapePunctuations(v)
	}
	if bytes.IndexByte(v, '&') >= 0 {
		v = util.ResolveEntityNames(util.ResolveNumericReferences(v))
	}
	return string(v)
}

// inlineState carries raw-HTML state across siblings (<kbd>…</kbd>).
type inlineState struct {
	kbd, drop int
}

// inlines flattens the inline children of n into runs.
func (r *mdr) inlines(n gast.Node, st pstyle, s *inlineState) []prun {
	if s == nil {
		s = &inlineState{}
	}
	var out []prun
	add := func(text string, st pstyle) {
		if text == "" || s.drop > 0 {
			return
		}
		if s.kbd > 0 {
			st = st.merge(r.pal.kbd)
		}
		out = append(out, prun{text: text, st: st})
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *gast.Text:
			v := c.Segment.Value(r.src)
			if c.IsRaw() {
				add(string(v), st)
			} else {
				add(unescapeText(v), st)
			}
			if c.SoftLineBreak() || c.HardLineBreak() {
				// LFM §3.1: a soft break is a line break
				out = append(out, prun{br: true})
			}
		case *gast.String:
			add(string(c.Value), st)
		case *gast.CodeSpan:
			var b strings.Builder
			for t := c.FirstChild(); t != nil; t = t.NextSibling() {
				if tx, ok := t.(*gast.Text); ok {
					b.Write(tx.Segment.Value(r.src))
				} else if str, ok := t.(*gast.String); ok {
					b.Write(str.Value)
				}
			}
			code := strings.ReplaceAll(b.String(), "\n", " ")
			if r.pal.codeTicks {
				code = "`" + code + "`"
			}
			if s.drop == 0 {
				out = append(out, prun{text: code, st: st.merge(r.pal.code), glue: true})
			}
		case *gast.Emphasis:
			e := st
			if c.Level >= 2 {
				e.bold = true
			} else {
				e.italic = true
			}
			out = append(out, r.inlines(c, e, s)...)
		case *extast.Strikethrough:
			out = append(out, r.inlines(c, st.merge(r.pal.strike), s)...)
		case *markNode:
			out = append(out, r.inlines(c, st.merge(r.pal.mark), s)...)
		case *gast.Link:
			ls := st.merge(r.pal.link)
			inner := r.inlines(c, ls, s)
			if s.drop == 0 && !imageOnly(c) {
				out = append(out, r.opts.links.icon(r.pal, false, string(c.Destination), st)...)
			}
			out = append(out, inner...)
			if t := r.linkTarget(string(c.Destination), runsText(inner)); t != "" && s.drop == 0 {
				out = append(out, prun{text: " " + t, st: st.merge(r.pal.linkTarget)})
			}
		case *gast.AutoLink:
			add(string(c.Label(r.src)), st.merge(r.pal.link))
		case *gast.Image:
			alt := runsText(r.inlines(c, st, &inlineState{}))
			if alt == "" {
				alt = imageName(string(c.Destination))
			}
			add(r.gl.img+" "+alt, st.merge(r.pal.dim))
		case *wikiNode:
			if c.embed {
				e, ok := image.ParseEmbed("![[" + c.raw + "]]")
				label := c.display()
				icon := "↪"
				if ok && e.Kind != image.KindNote {
					label = e.Name()
					icon = embedIcon(e.Kind, r.pal.ascii)
				}
				add(icon+" "+label, st.merge(r.pal.link))
				continue
			}
			if s.drop == 0 {
				out = append(out, r.opts.links.icon(r.pal, true, c.target+"#"+c.heading, st)...)
			}
			add(c.display(), st.merge(r.pal.link))
		case *tagNode:
			h := fnv.New32a()
			h.Write([]byte(strings.ToLower(c.name)))
			add("#"+c.name, st.merge(r.pal.tags[h.Sum32()%5]))
		case *gast.RawHTML:
			var b strings.Builder
			for i := 0; i < c.Segments.Len(); i++ {
				seg := c.Segments.At(i)
				b.Write(seg.Value(r.src))
			}
			tag := strings.ToLower(strings.TrimSpace(b.String()))
			switch {
			case strings.HasPrefix(tag, "<br"):
				out = append(out, prun{br: true})
			case tag == "<kbd>":
				s.kbd++
			case tag == "</kbd>":
				s.kbd = max(0, s.kbd-1)
			case strings.HasPrefix(tag, "<script"), strings.HasPrefix(tag, "<style"):
				s.drop++
			case tag == "</script>", tag == "</style>":
				s.drop = max(0, s.drop-1)
			}
		case *extast.TaskCheckBox:
			// drawn by the list item
		default:
			out = append(out, r.inlines(c, st, s)...)
		}
	}
	// the text right after a task box starts with its separating space
	if len(out) > 0 && n.FirstChild() != nil {
		if _, ok := n.FirstChild().(*extast.TaskCheckBox); ok {
			out = trimRunsLeft(out)
		}
	}
	return out
}

func runsText(runs []prun) string {
	var b strings.Builder
	for _, r := range runs {
		if r.br {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(r.text)
	}
	return strings.TrimSpace(b.String())
}

// linkTarget is what follows an external link's text: its host, dimmed
// (nothing for notes, anchors, mail or when the text already says it).
func (r *mdr) linkTarget(dest, text string) string {
	if r.opts.noTargets || !isExternal(dest) || strings.HasPrefix(dest, "mailto:") {
		return ""
	}
	u, err := url.Parse(dest)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	lt := strings.ToLower(text)
	if strings.Contains(lt, host) || lt == strings.ToLower(dest) {
		return ""
	}
	return "(" + host + ")"
}

func imageName(dest string) string {
	if u, err := url.Parse(dest); err == nil && u.Path != "" {
		dest = u.Path
	}
	if i := strings.LastIndexByte(dest, '/'); i >= 0 {
		dest = dest[i+1:]
	}
	return dest
}

func embedIcon(k image.Kind, ascii bool) string {
	if ascii {
		switch k {
		case image.KindImage:
			return "#"
		case image.KindVideo, image.KindYouTube, image.KindVimeo:
			return ">"
		case image.KindAudio:
			return "~"
		case image.KindPDF:
			return "="
		}
		return "->"
	}
	switch k {
	case image.KindImage:
		return "▣"
	case image.KindVideo, image.KindYouTube, image.KindVimeo:
		return "▶"
	case image.KindAudio:
		return "♪"
	case image.KindPDF:
		return "▤"
	case image.KindLink:
		return "↗"
	}
	return "↪"
}

// --- code ------------------------------------------------------------------

func codeText(n gast.Node, src []byte) string {
	var b strings.Builder
	for i := 0; i < n.Lines().Len(); i++ {
		s := n.Lines().At(i)
		b.Write(s.Value(src))
	}
	return strings.TrimRight(b.String(), "\n")
}

// cleanLang is a fence's language (LFM §3.2): the first word, lowercased,
// only [a-z0-9_+#.-], at most 24 characters; math/latex/tex → math.
func cleanLang(info string) string {
	f := strings.Fields(info)
	if len(f) == 0 {
		return ""
	}
	var b strings.Builder
	for _, c := range strings.ToLower(f[0]) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("_+#.-", c) {
			b.WriteRune(c)
		}
	}
	s := b.String()
	if len(s) > 24 {
		s = s[:24]
	}
	switch s {
	case "latex", "tex":
		s = "math"
	}
	return s
}
