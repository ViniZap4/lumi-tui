// Package kindstyle is the TUI port of docs/SPEC-CORES-TIPOS.md: the tone
// vocabulary (§2), kind resolution kindOf (§3), the kind table (§4),
// issue type styles (§5), folder styles with inheritance, validation and
// the move rewrite (§7) and the internal link icon decision (§8). It is
// pure: no file, network or theme access. Vectors: spec/vectors/kindstyle.
package kindstyle

import (
	"path"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Style is the result of kindOf / issueStyle / folderStyle.
type Style struct {
	Kind         string
	Type         string // issue type id (kind "issue" only)
	Icon         string
	Tone         string
	Unregistered bool // issue type absent from the registry: dashed issue.unknown
}

// Meta is the frontmatter subset of the kind index (§3.1): lumi, type,
// scope, lumi-view, kanban-plugin and the legacy overview.
type Meta map[string]any

// Item is what a list shows.
type Item struct {
	Path  string
	IsDir bool
	Meta  Meta
}

// IssueType is one entry of the book's issue_types registry.
type IssueType struct {
	ID      string `json:"id" yaml:"id"`
	Name    string `json:"name" yaml:"name"`
	Level   int    `json:"level" yaml:"level"`
	Default bool   `json:"default,omitempty" yaml:"default"`
	Icon    string `json:"icon,omitempty" yaml:"icon"`
	Tone    string `json:"tone,omitempty" yaml:"tone"`
}

// Folder is one explorer.folders entry (§7.1). Inherit nil = true.
type Folder struct {
	Path    string `json:"path" yaml:"path"`
	Tone    string `json:"tone,omitempty" yaml:"tone"`
	Icon    string `json:"icon,omitempty" yaml:"icon"`
	Inherit *bool  `json:"inherit,omitempty" yaml:"inherit"`
}

// Book is the book settings kindOf needs.
type Book struct {
	TemplatesFolder string      // "" = Modelos
	DailyFolder     string      // "" = no daily rule
	IssueTypes      []IssueType // nil = the default registry
	Folders         []Folder
	// Restricted are the book's restricted folders this account can see
	// (SPEC-ENTERPRISE §8.9; book-relative, no slashes at the ends): such
	// a folder shows the lock whatever its style says.
	Restricted []string
}

// Restricted is the style of a restricted folder (SPEC-ENTERPRISE §8, as
// the web: kind folder.restricted, icon folder.lock, tone warning).
var Restricted = Style{Kind: "folder.restricted", Icon: "folder.lock", Tone: "warning"}

// IsRestricted reports a folder that is itself a restricted prefix,
// compared case-folded as the server's prefix_fold.
func IsRestricted(p string, prefixes []string) bool {
	p = strings.ToLower(strings.Trim(nfc(p), "/"))
	if p == "" {
		return false
	}
	for _, x := range prefixes {
		if strings.ToLower(strings.Trim(nfc(x), "/")) == p {
			return true
		}
	}
	return false
}

// --- tones (§2) --------------------------------------------------------

var reTone = regexp.MustCompile(`^(ink|muted)$|^(primary|secondary|accent|success|warning|danger|info)(-strong)?$|^[1-6]$`)

// ValidTone reports whether v is a stored tone token.
func ValidTone(v string) bool { return reTone.MatchString(v) }

// Strong reports a `<t>-strong` tone and its base.
func Strong(tone string) (base string, strong bool) {
	if b, ok := strings.CutSuffix(tone, "-strong"); ok {
		return b, true
	}
	return tone, false
}

// ANSI16 is the 16-colour index of a tone (§2 column), -1 for none
// (ink: the default foreground).
func ANSI16(tone string) int {
	if base, strong := Strong(tone); strong {
		return map[string]int{"primary": 12, "secondary": 13, "accent": 14, "success": 10, "warning": 11, "danger": 9, "info": 12}[base]
	}
	switch tone {
	case "muted":
		return 8
	case "primary":
		return 4
	case "secondary":
		return 5
	case "accent":
		return 6
	case "success":
		return 2
	case "warning":
		return 3
	case "danger":
		return 1
	case "info":
		return 12
	case "1", "2", "3", "4", "5", "6":
		return int(tone[0] - '0')
	}
	return -1
}

// NoColorAttr is the attribute a tone keeps under NO_COLOR: "dim" for
// muted, "bold" for -strong, "" otherwise.
func NoColorAttr(tone string) string {
	if tone == "muted" {
		return "dim"
	}
	if _, strong := Strong(tone); strong {
		return "bold"
	}
	return ""
}

// --- the kind table (§4, §5.1, §7.2) -----------------------------------

// KindDef is a row of the kind table.
type KindDef struct {
	Kind, Icon, SF string
	Nerd           rune
	ASCII, Tone    string
}

// Kinds is the §4 table (vectors kinds.json "kinds", same order).
var Kinds = []KindDef{
	{"note", "note", "doc.text", 0xf0f6, "#", "ink"},
	{"note.daily", "note.daily", "calendar", 0xf274, "d", "info"},
	{"note.template", "note.template", "doc.on.doc", 0xf0c5, "t", "muted"},
	{"project", "project", "square.stack.3d.up", 0xf135, "P", "primary"},
	{"project.overview", "project.overview", "square.grid.2x2", 0xf009, "O", "accent"},
	{"cycle", "cycle", "arrow.triangle.2.circlepath", 0xf021, "@", "info"},
	{"release", "release", "tag", 0xf02b, "r", "success"},
	{"canvas", "canvas", "rectangle.connected.to.line.below", 0xf0e8, "%", "secondary"},
	{"board", "board", "rectangle.split.3x1", 0xf0db, "K", "warning"},
	{"view.table", "view.table", "tablecells", 0xf0ce, "=", "ink"},
	{"view.calendar", "view.calendar", "calendar.day.timeline.left", 0xf073, "C", "ink"},
	{"sheet", "sheet", "tablecells.badge.ellipsis", 0xf1c3, "S", "success"},
	{"slides", "slides", "rectangle.on.rectangle.angled", 0xf1c4, "s", "accent"},
	{"folder", "folder", "folder", 0xf07b, "/", "muted"},
	{"attachment.image", "attachment.image", "photo", 0xf1c5, "i", "muted"},
	{"attachment.pdf", "attachment.pdf", "doc.richtext", 0xf1c1, "p", "muted"},
	{"attachment.audio", "attachment.audio", "waveform", 0xf1c7, "a", "muted"},
	{"attachment.video", "attachment.video", "film", 0xf1c8, "v", "muted"},
	{"attachment.archive", "attachment.archive", "archivebox", 0xf1c6, "z", "muted"},
	{"attachment.other", "attachment.other", "paperclip", 0xf016, ".", "muted"},
	{"book", "book", "books.vertical", 0xf02d, "B", "ink"},
	{"book.bound", "book.bound", "books.vertical.fill", 0xf02d, "B*", "ink"},
	{"book.mirror", "book.mirror", "rectangle.on.rectangle", 0xf02d, "B~", "ink"},
	{"link.unresolved", "link.note", "link", 0xf0c1, "[", "muted"},
}

// IssueDef is a §5.1 issue type default (default registry, preset or alias).
type IssueDef struct {
	ID, Name, Icon, Tone, Registry string
	Level                          int
}

// IssueDefaults is kinds.json "issue_types".
var IssueDefaults = []IssueDef{
	{"epic", "Épico", "issue.epic", "secondary", "default", 0},
	{"feature", "Feature", "issue.feature", "accent", "default", 1},
	{"task", "Tarefa", "issue.task", "primary", "default", 2},
	{"bug", "Bug", "issue.bug", "danger", "default", 2},
	{"chore", "Manutenção", "issue.chore", "muted", "default", 2},
	{"hotfix", "Hotfix", "issue.hotfix", "danger-strong", "preset", 2},
	{"test", "Teste", "issue.test", "info", "preset", 2},
	{"teste", "Teste", "issue.test", "info", "alias", 0},
	{"docs", "Documentação", "issue.docs", "ink", "preset", 2},
}

// IconDef is an icon id outside the kind table: issue icons (the new ones
// of §5.1 included) and the §7.2 folder icons.
type IconDef struct {
	ID, SF string
	Nerd   rune
	ASCII  string
}

// NewIssueIcons is kinds.json "new_icons".
var NewIssueIcons = []IconDef{
	{"issue.hotfix", "flame", 0xf06d, "H"},
	{"issue.test", "testtube.2", 0xf0c3, "Q"},
	{"issue.docs", "book.pages", 0xf15c, "D"},
}

// FolderIcons is kinds.json "folder_icons" (a closed set).
var FolderIcons = []IconDef{
	{"folder", "folder", 0xf07b, "/"},
	{"folder.star", "star", 0xf006, "/"},
	{"folder.archive", "archivebox.fill", 0xf187, "/"},
	{"folder.inbox", "tray", 0xf01c, "/"},
	{"folder.people", "person.2", 0xf0c0, "/"},
	{"folder.code", "chevron.left.forwardslash.chevron.right", 0xf121, "/"},
	{"folder.media", "photo.on.rectangle", 0xf03e, "/"},
	{"folder.journal", "book.closed", 0xf02e, "/"},
}

// issueIcons are the icon ids an issue type entry may name.
var issueIcons = map[string]bool{
	"issue.epic": true, "issue.feature": true, "issue.task": true, "issue.bug": true,
	"issue.chore": true, "issue.unknown": true, "issue.hotfix": true, "issue.test": true, "issue.docs": true,
}

// KnownIcon reports an icon id of the registry (kinds, issues, folders, links).
func KnownIcon(id string) bool {
	if issueIcons[id] || id == "link.external" || id == "link.note" {
		return true
	}
	for _, k := range Kinds {
		if k.Icon == id {
			return true
		}
	}
	return isFolderIcon(id)
}

func isFolderIcon(id string) bool {
	for _, f := range FolderIcons {
		if f.ID == id {
			return true
		}
	}
	return false
}

func kindDef(kind string) KindDef {
	for _, k := range Kinds {
		if k.Kind == kind {
			return k
		}
	}
	return Kinds[0]
}

// Of is the default style of a kind of the §4 table.
func Of(kind string) Style {
	d := kindDef(kind)
	return Style{Kind: d.Kind, Icon: d.Icon, Tone: d.Tone}
}

// --- attachments (spec/vectors/icons/icons.json) ------------------------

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

// AttachmentKind is the attachment kind of a lower-case extension.
func AttachmentKind(ext string) string {
	if k, ok := attachmentExts[strings.ToLower(ext)]; ok {
		return k
	}
	return "attachment.other"
}

var noteExts = map[string]bool{"md": true, "markdown": true, "mdown": true, "txt": true}

// ext is the extension of the last segment ("" when none: `\.[^./]+$`).
func ext(p string) string {
	base := p[strings.LastIndex(p, "/")+1:]
	i := strings.LastIndex(base, ".")
	if i < 0 || i == len(base)-1 {
		return ""
	}
	return base[i+1:]
}

// --- kindOf (§3) -------------------------------------------------------

func nfc(s string) string { return norm.NFC.String(s) }

// under reports p inside folder (whole segments, case-sensitive).
func under(p, folder string) bool {
	folder = strings.Trim(nfc(folder), "/")
	return folder != "" && strings.HasPrefix(p, folder+"/")
}

func metaStr(m Meta, k string) (string, bool) {
	v, ok := m[k]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// KindOf resolves an item's kind and style (§3, first match wins).
func KindOf(it Item, b Book) Style {
	p := strings.Trim(nfc(it.Path), "/")
	if it.IsDir {
		if len(b.Restricted) > 0 && IsRestricted(p, b.Restricted) {
			return Restricted
		}
		icon, tone := FolderStyle(p, b.Folders)
		return Style{Kind: "folder", Icon: icon, Tone: tone}
	}
	e := strings.ToLower(ext(p))
	if e != "" && !noteExts[e] && e != "canvas" {
		return Of(AttachmentKind(e))
	}
	if e == "canvas" {
		return Of("canvas")
	}
	tpl := b.TemplatesFolder
	if tpl == "" {
		tpl = "Modelos"
	}
	if under(p, tpl) {
		return Of("note.template")
	}
	if lumi, _ := metaStr(it.Meta, "lumi"); lumi != "" {
		switch lumi {
		case "project":
			scope, _ := metaStr(it.Meta, "scope")
			if scope == "all" || it.Meta["overview"] == true {
				return Of("project.overview")
			}
			return Of("project")
		case "issue":
			typ, _ := metaStr(it.Meta, "type")
			return IssueKind(typ, b.IssueTypes)
		case "epic":
			return IssueKind("epic", b.IssueTypes)
		case "cycle", "sprint":
			return Of("cycle")
		case "release", "milestone":
			return Of("release")
		case "sheet", "slides":
			return Of(lumi)
		}
	}
	if v, _ := metaStr(it.Meta, "lumi-view"); v == "table" {
		return Of("view.table")
	}
	if v, ok := it.Meta["kanban-plugin"]; ok && v != nil && v != "" {
		return Of("board")
	}
	if b.DailyFolder != "" && under(p, b.DailyFolder) {
		return Of("note.daily")
	}
	return Of("note")
}

// IssueKind is the style of an issue note of type typ (trimmed; empty →
// the registry's default type).
func IssueKind(typ string, reg []IssueType) Style {
	typ = strings.TrimSpace(typ)
	if typ == "" {
		typ = DefaultType(reg)
	}
	s := IssueStyle(typ, reg)
	s.Kind, s.Type = "issue", typ
	return s
}

// DefaultTypes is the default registry (SPEC-PROJECTS-V2 §4.2).
func DefaultTypes() []IssueType {
	return []IssueType{
		{ID: "epic", Name: "Épico", Level: 0}, {ID: "feature", Name: "Feature", Level: 1},
		{ID: "task", Name: "Tarefa", Level: 2, Default: true}, {ID: "bug", Name: "Bug", Level: 2},
		{ID: "chore", Name: "Manutenção", Level: 2},
	}
}

// DefaultType is the registry's default type id.
func DefaultType(reg []IssueType) string {
	if reg == nil {
		reg = DefaultTypes()
	}
	for _, t := range reg {
		if t.Default {
			return t.ID
		}
	}
	if len(reg) > 0 {
		return reg[0].ID
	}
	return "task"
}

// IssueStyle is issueStyle(type, registry) (§5.1); reg nil = defaults.
func IssueStyle(typ string, reg []IssueType) Style {
	if reg == nil {
		reg = DefaultTypes()
	}
	var entry *IssueType
	for i := range reg {
		if reg[i].ID == typ {
			entry = &reg[i]
			break
		}
	}
	if entry == nil {
		return Style{Icon: "issue.unknown", Tone: "muted", Unregistered: true}
	}
	var def *IssueDef
	for i := range IssueDefaults {
		if IssueDefaults[i].ID == typ {
			def = &IssueDefaults[i]
			break
		}
	}
	s := Style{Icon: "issue.unknown", Tone: "muted"}
	if def != nil {
		s.Icon, s.Tone = def.Icon, def.Tone
	}
	if entry.Icon != "" && issueIcons[entry.Icon] {
		s.Icon = entry.Icon
	}
	if ValidTone(entry.Tone) {
		s.Tone = entry.Tone
	}
	return s
}

// --- folder styles (§7) --------------------------------------------------

// validEntries drops invalid values (read rule: never an error).
func folderTone(f Folder) string {
	if ValidTone(f.Tone) {
		return f.Tone
	}
	return ""
}

// FolderStyle is folderStyle(path, folders) (§7.3).
func FolderStyle(p string, folders []Folder) (icon, tone string) {
	p = strings.Trim(nfc(p), "/")
	byPath := make(map[string]Folder, len(folders))
	for _, f := range folders {
		byPath[nfc(f.Path)] = f
	}
	icon, tone = "folder", "muted"
	if f, ok := byPath[p]; ok {
		if isFolderIcon(f.Icon) {
			icon = f.Icon
		}
		if t := folderTone(f); t != "" {
			return icon, t
		}
	}
	for cur := p; ; {
		i := strings.LastIndex(cur, "/")
		if i < 0 {
			break
		}
		cur = cur[:i]
		f, ok := byPath[cur]
		if !ok || folderTone(f) == "" {
			continue
		}
		if f.Inherit != nil && !*f.Inherit {
			break
		}
		return icon, folderTone(f)
	}
	return icon, tone
}

// ValidateFolderStyles is the write check of §7.1: "" when valid, else
// the first error. raw entries are the decoded YAML/JSON maps.
func ValidateFolderStyles(raw []map[string]any) string {
	if len(raw) > 500 {
		return "too many entries"
	}
	size := 0
	seen := map[string]bool{}
	for _, e := range raw {
		for k := range e {
			switch k {
			case "path", "tone", "icon", "inherit":
			default:
				return "unknown key"
			}
		}
		p, _ := e["path"].(string)
		size += len(p) + 32
		if msg := validFolderPath(p); msg != "" {
			return msg
		}
		if seen[p] {
			return "duplicate path"
		}
		seen[p] = true
		tone, hasTone := e["tone"]
		icon, hasIcon := e["icon"]
		if !hasTone && !hasIcon {
			return "needs tone or icon"
		}
		if hasTone {
			if s, ok := tone.(string); !ok || !ValidTone(s) {
				return "invalid tone"
			}
		}
		if hasIcon {
			if s, ok := icon.(string); !ok || !isFolderIcon(s) {
				return "invalid icon"
			}
		}
		if v, ok := e["inherit"]; ok {
			if _, ok := v.(bool); !ok {
				return "inherit is a boolean"
			}
		}
	}
	if size > 64<<10 {
		return "too large"
	}
	return ""
}

func validFolderPath(p string) string {
	if len(p) < 1 || len(p) > 512 {
		return "path length"
	}
	if strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return "leading or trailing slash"
	}
	for _, r := range p {
		if r == '\\' || unicode.IsControl(r) {
			return "backslash or control character"
		}
	}
	if !norm.NFC.IsNormalString(p) {
		return "path not NFC"
	}
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." || s == ".." {
			return "empty, . or .. segment"
		}
	}
	if p == ".lumi" || strings.HasPrefix(p, ".lumi/") {
		return ".lumi is reserved"
	}
	return ""
}

