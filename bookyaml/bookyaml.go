// Package bookyaml is the one writer of a local book's settings,
// <book>/.lumi/book.yaml. People and other clients edit that file too, so a
// change here is made in the text: only the lines it is about change, and
// every other byte (comments, order, line endings, keys this version does
// not know) stays.
//
// What cannot be changed safely is refused and the file is left as it is:
// one that cannot be read or parsed or is read-only, a section with an
// anchor, an alias or a tag, a list written on one line, or something else
// than expected. The new text is parsed before it replaces
// the old one and has to say exactly what was asked, and nothing else.
package bookyaml

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Path is <root>/.lumi/book.yaml.
func Path(root string) string { return filepath.Join(root, ".lumi", "book.yaml") }

// RefusedError: Section is written in a way lumi does not edit.
type RefusedError struct{ Section string }

func (e *RefusedError) Error() string {
	return ".lumi/book.yaml: " + e.Section + " is written in a way lumi does not edit; the file was not changed"
}

// UnreadableError: the file is there and cannot be read or parsed.
type UnreadableError struct{ Err error }

func (e *UnreadableError) Error() string { return ".lumi/book.yaml cannot be read: " + e.Err.Error() }
func (e *UnreadableError) Unwrap() error { return e.Err }

// ErrReadOnly: the person made the file read-only.
var ErrReadOnly = errors.New(".lumi/book.yaml is read-only")

// ErrNoBook: the book's folder is not there (deleted, or on a disk that is
// not mounted). It is not made again.
var ErrNoBook = errors.New("the book's folder does not exist")

// ErrBusy: the file kept changing while it was being written.
var ErrBusy = errors.New(".lumi/book.yaml keeps changing")

// Message is err in the interface language.
func Message(err error) string {
	var r *RefusedError
	var u *UnreadableError
	switch {
	case errors.As(err, &r):
		return i18n.T(i18n.BookYamlRefused, r.Section)
	case errors.As(err, &u):
		return i18n.T(i18n.BookYamlUnreadable, u.Err.Error())
	case errors.Is(err, ErrReadOnly):
		return i18n.T(i18n.BookYamlReadOnly)
	case errors.Is(err, ErrNoBook):
		return i18n.T(i18n.BookYamlNoBook)
	case errors.Is(err, ErrBusy):
		return i18n.T(i18n.BookYamlBusy)
	}
	return err.Error()
}

// How long a change waits for another program to finish its own.
const (
	WaitUI      = 200 * time.Millisecond // the interface stands still meanwhile
	WaitCommand = 2 * time.Second
)

// SetScalar sets section.key to what fn makes of its value now (nil when
// absent): a string or an int. fn returning nil leaves the file alone.
func SetScalar(root, section, key string, wait time.Duration, fn func(old any) any) error {
	return edit(root, wait, false, setScalar(section, key, fn))
}

// CanSetScalar is SetScalar without the write: the error it would give.
func CanSetScalar(root, section, key string, v any) error {
	return edit(root, 0, true, setScalar(section, key, func(any) any { return v }))
}

func setScalar(section, key string, fn func(old any) any) func(d *doc) (*doc, error) {
	return func(d *doc) (*doc, error) {
		v := fn(get(get(d.tree, section), key))
		if v == nil {
			return d, nil
		}
		refused := &RefusedError{section}
		text, err := scalarText(v)
		if err != nil {
			return nil, refused
		}
		sk, sv := find(d.top, section)
		inline := sk != nil && !marked(sk) && !marked(sv) && sv.Kind == yaml.MappingNode && sv.Style&yaml.FlowStyle != 0
		if !inline || d.top.Style&yaml.FlowStyle != 0 {
			if sk, sv, err = d.block(d.top, section, yaml.MappingNode); err != nil {
				return nil, err
			}
		}
		var next string
		if _, old := find(sv, key); inline && old == nil { // {…} or {}
			at := d.off(sv) + 1
			if len(sv.Content) > 0 {
				text += ", "
			}
			next = splice(d.text, at, at, key+": "+text)
		} else if sk == nil {
			next = d.appendTop(section+":", "  "+key+": "+text)
		} else if _, old := find(sv, key); old == nil {
			next = d.insertAfter(d.off(sk), d.childIndent(sk, sv)+key+": "+text)
		} else if next, err = d.setValue(sv, key, text); err != nil {
			return nil, refused
		}
		return d.checked(next, section, key, v)
	}
}

