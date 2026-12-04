package ui

import (
	"github.com/vinizap/lumi/tui-client/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// --- floating explorer as the only navigation --------------------------

func TestFreshBookShowsEmptyHomeWithExplorerOpen(t *testing.T) {
	dir := notesVault(t)
	m := newTreeModel(t, dir)
	if m.legendContext() != CtxFloat || m.modeName() != "EXPLORAR" {
		t.Fatalf("context %v", m.legendContext())
	}
	if v := stripAnsi(m.View()); !strings.Contains(v, "╭") || !strings.Contains(v, "≡ notas") {
		t.Fatal("home shows the ≡ notas button under the open overlay")
	}
	m = keys(t, m, "esc")
	if m.floatExp || m.viewMode != ViewHome || m.legendContext() != CtxHome {
		t.Fatal("Esc closes the explorer, leaving the empty home")
	}
	// a quiet backdrop: no hero, no recents list (HOME2)
	v := stripAnsi(m.View())
	for _, want := range []string{filepath.Base(dir), "- explorador", "Esc início"} {
		if !strings.Contains(v, want) {
			t.Errorf("empty book view missing %q", want)
		}
	}
	for _, gone := range []string{"Notas recentes", "One", "recent", "notes ", "explorer", "keys"} {
		if strings.Contains(v, gone) {
			t.Errorf("empty book view still shows %q", gone)
		}
	}
	golden(t, "home-empty-book-100x30", v)
	// every way in reopens the same overlay
	for _, seq := range [][]string{{"-"}, {"enter"}, {"j"}, {`\`, "e"}, {" ", ";", "e", "x", "p", "l", "o", "r", "e", "enter"}} {
		m2 := keys(t, m, seq...)
		if !m2.floatExp || m2.bk != nil {
			t.Fatalf("%v should open the explorer", seq)
		}
	}
	// no dead end: Esc and q go to Início
	for _, k := range []string{"esc", "q"} {
		if m2 := keys(t, m, k); m2.viewMode != ViewStart {
			t.Fatalf("%s on the empty book view → %v, want Início", k, m2.viewMode)
		}
	}
}

func TestOverlayKeysAndSplits(t *testing.T) {
	dir := notesVault(t)
	m := newTreeModel(t, dir)
	m = moveTo(t, m, "One")
	m = keys(t, m, "enter")
	if m.viewMode != ViewFullNote || m.floatExp {
		t.Fatal("⏎ opens in the current pane and closes the explorer")
	}
	m = keys(t, m, "-")
	m = moveTo(t, m, "Two")
	m = keys(t, m, "ctrl+s")
	if len(m.ws.leaves()) != 2 || m.ws.root.dir != 'h' || m.floatExp {
		t.Fatal("⌃s opens in a horizontal split")
	}
	// the explorer keymap works inside the overlay: create a note
	m = keys(t, m, "-", "a")
	m = typeText(t, m, "fresh")
	m = keys(t, m, "enter")
	if _, err := os.Stat(filepath.Join(dir, "fresh.md")); err != nil || !m.floatExp {
		t.Fatalf("a inside the overlay: %v (open %v)", err, m.floatExp)
	}
	// q in the overlay closes it (it does not quit)
	m = keys(t, m, "q")
	if m.floatExp || m.viewMode != ViewFullNote {
		t.Fatal("q closes the overlay")
	}
}

func TestSmallTerminalUsesFullSheet(t *testing.T) {
	m := newTreeModel(t, notesVault(t))
	m.width, m.height = 99, 40
	if r := m.overlayRect(); !m.isSheet() || r != (rect{0, 0, 99, m.contentHeight()}) {
		t.Fatalf("narrow: %+v", r)
	}
	m.width, m.height = 140, 29
	if !m.isSheet() {
		t.Fatal("short terminals get the sheet too")
	}
	m.width, m.height = 140, 40
	if r := m.overlayRect(); m.isSheet() || r.w != 112 || r.x != 14 {
		t.Fatalf("centred 80%%: %+v", r)
	}
}

func TestSwitcherFromExplorerRoot(t *testing.T) {
	m, a, _ := newBooksModel(t)
	m = settle(m, m.loadItems)
	if !m.floatExp || m.currentDir != a {
		t.Fatal("fresh book: explorer open at the root")
	}
	// h at the book root drops the switcher from the chip, over the
	// explorer
	m = keys(t, m, "h")
	if m.bk == nil || m.modeName() != "LIVROS" || !m.floatExp {
		t.Fatal("h at the root opens the book switcher")
	}
	// ⏎ on the open book closes it: back to its files
	m = keys(t, m, "enter")
	if m.bk != nil || !m.floatExp {
		t.Fatal("⏎ on the open book returns to the files")
	}
	// Esc closes the switcher only; the explorer stays under it
	m = keys(t, m, "h", "esc")
	if m.bk != nil || !m.floatExp {
		t.Fatal("Esc closes the switcher, back to the explorer")
	}
}

// --- last opened note per book ----------------------------------------

func TestLastNoteRestoredPerBookFromConfigDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := notesVault(t)
	before, _ := os.ReadDir(dir)

	m := drive(NewModelWithInitialNote(dir, ""))
	if m.viewMode != ViewHome || !m.floatExp {
		t.Fatal("no last note: empty home with the explorer open")
	}
	m = moveTo(t, m, "Two")
	m = keys(t, m, "enter")

	f := filepath.Join(home, ".config", "lumi", "state", "last-notes.json")
	data, err := os.ReadFile(f)
	if err != nil || !strings.Contains(string(data), `"two.md"`) {
		t.Fatalf("record not in the config dir: %v %s", err, data)
	}
	if info, _ := os.Stat(f); info.Mode().Perm() != 0o600 {
		t.Fatalf("record mode %v", info.Mode().Perm())
	}
	after, _ := os.ReadDir(dir)
	if len(after) != len(before) {
		t.Fatal("nothing may be written into the book folder")
	}

	useBookOpen(t, config.OnBookOpenLastNote)
	re := drive(NewModelWithInitialNote(dir, ""))
	if re.viewMode != ViewFullNote || re.floatExp || re.ws.focus.buf.note.Title != "Two" {
		t.Fatalf("reopen: view %v explorer %v", re.viewMode, re.floatExp)
	}
	// another book keeps its own record
	other := notesVault(t)
	if o := drive(NewModelWithInitialNote(other, "")); o.viewMode != ViewHome {
		t.Fatal("other book has no last note")
	}
	// a deleted last note falls back to the home
	os.Remove(filepath.Join(dir, "two.md"))
	gone := drive(NewModelWithInitialNote(dir, ""))
	if gone.viewMode != ViewHome || !gone.floatExp {
		t.Fatal("missing last note: empty home")
	}
}

// --- motion -----------------------------------------------------------

func motionModel(t *testing.T) Model {
	t.Helper()
	t.Setenv("REDUCE_MOTION", "")
	t.Setenv("NO_MOTION", "")
	m := newTreeModel(t, notesVault(t))
	m.cfg.ReduceMotion = false
	m.mo.setReduced(false)
	m.mo.settle()
	m.mo.ticking = false
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	m.mo.now = func() time.Time { return now }
	clocks[m.mo] = &now
	return m
}

// clocks are the pinned clocks of motionModel's models.
var clocks = map[*motion]*time.Time{}

// runFrames lets the scheduled timers fire (moving the pinned clock to
// each one) until nothing is scheduled; it returns how many fired.
func runFrames(t *testing.T, m Model, cmd tea.Cmd) (Model, int) {
	t.Helper()
	n := 0
	for m.mo.ticking {
		if n > 600 {
			t.Fatal("motion never settles")
		}
		if c := clocks[m.mo]; c != nil {
			d, _ := m.mo.next()
			*c = c.Add(max(d, time.Millisecond))
		}
		next, _ := m.Update(frameMsg{})
		m = next.(Model)
		n++
	}
	return m, n
}

// Calm motion (owner 2026-12-04): the overlay, toasts, splits, the mode
// pill and the explorer rows change at once, with no timer at all; the
// idle TUI schedules nothing.
func TestMotionIsInstantAndIdleSchedulesNothing(t *testing.T) {
	m := motionModel(t)
	step := func(k string) {
		t.Helper()
		before := m.mo.frames
		next, cmd := m.Update(keyMsg(k))
		m = settle(next.(Model), cmd)
		if m.mo.ticking || m.mo.busy() || m.mo.frames != before {
			t.Fatalf("%q scheduled a timer", k)
		}
	}
	step("j")
	step("esc")
	if m.floatExp || strings.Contains(stripAnsi(m.View()), "╭") {
		t.Fatal("the overlay closes at once")
	}
	step("-")
	if !m.floatExp || !strings.Contains(stripAnsi(m.View()), "╭") {
		t.Fatal("the overlay opens at once")
	}
	m.showToast("oi", ToastInfo, time.Second)
	if m.mo.busy() || !strings.Contains(stripAnsi(m.View()), "oi") {
		t.Fatal("a toast shows whole, at once")
	}
	m = moveTo(t, m, "Two")
	m.mo.settle()
	next, _ := m.Update(keyMsg("enter"))
	m = next.(Model)
	m.mo.settle()
	m.mo.ticking = false
	frames := m.mo.frames
	step("ctrl+w")
	step("v")
	if len(m.ws.leaves()) != 2 {
		t.Fatal("split")
	}
	for p, r := range m.layoutRects() {
		if r.w < m.width/2-1 {
			t.Fatalf("pane %p starts at its full share, got %d", p, r.w)
		}
	}
	if m.mo.frames != frames {
		t.Fatal("a split schedules nothing")
	}
}

// One beat for the sync dot after a remote change, one timer to end it;
// the spinner shows only for a wait over 300 ms and stops with it.
func TestSyncBeatAndSpinnerAreBriefAndStop(t *testing.T) {
	m := motionModel(t)
	m.mo.flash(beatSync)
	if !m.mo.lit(beatSync) || m.mo.kick() == nil {
		t.Fatal("the beat lights and schedules its end")
	}
	m, n := runFrames(t, m, nil)
	if n != 1 || m.mo.lit(beatSync) || m.mo.busy() {
		t.Fatalf("one timer ends the beat (%d)", n)
	}
	m.mo.setSpinning(true)
	if g := m.mo.spinGlyph(); g != "" {
		t.Fatalf("no spinner before 300 ms: %q", g)
	}
	if d, ok := m.mo.next(); !ok || d != spinDelay {
		t.Fatalf("first timer at 300 ms, got %v", d)
	}
	*clocks[m.mo] = clocks[m.mo].Add(spinDelay + spinStep)
	if g := m.mo.spinGlyph(); g == "" || g == "…" {
		t.Fatalf("spinner after 300 ms: %q", g)
	}
	m.mo.setSpinning(false)
	m.mo.ticking = false
	if m.mo.kick() != nil || m.mo.busy() {
		t.Fatal("stops when the wait ends")
	}
}

func TestReducedMotionNeverTicks(t *testing.T) {
	for _, env := range []string{"REDUCE_MOTION", "NO_MOTION"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv("REDUCE_MOTION", "")
			t.Setenv("NO_MOTION", "")
			t.Setenv(env, "1")
			m := newTreeModel(t, notesVault(t))
			if !m.mo.reduced {
				t.Fatal("env reduces motion")
			}
			for _, k := range []string{"esc", "-", "j", "esc"} {
				next, _ := m.Update(keyMsg(k))
				m = next.(Model)
				if m.mo.ticking || m.mo.frames != 0 {
					t.Fatalf("%s scheduled a frame", k)
				}
			}
			m.showToast("x", ToastInfo, 0)
			m.mo.flash(beatTitle)
			m.mo.setSpinning(true)
			if m.mo.kick() != nil || m.mo.lit(beatTitle) || m.mo.spinGlyph() != "…" {
				t.Fatal("reduced: no timers, a static ellipsis for a wait")
			}
		})
	}
	// the Settings switch alone does it too
	t.Setenv("REDUCE_MOTION", "")
	t.Setenv("NO_MOTION", "")
	m := newTreeModel(t, notesVault(t))
	m.mo.setReduced(true)
	m.mo.ticking = false
	next, _ := m.Update(keyMsg("esc"))
	if m = next.(Model); m.mo.ticking {
		t.Fatal("setting: no ticks")
	}
}
