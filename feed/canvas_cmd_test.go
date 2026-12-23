package feed

import (
	"os/exec"
	"strings"
	"testing"
)

// The command is there to be copied: a name in it never runs anything.
func TestNewCanvasCommandRunsNothingElse(t *testing.T) {
	for _, c := range [][3]string{ // the name, on a unix shell, on Windows
		{"sub/mapa.canvas", "sub/mapa.canvas", "sub/mapa.canvas"},
		{"sub/meu mapa.canvas", "'sub/meu mapa.canvas'", `"sub/meu mapa.canvas"`},
		{"sub/ação.canvas", "sub/ação.canvas", "sub/ação.canvas"},
		{"a/$(touch x).canvas", "'a/$(touch x).canvas'", "…"},
		{"a/`touch x`.canvas", "'a/`touch x`.canvas'", "…"},
		{"a/b'; touch x; '.canvas", `'a/b'\''; touch x; '\''.canvas'`, "…"},
		{"a/%PATH% & x.canvas", "'a/%PATH% & x.canvas'", "…"},
		{`a\'; touch x; #.canvas`, "…", "…"},
		{`a\b.canvas`, "…", `a\b.canvas`},
		{"a/\x1b[2J.canvas", "…", "…"},
		{"a/\n.canvas", "…", "…"},
		{"a/\u202ex.canvas", "…", "…"},
		{"", "''", `""`},
	} {
		if got := shellArg("linux", c[0]); got != c[1] {
			t.Errorf("%q: %s", c[0], got)
		}
		if got := shellArg("windows", c[0]); got != c[2] {
			t.Errorf("%q on Windows: %s", c[0], got)
		}
		sh, err := exec.LookPath("sh")
		if err != nil || c[1] == "…" {
			continue
		}
		cmd := exec.Command(sh, "-c", "printf %s "+c[1])
		cmd.Dir = t.TempDir()
		if out, err := cmd.Output(); err != nil || string(out) != c[0] {
			t.Errorf("%q: the shell read %q (%v)", c[0], out, err)
		}
	}
	if got := NewCanvasCommand("https://a.example/", "", "/l", "x.canvas"); !strings.HasPrefix(got, "lumi vault sync https://a.example/… /l --new-canvas ") {
		t.Error(got)
	}
}
