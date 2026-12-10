package ui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kanban"
	"github.com/vinizap/lumi/tui-client/kindstyle"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Note kinds (markdown, kanban board, JSON canvas) get distinct glyphs
// in the explorer rows, the palette, pane headers and the breadcrumbs,
// and a subtle " · canvas" / " · quadro" suffix when two items in a
// list share a title. The explorer preview shows a canvas as its
// outline and a board as a mini board, never raw JSON.

type noteKind int

const (
	kindMarkdown noteKind = iota
	kindKanban
	kindCanvas
)

// kindGlyphs are the Unicode glyphs; asciiGlyphs the fallbacks
// (LUMI_ASCII=1, TERM=linux / vt*, or a non-UTF-8 locale).
var (
	kindGlyphs  = [...]string{"▤", "▥", "◈"}
	asciiGlyphs = [...]string{"-", "#", "%"}
	kindNames   = [...]i18n.Key{i18n.CoreKindNote, i18n.CoreKindBoard, i18n.CoreKindCanvas}
)

var asciiOnly = sync.OnceValue(func() bool {
	if v := os.Getenv("LUMI_ASCII"); v != "" && v != "0" && v != "false" {
		return true
	}
	t := os.Getenv("TERM")
	if t == "linux" || strings.HasPrefix(t, "vt") {
		return true
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			u := strings.ToUpper(v)
			return !strings.Contains(u, "UTF-8") && !strings.Contains(u, "UTF8") && u != "C.UTF-8"
		}
	}
	return false
})

func (k noteKind) glyph() string {
	if iconsExplicit() {
		return iconGlyph(kindIconID(k))
	}
	if asciiOnly() {
		return asciiGlyphs[k]
	}
	return kindGlyphs[k]
}

func (k noteKind) String() string { return i18n.T(kindNames[k]) }

type kindEntry struct {
	mod     time.Time
	size    int64
	kind    noteKind
	meta    kindstyle.Meta // the kind-index frontmatter subset (SPEC-CORES-TIPOS §3.1)
	checked time.Time
}

var kindCache sync.Map // path → kindEntry

// kindFresh is how long a cached kind is trusted without a stat: a
// frame never pays a syscall per row, and a file that turns into a
// board shows its new glyph within a second.
const kindFresh = time.Second

// kindOf is the kind of the note at path (cached by mtime and size;
// a board is detected from the frontmatter in the first 4 KB).
func kindOf(path string) noteKind {
	k, _ := kindAndMeta(path)
	return k
}

// kindAndMeta is kindOf plus the note's kind-index frontmatter subset.
func kindAndMeta(path string) (noteKind, kindstyle.Meta) {
	if isCanvasPath(path) {
		return kindCanvas, nil
	}
	now := time.Now()
	var prev kindEntry
	var had bool
	if v, ok := kindCache.Load(path); ok {
		prev, had = v.(kindEntry), true
		if now.Sub(prev.checked) < kindFresh {
			return prev.kind, prev.meta
		}
	}
	st, err := os.Stat(path)
	if err != nil {
		return kindMarkdown, nil
	}
	if had && prev.mod.Equal(st.ModTime()) && prev.size == st.Size() {
		prev.checked = now
		kindCache.Store(path, prev)
		return prev.kind, prev.meta
	}
	k := kindMarkdown
	var meta kindstyle.Meta
	if f, err := os.Open(path); err == nil {
		head := make([]byte, 4096)
		n, _ := io.ReadFull(f, head)
		k = kindOfData(path, head[:n])
		meta = kindMetaOf(head[:n])
		if k == kindMarkdown && st.Size() > int64(n) {
			// The Kanban settings block sits at the end of the file.
			k = kindOfTail(f, st.Size())
		}
		f.Close()
	}
	kindCache.Store(path, kindEntry{mod: st.ModTime(), size: st.Size(), kind: k, meta: meta, checked: now})
	return k, meta
}

// kindOfData is the kind of a note whose head (or whole file) is data.
func kindOfData(path string, data []byte) noteKind {
	if isCanvasPath(path) {
		return kindCanvas
	}
	if len(data) > 4096 {
		if kanban.IsBoard(string(data[:4096])) || kanban.HasSettingsBlock(string(data[len(data)-4096:])) {
			return kindKanban
		}
		return kindMarkdown
	}
	if kanban.IsBoard(string(data)) {
		return kindKanban
	}
	return kindMarkdown
}

// kindOfTail is kindKanban when the last 4 KB of a file hold the
// Kanban settings block (kanban.HasSettingsBlock).
func kindOfTail(f *os.File, size int64) noteKind {
	off := max(size-4096, 0)
	tail := make([]byte, size-off)
	n, _ := f.ReadAt(tail, off)
	tail = tail[:n]
	if off > 0 {
		if i := bytes.IndexByte(tail, '\n'); i >= 0 {
			tail = tail[i+1:]
		}
	}
	if kanban.HasSettingsBlock(string(tail)) {
		return kindKanban
	}
	return kindMarkdown
}

// itemKind is an explorer item's kind (folders are markdown here; the
// caller draws folders on its own).
func itemKind(it Item) noteKind {
	if it.IsFolder {
		return kindMarkdown
	}
	if it.kindKnown {
		return it.kind
	}
	return kindOf(it.Path)
}

// dupTitles reports, for a list, which items share a title with
// another item (case-insensitive): those get a kind suffix.
func dupTitles(items []Item) map[int]bool {
	seen := map[string][]int{}
	for i, it := range items {
		if it.IsFolder {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(it.Name))
		seen[k] = append(seen[k], i)
	}
	out := map[int]bool{}
	for _, idx := range seen {
		if len(idx) > 1 {
			for _, i := range idx {
				out[i] = true
			}
		}
	}
	return out
}

