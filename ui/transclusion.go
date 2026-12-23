package ui

import (
	"fmt"
	"hash/fnv"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/image"
	"github.com/vinizap/lumi/tui-client/transclude"
	"github.com/vinizap/lumi/tui-client/vim"
)

// Note transclusion (LFM 1.2 §3.16): a line that is only
// `![[nota]]`, `![[nota#Título]]`, `![[nota#A#B]]`, `![[nota#^id]]` or
// `![[#Título]]` renders the fragment inline, behind a left `│` gutter
// under a dim "nota › Título" header. Only notes of the same book are
// read, from the local copy (an open buffer wins over the file); nested
// transclusions go 3 deep, a cycle or anything deeper is a "⟲" chip, a
// missing note/heading/block a "não encontrado: …" line, and past 20
// transclusions per note the rest are "↪" chips.

const (
	transMaxDepth   = 3
	transMaxPerNote = 20
	transResolveTTL = 5 * time.Second  // a resolved link is re-checked this often
	transMissTTL    = 30 * time.Second // a miss (a book walk) this often
)

// transDep is one note a render read: re-rendered when the link
// resolves elsewhere or the note's signature changes.
type transDep struct{ from, target, path, sig string }

// transCache is shared by Model copies: link resolutions (briefly, a
// miss may become a note) and the explorer preview's renders.
type transCache struct {
	mu    sync.Mutex
	res   map[string]transRes
	out   map[uint64]transOut
	order []uint64
}

type transRes struct {
	path string
	at   time.Time
}

type transOut struct {
	lines []string
	deps  []transDep
}

func newTransCache() *transCache {
	return &transCache{res: map[string]transRes{}, out: map[uint64]transOut{}}
}

// transResolve is the .md note of the book that target (the note part
// of a link, never empty) names from the note at from, or "".
func (m Model) transResolve(from, target string) string {
	key := from + "\x00" + target
	c := m.trans
	if c != nil {
		c.mu.Lock()
		r, ok := c.res[key]
		c.mu.Unlock()
		if ok && (time.Since(r.at) < transResolveTTL || r.path == "" && time.Since(r.at) < transMissTTL) {
			return r.path
		}
	}
	path := ""
	mm := m
	if n := mm.resolveLink(from, target); n != nil && strings.EqualFold(filepath.Ext(n.Path), ".md") &&
		pathIsInsideVault(m.rootDir, n.Path) {
		path = n.Path
	} else {
		path = m.findNoteLoose(target)
	}
	if c != nil {
		c.mu.Lock()
		c.res[key] = transRes{path: path, at: time.Now()}
		c.mu.Unlock()
	}
	return path
}

// findNoteLoose is the wikilink router's case-insensitive tail: a note
// of the book whose path (from the book root), file name or title is
// target, ignoring case; "" when none.
func (m Model) findNoteLoose(target string) string {
	if m.rootDir == "" {
		return ""
	}
	want := strings.ToLower(strings.TrimSuffix(filepath.ToSlash(target), ".md"))
	var notes []string
	filepath.WalkDir(m.rootDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != m.rootDir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".md") && !isLostNote(m.rootDir, p) {
			notes = append(notes, p)
		}
		return nil
	})
	for _, p := range notes {
		rel, err := filepath.Rel(m.rootDir, p)
		if err != nil {
			continue
		}
		rel = strings.ToLower(strings.TrimSuffix(filepath.ToSlash(rel), filepath.Ext(rel)))
		if rel == want || path.Base(rel) == want {
			if pathIsInsideVault(m.rootDir, p) {
				return p
			}
		}
	}
	for _, p := range notes {
		if n, err := filesystem.ReadNote(p); err == nil && strings.ToLower(strings.TrimSpace(n.Title)) == want &&
			pathIsInsideVault(m.rootDir, p) {
			return p
		}
	}
	return ""
}

