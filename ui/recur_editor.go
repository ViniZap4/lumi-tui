package ui

// The recurrence rule editor (SPEC-QUADRO-VIVO §9.3): `Space t r` on a
// task (editor, reader, a Quadro card or panel task row, a note board
// card). The user never types the syntax: the box writes one canonical
// SPEC-DATES §4 rule through date.set {field: recurrence}. Presets: every
// day, weekdays, every week on… (weekday toggles), every N days/weeks/
// months/years, every month, every month on day N (writes `every month`
// and moves the due date to the next day N), every year, the "from
// completion" toggle (` when done`) and "don't repeat". A preview shows
// the next three occurrences with the shared Rule.Next. Keys: j/k
// presets, l/Enter open a preset's options, digits type N, Space toggles
// weekdays (and the from-completion row), Enter writes, h/Esc go back,
// Esc again cancels.

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/vim"
)

// recur editor rows
const (
	reDaily = iota
	reWeekdays
	reWeekOn
	reEveryN
	reMonthly
	reMonthDay
	reYearly
	reWhenDone
	reNone
	reRows
)

var recurUnits = []string{"day", "week", "month", "year"}

// recurApply writes the rule ("" clears it). due, when set, is written
// first (date.set due): the reference date a rule needs, or the day N.
type recurApply func(m Model, rule, due string) (tea.Model, tea.Cmd)

type recurEditor struct {
	row      int
	opts     bool // inside the row's options
	optRow   int  // weekday (Mon..Sun) or unit index
	n        string
	unit     int
	days     [7]bool // indexed by time.Weekday
	monthDay string
	whenDone bool
	fresh    bool   // the next digit replaces the number
	due      string // the task's due date ("" none)
	apply    recurApply
}

// openRecurEditor opens the box prefilled from the task's current rule.
func (m *Model) openRecurEditor(cur, due string, apply recurApply) {
	e := &recurEditor{due: due, apply: apply, n: "2", unit: 1}
	if r, ok := ops.ParseRecurrence(cur); ok {
		e.whenDone = r.WhenDone
		switch {
		case len(r.Weekdays) == 5 && r.Weekdays[0] == time.Monday && r.Weekdays[4] == time.Friday:
			e.row = reWeekdays
		case len(r.Weekdays) > 0:
			e.row = reWeekOn
			for _, w := range r.Weekdays {
				e.days[w] = true
			}
		case r.Every > 1:
			e.row, e.n = reEveryN, strconv.Itoa(r.Every)
			for i, u := range recurUnits {
				if u == r.Unit {
					e.unit = i
				}
			}
		case r.Unit == "day":
			e.row = reDaily
		case r.Unit == "week":
			e.row, e.days = reWeekOn, [7]bool{}
			if d, ok := recurDay(due); ok {
				e.days[d.Weekday()] = true
			}
		case r.Unit == "month":
			e.row = reMonthly
		case r.Unit == "year":
			e.row = reYearly
		}
	}
	if d, ok := recurDay(due); ok {
		e.monthDay = strconv.Itoa(d.Day())
	} else {
		e.monthDay = strconv.Itoa(todayTime().Day())
	}
	m.recur = e
}

func recurDay(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func todayTime() time.Time {
	t, _ := time.Parse("2006-01-02", opsToday())
	return t
}

// rule is the canonical rule of row (without the when-done suffix);
// ok=false when the row's options do not make a rule yet.
func (e *recurEditor) rule(row int) (string, bool) {
	switch row {
	case reDaily:
		return "every day", true
	case reWeekdays:
		return "every weekday", true
	case reWeekOn:
		var names []string
		for _, w := range weekOrder {
			if e.days[w] {
				names = append(names, strings.ToLower(w.String()))
			}
		}
		if len(names) == 0 {
			return "", false
		}
		return "every " + strings.Join(names, ", "), true
	case reEveryN:
		n, _ := strconv.Atoi(e.n)
		if n < 1 || n > 999 {
			return "", false
		}
		if n == 1 {
			return "every " + recurUnits[e.unit], true
		}
		return "every " + strconv.Itoa(n) + " " + recurUnits[e.unit] + "s", true
	case reMonthly, reMonthDay:
		if row == reMonthDay {
			if d, _ := strconv.Atoi(e.monthDay); d < 1 || d > 31 {
				return "", false
			}
		}
		return "every month", true
	case reYearly:
		return "every year", true
	}
	return "", false
}

var weekOrder = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}