// kindSuffix is " · canvas" (etc.) for a duplicated title.
func kindSuffix(it Item) string { return " · " + itemKind(it).String() }

// --- explorer preview: canvas outline and mini board ------------------

// renderCanvasPreview is a canvas as an outline: groups → nodes (text
// excerpts, file nodes by title), then the edges "A → B (label)".
func renderCanvasPreview(path string, width, rows int) []string {
	t := theme.Current
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{lipgloss.NewStyle().Foreground(t.Error).Render(i18n.T(i18n.CoreCannotRead))}
	}
	c, err := canvas.Parse(data)
	if err != nil {
		return []string{lipgloss.NewStyle().Foreground(t.Warning).Render(i18n.T(i18n.CoreInvalidJSON))}
	}
	if len(c.Nodes) == 0 {
		return []string{lipgloss.NewStyle().Foreground(t.TextDim).Render(i18n.T(i18n.CoreEmptyCanvas))}
	}
	glyph := map[canvas.RowKind]string{canvas.RowGroup: "▣ ", canvas.RowText: "¶ ", canvas.RowFile: "◇ ", canvas.RowLink: "↗ ", canvas.RowEdge: "", canvas.RowHeader: ""}
	if asciiOnly() {
		glyph = map[canvas.RowKind]string{canvas.RowGroup: "+ ", canvas.RowText: "* ", canvas.RowFile: "> ", canvas.RowLink: "@ ", canvas.RowEdge: "", canvas.RowHeader: ""}
	}
	var out []string
	groups, nodes := 0, 0
	for _, n := range c.Nodes {
		if n.Type == "group" {
			groups++
		} else {
			nodes++
		}
	}
	out = append(out, lipgloss.NewStyle().Foreground(t.TextDim).Render(i18n.T(i18n.CoreCanvasStats, nodes, groups, len(c.Edges))), "")
	for _, r := range c.Outline() {
		st := lipgloss.NewStyle().Foreground(t.Text)
		label := r.Label
		switch r.Kind {
		case canvas.RowGroup:
			st = st.Bold(true).Foreground(t.Secondary)
		case canvas.RowFile:
			st = st.Foreground(t.Accent)
			label = strings.TrimSuffix(label[strings.LastIndex(label, "/")+1:], ".md")
		case canvas.RowHeader:
			st = st.Bold(true).Foreground(t.Primary)
			out = append(out, "")
		case canvas.RowEdge:
			st = st.Foreground(t.TextDim)
		}
		text := strings.Repeat("  ", r.Depth) + glyph[r.Kind] + label
		out = append(out, " "+st.Render(truncate(text, width-2)))
		if len(out) >= rows {
			break
		}
	}
	return out
}

// renderBoardPreview is a mini board: columns side by side with their
// first cards.
func renderBoardPreview(path string, width, rows int) []string {
	t := theme.Current
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	b := kanban.Parse(string(data))
	if len(b.Columns) == 0 {
		return []string{lipgloss.NewStyle().Foreground(t.TextDim).Render(i18n.T(i18n.CoreEmptyBoard))}
	}
	n := len(b.Columns)
	colW := max(10, (width-1)/n-1)
	shown := min(n, max(1, (width-1)/(colW+1)))
	cardRows := max(1, rows-3)
	cols := make([][]string, shown)
	for ci := 0; ci < shown; ci++ {
		col := b.Columns[ci]
		h := lipgloss.NewStyle().Bold(true).Foreground(t.Secondary).Render(truncate(col.Title, colW-4)) +
			lipgloss.NewStyle().Foreground(t.TextDim).Render(fmt.Sprintf(" %d", len(col.Cards)))
		lines := []string{h, lipgloss.NewStyle().Foreground(t.Separator).Render(strings.Repeat("─", colW))}
		box, done := "• ", "• "
		if asciiOnly() {
			box, done = "- ", "- "
		}
		if b.ShowCheckboxes {
			box, done = "☐ ", "☑ "
			if asciiOnly() {
				box, done = "[ ] ", "[x] "
			}
		}
		for i, cd := range col.Cards {
			if len(lines) >= cardRows+1 {
				lines = append(lines, lipgloss.NewStyle().Foreground(t.TextDim).Italic(true).Render(fmt.Sprintf("… +%d", len(col.Cards)-i)))
				break
			}
			mark, st := box, lipgloss.NewStyle().Foreground(t.Text)
			if cd.Done {
				mark, st = done, st.Foreground(t.TextDim).Strikethrough(true)
			}
			if g, _, strike := cardMark(cd.Status, cd.Modifier, cd.Done); cd.Status != "" && g != "☐" && g != "☑" {
				// a status marker (SPEC-PROJECTS §2): its glyph, struck when finished
				mark = g + " "
				if strike {
					st = st.Foreground(t.TextDim).Strikethrough(true)
				}
			}
			lines = append(lines, st.Render(truncate(mark+stripAnsi(cd.Title), colW)))
		}
		cols[ci] = fitBlock(lines, colW, len(lines))
	}
	h := 0
	for _, c := range cols {
		h = max(h, len(c))
	}
	sep := lipgloss.NewStyle().Foreground(t.Separator).Render("│")
	out := make([]string, 0, h+1)
	for r := 0; r < h; r++ {
		var row strings.Builder
		row.WriteString(" ")
		for i, c := range cols {
			if i > 0 {
				row.WriteString(sep)
			}
			cell := ""
			if r < len(c) {
				cell = c[r]
			}
			row.WriteString(padVisual(cell, colW))
		}
		out = append(out, row.String())
	}
	if shown < n {
		out = append(out, lipgloss.NewStyle().Foreground(t.TextDim).Italic(true).Render(i18n.T(i18n.CoreMoreLanes, n-shown)))
	}
	return out
}