// transSig identifies a note's current content: its open buffer's
// generation, else the file's mtime and size.
func (m Model) transSig(path string) string {
	if m.ws != nil {
		if b := m.ws.bufs[path]; b != nil {
			return fmt.Sprintf("b%d", b.eng.Gen())
		}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "-"
	}
	return fmt.Sprintf("f%d.%d", fi.ModTime().UnixNano(), fi.Size())
}

// transBody is a note's body: the open buffer's text, else the file's.
func (m Model) transBody(path string) (string, bool) {
	if m.ws != nil {
		if b := m.ws.bufs[path]; b != nil {
			return b.eng.Text(), true
		}
	}
	body, err := readBody(path)
	return body, err == nil
}

// transFresh reports whether every dependency of a render still holds.
func (m Model) transFresh(deps []transDep) bool {
	for _, d := range deps {
		p := m.transResolve(d.from, d.target)
		if p != d.path || p != "" && m.transSig(p) != d.sig {
			return false
		}
	}
	return true
}

// transcluder renders the transclusions of one note.
type transcluder struct {
	m      *Model
	full   string   // the full body of the note being rendered (`![[#x]]`)
	stack  []string // note#sub keys from the host down (cycles, depth)
	count  *int
	deps   *[]transDep
	images bool
	// trace sees each embed's walk status (spec/vectors/transclusion
	// expand cases): ok, missing, cycle, depth or limit
	trace func(depth int, embed, status, path string)
}

func (m Model) newTranscluder(hostPath, hostBody string, images bool) *transcluder {
	mm := m
	n := 0
	return &transcluder{m: &mm, full: hostBody, stack: []string{transKey(hostPath, "")}, count: &n,
		deps: &[]transDep{}, images: images}
}

func transKey(path, sub string) string { return path + "#" + transclude.Fold(sub) }

// isTransclusion reports whether e is a note transclusion (a markdown
// note or a same-note heading/block), not a canvas or another file.
func isTransclusion(e image.Embed) bool {
	if e.Kind != image.KindNote || strings.Contains(e.Src, "://") {
		return false
	}
	note, _ := transclude.SplitTarget(e.Src)
	ext := strings.ToLower(filepath.Ext(note))
	return ext == "" || ext == ".md"
}

// placeholders swaps each whole-line transclusion (outside code fences)
// for a token and renders its rows.
func (tr *transcluder) placeholders(c *proseCache, body, notePath string, width int) (string, [][]string) {
	if !strings.Contains(body, "![[") {
		return body, nil
	}
	var rows [][]string
	lines := strings.Split(body, "\n")
	inFence := false
	for i, l := range lines {
		if fenceLine.MatchString(l) {
			inFence = !inFence
			continue
		}
		if inFence || !strings.Contains(l, "![[") {
			continue
		}
		e, ok := image.ParseEmbed(l)
		if !ok || !isTransclusion(e) {
			continue
		}
		lines[i] = fmt.Sprintf("LUMITRC%dX", len(rows))
		rows = append(rows, tr.embed(c, e, l, notePath, width))
	}
	return strings.Join(lines, "\n"), rows
}

// transLabel is the header "nota › Título" (a same-note embed names the
// note by its file name).
func transLabel(note, sub, from string) string {
	if note == "" {
		note = strings.TrimSuffix(filepath.Base(from), filepath.Ext(from))
	}
	if sub == "" {
		return note
	}
	return note + " › " + strings.Join(strings.Split(sub, "#"), " › ")
}

