package ui

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"strings"
	"sync"

	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Prose rendering for the reader, the split preview, hover cards and
// previews: the same reading spirit as the web/Apple prose stylesheet,
// terminal-native (LFM 1.3, docs/SPEC-LFM.md). The markdown is parsed
// by goldmark and drawn by prose_render.go; around it this file keeps
// what is easier on the source lines:
//
//   - frontmatter (a file that still carries it) as a quiet property list;
//   - top-level callouts and mermaid fences split into their own segments;
//   - footnotes (§3.12): `[^id]` → superscripts numbered by first
//     reference, the used definitions collected at the end.
//
// proseCache memoises renders by (look, width, content): whole notes
// and each segment (a run of plain markdown, a callout, the notes block)
// on its own, so an edit re-renders only the segment it touched and a
// resize renders the segments in parallel. Shared by Model copies.
type proseCache struct {
	*proseStore
	// pal is the look to render with; nil: the one in use.
	pal *prosePalette
}

type proseStore struct {
	mu    sync.Mutex
	out   map[uint64]string
	order []uint64
	segs  map[uint64]segOut
	segQ  []uint64
}

// segOut is a rendered segment and its outer blocks (for the spacing
// between segments).
type segOut struct {
	s           string
	first, last rblock
}

const (
	proseCacheCap = 64
	proseSegCap   = 2048
)

func newProseCache() *proseCache {
	return &proseCache{proseStore: &proseStore{out: map[uint64]string{}, segs: map[uint64]segOut{}}}
}

// palette is the look c renders with.
func (c *proseCache) palette() *prosePalette {
	if c != nil && c.pal != nil {
		return c.pal
	}
	return palette()
}

// snapshot is c fixed to the look in use now, sharing its renders: what a
// background render takes, so that a theme swap never races with it.
func (c *proseCache) snapshot() *proseCache {
	if c == nil {
		c = newProseCache()
	}
	return &proseCache{proseStore: c.proseStore, pal: c.palette()}
}

// proseLook names what changes a render besides the text and width:
// the theme, who paints the background, the colour profile and glyphs.
func proseLook() string {
	return fmt.Sprintf("%s/%v/%v/%d/%v", theme.Current.Key(), paintBg, mono, colorProfile(), asciiOnly())
}

func proseKey(look, tag string, width int, md string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(look))
	h.Write([]byte{0})
	h.Write([]byte(tag))
	h.Write([]byte{0, byte(width), byte(width >> 8), 0})
	h.Write([]byte(md))
	return h.Sum64()
}

// render returns the prose rendering of md at width columns.
func (c *proseCache) render(md string, width int) string { return c.renderL(md, width, nil) }

// renderL is render with internal link kind icons (lk nil: none).
func (c *proseCache) renderL(md string, width int, lk *linkIconer) string {
	return strings.ReplaceAll(c.renderTasks(md, width, lk), taskSeq, "")
}

// renderTasks is renderL with taskSeq before every task box.
func (c *proseCache) renderTasks(md string, width int, lk *linkIconer) string {
	if width < 8 {
		width = 8
	}
	if c == nil {
		return renderProseTasks(nil, md, width, lk)
	}
	key := proseKey(c.palette().look, "doc"+lk.cacheKey(), width, md)
	c.mu.Lock()
	s, ok := c.out[key]
	c.mu.Unlock()
	if ok {
		return s
	}
	s = renderProseTasks(c, md, width, lk)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.out[key]; !ok {
		c.out[key] = s
		c.order = append(c.order, key)
		if len(c.order) > proseCacheCap {
			delete(c.out, c.order[0])
			c.order = c.order[1:]
		}
	}
	return s
}

// forget drops the rendered output.
func (c *proseCache) forget() {
	c.mu.Lock()
	c.out, c.order = map[uint64]string{}, nil
	c.segs, c.segQ = map[uint64]segOut{}, nil
	c.mu.Unlock()
}