// full is the rule with the when-done suffix.
func (e *recurEditor) full(row int) (string, bool) {
	r, ok := e.rule(row)
	if ok && e.whenDone {
		r += " when done"
	}
	return r, ok
}

// nextMonthDay is the next date (today included) on day n of a month,
// clamped to the month's end like Tasks.
func nextMonthDay(today time.Time, n int) time.Time {
	for i := 0; i < 2; i++ {
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, i, 0)
		last := first.AddDate(0, 1, -1).Day()
		d := time.Date(first.Year(), first.Month(), min(n, last), 0, 0, 0, 0, time.UTC)
		if !d.Before(today) {
			return d
		}
	}
	return today
}

// writeDue is the due date the write sets first: the next day N for
// "every month on day N", today for a task without a due (Tasks needs a
// reference date, SPEC-DATES §3.4), else none.
func (e *recurEditor) writeDue(row int) string {
	if row == reMonthDay {
		n, _ := strconv.Atoi(e.monthDay)
		return nextMonthDay(todayTime(), n).Format("2006-01-02")
	}
	if row != reNone && e.due == "" {
		return opsToday()
	}
	return ""
}

// preview is the next three occurrences of the row's rule.
func (e *recurEditor) preview(row int) []time.Time {
	s, ok := e.rule(row)
	if !ok {
		return nil
	}
	r, ok := ops.ParseRecurrence(s)
	if !ok {
		return nil
	}
	ref, ok := recurDay(e.due)
	if !ok {
		ref = todayTime()
	}
	var out []time.Time
	if row == reMonthDay {
		d := e.writeDue(row)
		ref, _ = recurDay(d)
		out = append(out, ref)
	}
	for len(out) < 3 {
		ref = r.Next(ref)
		out = append(out, ref)
	}
	return out
}

func (m Model) updateRecur(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e := m.recur
	key := msg.String()
	if e.opts {
		switch key {
		case "esc", "h", "left":
			e.opts = false
			return m, nil
		case "enter":
			return m.recurWrite(e.row)
		case "j", "down", "k", "up":
			d := 1
			if key == "k" || key == "up" {
				d = -1
			}
			e.optRow = (e.optRow + d + e.optCount()) % e.optCount()
			if e.row == reEveryN {
				e.unit = e.optRow
			}
			return m, nil
		case " ", "space":
			if e.row == reWeekOn {
				w := weekOrder[e.optRow]
				e.days[w] = !e.days[w]
			}
			return m, nil
		case "backspace":
			switch e.row {
			case reEveryN:
				e.n = dropLast(e.n)
			case reMonthDay:
				e.monthDay = dropLast(e.monthDay)
			}
			return m, nil
		}
		if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
			if e.fresh {
				e.fresh = false
				switch e.row {
				case reEveryN:
					e.n = ""
				case reMonthDay:
					e.monthDay = ""
				}
			}
			switch e.row {
			case reEveryN:
				if len(e.n) < 3 {
					e.n = strings.TrimLeft(e.n+key, "0")
				}
			case reMonthDay:
				if len(e.monthDay) < 2 {
					e.monthDay = strings.TrimLeft(e.monthDay+key, "0")
				}
			}
		}
		return m, nil
	}
	switch key {
	case "esc", "q", "ctrl+c":
		m.recur = nil
		return m, nil
	case "j", "down", "tab", "ctrl+n":
		e.row = (e.row + 1) % reRows
	case "k", "up", "shift+tab", "ctrl+p":
		e.row = (e.row - 1 + reRows) % reRows
	case "g":
		e.row = 0
	case "G":
		e.row = reRows - 1
	case " ", "space":
		if e.row == reWhenDone {
			e.whenDone = !e.whenDone
		} else if e.optCount() > 0 {
			e.openOpts()
		}
	case "l", "right":
		if e.optCount() > 0 {
			e.openOpts()
		} else if e.row == reWhenDone {
			e.whenDone = !e.whenDone
		}
	case "enter":
		switch {
		case e.row == reWhenDone:
			e.whenDone = !e.whenDone
		case e.row == reNone:
			return m.recurWrite(reNone)
		case e.optCount() > 0 && !e.ready():
			e.openOpts()
		default:
			return m.recurWrite(e.row)
		}
	}
	return m, nil
}

func dropLast(s string) string {
	if s == "" {
		return s
	}
	return s[:len(s)-1]
}

