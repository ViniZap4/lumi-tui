package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/notestate"
)

// B1: a wipe is final. After sign-out (or a revoked book) neither a
// frame nor a key nor a late debounce writes the wiped note's draft or
// read marker back, and the sheet that held it is gone.
func TestWipeLeavesNothingBehind(t *testing.T) {
	m := noteGoldenModel(t)
	m = openNamed(t, m, "One")
	m = keys(t, m, " ", "v", "c")
	p := m.ws.focus
	if !p.sheet.open {
		t.Fatal("Space v c did not open the sheet")
	}
	// the pane's note as a bound book's (the wipes are per account)
	k := notestate.Key{Server: "https://s", Account: "ana", Book: "b1", Note: "one.md"}
	p.sheet.note, p.sheet.gen = k, notestate.Gen()
	notestate.Opened(k, "2026-12-11 10:00")
	m = keys(t, m, "C", "o", "i")
	pending := sheetFlushMsg{note: k, edits: p.sheet.edits}
	if p.sheet.draft.Body != "oi" {
		t.Fatalf("draft %q", p.sheet.draft.Body)
	}
	if err := notestate.WipeAccount(k.Server, k.Account); err != nil {
		t.Fatal(err)
	}
	_ = m.View()
	m = keys(t, m, "x")
	next, _ := m.Update(pending)
	m = next.(Model)
	_ = m.View()
	if p.sheet.open || p.sheet.note == k {
		t.Fatal("the wiped note's sheet is still there")
	}
	if d := notestate.LoadDraft(k); d.Body != "" {
		t.Fatalf("draft back: %+v", d)
	}
	if at, ok := notestate.Seen(k); ok {
		t.Fatalf("marker back: %q", at)
	}
}

// Frames only read: rendering a note's conversation line never sets
// its read marker; opening the note does.
func TestFramesNeverMarkSeen(t *testing.T) {
	m := noteGoldenModel(t)
	k := m.noteKey("two.md")
	_ = m.View()
	if _, ok := notestate.Seen(k); ok {
		t.Fatal("a marker before the open")
	}
	m = openNamed(t, m, "Two")
	if _, ok := notestate.Seen(m.noteKey("two.md")); !ok {
		t.Fatal("opening did not set the marker")
	}
}

// A draft alone puts the conversation line in the panel (§10.5: no
// comments but a draft still shows).
func TestPanelDraftAloneShowsTheLine(t *testing.T) {
	m, _, _ := flowBook(t, 120, 34)
	v := m.ws.focus.p2
	flowFocus(t, v, "WEB-2")
	m = flowKeys(t, m, "tab")
	has := func() bool {
		for _, r := range v.panelRows() {
			if r.kind == "comment" {
				return true
			}
		}
		return false
	}
	if has() {
		t.Fatal("a conversation row without comments or a draft")
	}
	r, _ := v.cur()
	_ = notestate.SaveDraft(v.noteKey(r.Path), notestate.Draft{Body: "quase"})
	if !has() {
		t.Fatal("a draft alone shows no conversation line")
	}
	if out := stripAnsi(m.View()); !strings.Contains(out, "rascunho") {
		t.Fatalf("the line lacks the draft:\n%s", out)
	}
}

// comment.list runs only on bound books (local ones have no ledger).
func TestVerifyOnlyBound(t *testing.T) {
	list := func(map[string]any) (any, error) {
		return map[string]any{"threads": []any{map[string]any{"root": map[string]any{"id": "c1", "verified": false}}}}, nil
	}
	if verifyCmd(notestate.Key{Book: "b", Note: "n.md"}, list) != nil {
		t.Fatal("a local book asked comment.list")
	}
	k := notestate.Key{Server: "https://s", Account: "ana", Book: "b", Note: "n.md"}
	msg, ok := verifyCmd(k, list)().(sheetVerifyMsg)
	if !ok || msg.note != k || !msg.unverified["c1"] {
		t.Fatalf("%+v", msg)
	}
}

// A book out of reach: the draft is stored and leaves the view, and no new one
// goes over it. It is back when the access is.
func TestALostBooksDraftLeavesTheViewAndComesBack(t *testing.T) {
	m := openNamed(t, noteGoldenModel(t), "One")
	m = keys(t, m, " ", "v", "c")
	p := m.ws.focus
	k := notestate.Key{Server: "https://s", Account: "ana", Book: "b1", Note: "one.md"}
	t.Cleanup(func() {
		notestate.Hide(k.Server, k.Account, k.Book, false)
		_ = notestate.WipeAccount(k.Server, k.Account)
	})
	p.sheet.note, p.sheet.gen = k, notestate.Gen()
	m = keys(t, m, "C", "o", "i") // not stored yet
	notestate.Hide(k.Server, k.Account, k.Book, true)
	m = keys(t, m, "x")
	if p.sheet.open || p.sheet.draft.Body != "" || notestate.LoadDraft(k).Body != "" {
		t.Fatalf("still in view: %+v", p.sheet.draft)
	}
	p.sheet.openSheet(k, true, p2Now())
	if p.sheet.composing || p.sheet.draft.Body != "" {
		t.Fatal("a new comment can be written over the one out of view")
	}
	p.sheet.composing, p.sheet.draft.Body = true, "outro" // from inside the sheet
	p.sheet.edits++
	m.Update(sheetFlushMsg{})
	p.sheet.openSheet(k, false, p2Now())
	notestate.Hide(k.Server, k.Account, k.Book, false)
	m.Update(sheetFlushMsg{})
	if p.sheet.draft.Body != "oi" || notestate.LoadDraft(k).Body != "oi" {
		t.Fatalf("not back: %+v", p.sheet.draft)
	}
}

// The book goes out of reach while a comment is being sent. It landed, so it is
// not back as a draft with the access; one that did not land is, and so is what
// was typed since.
func TestACommentSentFromABookThatIsLostIsNotADraftAgain(t *testing.T) {
	for name, c := range map[string]struct {
		stored string
		err    error
		reopen bool
		left   string
	}{
		"landed":              {"oi", nil, false, ""},
		"landed, sheet again": {"oi", nil, true, ""},
		"did not land":        {"oi", errors.New("network"), false, "oi"},
		"typed since":         {"oi, tudo bem?", nil, false, "oi, tudo bem?"},
	} {
		t.Run(name, func(t *testing.T) {
			m := openNamed(t, noteGoldenModel(t), "One")
			m = keys(t, m, " ", "v", "c")
			p := m.ws.focus
			k := notestate.Key{Server: "https://s", Account: "ana", Book: "b1", Note: "one.md"}
			t.Cleanup(func() {
				notestate.Hide(k.Server, k.Account, k.Book, false)
				_ = notestate.WipeAccount(k.Server, k.Account)
			})
			p.sheet.note, p.sheet.gen = k, notestate.Gen()
			p.sheet.draft.Body, p.sheet.sending = c.stored, "oi"
			p.sheet.edits++
			sent := p.sheet.sendingDraft()
			notestate.Hide(k.Server, k.Account, k.Book, true)
			m.dropWiped()
			if c.reopen {
				p.sheet.openSheet(k, false, p2Now())
			}
			m.draftSent(sent, c.err)
			notestate.Hide(k.Server, k.Account, k.Book, false)
			if got := notestate.LoadDraft(k).Body; got != c.left {
				t.Fatalf("draft %q, want %q", got, c.left)
			}
		})
	}
}
