// Package termsafe makes text that somebody else wrote, such as the name of a file,
// safe to show in a terminal.
package termsafe

import (
	"io"
	"strings"
	"unicode"
)

// Unsafe: r moves the cursor, starts a control sequence, or changes the order in
// which the text around it is read. (Not the joiners that emoji need.)
func Unsafe(r rune) bool {
	return unicode.IsControl(r) || r == 0x2028 || r == 0x2029 || r == 0x200b || r == 0xfeff || r == 0x200e || r == 0x200f ||
		r == 0x061c || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}

// Name is a name or a title on one line: what is Unsafe, line ends too, shows as
// U+FFFD. Only for showing it, never to find the file.
func Name(s string) string { return strings.Map(mend, s) }

// Text is Name for a message: its line ends and tabs stay.
func Text(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		return mend(r)
	}, s)
}

func mend(r rune) rune {
	if Unsafe(r) {
		return unicode.ReplacementChar
	}
	return r
}

type writer struct{ w io.Writer }

// Writer is Text for all that goes to w, for messages whose errors may name files.
// Not for one that gets styles, or a character in two writes.
func Writer(w io.Writer) io.Writer { return writer{w} }

func (t writer) Write(p []byte) (int, error) {
	if _, err := io.WriteString(t.w, Text(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}
