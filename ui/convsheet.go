package ui

// The conversations sheet (docs/SPEC-QUADRO-VIVO.md §10.5; keys
// SPEC-KEYMAP §4.12, context `comments`): it rises over the lower half of
// the panel box or the reader pane and holds the list of threads, one
// thread, and the composer. The sheet is state and pure key handling;
// the host (the panel, a note pane) runs the writes it asks for through
// the existing comment.* ops, so undo and the executor stay theirs.

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
	"github.com/vinizap/lumi/tui-client/theme"
)

// convSheet is one sheet's state.
type convSheet struct {
	open      bool
	thread    string // the open thread's root ("" = the list)
	cur       int    // the list's cursor
	resolved  bool   // the resolved threads are listed
	gPend     bool   // the first g of `g g`
	composing bool
	hidden    bool // the note's book is out of reach (notestate.Hidden)
	draft     notestate.Draft
	note      notestate.Key   // the note the draft belongs to
	gen       int             // notestate.Gen when it opened (a wipe since drops it)
	me        string          // who the composer writes as
	edits     int             // draft changes; dirty while above saved
	saved     int             // the edit count last stored
	sending   string          // the body a send in flight carries
	members   []string        // @ suggestions (the book's members)
	mcur      int             // the mention list's cursor
	mclosed   string          // the @word Esc closed the list on
	undo      []string        // a note pane's comment changesets (u)
	unverif   map[string]bool // comments the ledger does not vouch for (bound books)
}

// sheetAct is what a key asks the host to do.
type sheetAct struct {
	op   string // a comment op to run ("" none)
	args map[string]any
	note string // the status after the write
	undo bool   // u: undo the last comment write
	pass bool   // not a sheet key: the host's
	warn string // a refusal to show
	save bool   // the draft changed: store it after the debounce
}

// sheetRow is a row of the list: a thread, or the resolved toggle.
type sheetRow struct {
	root   string
	toggle bool
}

// openSheet opens the sheet on note k (its draft loads), composing when
// compose; the read marker moves to now. Another note's unsaved draft
// is stored first.
func (s *convSheet) openSheet(k notestate.Key, compose bool, now time.Time) {
	if s.note != k {
		s.flush()
		*s = convSheet{note: k, hidden: notestate.Hidden(k), draft: notestate.LoadDraft(k), members: s.members}
	}
	compose = compose && !notestate.Hidden(k)
	s.gen, s.me = notestate.Gen(), meFor(k)
	s.open, s.composing = true, compose || s.composing && s.draft.Body != ""
	if compose {
		s.draft.ReplyTo = ""
	}
	_ = notestate.MarkSeen(k, now.Format(markFmt))
}

// close closes the sheet, storing an unsaved draft.
func (s *convSheet) close() {
	s.flush()
	s.open = false
}

// flush stores the draft now when it changed since the last store
// (never after a wipe covered the note: then the sheet is dropped; nor over
// the draft of a hidden book).
func (s *convSheet) flush() {
	if s.edits == s.saved || s.note.Note == "" || s.hidden {
		return
	}
	if notestate.WipedSince(s.note, s.gen) {
		*s = convSheet{}
		return
	}
	_ = notestate.SaveDraft(s.note, s.draft)
	s.saved = s.edits
}

// follow keeps the sheet in step with its book. While the book is out of reach
// nothing is written: what is there is stored and leaves the view. When the
// access comes back, so does the draft.
func (s *convSheet) follow() {
	switch h := notestate.Hidden(s.note); {
	case h:
		s.flush()
		if s.hidden = true; s.composing || s.draft.Body != "" {
			*s = convSheet{}
		}
	case s.hidden:
		s.hidden = false
		if s.edits == s.saved {
			s.draft = notestate.LoadDraft(s.note)
		}
	}
}

// sent is a send that landed: the draft goes when it still holds the
// body sent (typing meanwhile keeps the new text).
func (s *convSheet) sent(body string) {
	if s.draft.Body == body {
		s.draft = notestate.Draft{}
		s.edits++
		s.flush()
	}
	s.sending = ""
}

// meFor is who writes on note k's book: the account on a bound book (the
// executor signs with it), else the local name (cached: config reads
// stay out of frames).
func meFor(k notestate.Key) string {
	if k.Server != "" && k.Account != "" {
		return k.Account
	}
	return localMe()
}

var (
	meOnce sync.Once
	meName string
)

// localMe is the name local comments are signed with, read once.
func localMe() string {
	meOnce.Do(func() {
		meName = "eu"
		if Services.CommentAuthor != nil {
			if n := strings.TrimSpace(Services.CommentAuthor()); n != "" {
				meName = n
			}
		}
	})
	return meName
}

