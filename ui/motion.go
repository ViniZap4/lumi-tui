package ui

import (
	"math"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Motion, terminal-native and calm (owner 2026-12-04: "less
// exaggerated animations"). A terminal redraws in whole cells, so
// multi-frame slides, growing boxes and staggered rows read as flicker,
// not as life. The TUI therefore draws every state change at once and
// keeps only what carries meaning:
//
//	title  an opened note's title is accent for one short beat (150 ms)
//	sync   the sync dot is accent for one beat after a remote change
//	spin   a braille spinner, only for a real wait (shown after 300 ms)
//
// The sync dot is static while a book syncs (`↻`, DESIGN-LANGUAGE
// §8.5). Each highlight is one timer, not a frame loop: a beat costs
// two repaints. Idle schedules nothing (0 wakeups/s, PERF-BUDGETS
// §3.5). Reduce motion (Settings, or NO_MOTION / REDUCE_MOTION) drops
// the beats and the spinner frames as well: no timer at all.

// springName is one of the five named springs of DESIGN-LANGUAGE §6.1.
// The TUI animates none of them; the table stays pinned to
// spec/vectors/motion/springs.json (design_port_test.go) so the shared
// contract has one copy per client.
type springName int

const (
	springSnappy springName = iota
	springGlide
	springGentle
	springBouncy
	springSoft
	springCount
)

// frameRate is the rate the spring table is checked at (harmonica).
const frameRate = 60

// springTable is §6.1's one table for web, Mac and TUI (mass 1).
var springTable = [springCount]struct{ stiffness, damping float64 }{
	springSnappy: {700, 42},
	springGlide:  {420, 30},
	springGentle: {260, 30},
	springBouncy: {420, 26},
	springSoft:   {150, 22},
}

// springParams are the table's ω0 = √k (rad/s) and ζ = c / (2√k).
var springParams = func() (out [springCount]struct{ omega, zeta float64 }) {
	for i, p := range springTable {
		w := math.Sqrt(p.stiffness)
		out[i].omega, out[i].zeta = w, p.damping/(2*w)
	}
	return out
}()

func (n springName) String() string {
	return [...]string{"snappy", "glide", "gentle", "bouncy", "soft"}[n]
}

// beat names a short highlight.
type beat int

const (
	beatTitle beat = iota // the opened note's title
	beatSync              // the sync dot after a remote change
	beatCount
)

// beatFor is how long each highlight lasts.
var beatFor = [beatCount]time.Duration{
	beatTitle: 150 * time.Millisecond,
	beatSync:  400 * time.Millisecond,
}

const (
	// spinDelay: a wait shorter than this shows no spinner at all.
	spinDelay = 300 * time.Millisecond
	// spinStep paces the spinner frames (10 fps).
	spinStep = 100 * time.Millisecond
)

// frameMsg wakes the model when a beat ends or a spinner steps.
type frameMsg struct{}

// motion is shared by Model copies (pointer), like the workspace.
type motion struct {
	reduced bool

	// until is when each beat ends (zero: off).
	until [beatCount]time.Time

	// spinning: a card shows work in progress (clone, sign-in, server
	// check); spinSince is when it started.
	spinning  bool
	spinSince time.Time

	// ticking: a timer is in flight; at most one at a time.
	ticking bool
	// frames counts scheduled timers (tests assert idle = none).
	frames int

	// now is the clock (tests pin it).
	now func() time.Time
}

// motionReducedByEnv reports NO_MOTION / REDUCE_MOTION (any value but
// "", "0", "false", "off", "no").
func motionReducedByEnv() bool {
	for _, k := range []string{"NO_MOTION", "REDUCE_MOTION"} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
		case "", "0", "false", "off", "no":
		default:
			return true
		}
	}
	return false
}

func newMotion(reduced bool) *motion {
	return &motion{reduced: reduced || motionReducedByEnv(), now: time.Now}
}

func (mo *motion) clock() time.Time {
	if mo.now != nil {
		return mo.now()
	}
	return time.Now()
}

// setReduced applies the setting (env always wins).
func (mo *motion) setReduced(on bool) {
	if mo == nil {
		return
	}
	mo.reduced = on || motionReducedByEnv()
	if mo.reduced {
		mo.settle()
	}
}

// flash starts beat b (nothing under reduce motion). nil-safe.
func (mo *motion) flash(b beat) {
	if mo == nil || mo.reduced {
		return
	}
	mo.until[b] = mo.clock().Add(beatFor[b])
}

// lit reports whether beat b is showing.
func (mo *motion) lit(b beat) bool {
	return mo != nil && !mo.reduced && mo.clock().Before(mo.until[b])
}

// setSpinning tells the motion whether a card waits on work.
func (mo *motion) setSpinning(on bool) {
	if mo == nil {
		return
	}
	if on && !mo.spinning {
		mo.spinSince = mo.clock()
	}
	mo.spinning = on
}

// busy: a timer is wanted (a beat shows, or a spinner waits or turns).
func (mo *motion) busy() bool {
	if mo == nil || mo.reduced {
		return false
	}
	if mo.spinning {
		return true
	}
	now := mo.clock()
	for _, u := range mo.until {
		if now.Before(u) {
			return true
		}
	}
	return false
}

// settle ends every beat.
func (mo *motion) settle() {
	if mo == nil {
		return
	}
	mo.until = [beatCount]time.Time{}
}

// next is how long until something changes on screen (ok=false: never).
func (mo *motion) next() (time.Duration, bool) {
	if mo == nil || mo.reduced {
		return 0, false
	}
	now := mo.clock()
	d, ok := time.Duration(math.MaxInt64), false
	for _, u := range mo.until {
		if now.Before(u) {
			d, ok = min(d, u.Sub(now)), true
		}
	}
	if mo.spinning {
		wait := spinStep
		if shown := now.Sub(mo.spinSince); shown < spinDelay {
			wait = spinDelay - shown
		}
		d, ok = min(d, wait), true
	}
	return d, ok
}

// kick schedules the next timer when something will change and no
// timer is in flight. nil when idle: the "zero wakeups" rule.
func (mo *motion) kick() tea.Cmd {
	if mo == nil || mo.ticking {
		return nil
	}
	d, ok := mo.next()
	if !ok {
		return nil
	}
	mo.ticking = true
	mo.frames++
	return tea.Tick(max(d, time.Millisecond), func(time.Time) tea.Msg { return frameMsg{} })
}

// frame handles a timer and schedules the next one if needed.
func (mo *motion) frame() tea.Cmd {
	if mo == nil {
		return nil
	}
	mo.ticking = false
	return mo.kick()
}

// spinFrames is the wait spinner (braille dots).
var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// spinGlyph is the spinner frame: "" before spinDelay (a short wait
// shows nothing), a static "…" under reduce motion.
func (mo *motion) spinGlyph() string {
	if mo == nil || mo.reduced {
		return "…"
	}
	if !mo.spinning {
		return ""
	}
	shown := mo.clock().Sub(mo.spinSince)
	if shown < spinDelay {
		return ""
	}
	return spinFrames[int((shown-spinDelay)/spinStep)%len(spinFrames)]
}