// optCount is how many option rows the current row has.
func (e *recurEditor) optCount() int {
	switch e.row {
	case reWeekOn:
		return 7
	case reEveryN:
		return len(recurUnits)
	case reMonthDay:
		return 1
	}
	return 0
}

func (e *recurEditor) openOpts() {
	e.opts, e.fresh = true, true
	e.optRow = 0
	if e.row == reEveryN {
		e.optRow = e.unit
	}
	if e.row == reWeekOn {
		for i, w := range weekOrder {
			if e.days[w] {
				e.optRow = i
				break
			}
		}
	}
}

func (e *recurEditor) ready() bool {
	_, ok := e.rule(e.row)
	return ok
}

// recurWrite closes the box and runs its apply.
func (m Model) recurWrite(row int) (tea.Model, tea.Cmd) {
	e := m.recur
	if row == reEveryN && e.opts {
		e.unit = e.optRow
	}
	if row == reNone {
		m.recur = nil
		return e.apply(m, "", "")
	}
	r, ok := e.full(row)
	if !ok {
		return m, nil
	}
	m.recur = nil
	return e.apply(m, r, e.writeDue(row))
}

// --- rendering ---------------------------------------------------------

func (e *recurEditor) label(row int) string {
	switch row {
	case reDaily:
		return i18n.T(i18n.QvRecurDaily)
	case reWeekdays:
		return i18n.T(i18n.QvRecurWeekdays)
	case reWeekOn:
		var names []string
		for _, w := range weekOrder {
			if e.days[w] {
				names = append(names, i18n.WeekdayShort(w))
			}
		}
		if len(names) == 0 {
			return i18n.T(i18n.QvRecurWeekOn, "…")
		}
		return i18n.T(i18n.QvRecurWeekOn, strings.Join(names, ", "))
	case reEveryN:
		n, _ := strconv.Atoi(e.n)
		return i18n.T(i18n.QvRecurEveryN, e.n, i18n.N(recurUnitKeys[e.unit], n))
	case reMonthly:
		return i18n.T(i18n.QvRecurMonthly)
	case reMonthDay:
		return i18n.T(i18n.QvRecurMonthDay, e.monthDay)
	case reYearly:
		return i18n.T(i18n.QvRecurYearly)
	case reWhenDone:
		box := "[ ]"
		if e.whenDone {
			box = "[x]"
		}
		return box + " " + i18n.T(i18n.QvRecurFromDone)
	case reNone:
		return i18n.T(i18n.QvRecurNone)
	}
	return ""
}

var recurUnitKeys = []i18n.Key{i18n.QvUnitDay, i18n.QvUnitWeek, i18n.QvUnitMonth, i18n.QvUnitYear}

func (m Model) renderRecur() string {
	e := m.recur
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	sel := selStyle().Bold(true)
	w := min(46, max(30, m.width-6))
	var rows []string
	rows = append(rows, lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(i18n.T(i18n.QvRecurTitle)))
	for i := 0; i < reRows; i++ {
		if i == reWhenDone || i == reNone {
			rows = append(rows, dim.Render(strings.Repeat("─", w)))
		}
		mark := "  "
		if e.optCountOf(i) > 0 {
			mark = " ›"
		}
		line := truncate(e.label(i), w-4) + dim.Render(mark)
		if i == e.row && !e.opts {
			line = sel.Render(padRight(stripAnsi(line), w))
		}
		rows = append(rows, line)
		if i == e.row && e.opts {
			rows = append(rows, e.renderOpts(w, sel, dim)...)
		}
	}
	rows = append(rows, dim.Render(strings.Repeat("─", w)))
	if pv := e.preview(e.row); len(pv) > 0 {
		var ds []string
		for _, d := range pv {
			ds = append(ds, i18n.WeekdayShort(d.Weekday())+" "+i18n.NumericDayMonth(d))
		}
		rows = append(rows, dim.Render(truncate(i18n.T(i18n.QvRecurNext, strings.Join(ds, " · ")), w)))
	} else if e.row != reWhenDone && e.row != reNone {
		rows = append(rows, dim.Render(truncate(i18n.T(i18n.QvRecurIncomplete), w)))
	}
	if e.row == reMonthDay {
		rows = append(rows, dim.Render(truncate(i18n.T(i18n.QvRecurOnDue), w)))
	}
	if r, ok := e.full(e.row); ok && e.row != reWhenDone && e.row != reNone {
		rows = append(rows, toned("info", truncate("🔁 "+r, w)))
	}
	foot := i18n.T(i18n.QvRecurFoot)
	if e.opts {
		foot = i18n.T(i18n.QvRecurOptsFoot)
	}
	rows = append(rows, dim.Render(truncate(foot, w)))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accentColor).Padding(0, 1).
		Render(strings.Join(rows, "\n"))
}

