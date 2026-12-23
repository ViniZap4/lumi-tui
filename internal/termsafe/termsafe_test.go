package termsafe

import (
	"bytes"
	"fmt"
	"testing"
)

func TestNoNameMovesTheTerminal(t *testing.T) {
	for in, want := range map[string]string{
		"sub/ação 🏳️‍🌈.md":      "sub/ação 🏳️‍🌈.md",
		"a\x1b[2Jb.md":          "a\ufffd[2Jb.md",
		"a\u009b2Jb":            "a\ufffd2Jb",
		"x\n  pushed  y.md":     "x\ufffd  pushed  y.md",
		"x\r\ty":                "x\ufffd\ufffdy",
		"nota\u202edm.exe":      "nota\ufffddm.exe",
		"a\u2066b\u2069\u200fc": "a\ufffdb\ufffd\ufffdc",
		"a\xffb":                "a\ufffdb",
	} {
		if got := Name(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	var b bytes.Buffer
	n, err := fmt.Fprintf(Writer(&b), "open %s:\n\tno\n", "a\x1b[2J\u202e")
	if want := "open a\ufffd[2J\ufffd:\n\tno\n"; err != nil || b.String() != want || n != len("open a\x1b[2J\u202e:\n\tno\n") {
		t.Errorf("%d, %v, %q", n, err, b.String())
	}
}