// lastAt is a thread's latest activity.
func lastAt(n convNote, t ops.CommentThread) string {
	at := ""
	for _, id := range threadIDs(t) {
		if c := n.comment(id); c != nil && c.At > at {
			at = c.At
		}
	}
	return at
}

// rows are the list: open threads newest activity first, then the
// resolved toggle and, while shown, the resolved threads.
func (s *convSheet) rows(n convNote) []sheetRow {
	byLast := func(resolved bool) []sheetRow {
		var ts []ops.CommentThread
		for _, t := range n.threads {
			if t.Resolved == resolved {
				ts = append(ts, t)
			}
		}
		sort.SliceStable(ts, func(i, j int) bool { return lastAt(n, ts[i]) > lastAt(n, ts[j]) })
		var out []sheetRow
		for _, t := range ts {
			out = append(out, sheetRow{root: t.Root})
		}
		return out
	}
	out := byLast(false)
	if res := byLast(true); len(res) > 0 {
		out = append(out, sheetRow{toggle: true})
		if s.resolved {
			out = append(out, res...)
		}
	}
	return out
}

// target is the thread the keys act on: the open one, else the list's.
func (s *convSheet) target(n convNote) string {
	if s.thread != "" {
		return s.thread
	}
	rows := s.rows(n)
	if s.cur < len(rows) {
		return rows[s.cur].root
	}
	return ""
}

// key runs one key of the sheet (context `comments`).
func (s *convSheet) key(msg tea.KeyMsg, n convNote) sheetAct {
	if s.composing {
		return s.composeKey(msg, n)
	}
	rows := s.rows(n)
	last := max(0, len(rows)-1)
	for i, r := range rows {
		if s.thread != "" && r.root == s.thread {
			s.cur = i // the open thread's row (a send may have moved it)
		}
	}
	g := s.gPend
	s.gPend = false
	move := func(to int) {
		from := s.cur
		s.cur = clamp(to, 0, last)
		if s.thread == "" || len(rows) == 0 {
			return
		}
		if rows[s.cur].toggle { // a thread skips the toggle row
			step := 1
			if s.cur < from {
				step = -1
			}
			if s.cur = s.cur + step; s.cur < 0 || s.cur > last {
				s.cur = from
			}
		}
		s.thread = rows[s.cur].root
	}
	switch k := msg.String(); k {
	case "j", "down":
		move(s.cur + 1)
	case "k", "up":
		move(s.cur - 1)
	case "g":
		if g {
			move(0)
		} else {
			s.gPend = true
		}
	case "G":
		move(last)
	case "enter", "l":
		switch {
		case s.thread != "" || len(rows) == 0:
		case rows[s.cur].toggle:
			s.resolved = !s.resolved
		default:
			s.thread = rows[s.cur].root
		}
	case "h", "backspace":
		s.thread = ""
	case "x":
		t := n.thread(s.target(n))
		if t == nil {
			return sheetAct{}
		}
		if t.Resolved {
			return sheetAct{op: "comment.reopen", args: map[string]any{"id": t.Root}, note: i18n.T(i18n.QvThreadReopened)}
		}
		return sheetAct{op: "comment.resolve", args: map[string]any{"id": t.Root}, note: i18n.T(i18n.QvThreadResolved)}
	case "r":
		if t := n.thread(s.target(n)); t != nil {
			s.composing, s.draft.ReplyTo = true, threadIDs(*t)[0]
		}
	case "C":
		s.composing, s.draft.ReplyTo = true, ""
	case "u":
		return sheetAct{undo: true}
	case "esc", "q":
		s.close()
	default:
		return sheetAct{pass: true}
	}
	return sheetAct{}
}

// typed is the text a key types: its runes (a bracketed paste arrives
// whole, line breaks as \n); "" for a command key.
func typed(msg tea.KeyMsg) string {
	switch {
	case msg.Alt:
		return ""
	case msg.Type == tea.KeySpace:
		return " "
	case msg.Type == tea.KeyRunes:
		return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(msg.Runes))
	}
	return ""
}