func (e *recurEditor) optCountOf(row int) int {
	r := e.row
	e.row = row
	n := e.optCount()
	e.row = r
	return n
}

func (e *recurEditor) renderOpts(w int, sel, dim lipgloss.Style) []string {
	var out []string
	add := func(i int, s string) {
		s = "    " + s
		if i == e.optRow {
			s = sel.Render(padRight(stripAnsi(s), w))
		}
		out = append(out, s)
	}
	switch e.row {
	case reWeekOn:
		for i, wd := range weekOrder {
			box := "[ ]"
			if e.days[wd] {
				box = "[x]"
			}
			add(i, box+" "+i18n.WeekdayLong(wd))
		}
	case reEveryN:
		n, _ := strconv.Atoi(e.n)
		for i, k := range recurUnitKeys {
			mark := "( )"
			if i == e.unit {
				mark = "(•)"
			}
			add(i, mark+" "+e.n+" "+i18n.N(k, n))
		}
	case reMonthDay:
		add(0, i18n.T(i18n.QvRecurDayN, e.monthDay+"_"))
	}
	return out
}

// --- markdown and board writers ----------------------------------------

// planDateSets runs date.set on body for each field/value (in order,
// re-addressing through addrOf after each edit since the line changed).
func planDateSets(body, kind string, meta map[string]any, addrKey string, addrOf func(string) (json.RawMessage, bool), sets [][2]any) (string, bool) {
	ctx := ops.Ctx{Kind: kind, Frontmatter: ops.FrontmatterExternal, Meta: meta, Today: opsToday()}
	for _, fv := range sets {
		addr, ok := addrOf(body)
		if !ok {
			return "", false
		}
		args, _ := json.Marshal(map[string]any{addrKey: addr, "field": fv[0], "value": fv[1]})
		res, oerr := ops.Run("date.set", body, args, ctx)
		if oerr != nil {
			return "", false
		}
		next, err := ops.ApplyWire(body, res.Edits)
		if err != nil {
			return "", false
		}
		body = next
	}
	return body, true
}

// recurSets are the date.set calls of one write (due first).
func recurSets(rule, due string) [][2]any {
	var sets [][2]any
	if due != "" {
		sets = append(sets, [2]any{"due", due})
	}
	var v any = rule
	if rule == "" {
		v = nil
	}
	return append(sets, [2]any{"recurrence", v})
}

// editorRecurrence is `Space t r` in the editor and the reader: the box
// for the task on the line, written into the buffer like Space t c.
func (m Model) editorRecurrence() (Model, tea.Cmd) {
	p, ok := m.focusMarkdown()
	if !ok {
		m.statusMsg = i18n.T(i18n.QvRecurNoTask)
		return m, nil
	}
	l, ok := m.focusTaskLine(p)
	buf := p.buf
	was := buf.eng.Text()
	lines := strings.Split(was, "\n")
	if !ok || l >= len(lines) || reTask.FindStringSubmatch(lines[l]) == nil {
		m.statusMsg = i18n.T(i18n.QvRecurNoTask)
		return m, nil
	}
	if _, ok := taskAddrAt(buf.eng.Text(), l, buf.meta); !ok {
		m.statusMsg = i18n.T(i18n.QvRecurNoTask)
		return m, nil
	}
	d := ops.DatesOf(lines[l])
	m.openRecurEditor(d.Recurrence, d.Due, func(m Model, rule, due string) (tea.Model, tea.Cmd) {
		l := vim.Follow(was, buf.eng.Text())(vim.Pos{Line: l}).Line // a save may have merged meanwhile
		addrOf := func(body string) (json.RawMessage, bool) { return taskAddrAt(body, l, buf.meta) }
		next, ok := planDateSets(buf.eng.Text(), "markdown", buf.meta, "target", addrOf, recurSets(rule, due))
		if !ok {
			m.statusMsg = i18n.T(i18n.QvRecurNoTask)
			return m, nil
		}
		at := buf.eng.Cursor()
		buf.eng.SetText(next)
		buf.eng.SetCursor(at)
		m.statusMsg = i18n.T(i18n.QvRecurSet)
		return m, m.saveBuffer(buf)
	})
	return m, nil
}
