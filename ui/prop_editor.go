package ui

// The property editor (docs/SPEC-PROPRIEDADES.md §8, §9): one keyboard
// popover over the panel, in four kinds.
//
//   - peDate: a box read by ops.ParseDateInput (hoje, amanhã, sex, +3,
//     2s, 24/12, ISO; a trailing 14:30 for a datetime) with a live preview
//     of the date it reads; Enter writes it, an empty box clears, an
//     unreadable one is refused inline (nothing written).
//   - pePick: a filter box over suggestions (at most 50, the shared fuzzy
//     matcher). Multi values keep chips: Tab adds the highlighted
//     suggestion (or the typed value) and stays open, Enter adds and
//     writes, Backspace on an empty box removes the last chip. A single
//     value: Tab / Enter pick and write.
//   - peText: inline text (a number box refuses what is not a number).
//   - peKey: the `a` key box, then the key's own editor.
//
// ↓ / ↑ and ⌃n / ⌃p move in the suggestions; Esc cancels, nothing is
// written.

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

const (
	peText = iota
	peDate
	pePick
	peKey
)

// propSuggMax is how many suggestions show (SPEC-PROPRIEDADES §3).
const propSuggMax = 50

// propSugg is one suggestion: the value written, its label and tone.
type propSugg struct{ value, label, tone string }

type propEditor struct {
	title    string
	kind     int
	box      string
	chips    []string
	multi    bool
	strict   bool // only the suggestions (select / multiselect with schema options)
	withTime bool // a datetime box
	number   bool // a number box
	items    []propSugg
	cur      int
	err      string
	// commit writes the value: a string (text, date, single pick, key),
	// []string (a multi pick), a float64 (number) or nil (clear).
	commit func(m Model, val any) (tea.Model, tea.Cmd)
}

// filtered are the suggestions for the box (chips left out), best first;
// a free value typed that no suggestion equals comes first when nothing
// starts with it, else last.
func (e *propEditor) filtered() []propSugg {
	q := strings.TrimSpace(e.box)
	type scored struct {
		s propSugg
		n int
	}
	var list []scored
	prefix, exact := false, false
	for _, it := range e.items {
		if hasStr(e.chips, it.value) {
			continue
		}
		n := 0
		if q != "" {
			n = fuzzyScore(q, it.label)
			if d := fuzzyScore(q, it.value); d > n {
				n = d
			}
			if n < 0 {
				continue
			}
			if strings.EqualFold(it.value, q) {
				exact = true
			}
			if strings.HasPrefix(strings.ToLower(it.label), strings.ToLower(q)) || strings.HasPrefix(strings.ToLower(it.value), strings.ToLower(q)) {
				prefix = true
			}
		}
		list = append(list, scored{it, n})
	}
	if q != "" {
		sort.SliceStable(list, func(i, j int) bool { return list[i].n > list[j].n })
	}
	out := make([]propSugg, 0, len(list)+1)
	for _, s := range list {
		out = append(out, s.s)
	}
	if q != "" && !e.strict && !exact && !hasStr(e.chips, q) && (e.kind == pePick || e.kind == peKey) {
		free := propSugg{value: q, label: i18n.T(i18n.PropCreate, q)}
		if prefix {
			out = append(out, free)
		} else {
			out = append([]propSugg{free}, out...)
		}
	}
	if len(out) > propSuggMax {
		out = out[:propSuggMax]
	}
	return out
}

// pick is the highlighted suggestion (ok false: none).
func (e *propEditor) pick() (propSugg, bool) {
	l := e.filtered()
	if len(l) == 0 {
		return propSugg{}, false
	}
	return l[clamp(e.cur, 0, len(l)-1)], true
}

// addChip adds the highlighted suggestion as a chip.
func (e *propEditor) addChip() {
	if it, ok := e.pick(); ok && !hasStr(e.chips, it.value) {
		e.chips = append(e.chips, it.value)
	}
	e.box, e.cur = "", 0
}

func (m Model) updatePropEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e := m.propEd
	key := msg.String()
	switch key {
	case "esc", "ctrl+c":
		m.propEd = nil
		return m, nil
	case "down", "ctrl+n":
		e.cur = min(e.cur+1, max(0, len(e.filtered())-1))
		return m, nil
	case "up", "ctrl+p":
		e.cur = max(0, e.cur-1)
		return m, nil
	case "tab":
		switch e.kind {
		case pePick:
			if e.multi {
				if strings.TrimSpace(e.box) != "" || len(e.filtered()) > 0 {
					e.addChip()
				}
				return m, nil
			}
			return m.propAccept()
		case peKey:
			return m.propAccept()
		}
		return m, nil
	case "enter":
		return m.propAccept()
	case "backspace":
		if e.box == "" && e.multi && len(e.chips) > 0 {
			e.chips = e.chips[:len(e.chips)-1]
			return m, nil
		}
	}
	if v, ok := editLine(e.box, msg); ok {
		e.box, e.cur, e.err = v, 0, ""
	}
	return m, nil
}