// KV is one key of a list entry; a nil V removes the key.
type KV struct {
	K string
	V any // string, bool or int
}

// Edit changes one entry of a list, by its index in the list as read.
type Edit struct {
	Index  int
	Remove bool
	Set    []KV
}

// Apply is what edits and then the new entries make of list. The entries
// it does not touch are the same values.
func Apply(list []any, edits []Edit, add [][]KV) []any {
	by := map[int]Edit{}
	for _, e := range edits {
		by[e.Index] = e
	}
	out := make([]any, 0, len(list)+len(add))
	for i, v := range list {
		e, hit := by[i]
		if hit && e.Remove {
			continue
		}
		if m, ok := v.(map[string]any); ok && hit {
			c := make(map[string]any, len(m))
			for k, x := range m {
				c[k] = x
			}
			for _, kv := range e.Set {
				if kv.V == nil {
					delete(c, kv.K)
				} else {
					c[kv.K] = kv.V
				}
			}
			v = c
		}
		out = append(out, v)
	}
	for _, kvs := range add {
		m := map[string]any{}
		for _, kv := range kvs {
			m[kv.K] = kv.V
		}
		out = append(out, m)
	}
	return out
}

// EditList changes entries of the list section.key: fn gets the list as it
// is in the file now. Returns the list as stored. An empty list goes, and
// so does a section that held nothing else.
func EditList(root, section, key string, wait time.Duration, fn func(list []any) ([]Edit, [][]KV, error)) ([]any, error) {
	var stored []any
	err := edit(root, wait, false, func(d *doc) (*doc, error) {
		name := section + "." + key
		cur := get(get(d.tree, section), key)
		list, ok := cur.([]any)
		if !ok && cur != nil {
			return nil, &RefusedError{name}
		}
		edits, add, err := fn(list)
		if err != nil {
			return nil, err
		}
		stored = Apply(list, edits, add)
		if len(edits) == 0 && len(add) == 0 {
			return d, nil
		}
		next, err := d.editList(section, key, edits, add)
		if err != nil {
			return nil, err
		}
		var want any
		if len(stored) > 0 {
			want = stored
		}
		return d.checked(next, section, key, want)
	})
	if err != nil {
		return nil, err
	}
	return stored, nil
}

func (d *doc) editList(section, key string, edits []Edit, add [][]KV) (string, error) {
	refused := &RefusedError{section + "." + key}
	sk, sv, err := d.block(d.top, section, yaml.MappingNode)
	if err != nil {
		return "", err
	}
	lines := make([]string, len(add))
	for i, kvs := range add {
		if lines[i], err = entryText(kvs); err != nil {
			return "", refused
		}
	}
	if sk == nil {
		return d.appendTop(append([]string{section + ":", "  " + key + ":"}, indent("    ", lines)...)...), nil
	}
	lk, lv, err := d.block(sv, key, yaml.SequenceNode)
	if err != nil {
		return "", refused
	}
	if lk == nil {
		in := d.childIndent(sk, sv)
		return d.insertAfter(d.off(sk), append([]string{in + key + ":"}, indent(in+"  ", lines)...)...), nil
	}
	if lv == nil {
		return d.insertAfter(d.off(lk), indent(strings.Repeat(" ", lk.Column+1), lines)...), nil
	}
	dash, end, err := d.entries(lv)
	if err != nil {
		return "", refused
	}
	// from the last to the first, so that the offsets stay right
	text := d.text
	if len(lines) > 0 {
		text = splice(text, end[len(end)-1], end[len(end)-1], d.asLines(end[len(end)-1], indent(d.text[d.lineStart(dash[0]):dash[0]], lines)))
	}
	left := len(lv.Content) + len(add)
	order := make([]*Edit, len(lv.Content))
	for i := range edits {
		if edits[i].Index < 0 || edits[i].Index >= len(order) {
			return "", refused
		}
		order[edits[i].Index] = &edits[i]
	}
	for i := len(order) - 1; i >= 0; i-- {
		switch e := order[i]; {
		case e == nil:
		case e.Remove:
			left--
			text = splice(text, d.lineStart(dash[i]), end[i], "")
		default:
			part, err := d.editEntry(lv.Content[i], end[i], e.Set)
			if err != nil {
				return "", refused
			}
			a := d.lineStart(dash[i])
			text = splice(text, a, end[i], part)
		}
	}
	if left > 0 {
		return text, nil
	}
	// nothing left: the key goes, and the section with it when it was the
	// only one; a line with a comment stays
	for _, k := range []*yaml.Node{lk, sk} {
		a := d.lineStart(d.off(k))
		if k == sk && len(sv.Content) > 2 {
			break
		}
		b := d.nextLine(a)
		if strings.Contains(d.text[a:b], "#") {
			break
		}
		text = splice(text, a, b, "")
	}
	return text, nil
}