// embed renders one transclusion: the header and the gutter'd fragment,
// or its chip.
func (tr *transcluder) embed(c *proseCache, e image.Embed, line, from string, width int) []string {
	t := &c.palette().theme
	note, sub := transclude.SplitTarget(e.Src)
	label := transLabel(note, sub, from)
	chip := func(s string, col lipgloss.Color) []string {
		return []string{lipgloss.NewStyle().Foreground(col).Render(truncate(s, max(1, width)))}
	}
	path, body := from, tr.full
	if note != "" {
		path = tr.m.transResolve(from, note)
		dep := transDep{from: from, target: note, path: path}
		if path != "" {
			dep.sig = tr.m.transSig(path)
		}
		*tr.deps = append(*tr.deps, dep)
	}
	depth := len(tr.stack) // the host is the first entry
	key := transKey(path, sub)
	trace := func(status string) {
		if tr.trace != nil {
			tr.trace(depth, strings.TrimSpace(line), status, path)
		}
	}
	if depth > transMaxDepth {
		trace("depth")
		return chip("⟲ "+label, t.Accent)
	}
	if path != "" {
		for _, k := range tr.stack {
			if k == key {
				trace("cycle")
				return chip("⟲ "+label, t.Accent)
			}
		}
	}
	if *tr.count >= transMaxPerNote {
		trace("limit")
		return chip("↪ "+label, t.Accent)
	}
	*tr.count++
	frag, ok := "", path != ""
	if ok && note != "" {
		body, ok = tr.m.transBody(path)
	}
	if ok {
		frag, ok = transclude.Fragment(body, sub)
	}
	if !ok {
		trace("missing")
		return chip(i18n.T(i18n.CoreNotFoundX, e.Src), t.TextDim)
	}
	trace("ok")
	box := width
	if e.Size != nil && e.Size.Width != nil {
		box = min(width, e.Size.Width.Cells(width))
	}
	box = max(10, box)
	child := *tr
	child.full = body
	child.stack = append(append([]string{}, tr.stack...), key)
	var inner []string
	if strings.TrimSpace(frag) != "" {
		inner = renderBodyT(c, frag, path, box-2, tr.images, &child)
	}
	gutter := lipgloss.NewStyle().Foreground(t.Separator).Render("│ ")
	out := []string{gutter + lipgloss.NewStyle().Foreground(t.TextDim).Render(truncate(label, box-2))}
	for _, l := range inner {
		out = append(out, gutter+l)
	}
	if pad := e.Offset(box, width); pad > 0 {
		sp := strings.Repeat(" ", pad)
		for i := range out {
			out[i] = sp + out[i]
		}
	}
	return out
}

// expandTrans puts each transclusion's rows where its token landed.
func expandTrans(lines []string, rows [][]string) []string {
	var out []string
	for _, l := range lines {
		plain := stripAnsi(l)
		idx := -1
		if i := strings.Index(plain, "LUMITRC"); i >= 0 {
			fmt.Sscanf(plain[i:], "LUMITRC%dX", &idx)
		}
		if idx < 0 || idx >= len(rows) {
			out = append(out, l)
			continue
		}
		margin := strings.Repeat(" ", len(plain)-len(strings.TrimLeft(plain, " ")))
		for _, r := range rows[idx] {
			out = append(out, margin+r)
		}
	}
	return out
}

