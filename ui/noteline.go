package ui

// The two quiet lines of a note (docs/SPEC-QUADRO-VIVO.md §10.5, §11.1;
// SPEC-PROPRIEDADES §7): the properties line under the title and the
// conversation line at the bottom of the note column. What they show and
// what overflows come from lumi-spec go/notaline (vectors
// vectors/notaline); this file only formats the items from the catalog
// and measures them in cells (lipgloss.Width), so ambiguous-width glyphs
// count right. It also cuts the comments section out of a rendered body:
// the conversation line replaces it.

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/notaline"
	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// lineSep is the items' separator; its width is Fit's sep.
const lineSep = " · "

// noteProps are a note's visible properties (hidden keys removed), in
// keys' order (nil: sorted; Compose only counts the rest).
func noteProps(meta map[string]any, keys []string, ctx ops.PropCtx) []notaline.Prop {
	if keys == nil {
		for k := range meta {
			keys = append(keys, k)
		}
		sort.Strings(keys)
	}
	var out []notaline.Prop
	for _, k := range keys {
		v, ok := meta[k]
		if !ok {
			continue
		}
		if d := ops.PropResolve(k, v, ctx); d.Type != ops.PropHidden {
			out = append(out, notaline.Prop{Key: k, Type: d.Type, Value: v})
		}
	}
	return out
}

// lineTasks are Compose's task counts.
func lineTasks(p ops.Progress) notaline.Tasks {
	return notaline.Tasks{Total: p.Total, Done: p.Done, Late: p.Late}
}

// statusLook is how a status shows: its glyph, name and tone.
type statusLook func(id string) (glyph, name, tone string)

// plainStatus shows a status outside a book's registry (a plain note).
func plainStatus(id string) (string, string, string) {
	return strings.TrimSpace(p2StatusGlyph("")), id, "muted"
}

// lineItem is one item's text and tone ("" = the line's dim).
func lineItem(it notaline.Item, today string, status statusLook) (string, string) {
	str := func(k string) string { s, _ := it[k].(string); return s }
	num := func(k string) int { n, _ := it[k].(int); return n }
	switch it["kind"] {
	case "status":
		g, name, tone := status(propString(it["value"]))
		if len([]rune(name)) > 24 {
			name = truncate(name, 24)
		}
		return g + " " + name, tone
	case "priority":
		return str("value"), str("tone")
	case "assignee":
		us, _ := it["value"].([]string)
		if len(us) == 0 {
			return "", ""
		}
		s := "@" + us[0]
		if len(us) > 1 {
			s += " +" + strconv.Itoa(len(us)-1)
		}
		return s, ""
	case "tags":
		ts, _ := it["value"].([]string)
		return "#" + strings.Join(ts, " #"), "accent"
	case "date":
		over, _ := it["overdue"].(bool)
		if over {
			return dateChip(str("key"), str("value"), today, true), "warning"
		}
		return dateChip(str("key"), str("value"), today, false), ""
	case "progress":
		return strconv.Itoa(num("done")) + "/" + strconv.Itoa(num("total")), ""
	case "late":
		return i18n.N(i18n.QvLateN, num("n"), num("n")), "warning"
	}
	return "", ""
}

// dateChip is a date item (SPEC-DATES chips): `vence dom`, `alvo 15 jan`,
// `início 1 dez`, an overdue due date `venceu ontem`.
func dateChip(key, day, today string, overdue bool) string {
	d, err1 := time.Parse("2006-01-02", day)
	t0, err2 := time.Parse("2006-01-02", today)
	word := day
	if err1 == nil && err2 == nil {
		diff := int(d.Sub(t0).Hours() / 24)
		switch word = i18n.DayLabel(diff); {
		case word != "":
		case diff > 1 && diff < 7:
			word = i18n.WeekdayShort(d.Weekday())
		default:
			word = i18n.DayMonth(d)
		}
	}
	k := map[string]i18n.Key{"due": i18n.NotaDue, "target": i18n.NotaTarget, "start": i18n.NotaStart}[key]
	if overdue {
		k = i18n.NotaOverdue
	}
	return i18n.T(k, word)
}

// propLine is the properties line fitted to w cells ("" = no line):
// Fit drops items by rank into "+N", then the line ends in "…".
func propLine(l notaline.Line, w int, item func(notaline.Item) (string, string)) string {
	if len(l.Items) == 0 && l.More == 0 {
		return ""
	}
	texts, tones := make([]string, len(l.Items)), make([]string, len(l.Items))
	fit := make([]notaline.FitItem, len(l.Items))
	for i, it := range l.Items {
		texts[i], tones[i] = item(it)
		drop, _ := it["drop"].(*int)
		prop, _ := it["prop"].(bool)
		fit[i] = notaline.FitItem{W: lipgloss.Width(texts[i]), Drop: drop, Prop: prop}
	}
	kept, more, clipped := notaline.Fit(fit, lipgloss.Width(lineSep), w, l.More)
	var parts []string
	for _, i := range kept {
		parts = append(parts, lineTone(tones[i], texts[i]))
	}
	if more > 0 {
		parts = append(parts, lineTone("", "+"+strconv.Itoa(more)))
	}
	s := strings.Join(parts, lineTone("", lineSep))
	if clipped {
		s = truncateToVisualWidth(s, max(0, w-1)) + lineTone("", "…")
	}
	return s
}

