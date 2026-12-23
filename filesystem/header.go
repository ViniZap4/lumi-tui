package filesystem

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vinizap/lumi/tui-client/domain"
	"gopkg.in/yaml.v3"
)

// A note's header (frontmatter) belongs to the person: lumi models five of
// its keys and edits only the lines of a key that changes. Everything else,
// comments, order, line endings and unknown keys, keeps its bytes. The spec
// module's planner (ops/meta.go) has the same aim, but refuses `id` and
// `updated_at`, drops the comment after a value and has no check of its
// result, so the positions here come from the YAML parser.

// ErrHeader: the header is not one lumi can edit safely (not valid YAML, a
// key twice, a flow map). It is left as it is.
var ErrHeader = errors.New("the note's header (frontmatter) cannot be edited safely")

// headerChange sets key to value; nil removes the key.
type headerChange struct {
	key     string
	value   *yaml.Node
	present bool // only when the header has the key
}

func setText(key, s string) headerChange {
	n := &yaml.Node{}
	_ = n.Encode(s)
	if strings.ContainsAny(s, "\r\n") {
		n.Style = yaml.DoubleQuotedStyle
	}
	return headerChange{key: key, value: n}
}

func setTime(key string, t time.Time) headerChange {
	return headerChange{key: key, value: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: t.Format(time.RFC3339)}}
}

func (c headerChange) ifPresent() headerChange { c.present = true; return c }

// editHead applies changes to a head as splitHead returns it.
func editHead(head string, changes ...headerChange) (string, error) {
	y, _, ok := splitFrontmatter([]byte(head))
	if !ok {
		return head, ErrHeader
	}
	at := strings.IndexByte(head, '\n') + 1
	eol := "\n"
	if strings.HasSuffix(head[:at], "\r\n") {
		eol = "\r\n"
	}
	out, err := editYAML(string(y), eol, changes)
	if err != nil {
		return head, err
	}
	return head[:at] + out + head[at+len(y):], nil
}

// headerRoot is the mapping of a header, nil for an empty one.
func headerRoot(y string) (*yaml.Node, error) {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(y), &doc) != nil {
		return nil, ErrHeader
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	r := doc.Content[0]
	if r.Kind != yaml.MappingNode || r.Style&yaml.FlowStyle != 0 {
		return nil, ErrHeader
	}
	for i := 0; i < len(r.Content); i += 2 {
		if r.Content[i].Kind != yaml.ScalarNode || find(r, r.Content[i].Value) != i {
			return nil, ErrHeader
		}
	}
	return r, nil
}

// find is the index of key in r.Content, -1 without it.
func find(r *yaml.Node, key string) int {
	if r != nil {
		for i := 0; i < len(r.Content); i += 2 {
			if r.Content[i].Value == key {
				return i
			}
		}
	}
	return -1
}

func editYAML(y, eol string, changes []headerChange) (string, error) {
	root, err := headerRoot(y)
	if err != nil {
		return "", err
	}
	lines := yamlLines(y)
	type edit struct {
		from, to int
		text     string
	}
	var edits []edit
	var top, bottom string // new keys: id and title first, the others last
	for _, c := range changes {
		i := find(root, c.key)
		switch {
		case i < 0 && (c.present || c.value == nil):
			continue
		case i < 0:
			pad := ""
			if root != nil {
				pad = strings.Repeat(" ", root.Column-1)
			}
			text, err := renderKey(c.key, c.value, pad, eol)
			if err != nil {
				return "", err
			}
			if c.key == "id" || c.key == "title" {
				top += text
			} else {
				bottom += text
			}
			continue
		}
		k, old := root.Content[i], root.Content[i+1]
		if c.value != nil && sameValue(old, c.value) {
			continue
		}
		first, last := keyLines(root, i, lines)
		if last > len(lines) || k.Line < 1 {
			return "", ErrHeader
		}
		from, to := lines[first].start, lines[last-1].end
		if c.value == nil {
			edits = append(edits, edit{from, to, ""})
			continue
		}
		nv := *c.value
		if nv.Kind == yaml.ScalarNode && nv.Style == 0 && (nv.ShortTag() == "!!str" || nv.ShortTag() == "!!timestamp") && old.Kind == yaml.ScalarNode && old.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			nv.Style, nv.Tag = old.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle), "!!str" // quoted as before
		}
		if nv.Kind == yaml.SequenceNode {
			nv.Style |= old.Style & yaml.FlowStyle
		}
		c.value = &nv
		text, err := renderKey(c.key, c.value, strings.Repeat(" ", root.Column-1), eol)
		if err != nil {
			return "", err
		}
		line := y[from:lines[first].stop]
		if a, b, ok := valueSpan(line, k); ok && last == first+1 && strings.Count(text, "\n") == 1 && c.value.Kind == yaml.ScalarNode {
			v, err := renderKey("k", c.value, "", "")
			if err != nil {
				return "", err
			}
			v = strings.TrimPrefix(v, "k: ")
			if line[a-1] == ':' {
				v = " " + v
			}
			edits = append(edits, edit{from + a, from + b, v})
			continue
		}
		if lines[last-1].stop == lines[last-1].end { // no line ending there
			text = strings.TrimSuffix(text, eol)
		}
		edits = append(edits, edit{from, to, text})
	}
	if top != "" || bottom != "" {
		head, tail := len(y), len(y)
		if root != nil && len(root.Content) > 0 {
			head = lines[root.Content[0].Line-1].start
			_, last := keyLines(root, len(root.Content)-2, lines)
			tail = lines[last-1].end
		}
		if bottom != "" {
			edits = append(edits, edit{tail, tail, bottom})
		}
		if top != "" {
			edits = append(edits, edit{head, head, top})
		}
	}
	slices.SortStableFunc(edits, func(a, b edit) int { return b.from - a.from })
	out := y
	for _, e := range edits {
		out = out[:e.from] + e.text + out[e.to:]
	}
	if !onlyChanged(root, out, changes) {
		return "", ErrHeader
	}
	return out, nil
}

