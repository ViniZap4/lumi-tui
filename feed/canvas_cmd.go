package feed

import (
	"runtime"
	"strings"
	"unicode"
)

// NewCanvasCommand is the command with which the person says that a waiting canvas
// (rel, in the book's folder) is a new one. slug "" is not known here.
func NewCanvasCommand(server, slug, folder, rel string) string {
	if slug == "" {
		slug = "…"
	}
	arg := func(s string) string { return shellArg(runtime.GOOS, s) }
	return "lumi vault sync " + arg(strings.TrimRight(server, "/")+"/"+slug) + " " + arg(folder) + " --new-canvas " + arg(rel)
}

// shellArg is s as one word of a command to be copied: a file name, which may come
// from somebody else, never runs anything. One that cannot be written safely is
// left out ("…").
func shellArg(goos, s string) string {
	plain, risky := s != "", false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), strings.ContainsRune("_./:@+,=-", r), r == '\\' && goos == "windows", r == '…':
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), r == 0x2028, r == 0x2029:
			return "…"
		case r == '\\': // in single quotes fish takes it for an escape
			return "…"
		default:
			plain = false
			risky = risky || !strings.ContainsRune(" ()[]{}#;~!", r)
		}
	}
	switch {
	case plain:
		return s
	case goos != "windows":
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	case risky: // cmd and PowerShell do not quote alike
		return "…"
	}
	return `"` + s + `"`
}