// segment is a cached render of one segment: tag names its kind, key
// is its content, draw renders it.
func (c *proseCache) segment(tag, key string, width int, draw func() segOut) segOut {
	if c == nil {
		return draw()
	}
	k := proseKey(c.palette().look, tag, width, key)
	c.mu.Lock()
	s, ok := c.segs[k]
	c.mu.Unlock()
	if ok {
		return s
	}
	s = draw()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.segs[k]; !ok {
		c.segs[k] = s
		c.segQ = append(c.segQ, k)
		if len(c.segQ) > proseSegCap {
			delete(c.segs, c.segQ[0])
			c.segQ = c.segQ[1:]
		}
	}
	return s
}

// chromaNames are the built-ins whose own code colours chroma ships.
var chromaNames = map[string]string{
	"tokyo-night": "tokyonight-night", "tokyo-moon": "tokyonight-moon", "tokyo-day": "tokyonight-day",
	"catppuccin-mocha": "catppuccin-mocha", "catppuccin-macchiato": "catppuccin-macchiato",
	"catppuccin-frappe": "catppuccin-frappe", "catppuccin-latte": "catppuccin-latte",
	"dracula": "dracula", "nord": "nord", "one-dark": "onedark",
	"gruvbox-dark": "gruvbox", "gruvbox-light": "gruvbox-light",
	"solarized-dark": "solarized-dark", "solarized-light": "solarized-light",
	"rose-pine": "rose-pine", "rose-pine-moon": "rose-pine-moon", "rose-pine-dawn": "rose-pine-dawn",
}

// chromaStyleFor maps a lumi theme to the closest chroma style.
func chromaStyleFor(t theme.Theme) string {
	if name, ok := chromaNames[t.BuiltinID()]; ok {
		if _, found := chromastyles.Registry[name]; found {
			return name
		}
	}
	if t.IsDark {
		return "github-dark"
	}
	return "github"
}

// --- preprocessing ---

var (
	calloutHead = regexp.MustCompile(`^>\s*\[!([A-Za-z][\w-]*)\]([+-]?)\s*(.*)$`)
	footDef     = regexp.MustCompile(`^\[\^([^\]\s]+)\]:[ \t]+(.*)$`)
	footRef     = regexp.MustCompile(`\[\^([^\]\s]+)\]`)
	fenceLine   = regexp.MustCompile("^\\s{0,3}(```|~~~)")
)

type proseSeg struct {
	callout string // "" = plain markdown
	fold    string // callouts: "", "+" or "-"
	mermaid bool   // body is a ```mermaid block's source
	title   string
	body    string
	at      []int // the line of md each line of body is
}

// splitProse cuts md into plain, callout and mermaid segments and pulls
// the footnote definitions out (LFM §3.12: one line each, the first
// definition of an id wins).
func splitProse(md string) (segs []proseSeg, defs map[string]string) {
	defs = map[string]string{}
	lines := strings.Split(md, "\n")
	var plain []string
	var at []int
	keep := func(i int) { plain, at = append(plain, lines[i]), append(at, i) }
	flush := func() {
		if len(plain) > 0 {
			segs = append(segs, proseSeg{body: strings.Join(plain, "\n"), at: at})
			plain, at = nil, nil
		}
	}
	inFence := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := reMermaidFence.FindStringSubmatch(line); m != nil && !inFence {
			flush()
			var body []string
			for i+1 < len(lines) {
				i++
				if mermaidFenceEnd(lines[i], m[1]) {
					break
				}
				body = append(body, lines[i])
			}
			segs = append(segs, proseSeg{mermaid: true, body: strings.Join(body, "\n")})
			continue
		}
		if fenceLine.MatchString(line) {
			inFence = !inFence
			keep(i)
			continue
		}
		if inFence {
			keep(i)
			continue
		}
		if m := footDef.FindStringSubmatch(line); m != nil {
			if _, ok := defs[m[1]]; !ok {
				defs[m[1]] = m[2]
			}
			continue
		}
		if m := calloutHead.FindStringSubmatch(line); m != nil && blockStart(plain) {
			flush()
			var body []string
			var at []int
			for i+1 < len(lines) && strings.HasPrefix(strings.TrimLeft(lines[i+1], " "), ">") {
				i++
				l := strings.TrimLeft(lines[i], " ")
				l = strings.TrimPrefix(l, ">")
				l = strings.TrimPrefix(l, " ")
				body, at = append(body, l), append(at, i)
			}
			segs = append(segs, proseSeg{callout: m[1], fold: m[2], title: strings.TrimSpace(m[3]), body: strings.Join(body, "\n"), at: at})
			continue
		}
		keep(i)
	}
	flush()
	return segs, defs
}

