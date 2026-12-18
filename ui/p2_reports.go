package ui

// Relatórios (docs/SPEC-NAVEGACAO-PROJETOS.md §2, §6.1.1 "Relatórios over
// v2 data", wave N3): four charts over the v2 reads, each with its table
// (`t`), `h` / `l` between them. Velocity is cycle.summary (closed
// cycles' delivered points, the plan as a ghost bar, the mean of the last
// three); Burndown is cycle.report of the viewed cycle; Fluxo counts the
// issues closed per week from every issue's `closed_at`; Contagens is
// project.status. The filter does not apply here (the filter line says
// so) and there is no issue cursor (`Tab` refuses).

import (
	"fmt"
	"math"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// The charts, in `h` / `l` order.
const (
	repBurndown = iota
	repVelocity
	repFlow
	repCounts
	repCharts
)

var repChartNames = []i18n.Key{i18n.PnavRepBurndown, i18n.PnavRepVelocity, i18n.PnavRepFlow, i18n.PnavRepCounts}

// repVelocityN is how many closed cycles the velocity mean takes.
const repVelocityN = 3

// repFlowWeeks is how many weeks the flow chart shows.
const repFlowWeeks = 12

// p2ReportsKey is a key of the Relatórios body: `h` / `l` the chart
// (wrapping), `t` its table; Tab has no issue to open; `/` opens the
// filter with the notice that it does not apply here.
func (m Model) p2ReportsKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	switch key {
	case "h", "left", "l", "right":
		d := 1
		if key == "h" || key == "left" {
			d = -1
		}
		v.chart = (v.chart + d + repCharts) % repCharts
	case "t":
		v.table = !v.table
	case "tab", "shift+tab":
		m.p2Refuse(v, i18n.T(i18n.PnavNoIssueHere))
	case "/":
		m.showInput, m.inputMode, m.inputValue = true, "p2filter", v.query
		m.statusMsg = i18n.T(i18n.PnavFilterNoRep)
	case "u":
		mm, cmd := m.p2Undo(v, false)
		return mm, cmd, true
	case "ctrl+r":
		mm, cmd := m.p2Undo(v, true)
		return mm, cmd, true
	case " ", "?", ",", "-", "f", "F", "ctrl+w", "ctrl+h", "ctrl+j", "ctrl+k", "ctrl+l", "ctrl+c", "ctrl+o":
		return m, nil, false // the shell's
	}
	return m, nil, true // nothing else acts here: consumed quietly
}

// repBar is one chart row: a label, a value, an optional ghost (the plan
// behind a delivered bar) and its tone.
type repBar struct {
	label string
	value float64
	ghost float64
	tone  string
	note  string // the table's extra column
}