// composeKey is a key while composing: every key is text but ⌃s (send)
// and Esc (leave, keeping the draft); the mention list takes its keys.
func (s *convSheet) composeKey(msg tea.KeyMsg, n convNote) sheetAct {
	k := msg.String()
	if ms := s.mentions(); len(ms) > 0 && !msg.Paste {
		switch k {
		case "down", "ctrl+n":
			s.mcur = (s.mcur + 1) % len(ms)
			return sheetAct{}
		case "up", "ctrl+p":
			s.mcur = (s.mcur + len(ms) - 1) % len(ms)
			return sheetAct{}
		case "tab", "enter":
			q, _ := mentionWord(s.draft.Body)
			return s.setBody(strings.TrimSuffix(s.draft.Body, q) + "@" + ms[s.mcur] + " ")
		case "esc":
			s.mclosed, _ = mentionWord(s.draft.Body)
			return sheetAct{}
		}
	}
	body := s.draft.Body
	if t := typed(msg); t != "" {
		return s.setBody(body + t)
	}
	switch k {
	case "esc":
		s.composing = false
		s.flush()
	case "ctrl+s":
		text := strings.TrimSpace(body)
		if text == "" {
			return sheetAct{warn: i18n.T(i18n.NotaEmptyBody)}
		}
		act := sheetAct{op: "comment.add", args: map[string]any{"body": text}, note: i18n.T(i18n.QvCommentSent)}
		s.thread = n.next
		if re := s.draft.ReplyTo; re != "" {
			act.op, act.args = "comment.reply", map[string]any{"re": re, "body": text}
			s.thread = re
			if c := n.comment(re); c != nil && c.Re != "" {
				s.thread = c.Re
			}
		}
		// the draft stays until the write lands (sent); a failure keeps it
		s.composing, s.sending = false, body
		s.flush()
		return act
	case "enter", "ctrl+j":
		return s.setBody(body + "\n")
	case "backspace", "ctrl+h":
		if body != "" {
			_, w := utf8.DecodeLastRuneInString(body)
			return s.setBody(body[:len(body)-w])
		}
	}
	return sheetAct{}
}

// setBody changes the draft; the host stores it after the debounce.
func (s *convSheet) setBody(b string) sheetAct {
	s.draft.Body = b
	s.mcur = 0
	s.edits++
	return sheetAct{save: true}
}

// mentionWord is the `@word` the draft ends with ("" none).
func mentionWord(body string) (string, bool) {
	w := body[strings.LastIndexAny(body, " \n\t")+1:]
	if !strings.HasPrefix(w, "@") {
		return "", false
	}
	return w, true
}

// mentions are the members the `@word` being typed matches (at most 8,
// best first; a bare @ lists them all); none while there is no @word,
// after Esc, or when nobody matches.
func (s *convSheet) mentions() []string {
	w, ok := mentionWord(s.draft.Body)
	if !ok || w == s.mclosed {
		return nil
	}
	q := strings.TrimPrefix(w, "@")
	type hit struct {
		u string
		n int
	}
	var hits []hit
	for _, u := range s.members {
		if n := fuzzyScore(q, u); q == "" || n >= 0 {
			hits = append(hits, hit{u, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].n > hits[j].n })
	var out []string
	for i := 0; i < len(hits) && i < 8; i++ {
		out = append(out, hits[i].u)
	}
	return out
}

// sheetLegend is the legend while the sheet has the keyboard.
func sheetLegend(s *convSheet) []LegendItem {
	if s.composing {
		return []LegendItem{{"⌃s", i18n.QvLgSend}, {"⏎", i18n.NotaLgNewLine}, {"@", i18n.NotaLgMention}, {"Esc", i18n.QvLgLeave}}
	}
	return []LegendItem{{"j k", i18n.NotaLgThread}, {"⏎ l", i18n.QvLgExpand}, {"h", i18n.NotaLgBack}, {"x", i18n.NotaLgResolve},
		{"r", i18n.QvLgReply}, {"C", i18n.QvLgComment}, {"u", i18n.LgUndo}, {"Esc", i18n.NotaLgClose}, {"?", i18n.LgKeys}}
}

// --- rendering -----------------------------------------------------------------------

// sheetHeight is the sheet's rows in a column of h rows: the lower half,
// at least 8; a column under 22 rows (a box under 24) gets all of it.
func sheetHeight(h int) int {
	if h < 22 {
		return h
	}
	return max(8, h/2)
}

// rowCursor marks the cursor's row across w cells.
func rowCursor(s string, w int) string {
	return lipgloss.NewStyle().Foreground(theme.Current.On(accentColor)).Background(accentColor).Reverse(mono).Bold(true).
		Render(padRight(truncateToVisualWidth(stripAnsi(s), w), w))
}

// render draws the sheet in exactly h lines of w cells; focused shows
// the cursor.
func (s *convSheet) render(n convNote, w, h int, now time.Time, focused bool) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	bold := lipgloss.NewStyle().Foreground(t.Text).Bold(true)
	var body []string
	cur := -1
	if th := n.thread(s.thread); th != nil {
		body = append(body, dim.Render(i18n.T(i18n.NotaSheetBack)))
		for _, id := range threadIDs(*th) {
			body = append(body, message(n.comment(id), w, now, s.unverif[id])...)
		}
		act := i18n.NotaActResolve
		if th.Resolved {
			act = i18n.NotaActReopen
		}
		body = append(body, dim.Render(truncate(i18n.T(act), w)))
	} else {
		body = append(body, bold.Render(i18n.T(i18n.NotaSheetHead)))
		rows := s.rows(n)
		if len(rows) == 0 {
			body = append(body, dim.Render(truncate(i18n.T(i18n.NotaSheetEmpty), w)))
		}
		s.cur = clamp(s.cur, 0, max(0, len(rows)-1))
		for i, r := range rows {
			line := s.listRow(n, r, w, now)
			if focused && !s.composing && i == s.cur {
				cur, line = len(body), rowCursor(line, w)
			}
			body = append(body, line)
		}
	}
	var foot []string
	if s.composing {
		foot = s.composer(n, w)
	}
	room := max(1, h-1-len(foot))
	top := 0
	if cur >= room {
		top = cur - room + 1
	}
	out := []string{lipgloss.NewStyle().Foreground(t.Border).Render(strings.Repeat("─", w))}
	for i := top; i < len(body) && len(out) < 1+room; i++ {
		out = append(out, body[i])
	}
	for len(out) < h-len(foot) {
		out = append(out, "")
	}
	return append(out, foot...)[:h]
}