// onlyChanged checks the result: the keys of changes hold their values and
// every other key is there, in order, with the value it had.
func onlyChanged(before *yaml.Node, text string, changes []headerChange) bool {
	after, err := headerRoot(text)
	if err != nil {
		return false
	}
	touched := map[string]bool{}
	for _, c := range changes {
		i := find(after, c.key)
		if c.present && find(before, c.key) < 0 {
			continue
		}
		touched[c.key] = true
		if (c.value == nil) != (i < 0) || i >= 0 && !sameValue(after.Content[i+1], c.value) {
			return false
		}
	}
	rest := func(r *yaml.Node) (out []*yaml.Node) {
		if r != nil {
			for i := 0; i < len(r.Content); i += 2 {
				if !touched[r.Content[i].Value] {
					out = append(out, r.Content[i], r.Content[i+1])
				}
			}
		}
		return out
	}
	return slices.EqualFunc(rest(before), rest(after), sameNode)
}

func sameNode(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.ShortTag() == b.ShortTag() && a.Value == b.Value && a.Anchor == b.Anchor &&
		slices.EqualFunc(a.Content, b.Content, sameNode)
}

// sameValue reports whether two values mean the same to a reader: a date
// with quotes is that date, `2026-02-16` is that day at midnight UTC.
func sameValue(a, b *yaml.Node) bool {
	for a.Kind == yaml.AliasNode {
		a = a.Alias
	}
	for b.Kind == yaml.AliasNode {
		b = b.Alias
	}
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == yaml.MappingNode {
		if len(a.Content) != len(b.Content) { // in any order
			return false
		}
		for i := 0; i < len(a.Content); i += 2 {
			j := find(b, a.Content[i].Value)
			if j < 0 || !sameValue(a.Content[i+1], b.Content[j+1]) {
				return false
			}
		}
		return true
	}
	if a.Kind != yaml.ScalarNode {
		return slices.EqualFunc(a.Content, b.Content, sameValue)
	}
	if a.Value == b.Value && a.ShortTag() == b.ShortTag() {
		return true
	}
	if x, ok := nodeTime(a); ok {
		y, ok := nodeTime(b)
		return ok && x.Equal(y)
	}
	var x, y any
	if a.Decode(&x) != nil || b.Decode(&y) != nil {
		return false
	}
	return number(x) == number(y)
}

// number makes 1 and 1.0 equal; other scalars stay.
func number(v any) any {
	switch x := v.(type) {
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	}
	return v
}

