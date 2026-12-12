package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/notestate"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

const sheetNote = "# n\n\n## Comentários\n\n" +
	"> [!comment]- @ana · 2026-12-08 10:00 ^c1\n> antiga\n\n" +
	"> [!comment] @bia · 2026-12-10 09:00 ^c2\n> primeira\n\n" +
	"> [!comment] @ana · 2026-12-10 18:00 · re ^c2 ^c3\n> resposta\n\n" +
	"> [!comment] @caio · 2026-12-09 12:00 ^c4\n> outra\n"

func sheetFixture(t *testing.T) (*convSheet, convNote, func(...string) sheetAct) {
	t.Helper()
	s := &convSheet{members: []string{"ana", "bia", "caio"}}
	s.openSheet(notestate.Key{Book: t.TempDir(), Note: "n.md"}, false, mustTime(t, "2026-12-11 10:00"))
	n := readConv(sheetNote)
	press := func(ks ...string) (a sheetAct) {
		for _, k := range ks {
			a = s.key(keyMsg(k), n)
		}
		return a
	}
	return s, n, press
}

func TestSheetListAndThreads(t *testing.T) {
	s, n, press := sheetFixture(t)
	// open threads by latest activity, then the resolved toggle
	if got := s.rows(n); len(got) != 3 || got[0].root != "c2" || got[1].root != "c4" || !got[2].toggle {
		t.Fatalf("rows %+v", got)
	}
	press("G", "enter") // the toggle lists the resolved
	if got := s.rows(n); len(got) != 4 || got[3].root != "c1" {
		t.Fatalf("resolved rows %+v", got)
	}
	press("g", "g", "l")
	if s.thread != "c2" {
		t.Fatalf("thread %q", s.thread)
	}
	press("j") // the next thread
	if s.thread != "c4" {
		t.Fatalf("next thread %q", s.thread)
	}
	press("j") // over the toggle row, both ways
	if s.thread != "c1" || s.cur != 3 {
		t.Fatalf("j over the toggle: %q at %d", s.thread, s.cur)
	}
	press("k")
	if s.thread != "c4" || s.cur != 1 {
		t.Fatalf("k over the toggle: %q at %d", s.thread, s.cur)
	}
	press("h")
	if s.thread != "" || s.cur != 1 {
		t.Fatalf("back: thread %q cur %d", s.thread, s.cur)
	}
	if a := press("x"); a.op != "comment.resolve" || a.args["id"] != "c4" {
		t.Fatalf("x %+v", a)
	}
	if a := press("k", "k", "x"); a.op != "comment.resolve" || a.args["id"] != "c2" {
		t.Fatalf("x on the top %+v", a)
	}
	if a := press("f"); !a.pass {
		t.Fatal("f is not the host's")
	}
	press("esc")
	if s.open {
		t.Fatal("Esc left the sheet open")
	}
}

// A thread at the end of the open list: j never lands on the toggle,
// it stays.
func TestSheetThreadStopsBeforeTheToggle(t *testing.T) {
	s, _, press := sheetFixture(t)
	press("j", "l", "j")
	if s.thread != "c4" || s.cur != 1 {
		t.Fatalf("%q at %d", s.thread, s.cur)
	}
}

func TestSheetComposer(t *testing.T) {
	s, _, press := sheetFixture(t)
	press("r") // a reply to the thread under the cursor
	if !s.composing || s.draft.ReplyTo != "c2" {
		t.Fatalf("reply %+v", s.draft)
	}
	for _, k := range []string{"x", " ", "@"} {
		if a := press(k); a.op != "" || a.pass || !a.save {
			t.Fatalf("%q is not text: %+v", k, a)
		}
	}
	if ms := s.mentions(); len(ms) != 3 {
		t.Fatalf("a bare @ lists every member: %v", ms)
	}
	press("c", "a", "i", "o")
	if ms := s.mentions(); len(ms) != 1 || ms[0] != "caio" {
		t.Fatalf("an exact match keeps the list: %v", ms)
	}
	press("tab", "enter") // the name, then a new line (the list is closed)
	if s.draft.Body != "x @caio \n" {
		t.Fatalf("body %q", s.draft.Body)
	}
	if d := notestate.LoadDraft(s.note); d.Body != "" {
		t.Fatalf("stored before the debounce: %+v", d)
	}
	press("esc") // leaves, stores the draft, the sheet stays
	if s.composing || !s.open || notestate.LoadDraft(s.note).Body != "x @caio \n" || notestate.LoadDraft(s.note).ReplyTo != "c2" {
		t.Fatalf("Esc: composing %v open %v draft %+v", s.composing, s.open, notestate.LoadDraft(s.note))
	}
	a := press("r", "ctrl+s")
	if a.op != "comment.reply" || a.args["re"] != "c2" || a.args["body"] != "x @caio" {
		t.Fatalf("send %+v", a)
	}
	// the draft stays until the write lands
	if s.thread != "c2" || s.composing || notestate.LoadDraft(s.note).Body == "" || s.sendingDraft() == nil {
		t.Fatalf("after send: thread %q draft %+v", s.thread, notestate.LoadDraft(s.note))
	}
	s.sent(s.sendingDraft().body)
	if s.draft.Body != "" || notestate.LoadDraft(s.note).Body != "" {
		t.Fatal("a landed send kept its draft")
	}
	if a := press("C", "ctrl+s"); a.op != "" || a.warn == "" {
		t.Fatalf("an empty body was sent: %+v", a)
	}
	if a := press("o", "ctrl+s"); a.op != "comment.add" || s.thread != "c5" {
		t.Fatalf("new thread %+v → %q", a, s.thread)
	}
}

