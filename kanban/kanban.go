// Package kanban is the TUI's view of an Obsidian Kanban board
// (SPEC-PARTE2 §5) on top of the canonical lumi-ops/1 planners
// (github.com/ViniZap4/lumi-spec/go/ops, SPEC-OPS WP 2.2).
//
// Parsing and every edit come from go/ops: the board's lanes and cards
// are ops.ParseKanban's, and Toggle / SetText / Delete / Insert / Move /
// AddColumn plan the registry ops card.toggle / card.edit / card.delete /
// card.add / card.move / lane.add against the text. So the TUI edits a
// board byte for byte like the web, the Mac app, the server executor and
// the CLI (`lumi card move`), and the edits stay minimal ranged ops.
//
// This package only adapts the parsed board to the shape the board view
// draws (Columns → Cards with a title and body lines) and turns screen
// positions (column, card index) into content addresses.
package kanban

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// Card is one board card.
type Card struct {
	Done bool
	// Status and Modifier are the card's marker (`[/]`, `[x!]`; "" without
	// a checkbox; docs/SPEC-PROJECTS.md §2).
	Status, Modifier string
	Title            string   // first line after the marker and checkbox
	Body             []string // non-blank continuation lines, as written
	// Text is the card content (first line plus de-indented continuation
	// lines, "\n"-joined), what card.edit replaces.
	Text string
	// View is what the card shows: the title without its metadata
	// tokens and the tokens as chips (cardview.go).
	View CardView
	addr ops.CardAddr
}

// Column is one `## ` lane.
type Column struct {
	Title    string
	Complete bool
	Cards    []Card
	// WIP is the lane's work-in-progress limit (frontmatter `lumi-wip`,
	// SPEC-OPS §7.4); 0 when none.
	WIP int
}

// Board is a parsed board.
type Board struct {
	Columns []Column
	Text    string
	// Meta is the note's frontmatter when the text is a body without it
	// (the TUI keeps frontmatter outside the editor buffer): it drives
	// the `lumi: sprint` date stamps and WIP limits like on the server.
	Meta map[string]any
	// ShowCheckboxes is the board's own `"show-checkboxes": true`
	// setting (Obsidian Kanban settings block). Off by default: done is
	// the `**Complete**` lane, so the views hide the `[ ]` marker.
	ShowCheckboxes bool
	// Archived counts the cards under `## Archive` after the `***`
	// divider (card.archive moves them there; they are not lanes).
	Archived int
}

// Edit is a planned change in the UTF-16 wire form of lumi-ops/1.
type Edit = ops.WireEdit

// Today is the local date planners stamp with (✅ / ➕ on sprint boards).
// Tests pin it.
var Today = func() string { return time.Now().Format("2006-01-02") }

// IsBoard reports whether text (a whole file or its frontmatter head) is
// a kanban note: `kanban-plugin: board|basic` in the frontmatter, or a
// whole file that carries the plugin's settings block (HasSettingsBlock).
func IsBoard(text string) bool { return ops.IsKanbanText(text) || HasSettingsBlock(text) }

// HasSettingsBlock reports a text (a body, a whole file, or the tail of
// one) that carries Obsidian Kanban's `%% kanban:settings` block naming
// a format (`"kanban-plugin":"board"|"basic"`). It is the fallback for a
// board whose frontmatter is not at hand (a mirror written before it
// kept the server's frontmatter, a copied body), the same rule as the
// Mac's `Kanban.hasSettingsBlock` (NoteKindResolver); the web reads the
// server's frontmatter instead.
func HasSettingsBlock(text string) bool {
	if !strings.Contains(text, "kanban:settings") {
		return false
	}
	pb := parseKanban(text)
	if pb == nil || pb.Settings[0] < 0 {
		return false
	}
	f, _ := ops.BoardSettings(pb)["kanban-plugin"].(string)
	return f == "board" || f == "basic"
}

// Parse reads a board. text is a whole file or a body; meta (optional)
// is the frontmatter of a body.
func Parse(text string, meta ...map[string]any) *Board {
	b := &Board{Text: text}
	if len(meta) > 0 {
		b.Meta = meta[0]
	}
	pb := parseKanban(text)
	if pb == nil {
		return b
	}
	b.ShowCheckboxes = ops.ShowCheckboxes(pb)
	fm := b.Meta
	if fm == nil {
		fm = ops.ReadFrontmatter(text)
	}
	wip := wipLimits(fm)
	b.Archived = countArchived(text, pb.FooterStart)
	today := Today()
	for _, l := range pb.Lanes {
		col := Column{Title: l.Title, Complete: l.Complete, WIP: wip[l.Title]}
		for _, c := range l.Cards {
			lines := strings.Split(c.Text, "\n")
			cd := Card{Done: c.Checked, Status: c.Status, Modifier: c.Modifier, Title: lines[0], Text: c.Text,
				View: View(c.Text, c.Checked, today),
				addr: ops.CardAddr{Lane: l.Title, H: ops.CardHash(pb, c), I: c.Index}}
			raw := strings.Split(strings.TrimRight(c.Raw, "\r\n"), "\n")
			for _, r := range raw[1:] {
				if r = strings.TrimRight(r, "\r"); strings.TrimSpace(r) != "" {
					cd.Body = append(cd.Body, r)
				}
			}
			col.Cards = append(col.Cards, cd)
		}
		b.Columns = append(b.Columns, col)
	}
	return b
}

// parseKanban is ops.ParseKanban that never takes the TUI down: a
// settings line on the last line of a frontmatter-less text panics the
// lumi-spec 0d2dfc6 parser (reported upstream). nil on a panic.
func parseKanban(text string) (b *ops.Board) {
	defer func() {
		if recover() != nil {
			b = nil
		}
	}()
	return ops.ParseKanban(text)
}