// editEntry is the text of one entry (its whole lines) with set applied.
func (d *doc) editEntry(e *yaml.Node, end int, set []KV) (string, error) {
	start := d.lineStart(d.off(e))
	if e.Kind != yaml.MappingNode || marked(e) {
		return "", errUnknown
	}
	// each key on a copy of the document, whose nodes are then read again
	cur, node := d, e
	for _, kv := range set {
		var next string
		var err error
		_, old := find(node, kv.K)
		switch {
		case kv.V == nil && old == nil:
			continue
		case kv.V == nil:
			next, err = cur.delKey(node, kv.K)
		default:
			var text string
			if text, err = scalarText(kv.V); err != nil {
				return "", err
			}
			if old != nil {
				next, err = cur.setValue(node, kv.K, text)
			} else {
				next, err = cur.addKey(node, kv.K+": "+text)
			}
		}
		if err != nil {
			return "", err
		}
		end += len(next) - len(cur.text)
		if cur, err = parse(next); err != nil {
			return "", err
		}
		if node = nodeAt(cur.top, e.Line, e.Column); node == nil {
			return "", errUnknown
		}
	}
	return cur.text[start:end], nil
}

var errUnknown = errors.New("not a form this package edits")

// ---- the document ------------------------------------------------------------

type doc struct {
	text  string
	eol   string
	lines []int      // the offset of each line
	top   *yaml.Node // nil for an empty document
	tree  any
}

const bom = "\ufeff"

func parse(text string) (*doc, error) {
	d := &doc{text: text, eol: "\n", lines: []int{0}}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			if len(d.lines) == 1 && i > 0 && text[i-1] == '\r' {
				d.eol = "\r\n"
			}
			d.lines = append(d.lines, i+1)
		}
	}
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(text), &n); err != nil {
		return nil, &UnreadableError{err}
	}
	if err := yaml.Unmarshal([]byte(text), &d.tree); err != nil {
		return nil, &UnreadableError{err}
	}
	if len(n.Content) > 0 && !empty(n.Content[0]) {
		d.top = n.Content[0]
	}
	return d, nil
}

// marked reports an anchor, a tag or an alias: other places may depend on
// the node, or it on them.
func marked(n *yaml.Node) bool {
	return n.Anchor != "" || n.Kind == yaml.AliasNode || n.Style&yaml.TaggedStyle != 0
}

// empty is a key with nothing after it.
func empty(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Value == "" && n.Tag == "!!null" && !marked(n)
}

func find(m *yaml.Node, key string) (k, v *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i], m.Content[i+1]
		}
	}
	return nil, nil
}

// block finds key in the block mapping m. k is nil when it is absent, v is
// nil when it has no value; a value that is not a plain block of the kind
// wanted is refused.
func (d *doc) block(m *yaml.Node, key string, kind yaml.Kind) (k, v *yaml.Node, err error) {
	if m != nil && (m.Kind != yaml.MappingNode || marked(m) || m.Style&yaml.FlowStyle != 0) {
		return nil, nil, &RefusedError{key}
	}
	k, v = find(m, key)
	switch {
	case k == nil || !marked(k) && empty(v):
		return k, nil, nil
	case marked(k) || marked(v) || v.Kind != kind || v.Style&yaml.FlowStyle != 0:
		return nil, nil, &RefusedError{key}
	}
	return k, v, nil
}

// off is where n starts in the text.
func (d *doc) off(n *yaml.Node) int {
	if n.Line < 1 || n.Line > len(d.lines) {
		return len(d.text)
	}
	i := d.lines[n.Line-1]
	if i == 0 && strings.HasPrefix(d.text, bom) {
		i = len(bom)
	}
	for c := 1; c < n.Column && i < len(d.text); c++ {
		_, w := utf8.DecodeRuneInString(d.text[i:])
		i += w
	}
	return i
}