// listRow is a thread's row: `@root author` and the root's first line,
// then `↳ N · há 40 min` on the right; the resolved toggle `▸ N resolvidas`.
func (s *convSheet) listRow(n convNote, r sheetRow, w int, now time.Time) string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	if r.toggle {
		k := 0
		for _, th := range n.threads {
			if th.Resolved {
				k++
			}
		}
		g := "▸ "
		if s.resolved {
			g = "▾ "
		}
		return dim.Render(g + i18n.N(i18n.NotaResolvedN, k, k))
	}
	th := n.thread(r.root)
	ids := threadIDs(*th)
	root := n.comment(ids[0])
	if root == nil {
		return ""
	}
	right := commentWhen(lastAt(n, *th), now)
	if k := len(ids) - 1; k > 0 {
		right = "↳ " + itoa(k) + lineSep + right
	}
	who := authorName(root.Author, false)
	if root.Agent {
		who = "✦ " + who
	}
	whoSt := lipgloss.NewStyle().Foreground(t.Accent)
	if th.Resolved {
		whoSt = dim
	}
	room := max(0, w-lipgloss.Width(who)-lipgloss.Width(right)-2)
	ex := padRight(truncate(oneLine(root.Body), room), room)
	if th.Resolved {
		ex = dim.Render(ex)
	}
	return whoSt.Render(who) + " " + ex + " " + dim.Render(right)
}

// reMention is an `@username` in a comment body.
var reMention = regexp.MustCompile(`(^|[^\w@])@[A-Za-z0-9._-]+`)

// message is one comment of a thread, `@author agente · não verificado ·
// há 2 h · editado`, then its body wrapped with the mentions in the
// accent tone.
func message(c *ops.Comment, w int, now time.Time, unverified bool) []string {
	if c == nil {
		return nil
	}
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	hdr := lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("@" + c.Author)
	if c.Agent {
		hdr += " " + toned("secondary", i18n.T(i18n.QvAgent))
	}
	meta := lineSep + commentWhen(c.At, now)
	if unverified {
		hdr += " " + toned("warning", i18n.T(i18n.NotaUnverified)) // never hidden (§10.5)
	}
	if c.Edited {
		meta += lineSep + i18n.T(i18n.QvCliCommentEdited)
	}
	out := []string{truncateToVisualWidth(hdr+dim.Render(meta), w)}
	for _, l := range wrapText(c.Body, w-2) {
		out = append(out, "  "+reMention.ReplaceAllStringFunc(l, func(m string) string {
			i := strings.Index(m, "@")
			return m[:i] + toned("accent", m[i:])
		}))
	}
	return out
}

// composer is the foot: who it writes as (or answers), the draft lines
// with the caret, the mention list.
func (s *convSheet) composer(n convNote, w int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	who := i18n.T(i18n.QvComposerAs, s.me)
	if c := n.comment(s.draft.ReplyTo); c != nil {
		who = i18n.T(i18n.QvReplyingTo, c.Author)
	}
	out := []string{dim.Render(truncate(who, w))}
	if s.draft.Body == "" {
		out = append(out, dim.Render(truncate(i18n.T(i18n.QvComposerHint), w)))
	}
	lines := strings.Split(s.draft.Body+"▏", "\n")
	if len(lines) > 8 {
		lines = lines[len(lines)-8:] // 1 to 8 lines, then it scrolls
	}
	for _, l := range lines {
		for _, wl := range wrapText(l, w-2) {
			out = append(out, lipgloss.NewStyle().Foreground(t.Text).Render("> "+wl))
		}
	}
	for i, u := range s.mentions() {
		row := "  @" + u
		if i == s.mcur {
			row = rowCursor(row, w)
		}
		out = append(out, row)
	}
	return out
}
