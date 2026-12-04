package ui

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// The prose parser: goldmark (CommonMark 0.31 + GFM tables,
// strikethrough, extended autolinks and task items) plus the LFM inline
// forms it lacks: [[wikilinks]] / inline ![[embeds]] (§3.7), ==mark==
// (§3.5) and #tags (§3.8). Callouts, footnotes, block embeds, block ids
// and task statuses are handled around it (prose.go, taskstatus.go,
// transclusion.go). A goldmark parser is safe for concurrent use.

var mdParser = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify, extension.TaskList),
	goldmark.WithParserOptions(parser.WithInlineParsers(
		util.Prioritized(wikiParser{}, 199),
		util.Prioritized(markParser{}, 500),
		util.Prioritized(tagParser{}, 999),
	)),
).Parser()

func parseMD(src []byte) gast.Node { return mdParser.Parse(text.NewReader(src)) }

// --- [[wikilinks]] -------------------------------------------------------

var kindWiki = gast.NewNodeKind("LumiWiki")

type wikiNode struct {
	gast.BaseInline
	embed                  bool
	target, heading, alias string
	raw                    string // the inner text (for embed captions)
}

func (n *wikiNode) Kind() gast.NodeKind           { return kindWiki }
func (n *wikiNode) Dump(source []byte, level int) { gast.DumpHelper(n, source, level, nil, nil) }
func (n *wikiNode) display() string {
	if n.alias != "" {
		return n.alias
	}
	switch {
	case n.target == "":
		return n.heading
	case n.heading != "":
		return n.target + " › " + n.heading
	}
	return n.target
}

type wikiParser struct{}

func (wikiParser) Trigger() []byte { return []byte{'[', '!'} }

func (wikiParser) Parse(parent gast.Node, block text.Reader, pc parser.Context) gast.Node {
	line, _ := block.PeekLine()
	embed := false
	if len(line) > 0 && line[0] == '!' {
		embed = true
		line = line[1:]
	}
	if len(line) < 4 || line[0] != '[' || line[1] != '[' {
		return nil
	}
	end := strings.Index(string(line[2:]), "]]")
	if end < 0 {
		return nil
	}
	inner := string(line[2 : 2+end])
	if strings.Contains(inner, "[[") || strings.TrimSpace(inner) == "" {
		return nil
	}
	n := &wikiNode{embed: embed, raw: inner}
	fields := splitPipes(inner)
	n.target = fields[0]
	if embed && len(fields) > 1 {
		fields = fields[:1+len(paramFree(fields[1:]))]
	}
	if len(fields) > 1 {
		n.alias = strings.TrimSpace(strings.Join(fields[1:], "|"))
	}
	if i := strings.IndexByte(n.target, '#'); i >= 0 {
		n.target, n.heading = n.target[:i], strings.TrimSpace(n.target[i+1:])
	}
	n.target = strings.TrimSpace(n.target)
	if n.target == "" && n.heading == "" {
		return nil
	}
	adv := 2 + end + 2
	if embed {
		adv++
	}
	block.Advance(adv)
	return n
}

// splitPipes splits at every | not preceded by a backslash (\| reads |).
func splitPipes(s string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if s[i] == '|' {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	return append(out, cur.String())
}

var (
	reEmbedSize  = regexp.MustCompile(`^[0-9]+%?(x[0-9]+%?)?$`)
	reEmbedAlign = regexp.MustCompile(`(?i)^(left|center|right)$`)
)

// paramFree drops the trailing parameter run (size / alignment, LFM
// §3.14) from an embed's fields.
func paramFree(fields []string) []string {
	size, align := false, false
	k := len(fields)
	for k > 0 {
		f := strings.Trim(fields[k-1], " \t")
		switch {
		case !size && reEmbedSize.MatchString(f):
			size = true
		case !align && reEmbedAlign.MatchString(f):
			align = true
		default:
			return fields[:k]
		}
		k--
	}
	return fields[:k]
}

// --- ==mark== -------------------------------------------------------------

var kindMark = gast.NewNodeKind("LumiMark")

type markNode struct{ gast.BaseInline }

func (n *markNode) Kind() gast.NodeKind           { return kindMark }
func (n *markNode) Dump(source []byte, level int) { gast.DumpHelper(n, source, level, nil, nil) }

type markDelim struct{}

func (markDelim) IsDelimiter(b byte) bool { return b == '=' }
func (markDelim) CanOpenCloser(opener, closer *parser.Delimiter) bool {
	return opener.Char == closer.Char
}
func (markDelim) OnMatch(consumes int) gast.Node { return &markNode{} }

type markParser struct{}

func (markParser) Trigger() []byte { return []byte{'='} }

func (markParser) Parse(parent gast.Node, block text.Reader, pc parser.Context) gast.Node {
	before := block.PrecendingCharacter()
	line, segment := block.PeekLine()
	node := parser.ScanDelimiter(line, before, 2, markDelim{})
	if node == nil || node.OriginalLength != 2 || before == '=' {
		return nil
	}
	node.Segment = segment.WithStop(segment.Start + node.OriginalLength)
	block.Advance(node.OriginalLength)
	pc.PushDelimiter(node)
	return node
}

func (markParser) CloseBlock(parent gast.Node, pc parser.Context) {}

// --- #tags ----------------------------------------------------------------

var kindTag = gast.NewNodeKind("LumiTag")

type tagNode struct {
	gast.BaseInline
	name string
}

func (n *tagNode) Kind() gast.NodeKind           { return kindTag }
func (n *tagNode) Dump(source []byte, level int) { gast.DumpHelper(n, source, level, nil, nil) }

type tagParser struct{}

func (tagParser) Trigger() []byte { return []byte{'#'} }

func tagRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }

func (tagParser) Parse(parent gast.Node, block text.Reader, pc parser.Context) gast.Node {
	before := block.PrecendingCharacter()
	if !(before == '\n' || before == '(' || unicode.IsSpace(before)) {
		return nil
	}
	line, _ := block.PeekLine()
	i := 1
	digitsOnly := true
	for i < len(line) {
		r, n := utf8.DecodeRune(line[i:])
		ok := tagRune(r) || (i > 1 && (r == '/' || r == '-'))
		if !ok {
			break
		}
		if !unicode.IsDigit(r) {
			digitsOnly = false
		}
		i += n
	}
	if i == 1 || digitsOnly {
		return nil
	}
	if r, _ := utf8.DecodeRune(line[1:]); !tagRune(r) {
		return nil
	}
	block.Advance(i)
	return &tagNode{name: string(line[1:i])}
}