// blockStart: a line after plain starts a new block (no paragraph or
// list item to continue): a callout marker on a lazy continuation line
// stays text.
func blockStart(plain []string) bool {
	if len(plain) == 0 {
		return true
	}
	last := strings.TrimSpace(plain[len(plain)-1])
	return last == ""
}

var superDigits = []rune("⁰¹²³⁴⁵⁶⁷⁸⁹")

func superscript(n int) string {
	var b strings.Builder
	for _, r := range fmt.Sprint(n) {
		b.WriteRune(superDigits[r-'0'])
	}
	return b.String()
}

// replaceFootRefs turns `[^id]` into its superscript number, numbering
// ids in order of first reference; a reference without a definition
// stays text (LFM §3.12). Fenced code is left alone.
func replaceFootRefs(s string, defs map[string]string, ids map[string]int) string {
	if !strings.Contains(s, "[^") {
		return s
	}
	var out strings.Builder
	inFence := false
	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		if fenceLine.MatchString(line) {
			inFence = !inFence
		}
		if inFence {
			out.WriteString(line)
			continue
		}
		out.WriteString(footRef.ReplaceAllStringFunc(line, func(ref string) string {
			id := footRef.FindStringSubmatch(ref)[1]
			if _, ok := defs[id]; !ok {
				return ref
			}
			n, ok := ids[id]
			if !ok {
				n = len(ids) + 1
				ids[id] = n
			}
			return superscript(n)
		}))
	}
	return out.String()
}

// calloutKind maps a callout type (LFM §3.6: 11 kinds, 16 aliases,
// anything else is a note) to (icon, canonical kind, colour).
func calloutKind(p *prosePalette, kind string) (string, string, lipgloss.Color) {
	t, ascii := &p.theme, p.ascii
	pick := func(u, a string) string {
		if ascii {
			return a
		}
		return u
	}
	switch kind {
	case "abstract", "summary", "tldr":
		return pick("≡", "="), "abstract", t.Accent
	case "info":
		return pick("ℹ", "i"), "info", t.Info
	case "todo":
		return pick("◎", "o"), "todo", t.Info
	case "tip", "hint", "important":
		return pick("✦", "*"), "tip", t.Accent
	case "success", "check", "done":
		return pick("✓", "v"), "success", t.Success
	case "question", "help", "faq":
		return "?", "question", t.Secondary
	case "warning", "caution", "attention":
		return pick("▲", "!"), "warning", t.Warning
	case "danger", "error", "bug", "failure", "fail", "missing":
		return pick("✖", "x"), "danger", t.Error
	case "example":
		return pick("◇", "o"), "example", t.Secondary
	case "quote", "cite":
		return pick("❝", "\""), "quote", t.TextDim
	default: // note and unknown kinds
		return pick("ℹ", "i"), "note", t.Info
	}
}

// --- frontmatter ---

// splitFrontmatter takes a leading YAML block off md (LFM §2.2: the
// first line is exactly ---, closed by the next line that is exactly ---).
func splitFrontmatter(md string) (yaml, body string, ok bool) {
	if !strings.HasPrefix(md, "---\n") {
		return "", md, false
	}
	rest := md[4:]
	if strings.HasPrefix(rest, "---\n") || rest == "---" {
		return "", strings.TrimPrefix(strings.TrimPrefix(rest, "---"), "\n"), true
	}
	i := strings.Index(rest, "\n---\n")
	if i < 0 {
		if strings.HasSuffix(rest, "\n---") {
			return rest[:len(rest)-4], "", true
		}
		return "", md, false
	}
	return rest[:i], rest[i+5:], true
}

