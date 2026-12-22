package ui

// Internal link kind icons in the prose preview (docs/SPEC-CORES-TIPOS.md
// §8.3, TUI): with icons = nerd, the Nerd glyph of the target's kind, in
// the kind's tone, precedes the link text (ink kinds and kinds not yet
// known take the link colour). ASCII and the built-in set add no glyph (a
// bare `#`/`P` before a word reads as markdown). Resolution runs over a
// cached path index of the book plus the kind index (kindAndMeta); a
// render never parses the target note's body.

import (
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"golang.org/x/text/unicode/norm"

	gast "github.com/yuin/goldmark/ast"

	"github.com/vinizap/lumi/tui-client/kindstyle"
)

// linkIconer resolves the links of one note (from) in one book (root).
type linkIconer struct {
	root, from string // absolute
	fromRel    string
}

// newLinkIconer is nil (no icons) unless icons = nerd and the note sits in
// a book.
func newLinkIconer(root, from string) *linkIconer {
	if iconSet.Load() != iconsNerd || from == "" {
		return nil
	}
	if root == "" {
		root, _ = kindBookRoot.Load().(string)
	}
	if root == "" {
		return nil
	}
	rel, ok := kindstyle.Rel(filepath.ToSlash(root), filepath.ToSlash(from))
	if !ok {
		return nil
	}
	return &linkIconer{root: root, from: from, fromRel: rel}
}

// cacheKey separates renders with icons (per note and index version).
func (l *linkIconer) cacheKey() string {
	if l == nil {
		return ""
	}
	return "\x00li\x00" + l.from + "\x00" + strconv.FormatUint(bookIndexOf(l.root).gen, 10)
}

// icon is the run(s) to draw before a link: the glyph and a space, or none.
// target is a wikilink's `name#heading` or a markdown link's href.
func (l *linkIconer) icon(pal *prosePalette, wiki bool, target string, st pstyle) []prun {
	if l == nil {
		return nil
	}
	li := l.decide(wiki, target)
	if li == nil {
		return nil
	}
	return []prun{{text: iconGlyph(li.Icon), st: st.merge(linkTone(pal, li.Tone)), glue: true}, {text: " ", st: st}}
}

func (l *linkIconer) decide(wiki bool, target string) *kindstyle.LinkIcon {
	ix := bookIndexOf(l.root)
	var link kindstyle.Link
	var res *kindstyle.Resolution
	if wiki {
		name, heading, _ := strings.Cut(target, "#")
		name = strings.TrimSpace(name)
		link = kindstyle.Link{T: "wikilink", Target: name, Heading: heading}
		if name == "" {
			return nil
		}
		res = ix.resolveWiki(norm.NFC.String(name))
	} else {
		link = kindstyle.Link{T: "link", Href: target}
		res = ix.resolveHref(l.fromRel, target)
	}
	item := func(rel string) (kindstyle.Item, bool) {
		if ix.dirs[rel] {
			return kindstyle.Item{Path: rel, IsDir: true}, true
		}
		abs := filepath.Join(l.root, filepath.FromSlash(rel))
		var meta kindstyle.Meta
		k := kindMarkdown
		if low := strings.ToLower(rel); strings.HasSuffix(low, ".md") || strings.HasSuffix(low, ".canvas") {
			k, meta = kindAndMeta(abs)
		}
		return kindstyle.Item{Path: rel, Meta: boardMeta(meta, k)}, true
	}
	return kindstyle.LinkIconFor(l.fromRel, link, res, item, kindBook(l.root), kindstyle.LinkSettings{LinkKindIconsOff: linkKindIconsOff.Load(), KindTonesOff: kindTonesOff.Load()})
}

// linkTone is the prose style of a link icon tone ("link": the link colour).
func linkTone(pal *prosePalette, tone string) pstyle {
	if tone == "link" {
		p := pal.link
		p.under = false
		return p
	}
	if pal.mono {
		switch kindstyle.NoColorAttr(tone) {
		case "dim":
			return pstyle{faint: true}
		case "bold":
			return pstyle{bold: true}
		}
		return pstyle{}
	}
	_, strong := kindstyle.Strong(tone)
	p := pstyle{bold: strong}
	if tone == "ink" {
		return p
	}
	if colorProfile() == termenv.ANSI {
		if n := kindstyle.ANSI16(tone); n >= 0 {
			p.fg = lipgloss.Color(strconv.Itoa(n))
		}
		return p
	}
	p.fg = pal.theme.Tone(tone)
	return p
}