func nodeTime(n *yaml.Node) (time.Time, bool) {
	if t := n.ShortTag(); t != "!!timestamp" && t != "!!str" {
		return time.Time{}, false
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02"} {
		if t, err := time.Parse(f, n.Value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// renderKey is `key: value` on its own lines.
func renderKey(key string, v *yaml.Node, pad, eol string) (string, error) {
	k := &yaml.Node{}
	_ = k.Encode(key)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{k, v}}); err != nil {
		return "", err
	}
	_ = enc.Close()
	out := strings.TrimSuffix(buf.String(), "\n")
	return pad + strings.ReplaceAll(out, "\n", eol+pad) + eol, nil
}

// keyLines are the lines [first, last) of the i-th key of root (an index in
// Content), without the blank lines and comments before the next key.
func keyLines(root *yaml.Node, i int, lines []yamlLine) (first, last int) {
	first, last = root.Content[i].Line-1, len(lines)
	if i+2 < len(root.Content) {
		last = root.Content[i+2].Line - 1
	}
	last = min(last, len(lines))
	for n := first + 1; n < last; n++ {
		if strings.HasPrefix(lines[n].text, "...") { // the YAML ends here
			last = n
		}
	}
	block := root.Content[i+1].Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0
	for last > first+1 {
		s := lines[last-1].text
		t := strings.TrimSpace(s)
		if t != "" && !strings.HasPrefix(s, "#") && (block || !strings.HasPrefix(t, "#")) {
			break
		}
		last--
	}
	return first, max(last, first+1)
}

// valueSpan is where the value of key k is on its line, when it is a plain
// or quoted scalar (or nothing) that ends there.
func valueSpan(line string, k *yaml.Node) (from, to int, ok bool) {
	at := 0
	for range k.Column - 1 {
		_, n := utf8.DecodeRuneInString(line[at:])
		at += n
	}
	rest := line[at:]
	switch {
	case k.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0:
		n := quotedEnd(rest)
		if n < 0 {
			return 0, 0, false
		}
		at += n
	case strings.HasPrefix(rest, k.Value):
		at += len(k.Value)
	default:
		return 0, 0, false
	}
	at += len(line[at:]) - len(strings.TrimLeft(line[at:], " \t"))
	if at >= len(line) || line[at] != ':' {
		return 0, 0, false
	}
	at++
	v := line[at:]
	lead := len(v) - len(strings.TrimLeft(v, " \t"))
	if lead == len(v) || v[lead] == '#' {
		return at, at, true // empty
	}
	at, v = at+lead, v[lead:]
	switch v[0] {
	case '"', '\'':
		n := quotedEnd(v)
		return at, at + n, n > 0
	case '|', '>', '&', '*', '!', '[', '{', '%', '@', '`':
		return 0, 0, false
	}
	n := len(v)
	for i := 1; i < len(v); i++ {
		if v[i] == '#' && (v[i-1] == ' ' || v[i-1] == '\t') {
			n = i
			break
		}
	}
	return at, at + len(strings.TrimRight(v[:n], " \t")), true
}

// quotedEnd is the length of the quoted scalar s starts with, -1 when it
// does not end.
func quotedEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch {
		case s[0] == '"' && s[i] == '\\':
			i++
		case s[i] == s[0]:
			if s[0] == '\'' && i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			return i + 1
		}
	}
	return -1
}

// yamlLine is y[start:end], its line ending from stop on.
type yamlLine struct {
	start, stop, end int
	text             string
}

// yamlLines splits y at the line breaks the YAML parser counts.
func yamlLines(y string) []yamlLine {
	var out []yamlLine
	start := 0
	for i := 0; i < len(y); {
		n := 0
		for _, b := range []string{"\r\n", "\n", "\r", "\u0085", "\u2028", "\u2029"} {
			if strings.HasPrefix(y[i:], b) {
				n = len(b)
				break
			}
		}
		if n == 0 {
			i++
			continue
		}
		out = append(out, yamlLine{start, i, i + n, y[start:i]})
		i += n
		start = i
	}
	if start < len(y) {
		out = append(out, yamlLine{start, len(y), len(y), y[start:]})
	}
	return out
}

// copyHead is head for a copy of the note: id is the copy's own ("" for
// none) and the title its new one; the other changes are lumi's dates. A
// header that cannot be edited is copied as it is, without the id.
func copyHead(head, id, title string, dates ...headerChange) string {
	own := headerChange{key: "id"}
	if id != "" {
		own = setText("id", id)
	}
	if out, err := editHead(head, append(dates, own, setText("title", title))...); err == nil {
		return out
	}
	y, _, ok := splitFrontmatter([]byte(head))
	if !ok {
		return head
	}
	at := strings.IndexByte(head, '\n') + 1
	var out string
	var doc yaml.Node
	if yaml.Unmarshal(y, &doc) == nil && len(doc.Content) > 0 && (doc.Content[0].Style&yaml.FlowStyle != 0 || doc.Content[0].Column > 1) && find(doc.Content[0], "id") >= 0 {
		// {id: a, …}: no line at column 0 to take away, so it is written anew
		r := doc.Content[0]
		for i := find(r, "id"); i >= 0; i = find(r, "id") {
			r.Content = slices.Delete(r.Content, i, i+2)
		}
		b, err := yaml.Marshal(&doc)
		if err != nil {
			return head
		}
		out = string(b)
	} else {
		// not valid YAML: the id line of the outer level, which is where the
		// first key is (a nested id is someone else's)
		pad, seen := "", false
		for _, l := range strings.SplitAfter(string(y), "\n") {
			t := strings.TrimLeft(l, " \t")
			if !seen && strings.TrimSpace(t) != "" && t[0] != '#' {
				pad, seen = l[:len(l)-len(t)], true
			}
			k, _, ok := strings.Cut(l, ":")
			k = strings.TrimRight(k, " \t")
			if !ok || strings.Trim(k, `"'`) != "id" && strings.Trim(strings.TrimPrefix(k, pad), `"'`) != "id" {
				out += l
			}
		}
	}
	return head[:at] + out + head[at+len(y):]
}

