package ui

// Pane-local back/forward history (docs/SPEC-NAVEGACAO.md §1): a list of
// entries and a cursor, like a browser tab. A navigation that replaces
// what the pane shows pushes one entry; going back or forward re-shows
// that pane only. Entries are addresses (never content) and live in
// memory only: no disk, no sync (LGPD: a history is a reading log).
// Vectors: spec/vectors/nav/history.cases.json.

// navLimit bounds one pane's history (the oldest entry is dropped).
const navLimit = 100

// histEntry is one remembered place of a pane.
type histEntry struct {
	id     string  // identity: book + target (the dedupe key)
	title  string  // shown in the entry list and the notices
	kind   string  // note | project | calendar | home | settings
	path   string  // the note's absolute path (note, project)
	mode   string  // the pane's view mode (updated, never pushed, on a switch)
	scroll float64 // 0..1
	cursor int     // line (text modes), card, row
	extra  string  // the project's tab/display/filter, the calendar mode
	stale  bool    // marked by the caller when its target is gone
}

// paneHist is one pane's history.
type paneHist struct {
	entries []histEntry
	cur     int
	// notice / edge describe the last move: "stale" (entries were skipped),
	// "start" / "end" (nothing older / newer).
	notice, edge string
}

func (h *paneHist) current() (histEntry, bool) {
	if h == nil || h.cur < 0 || h.cur >= len(h.entries) {
		return histEntry{}, false
	}
	return h.entries[h.cur], true
}

func (h *paneHist) canBack() bool    { return h != nil && h.cur > 0 }
func (h *paneHist) canForward() bool { return h != nil && h.cur+1 < len(h.entries) }

// push records e as the pane's new place. An entry equal to the current one
// replaces it (updating scroll and cursor); a push from the middle drops
// the entries ahead; the oldest entry goes past navLimit.
func (h *paneHist) push(e histEntry) {
	h.notice, h.edge = "", ""
	if c, ok := h.current(); ok && c.id == e.id {
		h.entries[h.cur] = e
		return
	}
	if len(h.entries) > 0 {
		h.entries = h.entries[:h.cur+1]
	}
	h.entries = append(h.entries, e)
	if len(h.entries) > navLimit {
		h.entries = h.entries[len(h.entries)-navLimit:]
	}
	h.cur = len(h.entries) - 1
}

// update refreshes the current entry (scroll, cursor, mode) in place.
func (h *paneHist) update(e histEntry) {
	if c, ok := h.current(); ok && c.id == e.id {
		e.stale = false
		h.entries[h.cur] = e
	}
}

// move steps one place back (dir -1) or forward (+1), skipping stale
// entries (those marked, or for which gone reports true). It returns the
// entry moved to; at an end, or with only stale entries that way, it stays
// (notice "stale" or edge "start"/"end").
func (h *paneHist) move(dir int, gone func(histEntry) bool) (histEntry, bool) {
	h.notice, h.edge = "", ""
	skipped := false
	for i := h.cur + dir; i >= 0 && i < len(h.entries); i += dir {
		e := h.entries[i]
		if e.stale || (gone != nil && gone(e)) {
			h.entries[i].stale = true
			skipped = true
			continue
		}
		h.cur = i
		if skipped {
			h.notice = "stale"
		}
		return e, true
	}
	switch {
	case skipped:
		h.notice = "stale"
	case dir < 0:
		h.edge = "start"
	default:
		h.edge = "end"
	}
	return histEntry{}, false
}

// split is a new pane's history: a copy of h truncated to its current
// entry (SPEC-NAVEGACAO §1.5), so back in the new pane returns to the note
// it was split from.
func (h *paneHist) split() *paneHist {
	n := &paneHist{}
	if h != nil && h.cur >= 0 && h.cur < len(h.entries) {
		n.entries = append(n.entries, h.entries[:h.cur+1]...)
		n.cur = h.cur
	}
	return n
}