// renderFrontmatter draws the properties as a quiet list: dim keys,
// values in ink, YAML lists joined with commas.
func renderFrontmatter(p *prosePalette, yaml string, width int) string {
	type prop struct{ k, v string }
	var props []prop
	for _, l := range strings.Split(yaml, "\n") {
		if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "-")) && len(props) > 0 {
			v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
			last := &props[len(props)-1]
			if last.v != "" {
				last.v += ", "
			}
			last.v += strings.Trim(v, `"'`)
			continue
		}
		k, v, _ := strings.Cut(l, ":")
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
			v = strings.Join(strings.Fields(strings.ReplaceAll(v[1:len(v)-1], ",", " ")), ", ")
		}
		props = append(props, prop{strings.TrimSpace(k), strings.Trim(v, `"'`)})
	}
	if len(props) == 0 {
		return ""
	}
	kw := 0
	for _, pr := range props {
		kw = max(kw, min(16, strW(pr.k)))
	}
	var out []string
	for _, pr := range props {
		key := pr.k
		if strW(key) > kw {
			key = truncate(key, kw)
		}
		lines, _ := wrapRuns([]prun{{text: pr.v, st: p.body}}, max(8, width-kw-2))
		pad := strings.Repeat(" ", kw-strW(key)+2)
		out = append(out, prefixLines(lines, p.dim.render(key)+pad, strings.Repeat(" ", kw+2), "")...)
	}
	out = append(out, p.h2Rule.render(strings.Repeat(p.g().hr, min(width, 24))))
	return strings.Join(out, "\n")
}

// --- the whole note ---

// renderProse renders md for a column of the given width. Segments
// render in parallel (each through the segment cache) and are joined
// in order.
func renderProse(c *proseCache, md string, width int) string { return renderProseL(c, md, width, nil) }

// renderProseL is renderProse with internal link kind icons (lk nil: none).
func renderProseL(c *proseCache, md string, width int, lk *linkIconer) string {
	return strings.ReplaceAll(renderProseTasks(c, md, width, lk), taskSeq, "")
}

// renderProseTasks is renderProseL with taskSeq before every task box.
func renderProseTasks(c *proseCache, md string, width int, lk *linkIconer) string {
	pal := c.palette()
	lkey := lk.cacheKey()
	yaml, segs, defs, marks := cutProse(md)
	front := ""
	if yaml != "" {
		front = renderFrontmatter(pal, yaml, width)
	}
	// footnote numbering walks the segments in order first, so the
	// parallel renders below see the same numbers a serial pass would
	ids := map[string]int{}
	bodies := make([]string, len(segs))
	titles := make([]string, len(segs))
	for i, sg := range segs {
		if !sg.mermaid {
			titles[i] = replaceFootRefs(sg.title, defs, ids)
			bodies[i] = replaceFootRefs(sg.body, defs, ids)
		}
	}
	var notes []string // by number; refs inside notes may add numbers
	for k := 0; k < len(ids); k++ {
		for id, n := range ids {
			if n == k+1 {
				notes = append(notes, replaceFootRefs(defs[id], defs, ids))
			}
		}
	}
	out := make([]segOut, len(segs)+1)
	parallelEach(len(segs)+1, func(i int) {
		if i == len(segs) {
			if len(notes) > 0 {
				key := strings.Join(notes, "\x00")
				out[i] = c.segment("notes", key, width, func() segOut { return renderNotes(pal, notes, width) })
			}
			return
		}
		sg, body := segs[i], bodies[i]
		switch {
		case sg.mermaid:
			out[i] = c.segment("mermaid", sg.body, width, func() segOut {
				return segOut{s: renderMermaid(&pal.theme, sg.body, width), first: rblock{kind: bkCode}, last: rblock{kind: bkCode}}
			})
		case sg.callout == "":
			if strings.TrimSpace(body) != "" {
				out[i] = c.segment("md"+lkey, body, width, func() segOut {
					s, f, l := renderMarkdown(body, width, proseOpts{links: lk, pal: pal, tasks: true})
					return segOut{s, f, l}
				})
			}
		default:
			key := sg.callout + "\x00" + sg.fold + "\x00" + titles[i] + "\x00" + body
			out[i] = c.segment("callout"+lkey, key, width, func() segOut {
				r := &mdr{pal: pal}
				r.gl = r.pal.g()
				var inner []string
				if strings.TrimSpace(body) != "" {
					s, _, _ := renderMarkdown(body, width-2, proseOpts{links: lk, pal: pal, tasks: true})
					inner = strings.Split(s, "\n")
				}
				b := r.callout(sg.callout, sg.fold, titles[i], inner, width, pstyle{})
				return segOut{s: strings.Join(b.lines, "\n"), first: b, last: b}
			})
		}
	})
	var b strings.Builder
	var prev *segOut
	b.WriteString(front)
	for i := range out {
		o := &out[i]
		if o.s == "" {
			continue
		}
		switch {
		case prev != nil:
			b.WriteString(strings.Repeat("\n", 1+gapBefore(prev.last, o.first)))
		case front != "":
			b.WriteString("\n\n")
		}
		b.WriteString(o.s)
		prev = o
	}
	return decorateTaskStatuses(b.String(), marks)
}