// RewriteFolders follows a folder move (to != nil) or delete (to == nil)
// (§7.4): every entry at from or below it gets the new prefix or goes.
func RewriteFolders(folders []Folder, from string, to *string) []Folder {
	out := make([]Folder, 0, len(folders))
	for _, f := range folders {
		rest, hit := "", false
		if f.Path == from {
			hit = true
		} else if r, ok := strings.CutPrefix(f.Path, from+"/"); ok {
			rest, hit = "/"+r, true
		}
		if !hit {
			out = append(out, f)
			continue
		}
		if to == nil {
			continue
		}
		f.Path = *to + rest
		out = append(out, f)
	}
	return out
}

// --- internal link icons (§8) ---------------------------------------------

// Link is an LFM link node as the §8 decision needs it.
type Link struct {
	T         string // "link" or "wikilink"
	Href      string
	Target    string
	Heading   string
	Embed     bool
	InCode    bool
	ImageOnly bool
}

// Resolution is a resolved target; nil = unresolved.
type Resolution struct {
	Path      string
	Ambiguous bool
	KindKnown *bool // nil = true
}

// LinkSettings are the two appearance toggles (zero value = both on via
// the Off flags).
type LinkSettings struct {
	LinkKindIconsOff bool
	KindTonesOff     bool
}

