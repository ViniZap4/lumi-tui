package ui

// Colours and styles by kind on the TUI (docs/SPEC-CORES-TIPOS.md §2, §4–§6,
// wave CT2): every icon cell takes the tone of its item's kind (issues by
// type, folders by their book style), resolved through the active theme.
// Only the icon is toned; names stay ink. A 16-colour terminal gets the §2
// ANSI column, NO_COLOR gets no colour (muted dim, -strong bold) and the
// icon shapes still tell the kinds apart. The kind index for local books is
// the frontmatter subset read with the note (readItem) or by the cached
// kindOf probe; a render never parses a file.

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"gopkg.in/yaml.v3"

	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/kindstyle"
	"github.com/vinizap/lumi/tui-client/theme"
)

// toneStyle is the lipgloss style of a tone token for an icon cell.
func toneStyle(tone string) lipgloss.Style {
	st := lipgloss.NewStyle()
	_, strong := kindstyle.Strong(tone)
	if mono {
		switch kindstyle.NoColorAttr(tone) {
		case "dim":
			return st.Faint(true)
		case "bold":
			return st.Bold(true)
		}
		return st
	}
	if strong {
		st = st.Bold(true)
	}
	if tone == "ink" || tone == "" || !kindstyle.ValidTone(tone) {
		return st
	}
	if colorProfile() == termenv.ANSI {
		if n := kindstyle.ANSI16(tone); n >= 0 {
			return st.Foreground(lipgloss.Color(strconv.Itoa(n)))
		}
		return st
	}
	if c := theme.Tone(tone); c != "" {
		st = st.Foreground(c)
	}
	return st
}

var kindTonesOff, linkKindIconsOff atomic.Bool

// setKindStyleToggles applies appearance.kind-tones and
// appearance.link-kind-icons (SPEC-CORES-TIPOS).
func setKindStyleToggles(cfg *config.Config) {
	kindTonesOff.Store(!cfg.KindTones)
	linkKindIconsOff.Store(!cfg.LinkKindIcons)
}

// toned renders s (an icon cell) in tone.
func toned(tone, s string) string {
	if s == "" {
		return s
	}
	return toneStyle(tone).Render(s)
}

// iconFor is the glyph of a style in the active icon set (no padding):
// Nerd glyph, ASCII form, or with icons=auto the built-in kind glyphs
// (▤ note, ▥ board, ◈ canvas, ▸ folder) and the ASCII form of the kinds
// that have no built-in glyph, so shapes always differ by kind.
func iconFor(st kindstyle.Style) string {
	if iconsExplicit() {
		return iconGlyph(st.Icon)
	}
	switch st.Kind {
	case "folder":
		return "▸"
	case "folder.restricted":
		return "▣" // the built-in lock: a closed folder
	case "note", "":
		return kindMarkdown.glyph()
	case "board":
		return kindKanban.glyph()
	case "canvas":
		return kindCanvas.glyph()
	}
	return asciiIcon(st.Icon)
}

// kindIcon is the toned glyph of a style.
func kindIcon(st kindstyle.Style) string {
	if kindTonesOff.Load() {
		return iconFor(st)
	}
	return toned(st.Tone, iconFor(st))
}

// --- the kind index (local books) -----------------------------------------

// kindBookRoot is the book root the explorer is in (set each frame).
var kindBookRoot atomic.Value // string

func setKindRoot(root string) {
	if v, _ := kindBookRoot.Load().(string); v != root {
		kindBookRoot.Store(root)
	}
}

// metaKeys are the frontmatter keys of the kind index (§3.1).
var metaKeys = []string{"lumi", "type", "scope", "lumi-view", "kanban-plugin", "overview"}

// kindMetaOf parses the kind-index subset of a note's frontmatter from its
// head (nil without frontmatter). String values over 64 bytes are absent.
func kindMetaOf(data []byte) kindstyle.Meta {
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	if !bytes.HasPrefix(data, []byte("---\n")) && !bytes.HasPrefix(data, []byte("---\r\n")) {
		return nil
	}
	rest := data[bytes.IndexByte(data, '\n')+1:]
	end := -1
	for off := 0; off < len(rest); {
		nl := bytes.IndexByte(rest[off:], '\n')
		line := rest[off:]
		if nl >= 0 {
			line = rest[off : off+nl]
		}
		if t := bytes.TrimRight(line, "\r \t"); bytes.Equal(t, []byte("---")) || bytes.Equal(t, []byte("...")) {
			end = off
			break
		}
		if nl < 0 {
			break
		}
		off += nl + 1
	}
	if end < 0 {
		return nil
	}
	var fm map[string]any
	if yaml.Unmarshal(rest[:end], &fm) != nil || len(fm) == 0 {
		return nil
	}
	var out kindstyle.Meta
	for _, k := range metaKeys {
		v, ok := fm[k]
		if !ok {
			continue
		}
		switch x := v.(type) {
		case string:
			if len(x) > 64 {
				continue
			}
		case bool:
		default:
			continue
		}
		if out == nil {
			out = kindstyle.Meta{}
		}
		out[k] = v
	}
	return out
}