// propAccept commits the editor (or refuses inline).
func (m Model) propAccept() (tea.Model, tea.Cmd) {
	e := m.propEd
	box := strings.TrimSpace(e.box)
	var val any
	switch e.kind {
	case peDate:
		if box != "" {
			got, ok := parseDateBox(box, e.withTime)
			if !ok {
				e.err = i18n.T(i18n.PropBadDate, box)
				return m, nil
			}
			val = got
		}
	case peText:
		if box != "" {
			val = box
			if e.number {
				n, ok := propNumber(box)
				if !ok {
					e.err = i18n.T(i18n.PropBadNumber, box)
					return m, nil
				}
				val = n
			}
		}
	case peKey:
		if it, ok := e.pick(); ok {
			val = it.value
		} else if box != "" {
			val = box
		} else {
			return m, nil
		}
	case pePick:
		if e.multi {
			if box != "" {
				if _, ok := e.pick(); !ok {
					e.err = i18n.T(i18n.PropOnlyOptions, e.title)
					return m, nil
				}
				e.addChip()
			}
			val = append([]string(nil), e.chips...)
		} else {
			it, ok := e.pick()
			if !ok {
				if box == "" {
					return m, nil
				}
				e.err = i18n.T(i18n.PropOnlyOptions, e.title)
				return m, nil
			}
			val = it.value
		}
	}
	m.propEd = nil
	return e.commit(m, val)
}

// parseDateBox is ops.ParseDateInput against today.
func parseDateBox(box string, withTime bool) (string, bool) {
	return parseDateInput(box, opsToday(), withTime)
}

func (m Model) renderPropEditor() string {
	e := m.propEd
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	w := clamp(m.width-6, 28, 56)
	var rows []string
	rows = append(rows, lipgloss.NewStyle().Foreground(t.Primary).Bold(true).Render(truncate(e.title, w)))
	var chips []string
	for _, c := range e.chips {
		label := c
		for _, it := range e.items {
			if it.value == c {
				label = it.label
			}
		}
		chips = append(chips, toned("accent", "["+label+"]"))
	}
	line := "› " + strings.Join(append(chips, lipgloss.NewStyle().Foreground(t.Text).Render(e.box)), " ") +
		lipgloss.NewStyle().Foreground(t.Accent).Render("▏")
	rows = append(rows, truncateToVisualWidth(line, w))
	hint := ""
	switch e.kind {
	case peDate:
		pv, ok := propDatePreview(e.box, e.withTime)
		if ok {
			rows = append(rows, toned("info", truncate(pv, w)))
		} else {
			rows = append(rows, toned("warning", truncate(pv, w)))
		}
		hint = i18n.T(i18n.PropDateHint)
		if e.withTime {
			hint = i18n.T(i18n.PropDateTimeHnt)
		}
	case peText:
		hint = i18n.T(i18n.PropTextHint)
	case peKey:
		hint = i18n.T(i18n.PropAddHint)
	case pePick:
		hint = i18n.T(i18n.PropPickOne)
		if e.multi {
			hint = i18n.T(i18n.PropPickHint)
		}
	}
	if e.kind == pePick || e.kind == peKey {
		l := e.filtered()
		if len(l) == 0 {
			rows = append(rows, dim.Render(i18n.T(i18n.PropNoMatch)))
		}
		cur := clamp(e.cur, 0, max(0, len(l)-1))
		top := clamp(cur-3, 0, max(0, len(l)-8))
		for i := top; i < len(l) && i < top+8; i++ {
			s := truncateToVisualWidth(toned(l[i].tone, l[i].label), w-2)
			if i == cur {
				s = lipgloss.NewStyle().Background(t.SelectedBg).Reverse(mono).Foreground(t.Text).Bold(true).
					Render(padRight(stripAnsi(s), w-2))
			}
			rows = append(rows, "  "+s)
		}
	}
	if e.err != "" {
		rows = append(rows, toned("warning", truncate(e.err, w)))
	}
	for _, l := range wrapText(hint, w) {
		rows = append(rows, dim.Render(l))
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.Border).
		Padding(0, 1).Width(w + 2).Render(strings.Join(rows, "\n"))
}