// LinkIcon is the §8 result; Tone "link" means the link colour.
type LinkIcon struct {
	Icon  string
	Tone  string
	Style string // normal, ambiguous, unresolved
	Dash  bool
}

var reScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// LinkIconFor decides the kind icon of an internal link written in note
// from; item looks the resolved path up in the book's index (ok false =
// not in it). It returns nil when the link gets no kind icon.
func LinkIconFor(from string, l Link, res *Resolution, item func(path string) (Item, bool), b Book, set LinkSettings) *LinkIcon {
	if set.LinkKindIconsOff || l.Embed || l.InCode || l.ImageOnly {
		return nil
	}
	switch l.T {
	case "link":
		if l.Href == "" || strings.HasPrefix(l.Href, "#") || reScheme.MatchString(l.Href) {
			return nil
		}
	case "wikilink":
		if strings.TrimSpace(l.Target) == "" {
			return nil
		}
	default:
		return nil
	}
	if res == nil {
		return &LinkIcon{Icon: "link.note", Tone: "muted", Style: "unresolved"}
	}
	if nfc(res.Path) == nfc(from) {
		return nil
	}
	style := "normal"
	if res.Ambiguous {
		style = "ambiguous"
	}
	if res.KindKnown != nil && !*res.KindKnown {
		return &LinkIcon{Icon: "note", Tone: "link", Style: style}
	}
	it, ok := item(res.Path)
	if !ok {
		it = Item{Path: res.Path}
	}
	k := KindOf(it, b)
	out := &LinkIcon{Icon: k.Icon, Tone: k.Tone, Style: style, Dash: k.Unregistered}
	if out.Tone == "ink" || set.KindTonesOff {
		out.Tone = "link"
	}
	return out
}

// Rel is p relative to the book root (slash-separated, NFC); ok false
// when p is outside it.
func Rel(root, p string) (string, bool) {
	root = strings.TrimSuffix(path.Clean(root), "/")
	p = path.Clean(p)
	if root == "" || root == "." {
		return nfc(strings.TrimPrefix(p, "/")), true
	}
	if r, ok := strings.CutPrefix(p, root+"/"); ok {
		return nfc(r), true
	}
	return "", false
}