// bookKindSettings is the kind part of a local book's .lumi/book.yaml.
type bookKindSettings struct {
	Templates struct {
		Folder string `yaml:"folder"`
	} `yaml:"templates"`
	Daily *struct {
		Folder string `yaml:"folder"`
	} `yaml:"daily"`
	IssueTypes []kindstyle.IssueType `yaml:"issue_types"`
	Explorer   struct {
		Folders []map[string]any `yaml:"folders"`
	} `yaml:"explorer"`
}

type bookKindEntry struct {
	mod     time.Time
	checked time.Time
	book    kindstyle.Book
}

var bookKindCache sync.Map // root → bookKindEntry

// kindBook is the kindstyle.Book of a local book root (cached; the file is
// stat'ed at most once a second).
func kindBook(root string) kindstyle.Book {
	if root == "" {
		return kindstyle.Book{}
	}
	now := time.Now()
	prev, had := bookKindCache.Load(root)
	if had && now.Sub(prev.(bookKindEntry).checked) < kindFresh {
		return prev.(bookKindEntry).book
	}
	p := filepath.Join(root, ".lumi", "book.yaml")
	st, err := os.Stat(p)
	if err != nil {
		bookKindCache.Store(root, bookKindEntry{checked: now})
		return kindstyle.Book{}
	}
	if had && prev.(bookKindEntry).mod.Equal(st.ModTime()) {
		e := prev.(bookKindEntry)
		e.checked = now
		bookKindCache.Store(root, e)
		return e.book
	}
	var b kindstyle.Book
	if data, err := os.ReadFile(p); err == nil {
		var y bookKindSettings
		if yaml.Unmarshal(data, &y) == nil {
			b.TemplatesFolder = y.Templates.Folder
			if y.Daily != nil {
				b.DailyFolder = y.Daily.Folder
			}
			if len(y.IssueTypes) > 0 {
				b.IssueTypes = y.IssueTypes
			}
			// read rule: invalid entries are dropped one by one (§7.1)
			for _, e := range y.Explorer.Folders {
				if kindstyle.ValidateFolderStyles([]map[string]any{e}) != "" {
					continue
				}
				f := kindstyle.Folder{}
				f.Path, _ = e["path"].(string)
				f.Tone, _ = e["tone"].(string)
				f.Icon, _ = e["icon"].(string)
				if v, ok := e["inherit"].(bool); ok {
					f.Inherit = &v
				}
				b.Folders = append(b.Folders, f)
			}
		}
	}
	bookKindCache.Store(root, bookKindEntry{mod: st.ModTime(), checked: now, book: b})
	return b
}

// styleOfPath is the kind style of an absolute path in the current book,
// from the cached kind index (kindOf) — no parse at render time beyond the
// cache's own once-a-second freshness check.
func styleOfPath(abs string, isDir bool) kindstyle.Style {
	if isDir {
		return styleFor(abs, true, nil, kindMarkdown)
	}
	k, meta := kindAndMeta(abs)
	return styleFor(abs, false, meta, k)
}

// styleOfItem is styleOfPath for an explorer item (its kind read with it).
func styleOfItem(it Item) kindstyle.Style {
	if it.IsFolder {
		return styleFor(it.Path, true, nil, kindMarkdown)
	}
	if it.kindKnown {
		return styleFor(it.Path, false, it.meta, it.kind)
	}
	return styleOfPath(it.Path, false)
}

func styleFor(abs string, isDir bool, meta kindstyle.Meta, k noteKind) kindstyle.Style {
	root, _ := kindBookRoot.Load().(string)
	rel, ok := kindstyle.Rel(filepath.ToSlash(root), filepath.ToSlash(abs))
	if !ok || root == "" {
		rel = filepath.ToSlash(filepath.Base(abs))
		root = ""
	}
	// The icon follows the view the note opens in (boardMeta).
	meta = boardMeta(meta, k)
	st := kindstyle.KindOf(kindstyle.Item{Path: rel, IsDir: isDir, Meta: meta}, kindFolders(root, kindBook(root)))
	// The Kanban text form (isKanbanText) without frontmatter (§3 rule 7).
	if k == kindKanban && st.Kind == "note" {
		st = kindstyle.Of("board")
	}
	return st
}

// issueTypeStyle is the style of an issue type id in the current book.
func issueTypeStyle(typ string) kindstyle.Style {
	root, _ := kindBookRoot.Load().(string)
	return kindstyle.IssueKind(typ, kindBook(root).IssueTypes)
}