// MirrorNote writes the server's note to path and reports whether anything
// changed: fm (as RenderFrontmatter returns it), row (MissingFromRow) and
// body. A header that is there keeps its bytes but for the lines of the keys
// that differ; one that is not valid YAML is left alone, and one that cannot
// be edited line by line is replaced. A file without a header gets fm, and
// row with it when fm has no title.
func MirrorNote(path string, fm, row []byte, body string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if head, _ := splitHead(data); head != "" {
		y, _, _ := splitFrontmatter(data)
		merged, ok := mergeHead(head, string(y), string(fm), string(row))
		if !ok && yaml.Unmarshal(y, &map[string]any{}) != nil {
			merged, ok = head, true
		}
		if ok {
			return WriteIfChanged(path, []byte(compose(string(data), merged, body)))
		}
	}
	if r, err := headerRoot(string(fm)); err == nil && r != nil && find(r, "title") < 0 && len(row) > 0 {
		fm = slices.Concat(fm, []byte("\n"), row)
	}
	return WriteIfChanged(path, MarkdownBytes(fm, body))
}

// mergeHead is head (y is its YAML) with the values of fm. The title and
// dates the server's header lacks are not removed: where the file has them
// (lumi fills them in for a new file) they take the values of row.
func mergeHead(head, y, fm, row string) (string, bool) {
	want, err := headerRoot(fm + "\n") // a block scalar at the end needs it
	if err != nil || want == nil {
		return "", false
	}
	known, err := headerRoot(row)
	if err != nil {
		return "", false
	}
	have, err := headerRoot(y)
	if err != nil {
		return "", false
	}
	var changes []headerChange
	for i := 0; i < len(want.Content); i += 2 {
		changes = append(changes, headerChange{key: want.Content[i].Value, value: want.Content[i+1]})
	}
	if have != nil {
		for i := 0; i < len(have.Content); i += 2 {
			k := have.Content[i].Value
			if find(want, k) >= 0 {
				continue
			}
			if j := find(known, k); j >= 0 {
				changes = append(changes, headerChange{key: k, value: known.Content[j+1]})
			} else if k != "title" && k != "created_at" && k != "updated_at" {
				changes = append(changes, headerChange{key: k})
			}
		}
	}
	out, err := editHead(head, changes...)
	return out, err == nil
}

// OtherHeader reports whether the header head says something else than the
// server's (fm and row, see MirrorNote): another value, or a key that only one of
// them has. The id, and the time of the last change, are not compared; the title
// and dates the server's lacks stay as they are. A note without a header has
// nothing to lose.
func OtherHeader(head string, fm, row []byte) bool {
	if head == "" {
		return false
	}
	y, _, _ := splitFrontmatter([]byte(head))
	have, err := headerRoot(string(y))
	want, werr := headerRoot(string(fm) + "\n")
	known, kerr := headerRoot(string(row))
	if err != nil || werr != nil || kerr != nil {
		return true
	}
	skip := func(k string) bool { return k == "id" || k == "updated_at" }
	if have != nil {
		for i := 0; i < len(have.Content); i += 2 {
			k := have.Content[i].Value
			from, j := want, find(want, k)
			if j < 0 {
				from, j = known, find(known, k)
			}
			switch {
			case skip(k):
			case j < 0 && k != "title" && k != "created_at", j >= 0 && !sameValue(have.Content[i+1], from.Content[j+1]):
				return true
			}
		}
	}
	if want != nil {
		for i := 0; i < len(want.Content); i += 2 {
			if k := want.Content[i].Value; !skip(k) && find(have, k) < 0 {
				return true
			}
		}
	}
	return false
}

// HeaderCreated is the created_at line of n's header. Only a time with a zone
// (RFC 3339) counts: any other is a different moment on another device.
func HeaderCreated(n *domain.Note) (time.Time, bool) {
	y, _, ok := splitFrontmatter([]byte(n.Head))
	if !ok {
		return time.Time{}, false
	}
	r, err := headerRoot(string(y))
	if err != nil {
		return time.Time{}, false
	}
	i := find(r, "created_at")
	if i < 0 || r.Content[i+1].Kind != yaml.ScalarNode {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, r.Content[i+1].Value)
	return t, err == nil
}