// Typed brackets stay text and a paste arrives whole (runes, not the
// key's name).
func TestSheetComposerTypesBracketsAndPastes(t *testing.T) {
	s, n, press := sheetFixture(t)
	press("C")
	for _, r := range "[nota](x.md)" {
		s.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, n)
	}
	if s.draft.Body != "[nota](x.md)" {
		t.Fatalf("typed %q", s.draft.Body)
	}
	s.key(keyMsg("ctrl+s"), n)
	s.sent(s.sendingDraft().body)
	press("C")
	s.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("veja [nota](x.md)\r\n[[b]] @c"), Paste: true}, n)
	if s.draft.Body != "veja [nota](x.md)\n[[b]] @c" {
		t.Fatalf("pasted %q", s.draft.Body)
	}
	if a := s.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Alt: true}, n); a.save {
		t.Fatal("alt+x typed text")
	}
}

// A failed send keeps the draft and brings the composer back.
func TestSheetSendFailureKeepsTheDraft(t *testing.T) {
	m := Model{}
	s, _, press := sheetFixture(t)
	press("C", "o", "i", "ctrl+s")
	sd := s.sendingDraft()
	m.ws = &workspace{}
	p := &notePane{sheet: *s}
	m.ws.root, m.ws.focus = &layoutNode{pane: p}, p
	m.draftSent(sd, errTest)
	if !p.sheet.composing || p.sheet.draft.Body != "oi" || notestate.LoadDraft(sd.note).Body != "oi" {
		t.Fatalf("failure: %+v", p.sheet.draft)
	}
	p.sheet.key(keyMsg("ctrl+s"), readConv(sheetNote))
	m.draftSent(p.sheet.sendingDraft(), nil)
	if p.sheet.draft.Body != "" || notestate.LoadDraft(sd.note).Body != "" {
		t.Fatal("success kept the draft")
	}
}

type testErr string

func (e testErr) Error() string { return string(e) }

var errTest = testErr("offline")

func TestSheetRendersAtItsHeight(t *testing.T) {
	s, n, _ := sheetFixture(t)
	now := mustTime(t, "2026-12-11 10:00")
	out := s.render(n, 40, 8, now, true)
	if len(out) != 8 {
		t.Fatalf("%d lines", len(out))
	}
	text := stripAnsi(strings.Join(out, "\n"))
	for _, want := range []string{"Conversas", "@bia primeira", "↳ 1 · ontem", "@caio outra", "▸ 1 resolvida"} {
		if !strings.Contains(text, want) {
			t.Errorf("list lacks %q:\n%s", want, text)
		}
	}
	s.thread, s.unverif = "c2", map[string]bool{"c3": true}
	text = stripAnsi(strings.Join(s.render(n, 50, 10, now, true), "\n"))
	if !strings.Contains(text, "@ana não verificado · ontem") || strings.Contains(text, "@bia não verificado") {
		t.Errorf("the unverified chip:\n%s", text)
	}
	if sheetHeight(21) != 21 || sheetHeight(30) != 15 || sheetHeight(22) != 11 {
		t.Error("sheet heights")
	}
}

func TestUnverifiedIDs(t *testing.T) {
	res := map[string]any{"threads": []any{map[string]any{
		"root":    map[string]any{"id": "c1", "verified": true},
		"replies": []any{map[string]any{"id": "c2", "verified": false}, map[string]any{"id": "c3"}},
	}}}
	got := map[string]bool{}
	unverifiedIDs(res, got)
	if len(got) != 1 || !got["c2"] {
		t.Fatalf("%v", got)
	}
}
