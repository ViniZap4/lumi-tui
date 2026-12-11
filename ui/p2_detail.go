package ui

// What a card knows beyond its issue.list row (docs/SPEC-QUADRO-VIVO.md
// §5, §6, §7, §10): task progress and overdue, the trail, the comments.
// They are read from the issue files off the UI thread with the shared
// planners (TaskProgress, ParseComments, note.outline): computed, never
// written. A bound book's files are this device's copy, so the same read
// serves both kinds of books.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// p2Task is one task line of an issue note.
type p2Task struct {
	line     int // 1-based line of the file
	addr     json.RawMessage
	text     string
	sym, mod string
	cat      string // done | doing | todo | canceled | none
	due      string
	late     bool
}

// p2Detail is one issue's computed facts.
type p2Detail struct {
	prog     ops.Progress
	tasks    []p2Task
	trail    any
	returns  int
	comments []ops.Comment
	threads  []ops.CommentThread
	open     int // open threads
	// meta is the frontmatter (ops.ReadFrontmatter) and keys its
	// top-level keys in file order (typed properties, p2_props.go).
	meta map[string]any
	keys []string
}

// readP2Details reads every row's file (root "" = no files on this device).
func readP2Details(root string, rows []p2Row, statuses []ops.IssueStatus) map[string]*p2Detail {
	if root == "" {
		return nil
	}
	out := map[string]*p2Detail{}
	for _, r := range rows {
		if r.Ghost || r.Path == "" || out[r.Path] != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.Path)))
		if err != nil {
			continue
		}
		out[r.Path] = readP2Detail(string(b))
	}
	return out
}

// reDueToken is a due date written as a Tasks emoji or a Dataview field.
var reDueToken = regexp.MustCompile(`(?:📅|\[?due::)\s*(\d{4}-\d{2}-\d{2})`)

// readP2Detail computes one issue's facts from its text.
func readP2Detail(text string) *p2Detail {
	d := &p2Detail{prog: ops.TaskProgress(text, nil, opsToday())}
	meta := ops.ReadFrontmatter(text)
	d.meta, d.keys = meta, frontKeys(text)
	if t, ok := meta["trail"]; ok {
		d.trail = t
		if tm, ok := t.(map[string]any); ok {
			switch n := tm["returns"].(type) {
			case int:
				d.returns = n
			case float64:
				d.returns = int(n)
			case string:
				d.returns, _ = strconv.Atoi(n)
			}
		}
	}
	d.comments, d.threads = ops.ParseComments(text)
	for _, t := range d.threads {
		if !t.Resolved {
			d.open++
		}
	}
	late := map[int]bool{}
	for _, l := range d.prog.LateLines {
		late[l] = true
	}
	inComment := func(line int) bool {
		for _, c := range d.comments {
			if line >= c.Line && line <= c.EndLine {
				return true
			}
		}
		return false
	}
	out, oerr := ops.Run("note.outline", text, nil, ops.Ctx{Kind: "markdown", Frontmatter: ops.FrontmatterInline, Today: opsToday()})
	if oerr != nil {
		return d
	}
	raw, _ := json.Marshal(out.Result)
	var view struct {
		Tasks []struct {
			Addr json.RawMessage `json:"addr"`
			Text string          `json:"text"`
			Line int             `json:"line"`
			Meta struct {
				Due string `json:"due"`
			} `json:"meta"`
		} `json:"tasks"`
	}
	_ = json.Unmarshal(raw, &view)
	lines := strings.Split(text, "\n")
	for _, t := range view.Tasks {
		if inComment(t.Line) || t.Line < 1 || t.Line > len(lines) {
			continue
		}
		tk := p2Task{line: t.Line, addr: t.Addr, text: t.Text, due: t.Meta.Due, late: late[t.Line]}
		if m := reTask.FindStringSubmatch(lines[t.Line-1]); m != nil {
			tk.sym, tk.mod = m[2], m[3]
		}
		if tk.due == "" {
			if m := reDueToken.FindStringSubmatch(t.Text); m != nil {
				tk.due = m[1]
			}
		}
		tk.cat = taskCat(tk.sym)
		if tk.cat == "none" {
			continue
		}
		d.tasks = append(d.tasks, tk)
	}
	return d
}

// taskCat is a status symbol's progress category (SPEC-QUADRO-VIVO §6.1).
func taskCat(sym string) string {
	switch statusSet.Of(sym).Type {
	case ops.StatusDone:
		return "done"
	case ops.StatusInProgress:
		return "doing"
	case ops.StatusCancelled:
		return "canceled"
	case ops.StatusNonTask:
		return "none"
	}
	return "todo"
}

// taskOf is the task on line (nil none).
func (d *p2Detail) taskOf(line int) *p2Task {
	if d == nil {
		return nil
	}
	for i := range d.tasks {
		if d.tasks[i].line == line {
			return &d.tasks[i]
		}
	}
	return nil
}

// --- text forms ----------------------------------------------------------------------------

// progressBar is the text bar `▰▰▱▱` (ASCII `[##--]`), n cells.
func taskBar(c ops.TaskCounts, n int) string {
	if c.Total == 0 {
		return ""
	}
	full := c.Done * n / c.Total
	if c.Done > 0 && full == 0 {
		full = 1
	}
	if asciiOnly() {
		return "[" + strings.Repeat("#", full) + strings.Repeat("-", n-full) + "]"
	}
	return strings.Repeat("▰", full) + strings.Repeat("▱", n-full)
}

// progressLabel is `2/4 · 1 fazendo` (the text always carries it, §6.2).
func progressLabel(c ops.TaskCounts) string {
	if c.Total == 0 {
		return ""
	}
	s := strconv.Itoa(c.Done) + "/" + strconv.Itoa(c.Total)
	if c.Doing > 0 {
		s += " · " + i18n.N(i18n.QvDoing, c.Doing, c.Doing)
	}
	return s
}

// lateGlyph is the overdue mark (§7: `!`, warning tone).
func lateGlyph() string { return "!" }

// returnGlyph is the return mark (`↺`; ASCII `<-`).
func returnGlyph() string {
	if asciiOnly() {
		return "<-"
	}
	return "↺"
}

// commentGlyph is the comments chip mark.
func commentGlyph() string {
	if asciiOnly() {
		return "c"
	}
	return "❝"
}

// cardChips are a card's chips, plain text (§3): overdue, returns,
// comments, then the progress bar and its text.
func (d *p2Detail) cardChips(withBar bool) []chip {
	if d == nil {
		return nil
	}
	var out []chip
	if d.prog.Late > 0 {
		out = append(out, chip{lateGlyph() + strconv.Itoa(d.prog.Late), "warning"})
	}
	if d.returns > 0 {
		out = append(out, chip{returnGlyph() + strconv.Itoa(d.returns), "warning"})
	}
	if len(d.threads) > 0 {
		tone := "accent"
		if d.open == 0 {
			tone = "muted"
		}
		out = append(out, chip{commentGlyph() + strconv.Itoa(len(d.comments)), tone})
	}
	if withBar && d.prog.Total > 0 {
		out = append(out, chip{taskBar(d.prog.TaskCounts, 4) + " " + progressLabel(d.prog.TaskCounts), "success"})
	}
	return out
}

// chip is a short coloured text.
type chip struct{ text, tone string }

func chipsText(cs []chip, styled bool) string {
	var parts []string
	for _, c := range cs {
		if styled {
			parts = append(parts, toned(c.tone, c.text))
		} else {
			parts = append(parts, c.text)
		}
	}
	return strings.Join(parts, " ")
}