// cutProse cuts a note into what is drawn on its own: the YAML of its header, the
// segments with every task status as a box goldmark knows, and the footnotes.
// tasks are the tasks of the segments, in the order they are drawn.
func cutProse(md string) (yaml string, segs []proseSeg, defs map[string]string, tasks []taskMark) {
	md = strings.ReplaceAll(strings.TrimPrefix(md, "\ufeff"), "\r\n", "\n")
	first := 0
	if y, body, ok := splitFrontmatter(md); ok {
		first = strings.Count(md[:len(md)-len(body)], "\n")
		yaml, md = y, body
	}
	md, kept := hideBlockIDs(md)
	segs, defs = splitProse(md)
	for i := range segs {
		sg := &segs[i]
		if sg.mermaid {
			continue
		}
		var marks []taskMark
		sg.body, marks = prepTaskStatuses(sg.body)
		for _, k := range marks {
			if k.line >= 0 {
				k.line = sg.at[k.line]
				if kept != nil {
					k.line = kept[k.line]
				}
				k.line += first
			}
			tasks = append(tasks, k)
		}
	}
	return yaml, segs, defs, tasks
}

// renderNotes draws the footnotes: a short rule, then each note with its
// number hanging in the margin.
func renderNotes(pal *prosePalette, notes []string, width int) segOut {
	r := &mdr{pal: pal}
	r.gl = r.pal.g()
	out := []string{r.pal.h2Rule.render(strings.Repeat(r.gl.hr, min(width, 24)))}
	mw := strW(superscript(len(notes)))
	for i, n := range notes {
		sup := superscript(i + 1)
		lines, _ := wrapRuns(r.inlineMD(n, pstyle{}), width-mw-1)
		first := strings.Repeat(" ", mw-strW(sup)) + r.pal.dim.render(sup) + " "
		out = append(out, prefixLines(lines, first, strings.Repeat(" ", mw+1), "")...)
	}
	return segOut{s: strings.Join(out, "\n"), first: rblock{kind: bkOther}, last: rblock{kind: bkOther}}
}

// inline renders one line of markdown (kanban card text) through the
// same prose system and returns it as plain, single-spaced text.
func (c *proseCache) inline(md string) string {
	s := c.segment("inline", md, 400, func() segOut {
		s, _, _ := renderMarkdown(md, 400, proseOpts{noTargets: true, pal: c.palette()})
		return segOut{s: s}
	})
	return strings.Join(strings.Fields(stripAnsi(s.s)), " ")
}
