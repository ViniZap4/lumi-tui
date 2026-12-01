package ui

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/harmonica"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/vim"
)

// springsVector loads spec/vectors/motion/springs.json from this repo's
// spec/ submodule, else the umbrella's spec/ (this repo checked out
// inside it).
func springsVector(t *testing.T) (tol map[string]float64, springs map[string]map[string]any) {
	t.Helper()
	for _, p := range []string{"../spec/vectors/motion/springs.json", "../../spec/vectors/motion/springs.json"} {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var v struct {
			Tolerance map[string]float64        `json:"tolerance"`
			Springs   map[string]map[string]any `json:"springs"`
		}
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatal(err)
		}
		return v.Tolerance, v.Springs
	}
	t.Skip("spec/vectors/motion/springs.json not found (spec submodule or umbrella checkout)")
	return nil, nil
}

// DESIGN-LANGUAGE §6.1 (Q6): five named springs, ONE table for web, Mac
// and TUI, and each animated value rides one of them.
func TestNamedSpringsMatchTheDesignLanguage(t *testing.T) {
	tol, springs := springsVector(t)
	if len(springs) != int(springCount) {
		t.Fatalf("vector has %d springs, TUI %d", len(springs), springCount)
	}
	for n := springName(0); n < springCount; n++ {
		want, ok := springs[n.String()]
		if !ok {
			t.Errorf("%s: not in the vector", n)
			continue
		}
		num := func(k string) float64 { f, _ := want[k].(float64); return f }
		if got := springTable[n]; got.stiffness != num("stiffness") || got.damping != num("damping") {
			t.Errorf("%s: k %v c %v, want %v / %v", n, got.stiffness, got.damping, num("stiffness"), num("damping"))
		}
		if got := springParams[n]; math.Abs(got.omega-num("omega0")) > tol["omega0"] || math.Abs(got.zeta-num("zeta")) > tol["zeta"] {
			t.Errorf("%s: ω0 %.3f ζ %.4f, want %v / %v", n, got.omega, got.zeta, num("omega0"), num("zeta"))
		}
	}
	// overshoot and settle, integrated at 60 Hz like the frame tick
	run := func(n springName) (peak float64, frames int) {
		s := harmonica.NewSpring(harmonica.FPS(frameRate), springParams[n].omega, springParams[n].zeta)
		a := anim{target: 1, active: true}
		for a.active && frames < 600 {
			a.step(s)
			peak = max(peak, a.pos)
			frames++
		}
		return peak, frames
	}
	// The 60 Hz peak lands near the vector's overshoot (sampling can only
	// miss the true peak, by at most half a point here) and never past 8 %.
	for n := springName(0); n < springCount; n++ {
		ov, _ := springs[n.String()]["overshoot_pct"].(float64)
		peak, frames := run(n)
		if got := (peak - 1) * 100; got > ov+tol["overshoot_pct"] || got < ov-0.5 || got > 8 {
			t.Errorf("%s overshoot %.2f %%, vector %.2f %%", n, got, ov)
		}
		// settles well under a second (soft's 687 ms plus the rest threshold)
		if frames > 60 {
			t.Errorf("%s settles in %d frames", n, frames)
		}
	}
	for k := animKind(0); k < animCount; k++ {
		if animSpring[k] >= springCount {
			t.Errorf("anim %d has no spring", k)
		}
	}
	if animSpring[animOverlay] != springBouncy || animSpring[animSplit] != springGlide || animSpring[animReveal] != springGentle {
		t.Error("overlay pops (bouncy), panes travel (glide), rows rise (gentle)")
	}
}

// §6.7 / §8 row 16: the mode colour is the pill's and the gutter mark's.
func TestModeColourOnPillAndGutter(t *testing.T) {
	th := theme.Current
	for md, want := range map[vim.Mode]string{
		vim.ModeNormal: string(th.Primary), vim.ModeInsert: string(th.Accent),
		vim.ModeVisual: string(th.Secondary), vim.ModeVisualLine: string(th.Secondary), vim.ModeReplace: string(th.Error),
	} {
		if got := string(modeColor(md)); got != want {
			t.Errorf("%v: %s want %s", md, got, want)
		}
	}
	m := newTreeModel(t, notesVault(t))
	m = openNamed(t, m, "One")
	m = keys(t, m, "e") // source view
	if m.ws.focus.view != viewSource && m.ws.focus.view != viewSplit {
		m.ws.focus.view = viewSource
	}
	if string(m.modeTint()) != string(th.Primary) {
		t.Fatal("normal mode: primary")
	}
	m = keys(t, m, "i")
	if string(m.modeTint()) != string(th.Accent) {
		t.Fatal("insert mode: accent pill")
	}
	if !strings.Contains(stripAnsi(m.View()), "▎") {
		t.Fatal("the cursor line carries the mode mark")
	}
}

// §8 row 7: the divider beside the focused pane is lit (┃, accent); the
// others rest thin (│).
func TestFocusLightsTheDividerBesideTheFocusedPane(t *testing.T) {
	m := newTreeModel(t, notesVault(t))
	m = openNamed(t, m, "One")
	m.mo.setReduced(true)
	m = keys(t, m, "ctrl+w", "v", "ctrl+w", "v")
	if n := len(m.ws.leaves()); n != 3 {
		t.Fatalf("%d panes", n)
	}
	dividers := func() string {
		row := strings.Split(stripAnsi(m.renderWorkspace()), "\n")[3]
		var out []rune
		for _, r := range row {
			if r == '┃' || r == '│' {
				out = append(out, r)
			}
		}
		return string(out)
	}
	// panes: [A | B | C]; focus is the newest (left-most after two vsplits
	// or right-most, depending on splitright) — find it from the rects
	rects := m.layoutRects()
	fr := rects[m.ws.focus]
	lit := 0
	for _, r := range dividers() {
		if r == '┃' {
			lit++
		}
	}
	middle := fr.x > 0 && fr.x+fr.w < m.width
	if (middle && lit != 2) || (!middle && lit != 1) {
		t.Fatalf("focus at x=%d w=%d: %d lit dividers (%q)", fr.x, fr.w, lit, dividers())
	}
	// moving focus moves the light
	before := dividers()
	m = keys(t, m, "ctrl+w", "w")
	if dividers() == before && len(before) > 2 {
		t.Fatalf("the light should move with focus: %q", before)
	}
}

// §8 row 5: opening a note from the explorer flashes its title, briefly,
// and the ticks stop once it is done.
func TestNoteOpenFlashesTitleThenIdles(t *testing.T) {
	m := motionModel(t)
	m = moveTo(t, m, "One")
	next, _ := m.Update(keyMsg("enter"))
	m = next.(Model)
	if a, _ := m.mo.get(animTitle); !a.active {
		t.Fatal("title flash starts")
	}
	m, n := runFrames(t, m, nil)
	if n == 0 || m.mo.busy() || m.mo.a[animTitle].active {
		t.Fatalf("flash settles and the ticker stops (%d frames)", n)
	}
}
