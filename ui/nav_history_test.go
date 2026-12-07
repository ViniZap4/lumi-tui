package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/filesystem"
)

// spec/vectors/nav/history.cases.json (SPEC-NAVEGACAO §1): sequences of
// push / back / forward / set_mode / mark_stale / split / restore_layout
// over pane histories.
func TestNavHistoryVectors(t *testing.T) {
	var file struct {
		Limit int `json:"limit"`
		Cases []struct {
			ID  string `json:"id"`
			Ops []struct {
				Op     string            `json:"op"`
				Title  string            `json:"title"`
				Mode   string            `json:"mode"`
				Scroll float64           `json:"scroll"`
				Into   string            `json:"into"`
				Pane   string            `json:"pane"`
				Panes  map[string]string `json:"panes"`
			} `json:"ops"`
			Expect struct {
				Titles      []string `json:"titles"`
				Current     string   `json:"current"`
				Back        *int     `json:"back"`
				Forward     *int     `json:"forward"`
				Length      int      `json:"length"`
				First       string   `json:"first"`
				Mode        string   `json:"mode"`
				Scroll      *float64 `json:"scroll"`
				Edge        string   `json:"edge"`
				Notice      string   `json:"notice"`
				Pane        string   `json:"pane"`
				OtherPaneAt string   `json:"other_pane_current"`
			} `json:"expect"`
		} `json:"cases"`
	}
	specVectorJSON(t, "nav/history.cases.json", &file)
	if file.Limit != navLimit {
		t.Fatalf("limit %d, vectors %d", navLimit, file.Limit)
	}
	for _, c := range file.Cases {
		panes := map[string]*paneHist{"main": {}}
		in := "main"
		for _, o := range c.Ops {
			h := panes[in]
			switch o.Op {
			case "push":
				h.push(histEntry{id: o.Title, title: o.Title, mode: o.Mode, scroll: o.Scroll})
			case "back":
				h.move(-1, nil)
			case "forward":
				h.move(1, nil)
			case "set_mode":
				e, _ := h.current()
				e.mode = o.Mode
				h.update(e)
			case "mark_stale":
				for i := range h.entries {
					if h.entries[i].title == o.Title {
						h.entries[i].stale = true
					}
				}
			case "split":
				panes[o.Into] = h.split()
			case "in":
				in = o.Pane
			case "restore_layout":
				for name, title := range o.Panes {
					panes[name] = &paneHist{}
					panes[name].push(histEntry{id: title, title: title})
				}
			default:
				t.Fatalf("%s: op %q", c.ID, o.Op)
			}
		}
		h := panes[in]
		e := c.Expect
		if e.Pane != "" {
			h = panes[e.Pane]
		}
		cur, _ := h.current()
		if e.Current != "" && cur.title != e.Current {
			t.Errorf("%s: current %q, want %q", c.ID, cur.title, e.Current)
		}
		if e.Titles != nil {
			var got []string
			for _, x := range h.entries {
				got = append(got, x.title)
			}
			if len(got) != len(e.Titles) {
				t.Errorf("%s: titles %v, want %v", c.ID, got, e.Titles)
			} else {
				for i := range got {
					if got[i] != e.Titles[i] {
						t.Errorf("%s: titles %v, want %v", c.ID, got, e.Titles)
						break
					}
				}
			}
		}
		if e.Back != nil && h.cur != *e.Back {
			t.Errorf("%s: %d behind, want %d", c.ID, h.cur, *e.Back)
		}
		if e.Forward != nil && len(h.entries)-1-h.cur != *e.Forward {
			t.Errorf("%s: %d ahead, want %d", c.ID, len(h.entries)-1-h.cur, *e.Forward)
		}
		if e.Length != 0 && len(h.entries) != e.Length {
			t.Errorf("%s: length %d, want %d", c.ID, len(h.entries), e.Length)
		}
		if e.First != "" && h.entries[0].title != e.First {
			t.Errorf("%s: first %q, want %q", c.ID, h.entries[0].title, e.First)
		}
		if e.Mode != "" && cur.mode != e.Mode {
			t.Errorf("%s: mode %q, want %q", c.ID, cur.mode, e.Mode)
		}
		if e.Scroll != nil && cur.scroll != *e.Scroll {
			t.Errorf("%s: scroll %v, want %v", c.ID, cur.scroll, *e.Scroll)
		}
		if e.Edge != "" && h.edge != e.Edge {
			t.Errorf("%s: edge %q, want %q", c.ID, h.edge, e.Edge)
		}
		if e.Notice != "" && h.notice != e.Notice {
			t.Errorf("%s: notice %q, want %q", c.ID, h.notice, e.Notice)
		}
		if e.OtherPaneAt != "" {
			for name, o := range panes {
				if name != in && name != e.Pane {
					if oc, _ := o.current(); oc.title != e.OtherPaneAt {
						t.Errorf("%s: pane %s at %q, want %q", c.ID, name, oc.title, e.OtherPaneAt)
					}
				}
			}
		}
	}
}