// boardMeta drops kanban-plugin unless the note opens as a board (the
// opener reads only board / basic, ops.IsKanbanText).
func boardMeta(meta kindstyle.Meta, k noteKind) kindstyle.Meta {
	if _, ok := meta["kanban-plugin"]; !ok || k == kindKanban {
		return meta
	}
	m := make(kindstyle.Meta, len(meta))
	for key, v := range meta {
		if key != "kanban-plugin" {
			m[key] = v
		}
	}
	return m
}

// --- the book's path index ------------------------------------------------

type bookIndex struct {
	built time.Time
	gen   uint64
	files []string // book-relative, NFC, sorted by walk order
	set   map[string]bool
	dirs  map[string]bool
}

var (
	bookIndexMu  sync.Mutex
	bookIndexes  = map[string]*bookIndex{}
	bookIndexGen uint64
)

// bookIndexFresh is how long a walked index is trusted.
const bookIndexFresh = 3 * time.Second

// bookIndexOf is the cached path index of a book (dot folders skipped).
func bookIndexOf(root string) *bookIndex {
	bookIndexMu.Lock()
	defer bookIndexMu.Unlock()
	if ix, ok := bookIndexes[root]; ok && time.Since(ix.built) < bookIndexFresh {
		return ix
	}
	ix := &bookIndex{built: time.Now(), set: map[string]bool{}, dirs: map[string]bool{}}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil
		}
		rel = norm.NFC.String(filepath.ToSlash(rel))
		if d.IsDir() {
			ix.dirs[rel] = true
			return nil
		}
		if lostRel(root, rel) {
			return nil // no longer visible to this account: links read unresolved (§8.5)
		}
		ix.files = append(ix.files, rel)
		ix.set[rel] = true
		return nil
	})
	old, had := bookIndexes[root]
	if had && sameIndex(old, ix) {
		ix.gen = old.gen
	} else {
		bookIndexGen++
		ix.gen = bookIndexGen
	}
	bookIndexes[root] = ix
	return ix
}

func sameIndex(a, b *bookIndex) bool {
	if len(a.files) != len(b.files) || len(a.dirs) != len(b.dirs) {
		return false
	}
	for i := range a.files {
		if a.files[i] != b.files[i] {
			return false
		}
	}
	return true
}

// resolveWiki matches a wikilink name by shortest path (SPEC-LFM §3.7):
// the path itself, with .md, or as the last segments of a path.
func (ix *bookIndex) resolveWiki(name string) *kindstyle.Resolution {
	var hits []string
	for _, f := range ix.files {
		bare := strings.TrimSuffix(f, ".md")
		if f == name || bare == name || strings.HasSuffix(f, "/"+name) || strings.HasSuffix(bare, "/"+name) {
			hits = append(hits, f)
		}
	}
	if len(hits) == 0 {
		return nil
	}
	best := hits[0]
	for _, h := range hits[1:] {
		if len(h) < len(best) {
			best = h
		}
	}
	return &kindstyle.Resolution{Path: best, Ambiguous: len(hits) > 1}
}

// resolveHref resolves a markdown link exactly, relative to the note.
func (ix *bookIndex) resolveHref(fromRel, href string) *kindstyle.Resolution {
	h := href
	if i := strings.IndexAny(h, "#?"); i >= 0 {
		h = h[:i]
	}
	if h == "" {
		return &kindstyle.Resolution{Path: fromRel}
	}
	if dec, err := url.PathUnescape(h); err == nil {
		h = dec
	}
	var p string
	if strings.HasPrefix(h, "/") {
		p = path.Clean(strings.TrimPrefix(h, "/"))
	} else {
		p = path.Clean(path.Join(path.Dir(fromRel), h))
	}
	if p == ".." || strings.HasPrefix(p, "../") {
		return nil
	}
	p = norm.NFC.String(p)
	if ix.set[p] || ix.dirs[p] {
		return &kindstyle.Resolution{Path: p}
	}
	return nil
}

// imageOnly reports a link whose content is only images (§8.1: no icon).
func imageOnly(n gast.Node) bool {
	if n.FirstChild() == nil {
		return false
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if _, ok := c.(*gast.Image); !ok {
			return false
		}
	}
	return true
}
