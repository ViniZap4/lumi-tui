package filesystem

import (
	"os"
	"strings"
	"time"
)

// A note's text belongs to the person as its header does: what nobody changed
// keeps its bytes. That is the indentation of the first line, the blanks and the
// blank lines at the end, the last line ending or that there is none, "\r\n",
// and a byte order mark, which is part of the text.

// LF is text with every "\r\n" as "\n", as the editor has it.
func LF(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

// content is what a note's Content is of the text after its header (raw): not
// the blank lines before it nor the last line ending.
func content(raw string) string {
	raw = strings.TrimLeft(raw, "\r\n")
	if s, ok := strings.CutSuffix(raw, "\n"); ok {
		return strings.TrimSuffix(s, "\r")
	}
	return raw
}

// AsRead is the body ReadRaw gives once the editor's body was written.
func AsRead(body string) string { return strings.TrimLeft(LF(body), "\n") }

// WriteBody writes the editor's body (as ReadRaw gives it) under the header the
// file has, which keeps its bytes. When bump is set and the header has an
// `updated_at:` line, only that value changes. Atomic.
func WriteBody(path, body string, bump bool, now time.Time) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	head, _ := splitHead(data)
	if head != "" && bump {
		head, _ = editHead(head, setTime("updated_at", now).ifPresent())
	}
	return WriteHead(path, head, body)
}

// RestoreNote is WriteBody for a note whose file is gone, with the header it had.
func RestoreNote(path, head, body string, now time.Time) error {
	head, _ = editHead(head, setTime("updated_at", now).ifPresent())
	return WriteHead(path, head, body)
}

// WriteHead writes the note file of head and the editor's body.
func WriteHead(path, head, body string) error {
	return writeText(path, "", head, FromEditor(path, head, body), false)
}

// WriteText puts a server's text under the header the file has.
func WriteText(path, text string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	head, _ := splitHead(data)
	return writeText(path, "", head, text, false)
}

// SplitNote splits the text of a note file as ReadRaw does.
func SplitNote(text string) (head, body string) {
	h, b := splitHead([]byte(text))
	return h, LF(content(string(b)))
}

// FromEditor is the text after the header that the editor's body makes of the
// file at path: its lines have the endings they have there.
func FromEditor(path, head, body string) string {
	data, _ := os.ReadFile(path)
	was, b := splitHead(data)
	raw := string(b)
	if body = LF(body); body == LF(content(raw)) {
		return raw
	}
	lead := ""
	if head == "" && was == "" && !strings.HasPrefix(body, "\n") {
		rest := strings.TrimLeft(raw, "\r\n")
		if lead = raw[:len(raw)-len(rest)]; strings.Count(lead, "\n") == 1 && opensLikeHeader(rest) && !opensLikeHeader(body+"\n") {
			lead = "" // plainText put it there, for a rule that is gone
		}
		raw = rest
	}
	out := keepEndings(raw, head, body+"\n")
	if raw != "" && !strings.HasSuffix(raw, "\n") && !strings.HasSuffix(body, "\n") {
		out = strings.TrimSuffix(strings.TrimSuffix(out, "\n"), "\r")
	}
	return lead + out
}

func opensLikeHeader(text string) bool { _, ok := trimFences(text); return ok }

// looseHead: only the programs that allow blanks after a fence read a header at
// the top of text.
func looseHead(text string) bool {
	_, _, exact := splitFrontmatter([]byte(text))
	return opensLikeHeader(text) && !exact
}

// plainText is the file of a note without a header. A body that opens with a
// `---` rule gets a blank line first, so that what follows is not read as one.
func plainText(text string) string {
	if opensLikeHeader(text) {
		return "\n" + text
	}
	return text
}