// navTitles is the focused pane's history as base names, with the cursor.
func navTitles(m Model) (titles []string, cur int) {
	n := m.ws.nodeOf(m.ws.focus)
	if n == nil || n.hist == nil {
		return nil, -1
	}
	for _, e := range n.hist.entries {
		titles = append(titles, e.title)
	}
	return titles, n.hist.cur
}

func navOpen(t *testing.T, m Model, name string) Model {
	t.Helper()
	note, err := filesystem.ReadNote(filepath.Join(m.rootDir, name))
	if err != nil || note == nil {
		t.Fatalf("read %s: %v", name, err)
	}
	m.syncFocusOut()
	cmd := m.openNoteIn(note, "replace")
	m = kmSettle(m, cmd)
	m = kmKeys(m, "esc") // any message: the observer pushes the entry
	return m
}

// A pane keeps a history: opening notes pushes entries; Ctrl-o goes back,
// Space ] forward, Tab forward where it is free, and the ends say so.
func TestNavBackForwardInPane(t *testing.T) {
	m := kmSetup(t, "reader", nil).m
	m = navOpen(t, m, "board.md")
	m = navOpen(t, m, "two.md")
	if got, cur := navTitles(m); cur != len(got)-1 || got[len(got)-1] != "two.md" || got[len(got)-2] != "board.md" {
		t.Fatalf("history %v cur %d", got, cur)
	}
	m = kmKeys(m, "ctrl+o")
	if b := m.ws.focus.buf.path; filepath.Base(b) != "board.md" {
		t.Fatalf("back → %s", b)
	}
	m = kmKeys(m, " ", "[")
	if b := m.ws.focus.buf.path; filepath.Base(b) != "one.md" {
		t.Fatalf("Space [ → %s", b)
	}
	m = kmKeys(m, "ctrl+o")
	if !strings.Contains(m.statusMsg, "início do histórico") {
		t.Fatalf("edge notice %q", m.statusMsg)
	}
	m = kmKeys(m, "tab") // reader: Tab is forward while there is a newer entry
	if b := m.ws.focus.buf.path; filepath.Base(b) != "board.md" {
		t.Fatalf("Tab → %s", b)
	}
	m = kmKeys(m, " ", "]")
	if b := m.ws.focus.buf.path; filepath.Base(b) != "two.md" {
		t.Fatalf("Space ] → %s", b)
	}
	m = kmKeys(m, " ", "]")
	if !strings.Contains(m.statusMsg, "fim do histórico") {
		t.Fatalf("edge notice %q", m.statusMsg)
	}
	// a push from the middle drops what is ahead
	m = kmKeys(m, "ctrl+o", "ctrl+o")
	m = navOpen(t, m, "two.md")
	if got, _ := navTitles(m); len(got) != 2 {
		t.Fatalf("truncated history %v", got)
	}
}

// A deleted target is skipped with one notice; a split starts with a copy.
func TestNavStaleAndSplit(t *testing.T) {
	m := kmSetup(t, "reader", nil).m
	m = navOpen(t, m, "board.md")
	m = navOpen(t, m, "two.md")
	if err := os.Remove(filepath.Join(m.rootDir, "board.md")); err != nil {
		t.Fatal(err)
	}
	m = kmKeys(m, "ctrl+o")
	if b := m.ws.focus.buf.path; filepath.Base(b) != "one.md" || !strings.Contains(m.statusMsg, "Nota removida") {
		t.Fatalf("back over a deleted note → %s (%q)", b, m.statusMsg)
	}
	m = kmKeys(m, "ctrl+w", "v")
	if len(m.ws.leaves()) != 2 {
		t.Fatalf("%d panes", len(m.ws.leaves()))
	}
	n := m.ws.nodeOf(m.ws.focus)
	if n.hist == nil || n.hist.cur != 0 && len(n.hist.entries) < 1 {
		t.Fatalf("the split's history %+v", n.hist)
	}
	if e, _ := n.hist.current(); filepath.Base(e.path) != "one.md" {
		t.Fatalf("the split starts at %s", e.path)
	}
	// the other pane is untouched by moves here
	other := m.ws.leaves()[0]
	before := other.buf.path
	m = navOpen(t, m, "two.md")
	m = kmKeys(m, "ctrl+o")
	if filepath.Base(m.ws.focus.buf.path) != "one.md" || other.buf.path != before {
		t.Fatalf("pane isolation: %s / %s", m.ws.focus.buf.path, other.buf.path)
	}
}
