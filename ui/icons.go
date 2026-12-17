package ui

// Per-type icons (docs/SPEC-NAVEGACAO.md §6): one registry maps a type id
// to a Nerd Font (nf-fa) glyph and an ASCII fallback, and every icon takes
// exactly 2 cells in every mode so columns never shift. The set is chosen
// by config `icons`: auto (Nerd Font glyphs only when LUMI_NERD_FONT=1,
// else the built-in kind glyphs), nerd or ascii. Vectors:
// spec/vectors/icons/icons.json.

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/kindstyle"
)

type iconDef struct {
	id    string
	nerd  rune // Font Awesome codepoint
	ascii string
}

// iconRegistry is the table of §6, in its order.
var iconRegistry = []iconDef{
	{"note", 0xf0f6, "#"}, {"note.daily", 0xf274, "d"}, {"note.template", 0xf0c5, "t"},
	{"folder", 0xf07b, "/"}, {"book", 0xf02d, "B"}, {"book.bound", 0xf02d, "B*"}, {"book.mirror", 0xf02d, "B~"},
	{"project", 0xf135, "P"}, {"project.overview", 0xf009, "O"},
	{"issue.epic", 0xf024, "E"}, {"issue.feature", 0xf005, "F"}, {"issue.task", 0xf0ae, "T"},
	{"issue.bug", 0xf188, "!"}, {"issue.chore", 0xf0ad, "c"}, {"issue.unknown", 0xf128, "?"},
	{"cycle", 0xf021, "@"}, {"release", 0xf02b, "r"},
	{"canvas", 0xf0e8, "%"}, {"board", 0xf0db, "K"}, {"view.table", 0xf0ce, "="}, {"view.calendar", 0xf073, "C"},
	{"sheet", 0xf1c3, "S"}, {"slides", 0xf1c4, "s"},
	{"attachment.image", 0xf1c5, "i"}, {"attachment.pdf", 0xf1c1, "p"}, {"attachment.audio", 0xf1c7, "a"},
	{"attachment.video", 0xf1c8, "v"}, {"attachment.archive", 0xf1c6, "z"}, {"attachment.other", 0xf016, "."},
	{"link.external", 0xf08e, "^"}, {"link.note", 0xf0c1, "["},
	{"link.commit", 0xf10c, "*"}, {"link.pr", 0xf126, ">"}, {"link.repo", 0xf1c0, "R"},
}

// attachmentExts maps a lower-case extension to its attachment kind.
var attachmentExts = map[string]string{}

func init() {
	for kind, exts := range map[string][]string{
		"image":   {"png", "jpg", "jpeg", "gif", "webp", "svg", "heic", "avif"},
		"pdf":     {"pdf"},
		"audio":   {"mp3", "m4a", "wav", "ogg", "flac"},
		"video":   {"mp4", "mov", "webm", "mkv"},
		"archive": {"zip", "tar", "gz", "tgz", "7z"},
	} {
		for _, e := range exts {
			attachmentExts[e] = "attachment." + kind
		}
	}
}

// attachmentIconID is the icon id of a file name by extension
// (case-insensitive); an unknown extension is attachment.other.
func attachmentIconID(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if id, ok := attachmentExts[ext]; ok {
		return id
	}
	return "attachment.other"
}

// Icon sets as the code sees them.
const (
	iconsBuiltin = iota // auto without a Nerd Font: the kind glyphs
	iconsNerd
	iconsASCII
)

var iconSet atomic.Int32

// setIcons applies config `icons`: nerd / ascii are explicit; auto picks
// Nerd Font glyphs only with LUMI_NERD_FONT=1 (a terminal cannot be probed).
func setIcons(setting string) {
	switch setting {
	case config.IconsNerd:
		iconSet.Store(iconsNerd)
	case config.IconsASCII:
		iconSet.Store(iconsASCII)
	default:
		if v := os.Getenv("LUMI_NERD_FONT"); v != "" && v != "0" && v != "false" {
			iconSet.Store(iconsNerd)
			return
		}
		iconSet.Store(iconsBuiltin)
	}
}

func iconsExplicit() bool { return iconSet.Load() != iconsBuiltin }

// iconCells is the 2-cell icon of id in the active set: the Nerd glyph and
// a space, or the ASCII form padded to 2 cells ("B*", "# ").
func iconCells(id string) string {
	if d, ok := iconDefOf(id); ok {
		if iconSet.Load() == iconsNerd {
			return string(d.nerd) + " "
		}
		return padIcon(d.ascii)
	}
	return padIcon("?")
}

// extraIcons are the ids SPEC-CORES-TIPOS adds to §6 (issue.hotfix,
// issue.test, issue.docs and the §7.2 folder icons), kept apart from
// iconRegistry so it keeps mirroring spec/vectors/icons/icons.json.
var extraIcons = func() []iconDef {
	var out []iconDef
	for _, d := range kindstyle.NewIssueIcons {
		out = append(out, iconDef{d.ID, d.Nerd, d.ASCII})
	}
	for _, d := range kindstyle.FolderIcons[1:] {
		out = append(out, iconDef{d.ID, d.Nerd, d.ASCII})
	}
	return out
}()

// uiIcons are glyphs that are not a type (kept apart from iconRegistry,
// which mirrors spec/vectors/icons/icons.json): the read-only seal of
// SPEC-PARTE2 §2.2 (Nerd fa-lock, ASCII "RO"), and the lock of a
// restricted folder (SPEC-ENTERPRISE §8; the web's folder.lock).
var uiIcons = []iconDef{{"seal.readonly", 0xf023, "RO"}, {"folder.lock", 0xf023, "L"}}

func iconDefOf(id string) (iconDef, bool) {
	for _, d := range uiIcons {
		if d.id == id {
			return d, true
		}
	}
	for _, d := range iconRegistry {
		if d.id == id {
			return d, true
		}
	}
	for _, d := range extraIcons {
		if d.id == id {
			return d, true
		}
	}
	return iconDef{}, false
}

// asciiIcon is the ASCII form of an icon id ("?" when unknown).
func asciiIcon(id string) string {
	if d, ok := iconDefOf(id); ok {
		return d.ascii
	}
	return "?"
}

func padIcon(s string) string {
	if w := lipgloss.Width(s); w < 2 {
		return s + strings.Repeat(" ", 2-w)
	}
	return s
}

// iconGlyph is iconCells without the trailing space where the caller adds
// its own (a 1-cell Nerd glyph, or the ASCII form trimmed).
func iconGlyph(id string) string { return strings.TrimRight(iconCells(id), " ") }

// kindIconID is the registry id of a note kind.
func kindIconID(k noteKind) string {
	switch k {
	case kindKanban:
		return "board"
	case kindCanvas:
		return "canvas"
	}
	return "note"
}