func (d *doc) lineStart(off int) int { return strings.LastIndexByte(d.text[:off], '\n') + 1 }

// nextLine is the start of the line after the one off is on.
func (d *doc) nextLine(off int) int {
	if i := strings.IndexByte(d.text[off:], '\n'); i >= 0 {
		return off + i + 1
	}
	return len(d.text)
}

func splice(s string, a, b int, with string) string { return s[:a] + with + s[b:] }

func indent(in string, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = in + "- " + l
	}
	return out
}

// asLines is lines as text to put at off, the start of a line or the end of
// a file whose last line may not be ended.
func (d *doc) asLines(off int, lines []string) string {
	s := strings.Join(lines, d.eol) + d.eol
	if off > 0 && off == len(d.text) && d.text[off-1] != '\n' && d.text != bom {
		s = d.eol + s
	}
	return s
}

func (d *doc) insertAfter(off int, lines ...string) string {
	at := d.nextLine(off)
	return splice(d.text, at, at, d.asLines(at, lines))
}

// appendTop adds a section at the end of the file.
func (d *doc) appendTop(lines ...string) string {
	if d.top != nil {
		in := strings.Repeat(" ", d.top.Column-1)
		for i := range lines {
			lines[i] = in + lines[i]
		}
	}
	return d.text + d.asLines(len(d.text), lines)
}

// childIndent is the indentation of the keys of the section k: v.
func (d *doc) childIndent(k, v *yaml.Node) string {
	if v != nil && len(v.Content) > 0 {
		return strings.Repeat(" ", v.Content[0].Column-1)
	}
	return strings.Repeat(" ", k.Column+1)
}

// tokenEnd is where the scalar n ends (plain or quoted, not a block).
func (d *doc) tokenEnd(n *yaml.Node) (int, error) {
	a := d.off(n)
	rest := d.text[a:]
	if n.Kind != yaml.ScalarNode || marked(n) {
		return 0, errUnknown
	}
	switch {
	case n.Style&yaml.DoubleQuotedStyle != 0 && strings.HasPrefix(rest, `"`):
		for i := 1; i < len(rest); i++ {
			if rest[i] == '\\' {
				i++
			} else if rest[i] == '"' {
				return a + i + 1, nil
			}
		}
	case n.Style&yaml.SingleQuotedStyle != 0 && strings.HasPrefix(rest, "'"):
		for i := 1; i < len(rest); i++ {
			if rest[i] == '\'' {
				if i+1 < len(rest) && rest[i+1] == '\'' {
					i++
					continue
				}
				return a + i + 1, nil
			}
		}
	case n.Style == 0 && strings.HasPrefix(rest, n.Value):
		return a + len(n.Value), nil
	}
	return 0, errUnknown
}

// setValue replaces the value of key in m, which has it.
func (d *doc) setValue(m *yaml.Node, key, text string) (string, error) {
	k, v := find(m, key)
	if empty(v) {
		end, err := d.tokenEnd(k)
		if err != nil {
			return "", err
		}
		if !strings.HasPrefix(d.text[end:], ":") {
			return "", errUnknown
		}
		return splice(d.text, end+1, end+1, " "+text), nil
	}
	end, err := d.tokenEnd(v)
	if err != nil {
		return "", err
	}
	return splice(d.text, d.off(v), end, text), nil
}

// addKey adds a key to the entry m: at its end, or after its path when the
// last value is not a plain one.
func (d *doc) addKey(m *yaml.Node, pair string) (string, error) {
	if len(m.Content) < 2 {
		return "", errUnknown
	}
	end, err := d.tokenEnd(m.Content[len(m.Content)-1])
	if _, p := find(m, "path"); err != nil && p != nil {
		end, err = d.tokenEnd(p)
	}
	if err != nil {
		return "", err
	}
	if m.Style&yaml.FlowStyle != 0 {
		return splice(d.text, end, end, ", "+pair), nil
	}
	at := d.nextLine(end)
	return splice(d.text, at, at, d.asLines(at, []string{strings.Repeat(" ", m.Content[0].Column-1) + pair})), nil
}