// lineTone is a line's text: its tone, else the line's dim.
func lineTone(tone, s string) string {
	if tone == "" {
		return lipgloss.NewStyle().Foreground(theme.Current.TextDim).Render(s)
	}
	return toned(tone, s)
}

// --- conversations ------------------------------------------------------------------

// convNote is a note's comments (ops.ParseComments) and the id the next
// comment gets.
type convNote struct {
	comments []ops.Comment
	threads  []ops.CommentThread
	next     string
}

func readConv(text string) convNote {
	cs, ths := ops.ParseComments(text)
	return convNote{comments: cs, threads: ths, next: ops.NextCommentID(text)}
}

// comment is the comment id (nil when absent).
func (n convNote) comment(id string) *ops.Comment {
	for i := range n.comments {
		if n.comments[i].ID == id {
			return &n.comments[i]
		}
	}
	return nil
}

// thread is the thread rooted at root (nil when absent).
func (n convNote) thread(root string) *ops.CommentThread {
	for i := range n.threads {
		if n.threads[i].Root == root {
			return &n.threads[i]
		}
	}
	return nil
}

// ids are a thread's comment ids in file order.
func threadIDs(t ops.CommentThread) []string {
	if t.RootMissing {
		return t.Replies
	}
	return append([]string{t.Root}, t.Replies...)
}

// convInput is Summarise's input; seen is this device's read marker
// (nil: the note was never opened here).
func convInput(n convNote, me string, seen *string, draft bool) notaline.ConvInput {
	in := notaline.ConvInput{Me: me, LastSeen: seen, Draft: draft, CanComment: true}
	for _, t := range n.threads {
		th := notaline.Thread{Root: t.Root, Resolved: t.Resolved}
		for _, id := range threadIDs(t) {
			if c := n.comment(id); c != nil {
				th.Comments = append(th.Comments, notaline.Comment{ID: c.ID, Author: c.Author, Agent: c.Agent, At: c.At})
			}
		}
		in.Threads = append(in.Threads, th)
	}
	return in
}

// authorName is `@ana`, an agent's `@ana (agente)`.
func authorName(author string, agent bool) string {
	if agent {
		return i18n.T(i18n.NotaAgentOf, author)
	}
	return "@" + author
}

// convLine is the conversation line in w cells ("" = no line). When it
// is too narrow it drops the resolved count, then the latest activity.
func convLine(c notaline.Conv, now time.Time, w int) string {
	if !c.Show {
		return ""
	}
	first, last, resolved := "", "", ""
	switch {
	case c.Open > 0:
		first = i18n.N(i18n.NotaConvN, c.Open, c.Open)
		if c.Resolved > 0 {
			resolved = i18n.N(i18n.NotaResolvedN, c.Resolved, c.Resolved)
		}
	case c.Resolved > 0:
		first = i18n.N(i18n.NotaResolvedN, c.Resolved, c.Resolved)
	}
	if c.Last != nil {
		last = authorName(c.Last.Author, c.Last.Agent) + " " + commentWhen(c.Last.At, now)
	}
	var tail []string
	if c.Pending > 0 {
		tail = append(tail, i18n.N(i18n.NotaPendingN, c.Pending, c.Pending))
	}
	if c.Draft {
		tail = append(tail, i18n.T(i18n.NotaDraft))
	}
	dot := ""
	if c.Unread {
		dot = toned("accent", "●") + " "
	}
	build := func(parts ...string) string {
		var keep []string
		for _, p := range append(parts, tail...) {
			if p != "" {
				keep = append(keep, p)
			}
		}
		return dot + lineTone("", strings.Join(keep, lineSep))
	}
	for _, s := range []string{build(first, last, resolved), build(first, last), build(first)} {
		if lipgloss.Width(s) <= w {
			return s
		}
	}
	return truncateToVisualWidth(build(first), max(0, w-1)) + lineTone("", "…")
}

// --- the comments section in a rendered body -----------------------------------------------

// withoutComments is body without its comments section (the one
// comment.add writes into: ops.CommentSectionLines with the book's
// comments.heading), and which lines went (nil when none).
func withoutComments(body, heading string) (string, []bool) {
	start, end, ok := ops.CommentSectionLines(body, heading)
	if !ok {
		return body, nil
	}
	lines := strings.Split(body, "\n")
	hide := make([]bool, len(lines))
	for i := start; i < end && i < len(lines); i++ {
		hide[i] = true
	}
	kept := append(append([]string(nil), lines[:start]...), lines[min(end, len(lines)):]...)
	return strings.TrimRight(strings.Join(kept, "\n"), "\n") + "\n", hide
}
