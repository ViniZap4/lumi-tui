package ui

// Hint mode in the pane views (docs/SPEC-KEYMAP.md §4.4, §4.5; the same
// grammar as Início's, start_extra.go): `f` labels every item of the
// calendar / agenda and every row or card of the project view, typing a
// label opens it here, `F` opens it beside (a vsplit); Backspace drops a
// typed letter, Esc (or any key that continues no label) cancels.

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/theme"
)

// paneHints is a pane view's hint-mode state.
type paneHints struct {
	on    bool
	split bool
	typed string
}

func (h *paneHints) start(split bool) { h.on, h.split, h.typed = true, split, "" }
func (h *paneHints) stop()            { h.on, h.split, h.typed = false, false, "" }

// feed handles one key for n targets: picked is the chosen target (-1
// none yet); done reports that hint mode ended (a pick or a cancel).
func (h *paneHints) feed(key string, n int) (picked int, done bool) {
	switch key {
	case "esc", "ctrl+c":
		h.stop()
		return -1, true
	case "backspace":
		if h.typed != "" {
			h.typed = h.typed[:len(h.typed)-1]
		}
		return -1, false
	}
	if len(key) != 1 || !strings.Contains(hintAlphabet, key) {
		return -1, false
	}
	typed := h.typed + key
	prefix := false
	for i, l := range hintLabels(n) {
		if l == typed {
			h.stop()
			return i, true
		}
		if strings.HasPrefix(l, typed) {
			prefix = true
		}
	}
	if prefix {
		h.typed = typed
	}
	return -1, false
}

// tag renders target i's label (with a trailing space) while hint mode is
// on: highlighted while it still matches what was typed, blank otherwise.
// "" when hint mode is off.
func (h *paneHints) tag(i, n int) string {
	if !h.on || i < 0 || i >= n {
		return ""
	}
	lab := hintLabels(n)[i]
	if !strings.HasPrefix(lab, h.typed) {
		return strings.Repeat(" ", len(lab)+1)
	}
	t := theme.Current
	return lipgloss.NewStyle().Foreground(t.On(t.Warning)).Background(t.Warning).Reverse(mono).Bold(true).Render(lab) + " "
}

// --- the calendar ------------------------------------------------------------------

// calHint is one labelled calendar item: day's item idx (dayItems), or
// agenda row idx when day is "".
type calHint struct {
	day string
	idx int
}

// hintTargets are the items the view shows, in screen order: the agenda
// rows; the cursor day's items (day view); every item of every day of the
// grid (month, week; the cursor day's list under the grid shares them).
func (cv *calView) hintTargets() []calHint {
	var out []calHint
	switch cv.mode {
	case calAgenda:
		for i := range cv.agendaRows() {
			out = append(out, calHint{idx: i})
		}
	case calDay:
		d := dayStr(cv.anchor)
		for i := range cv.dayItems(d) {
			out = append(out, calHint{day: d, idx: i})
		}
	default:
		for _, d := range cv.gridDays() {
			for i := range cv.dayItems(d) {
				out = append(out, calHint{day: d, idx: i})
			}
		}
	}
	return out
}

// gridDays are the days the month / week grid shows.
func (cv *calView) gridDays() []string {
	var out []string
	if cv.mode == calWeek {
		f := weekStart(cv.anchor)
		for i := 0; i < 7; i++ {
			out = append(out, dayStr(f.AddDate(0, 0, i)))
		}
		return out
	}
	a := cv.anchor
	start := weekStart(time.Date(a.Year(), a.Month(), 1, 0, 0, 0, 0, time.Local))
	weeks := 6
	if start.AddDate(0, 0, 35).Month() != a.Month() {
		weeks = 5
	}
	for i := 0; i < weeks*7; i++ {
		out = append(out, dayStr(start.AddDate(0, 0, i)))
	}
	return out
}

// hintTag is the label of day's item idx (agenda row idx when day is "").
func (cv *calView) hintTag(day string, idx int) string {
	if !cv.hints.on {
		return ""
	}
	ts := cv.hintTargets()
	for k, h := range ts {
		if h.day == day && h.idx == idx {
			return cv.hints.tag(k, len(ts))
		}
	}
	return ""
}

// calHintKey runs a key in hint mode: a full label opens the item (here,
// or beside after F).
func (m Model) calHintKey(cv *calView, key string) (Model, tea.Cmd) {
	split := cv.hints.split
	ts := cv.hintTargets()
	k, done := cv.hints.feed(key, len(ts))
	if !done || k < 0 {
		return m, nil
	}
	h := ts[k]
	if h.day == "" {
		cv.agCur = h.idx
	} else {
		if d, ok := parseDayLocal(h.day); ok {
			cv.anchor = d
		}
		cv.sel = h.idx
	}
	it, ok := cv.selItem()
	if !ok {
		return m, nil
	}
	return m.calOpenItem(cv, it, split)
}

// --- the project view ----------------------------------------------------------------

// projHint is one labelled project target: a row of a list tab (lane -1)
// or card idx of a board lane.
type projHint struct {
	lane, idx int
}

// hintTargets are the current tab's rows, or every lane's cards.
func (pv *projView) hintTargets() []projHint {
	var out []projHint
	switch {
	case pv.boardTab():
		for li, l := range pv.board {
			cards := l.cards
			if li == pv.col {
				cards = pv.laneCards()
			}
			for ci := range cards {
				out = append(out, projHint{lane: li, idx: ci})
			}
		}
	case pv.tab == tabReports:
	default:
		for i := range pv.rows() {
			out = append(out, projHint{lane: -1, idx: i})
		}
	}
	return out
}

// hintTag is the label of a row (lane -1) or of a lane's card.
func (pv *projView) hintTag(lane, idx int) string {
	if !pv.hints.on {
		return ""
	}
	ts := pv.hintTargets()
	for k, h := range ts {
		if h.lane == lane && h.idx == idx {
			return pv.hints.tag(k, len(ts))
		}
	}
	return ""
}

// projHintKey runs a key in hint mode: a full label moves the cursor to
// the row or card and opens its note (here, or beside after F).
func (m Model) projHintKey(pv *projView, key string) (Model, tea.Cmd) {
	split := pv.hints.split
	ts := pv.hintTargets()
	k, done := pv.hints.feed(key, len(ts))
	if !done || k < 0 {
		return m, nil
	}
	h := ts[k]
	if h.lane >= 0 && h.lane != pv.col {
		var key string
		if l := pv.board[h.lane]; h.idx < len(l.cards) {
			key = cardKey(l.title, l.cards[h.idx])
		}
		pv.col = h.lane
		pv.visual = false
		pv.cur[pv.tab] = 0
		for i, c := range pv.laneCards() {
			if cardKey(pv.board[h.lane].title, c) == key {
				pv.cur[pv.tab] = i
			}
		}
	} else {
		pv.cur[pv.tab] = h.idx
	}
	return m.projOpen(pv, split)
}