// delKey removes key and its value from the entry m, which has it.
func (d *doc) delKey(m *yaml.Node, key string) (string, error) {
	i := 0
	for m.Content[i].Value != key {
		i += 2
	}
	k, v := m.Content[i], m.Content[i+1]
	a := d.off(k)
	end, err := d.tokenEnd(v)
	if err != nil {
		return "", err
	}
	if m.Style&yaml.FlowStyle != 0 {
		if i == 0 {
			if len(m.Content) < 3 {
				return "", errUnknown
			}
			return splice(d.text, a, d.off(m.Content[2]), ""), nil
		}
		comma := strings.TrimRight(d.text[:a], " \t\r\n")
		if !strings.HasSuffix(comma, ",") {
			return "", errUnknown
		}
		return splice(d.text, len(comma)-1, end, ""), nil
	}
	if s := d.lineStart(a); strings.TrimSpace(d.text[s:a]) == "" {
		return splice(d.text, s, d.nextLine(end), ""), nil
	}
	// on the line of the dash: the next key takes its place
	if len(m.Content) < 3 || m.Content[2].Line != v.Line+1 {
		return "", errUnknown
	}
	return splice(d.text, a, d.off(m.Content[2]), ""), nil
}

// entries is, for each entry of the block list seq, where its dash is and
// where its lines end. Every entry has to start on the line of its dash.
func (d *doc) entries(seq *yaml.Node) (dash, end []int, err error) {
	for _, e := range seq.Content {
		o := d.off(e)
		s := d.lineStart(o)
		if s == 0 && strings.HasPrefix(d.text, bom) {
			return nil, nil, errUnknown
		}
		in := strings.TrimRight(d.text[s:o], " \t")
		if e.Kind == yaml.AliasNode || !strings.HasSuffix(in, "-") || strings.Trim(in[:len(in)-1], " ") != "" {
			return nil, nil, errUnknown
		}
		col := len(in) - 1
		stop := d.nextLine(o)
		for at := stop; at < len(d.text); {
			nl := d.nextLine(at)
			line := strings.TrimRight(d.text[at:nl], " \t\r\n")
			if line != "" {
				if len(line)-len(strings.TrimLeft(line, " ")) <= col {
					break
				}
				stop = nl
			}
			at = nl
		}
		dash, end = append(dash, s+col), append(end, stop)
	}
	if len(dash) == 0 {
		return nil, nil, errUnknown
	}
	return dash, end, nil
}

func nodeAt(n *yaml.Node, line, col int) *yaml.Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Content {
		if c.Line == line && c.Column == col && c.Kind == yaml.MappingNode {
			return c
		}
		if x := nodeAt(c, line, col); x != nil {
			return x
		}
	}
	return nil
}

// scalarText is v as YAML that is right in a block and between braces.
func scalarText(v any) (string, error) {
	n := &yaml.Node{}
	if err := n.Encode(v); err != nil || n.Kind != yaml.ScalarNode {
		return "", errUnknown
	}
	if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		n.Style = yaml.DoubleQuotedStyle
	}
	b, err := yaml.Marshal(&yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{n}})
	s := strings.TrimSuffix(strings.TrimPrefix(string(b), "["), "]\n")
	if err != nil || strings.Contains(s, "\n") {
		return "", errUnknown
	}
	return s, nil
}

func entryText(kvs []KV) (string, error) {
	parts := make([]string, len(kvs))
	for i, kv := range kvs {
		t, err := scalarText(kv.V)
		if err != nil {
			return "", err
		}
		parts[i] = kv.K + ": " + t
	}
	return "{" + strings.Join(parts, ", ") + "}", nil
}

// ---- the check -----------------------------------------------------------------

func get(tree any, key string) any {
	switch m := tree.(type) {
	case map[string]any:
		return m[key]
	case map[any]any:
		return m[key]
	}
	return nil
}

// checked parses next and compares: section.key holds want (nil: absent)
// and the rest says what it said before.
func (d *doc) checked(next, section, key string, want any) (*doc, error) {
	n, err := parse(next)
	if err != nil {
		return nil, &RefusedError{section}
	}
	if !reflect.DeepEqual(get(get(n.tree, section), key), want) ||
		!reflect.DeepEqual(without(d.tree, section, key), without(n.tree, section, key)) {
		return nil, &RefusedError{section}
	}
	return n, nil
}