// renderNoteBody renders a note body for a preview column, with its
// transclusions (cached; re-rendered when an embedded note changes).
func (m Model) renderNoteBody(body, path string, width int) []string {
	if !strings.Contains(body, "![[") {
		return strings.Split(m.prose.render(body, width), "\n")
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00%s", m.prose.palette().look, path, width, body)
	key := h.Sum64()
	c := m.trans
	if c != nil {
		c.mu.Lock()
		o, ok := c.out[key]
		c.mu.Unlock()
		if ok && m.transFresh(o.deps) {
			return o.lines
		}
	}
	tr := m.newTranscluder(path, body, false)
	lines := renderBodyT(m.prose, body, path, width, false, tr)
	if c != nil {
		c.mu.Lock()
		if _, ok := c.out[key]; !ok {
			c.order = append(c.order, key)
		}
		c.out[key] = transOut{lines: lines, deps: *tr.deps}
		if len(c.order) > proseCacheCap {
			delete(c.out, c.order[0])
			c.order = c.order[1:]
		}
		c.mu.Unlock()
	}
	return lines
}

// --- heading / block links -------------------------------------------

// jumpToAnchor moves p to the heading or block sub of its note: the
// editor cursor at once (the split preview follows it), the reader on
// its next render.
func (m *Model) jumpToAnchor(p *notePane, sub string) bool {
	if p == nil || sub == "" {
		return false
	}
	line, ok := transclude.Locate(p.buf.eng.Text(), sub)
	if !ok {
		m.statusMsg = i18n.T(i18n.CoreNotFoundX, "#"+sub)
		return false
	}
	pos := vim.Pos{Line: line}
	p.buf.eng.SetCursor(pos)
	p.buf.eng.Top = max(0, line-2)
	p.cur, p.top = p.buf.eng.Cursor(), p.buf.eng.Top
	if p.view == viewReader {
		p.anchor = line + 1
	}
	m.statusMsg = "↪ #" + sub
	return true
}

// applyAnchor puts the reader's cursor on the rendered line of the
// pending anchor (a source line).
func (m Model) applyAnchor(p *notePane, d *readerDoc, width int, images bool) {
	if p.anchor <= 0 {
		return
	}
	src := p.anchor - 1
	p.anchor = 0
	body := p.buf.eng.Text()
	lines := strings.Split(body, "\n")
	if src >= len(lines) || len(d.plain) == 0 {
		return
	}
	// the rendered height of everything before the line is where it
	// starts; the line's own text pins it within a few rows
	at := 0
	if prefix := strings.Join(lines[:src], "\n"); strings.TrimSpace(prefix) != "" {
		var tr *transcluder
		if strings.Contains(prefix, "![[") {
			tr = m.newTranscluder(p.buf.path, body, images)
		}
		at = len(renderBodyT(m.prose, prefix, p.buf.path, width, images, tr)) + 1
	}
	at = clamp(at, 0, len(d.plain)-1)
	if needle := anchorNeedle(lines[src]); needle != "" {
		// the closest row holding it (forward first)
	search:
		for dist := 0; dist < 8; dist++ {
			for _, i := range []int{at + dist, at - dist} {
				if i >= 0 && i < len(d.plain) && (dist <= 3 || i > at) && strings.Contains(string(d.plain[i]), needle) {
					at = i
					break search
				}
			}
		}
	}
	d.eng.SetCursor(vim.Pos{Line: at})
	d.eng.Top = max(0, at-1)
	p.scroll = d.eng.Top
}

var reListMarker = regexp.MustCompile(`^(?:[-*+]|\d{1,9}[.)])[ \t]+`)

// anchorNeedle is a stretch of plain text from a source line: block
// markers, emphasis and the `^id` dropped, at most 24 runes.
func anchorNeedle(line string) string {
	s := transclude.StripBlockID(line)
	s = strings.TrimLeft(s, " \t>#")
	if m := reListMarker.FindStringIndex(s); m != nil {
		s = s[m[1]:]
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "[ ] "), "[x] ")
	s = strings.NewReplacer("**", "", "__", "", "`", "", "==", "").Replace(strings.TrimSpace(s))
	if strings.HasPrefix(s, "|") || strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
		s = strings.TrimSpace(strings.Trim(strings.SplitN(strings.Trim(s, "|"), "|", 2)[0], "`~"))
	}
	r := []rune(s)
	if len(r) > 24 {
		r = r[:24]
	}
	return strings.TrimSpace(string(r))
}

// hideBlockIDs drops the `^id` markers (LFM 1.2: a block's trailing
// ` ^id`, or a line holding only one) outside code.
// kept is the line of md each line left was, nil when all are there.
func hideBlockIDs(md string) (out string, kept []int) {
	if !strings.Contains(md, "^") {
		return md, nil
	}
	lines := strings.Split(md, "\n")
	left := lines[:0]
	inFence := false
	for i, l := range lines {
		if fenceLine.MatchString(l) {
			inFence = !inFence
		}
		if !inFence && !transclude.IsHeading(l) {
			if transclude.IsBlockIDLine(l) {
				continue
			}
			if _, ok := transclude.BlockID(l); ok {
				l = transclude.StripBlockID(l)
			}
		}
		left, kept = append(left, l), append(kept, i)
	}
	return strings.Join(left, "\n"), kept
}