// Apply applies planned edits (as returned by the methods below) to text.
// Edits that do not fit text leave it unchanged.
func Apply(text string, edits []Edit) string {
	out, err := ops.ApplyWire(text, edits)
	if err != nil {
		return text
	}
	return out
}

func (b *Board) card(c, i int) (*Card, bool) {
	if c < 0 || c >= len(b.Columns) || i < 0 || i >= len(b.Columns[c].Cards) {
		return nil, false
	}
	return &b.Columns[c].Cards[i], true
}

func laneRef(b *Board, c int) any {
	return map[string]any{"title": b.Columns[c].Title, "i": c}
}

// Plan runs a registry op against the board's text. A failed plan (or a
// no-op) returns nil.
func (b *Board) Plan(op string, args map[string]any) []Edit {
	raw, err := json.Marshal(args)
	if err != nil {
		return nil
	}
	ctx := ops.Ctx{Kind: "board", Today: Today(), Meta: b.Meta, Frontmatter: ops.FrontmatterExternal}
	if b.Meta == nil && ops.IsKanbanText(b.Text) {
		// a whole file: frontmatter changes are lowered into the text
		ctx.Frontmatter = ops.FrontmatterInline
	}
	return runSafe(op, b.Text, raw, ctx)
}

func runSafe(op, text string, raw json.RawMessage, ctx ops.Ctx) (es []Edit) {
	defer func() {
		if recover() != nil {
			es = nil
		}
	}()
	out, oerr := ops.Run(op, text, raw, ctx)
	if oerr != nil || len(out.Edits) == 0 {
		return nil
	}
	return out.Edits
}

// Toggle flips a card's done state (card.toggle: one character).
func (b *Board) Toggle(c, i int) []Edit {
	cd, ok := b.card(c, i)
	if !ok {
		return nil
	}
	return b.Plan("card.toggle", map[string]any{"card": cd.addr})
}

// SetText replaces a card's first line, keeping its continuation lines
// (card.edit).
func (b *Board) SetText(c, i int, text string) []Edit {
	cd, ok := b.card(c, i)
	if !ok {
		return nil
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	if text == "" || text == cd.Title {
		return nil
	}
	if nl := strings.IndexByte(cd.Text, '\n'); nl >= 0 {
		text += cd.Text[nl:]
	}
	return b.Plan("card.edit", map[string]any{"card": cd.addr, "text": text})
}

// Delete removes a card with its continuation lines (card.delete).
func (b *Board) Delete(c, i int) []Edit {
	cd, ok := b.card(c, i)
	if !ok {
		return nil
	}
	return b.Plan("card.delete", map[string]any{"card": cd.addr})
}

// Insert adds a card at index i of column c (card.add; i is clamped).
func (b *Board) Insert(c, i int, text string) []Edit {
	if c < 0 || c >= len(b.Columns) {
		return nil
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	if text == "" {
		return nil
	}
	i = max(0, min(i, len(b.Columns[c].Cards)))
	return b.Plan("card.add", map[string]any{"lane": laneRef(b, c), "text": text, "index": i})
}

// Move moves card (c, i) to index ti of column tc; ti counts positions
// with the card removed (card.move: one delete plus one insert).
func (b *Board) Move(c, i, tc, ti int) []Edit {
	cd, ok := b.card(c, i)
	if !ok || tc < 0 || tc >= len(b.Columns) {
		return nil
	}
	return b.Plan("card.move", map[string]any{"card": cd.addr, "to_lane": laneRef(b, tc), "to_index": max(0, ti)})
}

// AddColumn appends a lane (lane.add).
func (b *Board) AddColumn(title string) []Edit {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	return b.Plan("lane.add", map[string]any{"title": title})
}

// wipLimits reads `lumi-wip: {lane: n}` from the frontmatter.
func wipLimits(meta map[string]any) map[string]int {
	out := map[string]int{}
	m, _ := meta["lumi-wip"].(map[string]any)
	for k, v := range m {
		switch n := v.(type) {
		case int:
			out[k] = n
		case int64:
			out[k] = int(n)
		case uint64:
			out[k] = int(n)
		case float64:
			out[k] = int(n)
		}
	}
	return out
}

// countArchived counts the list items under `## Archive` in the footer
// (text from footer on: the `***` divider and the settings block).
func countArchived(text string, footer int) int {
	if footer <= 0 || footer >= len(text) {
		return 0
	}
	n, in := 0, false
	for _, l := range strings.Split(text[footer:], "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "%%"):
			return n
		case strings.HasPrefix(t, "## "):
			in = strings.TrimSpace(t[3:]) == "Archive"
		case in && (strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "+ ")) && l == strings.TrimLeft(l, " \t"):
			n++
		}
	}
	return n
}

// RenameColumn renames lane c (lane.rename; WIP limits follow).
func (b *Board) RenameColumn(c int, title string) []Edit {
	title = strings.TrimSpace(strings.ReplaceAll(title, "\n", " "))
	if c < 0 || c >= len(b.Columns) || title == "" || title == b.Columns[c].Title {
		return nil
	}
	return b.Plan("lane.rename", map[string]any{"lane": laneRef(b, c), "title": title})
}

// MoveColumn moves lane c to index to (lane.move).
func (b *Board) MoveColumn(c, to int) []Edit {
	if c < 0 || c >= len(b.Columns) || to < 0 || to >= len(b.Columns) || to == c {
		return nil
	}
	return b.Plan("lane.move", map[string]any{"lane": laneRef(b, c), "to_index": to})
}