// without is a copy of tree less section.key; a section with nothing else
// counts as absent, and so does a document without a key.
func without(tree any, section, key string) map[any]any {
	cp := func(v any) (map[any]any, bool) {
		out := map[any]any{}
		switch m := v.(type) {
		case nil:
		case map[string]any:
			for k, x := range m {
				out[k] = x
			}
		case map[any]any:
			for k, x := range m {
				out[k] = x
			}
		default:
			return nil, false
		}
		return out, true
	}
	out, ok := cp(tree)
	if !ok {
		return map[any]any{"": tree}
	}
	if sec, ok := cp(out[section]); ok {
		delete(sec, key)
		if len(sec) == 0 {
			delete(out, section)
		} else {
			out[section] = sec
		}
	}
	return out
}

// ---- the file --------------------------------------------------------------------

// The lock (the same in the Mac app) is an flock on the book's .lumi
// directory: it adds no file to the book and outlives the replacement of
// book.yaml. It is held from the read to the rename. Editors and older
// versions do not take it, so the file is compared before the rename all
// the same, and where a disk has no flock only that is left.

// mu is one change at a time in this process: an flock taken twice by one
// process would wait for itself, so nothing may call this package from fn.
var mu sync.Mutex

const retryEvery = 10 * time.Millisecond

// edit applies fn to the file as it is on disk and replaces it, starting
// over when somebody else wrote it in between. dry stops before writing.
func edit(root string, wait time.Duration, dry bool, fn func(d *doc) (*doc, error)) error {
	until := time.Now().Add(wait)
	for !mu.TryLock() {
		if !dry && time.Now().After(until) {
			return ErrBusy
		}
		time.Sleep(retryEvery)
	}
	defer mu.Unlock()
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return ErrNoBook
	}
	dir := filepath.Dir(Path(root))
	if !dry {
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			// a book without settings, and nothing to store: no .lumi
			if d, err := parse(""); err != nil {
				return err
			} else if next, err := fn(d); err != nil || next.text == "" {
				return err
			}
			if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
		}
		unlock, err := lockDir(dir, until)
		if err != nil {
			return err
		}
		defer unlock()
	}
	for try := range 5 {
		if try > 0 && !dry && time.Now().After(until) {
			break
		}
		done, err := editOnce(Path(root), dry, fn)
		if done || err != nil {
			return err
		}
	}
	return ErrBusy
}

func read(path string) (data []byte, there bool, err error) {
	data, err = os.ReadFile(path)
	if err == nil {
		return data, true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		if _, lerr := os.Lstat(path); errors.Is(lerr, fs.ErrNotExist) {
			return nil, false, nil
		}
	}
	return nil, true, &UnreadableError{err} // a link to nowhere too
}

func editOnce(path string, dry bool, fn func(d *doc) (*doc, error)) (done bool, err error) {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		path = p // the file a link points to, not the link
	}
	old, there, err := read(path)
	if err != nil {
		return false, err
	}
	d, err := parse(string(old))
	if err != nil {
		return false, err
	}
	next, err := fn(d)
	if err != nil {
		return false, err
	}
	if next.text == d.text {
		return true, nil
	}
	mode := fs.FileMode(0o644)
	if there {
		st, err := os.Stat(path)
		if err != nil {
			return false, err
		}
		// the rename below would replace it all the same
		if mode = st.Mode().Perm(); mode&0o222 == 0 {
			return false, ErrReadOnly
		}
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if errors.Is(err, fs.ErrPermission) {
			return false, ErrReadOnly
		}
		if err != nil {
			return false, err
		}
		_ = f.Close()
	}
	tmp, err := createTemp(filepath.Dir(path), ".book-*.tmp")
	if dry {
		if errors.Is(err, fs.ErrNotExist) { // no .lumi yet: it has to be made
			tmp, err = createTemp(filepath.Dir(filepath.Dir(path)), ".book-*.tmp")
		}
		if err == nil {
			_ = tmp.Close()
			err = os.Remove(tmp.Name())
		}
		return err == nil, err
	}
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(next.text)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, fmt.Errorf(".lumi/book.yaml: %w", err)
	}
	beforeReplace()
	if now, still, err := read(path); err != nil || still != there || !bytes.Equal(now, old) {
		return false, err
	}
	return true, os.Rename(tmp.Name(), path)
}

// createTemp is os.CreateTemp (tests make it fail).
var createTemp = os.CreateTemp

// beforeReplace lets a test write the file at the worst moment.
var beforeReplace = func() {}