// renderP2Reports paints the chart strip and the current chart (or its
// table).
func (m Model) renderP2Reports(v *p2View, w, h int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	acc := lipgloss.NewStyle().Foreground(accentColor).Bold(true)
	var tabs []string
	for i, k := range repChartNames {
		if i == v.chart {
			tabs = append(tabs, acc.Render(i18n.T(k)))
		} else {
			tabs = append(tabs, dim.Render(i18n.T(k)))
		}
	}
	out := []string{" " + strings.Join(tabs, dim.Render(" · ")), ""}
	var bars []repBar
	var note string
	switch v.chart {
	case repBurndown:
		bars, note = v.repBurndown()
	case repVelocity:
		bars, note = v.repVelocity()
	case repFlow:
		bars, note = v.repFlow()
	case repCounts:
		bars = v.repCounts()
	}
	if note != "" {
		out = append(out, dim.Render(" "+truncate(note, w-2)))
	}
	if len(bars) == 0 {
		return append(out, dim.Render(" "+i18n.T(i18n.PnavRepNoData)))
	}
	labelW := 16
	for _, b := range bars {
		labelW = max(labelW, min(24, lipgloss.Width(b.label)))
	}
	if v.table {
		return append(out, repTable(v.chart, bars, labelW, w)...)
	}
	top := 0.0
	for _, b := range bars {
		top = math.Max(top, math.Max(b.value, b.ghost))
	}
	// the value column is as wide as its widest value, so a value and
	// its note never pass the pane's edge
	vals := make([]string, len(bars))
	valW := 0
	for i, b := range bars {
		val := numStr(b.value)
		switch {
		case v.chart == repBurndown:
			val += " · " + i18n.T(i18n.PnavRepIdeal) + " " + numStr(b.ghost)
		case b.ghost > 0:
			val += "/" + numStr(b.ghost)
		}
		vals[i], valW = val, max(valW, lipgloss.Width(val))
	}
	bw := max(4, w-labelW-valW-4)
	block, shade := "█", "░"
	if asciiOnly() {
		block, shade = "#", "."
	}
	for i, b := range bars {
		n, g := 0, 0
		if top > 0 {
			n = int(math.Round(b.value / top * float64(bw)))
			g = int(math.Round(b.ghost / top * float64(bw)))
		}
		bar := toned(firstNonEmptyStr(b.tone, "info"), strings.Repeat(block, n))
		if g > n {
			bar += dim.Render(strings.Repeat(shade, g-n))
		}
		out = append(out, " "+padRight(truncate(b.label, labelW), labelW)+" "+bar+" "+dim.Render(vals[i]))
	}
	return scrollTo(out, 0, h)
}

// repTable is a chart as a table: the label and its numbers.
func repTable(chart int, bars []repBar, labelW, w int) []string {
	dim := lipgloss.NewStyle().Foreground(theme.Current.TextDim)
	head := map[int][]i18n.Key{
		repBurndown: {i18n.PnavRepDate, i18n.PnavRepRemaining, i18n.PnavRepIdeal},
		repVelocity: {i18n.PnavViewCycle, i18n.PnavRepDone, i18n.PnavRepPlanned},
		repFlow:     {i18n.PnavRepDate, i18n.PnavRepClosedWeek},
		repCounts:   {i18n.PnavRepTotal},
	}[chart]
	cells := func(a, b, c string) string {
		s := " " + padRight(truncate(a, labelW), labelW) + " " + padRight(b, 10)
		if c != "" {
			s += " " + c
		}
		return truncate(s, w)
	}
	var out []string
	if len(head) >= 2 {
		c := ""
		if len(head) > 2 {
			c = i18n.T(head[2])
		}
		out = append(out, dim.Render(cells(i18n.T(head[0]), i18n.T(head[1]), c)))
	}
	for _, b := range bars {
		c := b.note
		if c == "" && b.ghost > 0 {
			c = numStr(b.ghost)
		}
		out = append(out, cells(b.label, numStr(b.value), c))
	}
	return out
}

// repBurndown is the viewed cycle's burndown: one row per point
// (remaining, the ideal as the ghost); the days after today are left out.
func (v *p2View) repBurndown() ([]repBar, string) {
	c, ok := v.viewedCycle()
	if !ok {
		return nil, ""
	}
	r := v.report
	if r == nil || r.Cycle.Path != c.Path {
		return nil, c.Name()
	}
	if len(r.Burndown) == 0 {
		return nil, i18n.T(i18n.PnavRepNoDates, c.Name())
	}
	var bars []repBar
	for _, p := range r.Burndown {
		if p.Remaining == nil {
			continue
		}
		tone := "primary"
		if *p.Remaining > p.Ideal {
			tone = "warning"
		}
		bars = append(bars, repBar{label: dayMonth(p.Date), value: *p.Remaining, ghost: p.Ideal, tone: tone, note: numStr(p.Ideal)})
	}
	note := c.Name() + " · " + stateWord(c.State())
	if c.Planned > 0 {
		note += " · " + i18n.T(i18n.PnavCycDelivered, numStr(c.Done), numStr(c.Planned))
	}
	if who := repPeople(r); who != "" {
		note += " · " + who
	}
	return bars, note
}