// compose is the note file of head and text in the place of the file old. The
// blank lines after the closing fence are head's (splitHead), so the ones text
// starts with (a server's may) are not added to them on every write. A text
// without its last line ending gets one, unless the one in old has none either.
// A block at the top of old that Lumi.app reads as its header stays one there.
func compose(old, head, text string) string {
	_, b := splitHead([]byte(old))
	raw := string(b)
	eol := "\n"
	for _, s := range []string{head, raw, text} { // the last that says one
		if i := strings.LastIndexByte(s, '\n'); i >= 0 {
			if eol = "\n"; i > 0 && s[i-1] == '\r' {
				eol = "\r\n"
			}
		}
	}
	if head != "" {
		text = strings.TrimLeft(text, "\r\n")
	}
	if !strings.HasSuffix(head, "\n") && head != "" && (text != "" || old == "" || strings.HasSuffix(old, "\n")) {
		head += eol
	}
	if head != "" && text == "" {
		return head
	}
	if !strings.HasSuffix(text, "\n") && (raw == "" || strings.HasSuffix(raw, "\n")) {
		text += eol
	}
	if head == "" && !(looseHead(text) && looseHead(old)) {
		text = plainText(text)
	}
	return head + text
}

// writeText writes a note file with the mode it has, else the mode of the file
// like. same: a text that is the Content of the file there (else of like) is
// that text, with everything Content leaves out.
func writeText(path, like, head, text string, same bool) error {
	perm, old := os.FileMode(0o644), ""
	for _, p := range []string{path, like} {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		perm = info.Mode().Perm()
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		old = string(data)
		break
	}
	if same {
		if _, raw := splitHead([]byte(old)); text == content(string(raw)) {
			text = string(raw)
		}
	}
	return atomicWriteFile(path, []byte(compose(old, head, text)), perm)
}

// maxDiff is how many pairs of lines keepEndings compares.
const maxDiff = 1 << 22

// keepEndings gives the lines of text, which end in "\n", the endings they have
// in old, the text they come from. A new line ends as the one before it.
func keepEndings(old, head, text string) string {
	crlf := strings.Count(old, "\r\n")
	switch all := strings.Count(old, "\n"); {
	case all == 0 && strings.Contains(head, "\r\n"), all > 0 && crlf == all:
		return strings.ReplaceAll(text, "\n", "\r\n")
	case crlf == 0:
		return text
	}
	was, is := strings.SplitAfter(old, "\n"), strings.SplitAfter(text, "\n")
	from := make([]int, len(is)) // the line of old each one is, -1 for none
	for i := range from {
		from[i] = -1
	}
	same := func(a, b string) bool { return strings.TrimRight(a, "\r\n") == strings.TrimRight(b, "\r\n") }
	top, a, b := 0, len(was), len(is)
	for top < a && top < b && same(was[top], is[top]) {
		from[top] = top
		top++
	}
	for a > top && b > top && same(was[a-1], is[b-1]) {
		a, b = a-1, b-1
		from[b] = a
	}
	if n, m := a-top, b-top; n > 0 && m > 0 && n <= maxDiff/m {
		// the longest list of lines that both have
		long := make([]int32, (n+1)*(m+1))
		for i := n - 1; i >= 0; i-- {
			for j := m - 1; j >= 0; j-- {
				if same(was[top+i], is[top+j]) {
					long[i*(m+1)+j] = long[(i+1)*(m+1)+j+1] + 1
				} else {
					long[i*(m+1)+j] = max(long[(i+1)*(m+1)+j], long[i*(m+1)+j+1])
				}
			}
		}
		for i, j := 0, 0; i < n && j < m; {
			switch {
			case same(was[top+i], is[top+j]):
				from[top+j] = top + i
				i, j = i+1, j+1
			case long[(i+1)*(m+1)+j] >= long[i*(m+1)+j+1]:
				i++
			default:
				j++
			}
		}
	}
	cr := strings.HasSuffix(was[0], "\r\n")
	var out strings.Builder
	for i, l := range is {
		if from[i] >= 0 && strings.HasSuffix(was[from[i]], "\n") {
			cr = strings.HasSuffix(was[from[i]], "\r\n")
		}
		if s, ok := strings.CutSuffix(l, "\n"); ok && cr {
			l = s + "\r\n"
		}
		out.WriteString(l)
	}
	return out.String()
}