// repPeople is the report's by-assignee line ("" when nobody is assigned).
func repPeople(r *p2Report) string {
	var parts []string
	named := false
	for _, a := range r.ByAssignee {
		who := i18n.T(i18n.PnavRepNobody)
		if a.Assignee != nil && *a.Assignee != "" {
			who, named = "@"+*a.Assignee, true
		}
		parts = append(parts, fmt.Sprintf("%s %s/%s", who, numStr(a.Done), numStr(a.Planned)))
	}
	if !named {
		return ""
	}
	return i18n.T(i18n.PnavRepByPerson) + ": " + strings.Join(parts, ", ")
}

// repVelocity is one bar per closed cycle (delivered, the plan as the
// ghost; warning under 80 % of plan) and the mean of the last three.
func (v *p2View) repVelocity() ([]repBar, string) {
	var bars []repBar
	for _, c := range v.cycles {
		if c.State() != "closed" {
			continue
		}
		tone := "info"
		if c.Under() {
			tone = "warning"
		}
		bars = append(bars, repBar{label: c.Name(), value: c.Done, ghost: c.Planned, tone: tone})
	}
	if len(bars) == 0 {
		return nil, ""
	}
	last := bars[max(0, len(bars)-repVelocityN):]
	sum := 0.0
	for _, b := range last {
		sum += b.value
	}
	return bars, i18n.T(i18n.PnavRepAverage, len(last), numStr(math.Round(sum/float64(len(last))*10)/10))
}

// repFlow counts the issues closed per week over the last twelve weeks
// (from each row's closed_at), against every issue of the project.
func (v *p2View) repFlow() ([]repBar, string) {
	today := parseDay(opsToday())
	if today.IsZero() || len(v.repRows) == 0 {
		return nil, ""
	}
	// weeks start on Monday
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	first := monday.AddDate(0, 0, -7*(repFlowWeeks-1))
	counts := make([]int, repFlowWeeks)
	done := 0
	for _, r := range v.repRows {
		if r.Ghost || (r.Category != "done" && r.Category != "canceled") {
			continue
		}
		done++
		d := parseDay(r.ClosedAt)
		if d.IsZero() || d.Before(first) || d.After(today) {
			continue
		}
		counts[int(d.Sub(first).Hours()/24)/7]++
	}
	var bars []repBar
	any := false
	for i, n := range counts {
		any = any || n > 0
		bars = append(bars, repBar{label: i18n.T(i18n.PnavRepWeek, dayMonth(first.AddDate(0, 0, 7*i).Format("2006-01-02"))), value: float64(n)})
	}
	if !any {
		return nil, ""
	}
	return bars, i18n.T(i18n.PnavRepFlowNote, done, len(v.repRows))
}

// repCounts is project.status: the issues by category, then by type.
func (v *p2View) repCounts() []repBar {
	st := v.pstatus
	if st == nil {
		return nil
	}
	var bars []repBar
	if is, ok := st["issues"].(map[string]any); ok {
		for _, x := range []struct {
			k   string
			key i18n.Key
		}{{"total", i18n.PnavRepTotal}, {"open", i18n.PnavRepOpen}, {"backlog", i18n.PnavRepBacklog}, {"active", i18n.PnavRepActive}, {"done", i18n.PnavRepDone}} {
			if n := numOf(is[x.k]); n > 0 {
				bars = append(bars, repBar{label: i18n.T(x.key), value: n})
			}
		}
	}
	if bt, ok := st["by_type"].(map[string]any); ok {
		var types []string
		for k := range bt {
			types = append(types, k)
		}
		sort.Strings(types)
		for _, k := range types {
			if n := numOf(bt[k]); n > 0 && k != "" {
				bars = append(bars, repBar{label: k, value: n, tone: v.typeStyle(k).Tone})
			}
		}
	}
	return bars
}

// dayMonth is "07 dez" for a YYYY-MM-DD date.
func dayMonth(s string) string {
	t := parseDay(s)
	if t.IsZero() {
		return s
	}
	return fmt.Sprintf("%02d %s", t.Day(), i18n.MonthShort(t.Month()))
}
