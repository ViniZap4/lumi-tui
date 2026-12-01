package image

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Embed display size and alignment, Obsidian-style (owner decision
// 2026-12-01; LFM embeds):
//
//	![[foto.png|400|center]]
//	![[aula.mp4|640x360|left]]
//	![[manual.pdf|100%x800]]
//	![Diagrama|600|right](https://exemplo.com/d.png)
//	![|560|center](https://youtu.be/abc123)
//
// LFM 1.1, SPEC-LFM §3.14: fields split at every | not preceded by \;
// the parameter run is read from the last field backwards (one size
// W/WxH in px or %, one alignment left|center|right, any order) and stops
// at the first field that is neither. The fields before it are the alias
// (![[…]]) or the alt (![…](…)), as in LFM 1.0.

// Length is one dimension of an embed size: px, or percent of the measure.
type Length struct {
	Value   int
	Percent bool
}

func (l Length) String() string {
	if l.Percent {
		return fmt.Sprintf("%d%%", l.Value)
	}
	return fmt.Sprintf("%d", l.Value)
}

// Cells converts the length to terminal columns within a measure of
// `measure` columns (one cell ≈ 8 px), clamped to [1, measure].
func (l Length) Cells(measure int) int {
	var c int
	if l.Percent {
		c = measure * l.Value / 100
	} else {
		c = (l.Value + 4) / 8
	}
	return max(1, min(c, measure))
}

// Rows converts a height to terminal rows (one cell ≈ 16 px tall; a
// percent is of the measure's width in px).
func (l Length) Rows(measure int) int {
	px := l.Value
	if l.Percent {
		px = measure * 8 * l.Value / 100
	}
	return max(1, (px+8)/16)
}

// Size is W or WxH; a zero side is nil (consumed, sets nothing).
type Size struct {
	Width  *Length
	Height *Length
}

// parseLength reads one side: ASCII digits, optional %, clamped to
// 10000 px / 100 %. ok with a nil length is a zero side.
func parseLength(s string) (*Length, bool) {
	pct := strings.HasSuffix(s, "%")
	digits := strings.TrimSuffix(s, "%")
	if digits == "" {
		return nil, false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return nil, false
		}
	}
	limit := 10000
	if pct {
		limit = 100
	}
	v := limit
	if t := strings.TrimLeft(digits, "0"); len(t) <= 6 {
		v, _ = strconv.Atoi("0" + t)
		v = min(v, limit)
	}
	if v == 0 {
		return nil, true
	}
	return &Length{Value: v, Percent: pct}, true
}

// ParseSize reads `400`, `640x360`, `100%x800`, `50%`, `0x300`.
func ParseSize(s string) (Size, bool) {
	parts := strings.Split(strings.Trim(s, " \t"), "x")
	switch len(parts) {
	case 1:
		w, ok := parseLength(parts[0])
		return Size{Width: w}, ok
	case 2:
		w, ok1 := parseLength(parts[0])
		h, ok2 := parseLength(parts[1])
		if !ok1 || !ok2 {
			return Size{}, false
		}
		return Size{Width: w, Height: h}, true
	}
	return Size{}, false
}

// splitFields splits at every | not preceded by a backslash.
func splitFields(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '|' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// paramRun takes the parameter run off the end of fields and returns the
// fields before it.
func paramRun(fields []string, e *Embed) []string {
	sizeTaken := false
	i := len(fields) - 1
	for ; i >= 0; i-- {
		f := strings.Trim(fields[i], " \t")
		if s, ok := ParseSize(f); ok && !sizeTaken {
			sizeTaken = true
			if s.Width != nil || s.Height != nil {
				e.Size = &s
			}
			continue
		}
		if a := strings.ToLower(f); e.Align == "" && (a == "left" || a == "center" || a == "right") {
			e.Align = a
			continue
		}
		break
	}
	return fields[:i+1]
}

// Kind of a block embed.
type Kind string

const (
	KindImage   Kind = "image"
	KindVideo   Kind = "video"
	KindAudio   Kind = "audio"
	KindPDF     Kind = "pdf"
	KindYouTube Kind = "youtube"
	KindVimeo   Kind = "vimeo"
	KindNote    Kind = "note"
	KindLink    Kind = "link" // a remote file of no known kind
)

var kindByExt = map[string]Kind{
	".png": KindImage, ".jpg": KindImage, ".jpeg": KindImage, ".gif": KindImage, ".webp": KindImage,
	".svg": KindImage, ".avif": KindImage, ".bmp": KindImage, ".heic": KindImage, ".heif": KindImage, ".tiff": KindImage,
	".mp4": KindVideo, ".webm": KindVideo, ".mov": KindVideo, ".m4v": KindVideo, ".ogv": KindVideo, ".mkv": KindVideo,
	".mp3": KindAudio, ".wav": KindAudio, ".ogg": KindAudio, ".m4a": KindAudio, ".flac": KindAudio,
	".pdf": KindPDF,
}

// Embed is a paragraph that is nothing but one embed.
type Embed struct {
	Kind  Kind
	Src   string // file path / URL as written (wikilink: the target)
	Label string // alias / alt; empty when none was written
	Size  *Size
	Align string // "", "left", "center", "right"
	ID    string // youtube / vimeo id
}

var (
	reWikiEmbed = regexp.MustCompile(`^!\[\[([^\[\]\n]+)\]\]$`)
	reMdEmbed   = regexp.MustCompile(`^!\[([^\]\n]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)$`)
	reYouTube   = regexp.MustCompile(`(?:youtube\.com/(?:watch\?(?:.*&)?v=|embed/|shorts/)|youtu\.be/)([A-Za-z0-9_-]+)`)
	reVimeo     = regexp.MustCompile(`vimeo\.com/(?:video/)?(\d+)`)
)

// ParseEmbed recognises a whole line that is one embed (leading and
// trailing spaces allowed): `![[target|…]]` or `![alt|…](src)`.
func ParseEmbed(line string) (Embed, bool) {
	s := strings.TrimSpace(line)
	if m := reWikiEmbed.FindStringSubmatch(s); m != nil {
		fields := splitFields(m[1])
		target := strings.TrimSpace(fields[0])
		if target == "" {
			return Embed{}, false
		}
		e := Embed{Src: target}
		if rest := paramRun(fields[1:], &e); len(rest) > 0 {
			e.Label = strings.TrimSpace(strings.ReplaceAll(strings.Join(rest, "|"), `\|`, "|"))
		}
		file := strings.SplitN(target, "#", 2)[0]
		if k, ok := kindByExt[strings.ToLower(path.Ext(file))]; ok {
			e.Kind = k
		} else {
			e.Kind = KindNote
		}
		e.dropAudioHeight()
		return e, true
	}
	if m := reMdEmbed.FindStringSubmatch(s); m != nil {
		e := Embed{Src: m[2]}
		fields := splitFields(m[1])
		rest := append(fields[:1:1], paramRun(fields[1:], &e)...)
		e.Label = strings.TrimSpace(unescapeMarkdown(strings.Join(rest, "|")))
		switch {
		case reYouTube.MatchString(e.Src):
			e.Kind, e.ID = KindYouTube, reYouTube.FindStringSubmatch(e.Src)[1]
		case reVimeo.MatchString(e.Src):
			e.Kind, e.ID = KindVimeo, reVimeo.FindStringSubmatch(e.Src)[1]
		default:
			p := e.Src
			if u, err := url.Parse(e.Src); err == nil && u.Path != "" {
				p = u.Path
			}
			if k, ok := kindByExt[strings.ToLower(path.Ext(p))]; ok {
				e.Kind = k
			} else if strings.EqualFold(path.Ext(p), ".md") {
				e.Kind = KindNote
			} else {
				e.Kind = KindImage // LFM: any other destination stays an image
			}
		}
		e.dropAudioHeight()
		return e, true
	}
	return Embed{}, false
}

// dropAudioHeight: audio keeps width and alignment only (§3.14).
func (e *Embed) dropAudioHeight() {
	if e.Kind == KindAudio && e.Size != nil {
		if e.Size.Width == nil {
			e.Size = nil
		} else {
			e.Size = &Size{Width: e.Size.Width}
		}
	}
}

var reMdEscape = regexp.MustCompile(`\\([!-/:-@\[-` + "`" + `{-~])`)

// unescapeMarkdown decodes backslash escapes of ASCII punctuation.
func unescapeMarkdown(s string) string { return reMdEscape.ReplaceAllString(s, "$1") }

// Name is what the caption shows: the alias / alt, else the file name
// (or the service and id).
func (e Embed) Name() string {
	if e.Label != "" {
		return e.Label
	}
	switch e.Kind {
	case KindYouTube, KindVimeo:
		return string(e.Kind) + " " + e.ID
	}
	src := strings.SplitN(e.Src, "#", 2)[0]
	if u, err := url.Parse(src); err == nil && u.Path != "" {
		src = u.Path
	}
	if dec, err := url.PathUnescape(src); err == nil {
		src = dec
	}
	return path.Base(src)
}

var glyphs = map[Kind]string{
	KindImage: "▣", KindVideo: "▶", KindAudio: "♪", KindPDF: "▤",
	KindYouTube: "▶", KindVimeo: "▶", KindNote: "↪", KindLink: "↗",
}

var alignWords = map[string]string{"left": "esquerda", "center": "centro", "right": "direita"}

// Caption is the degraded one-line form: `▣ foto.png · 400px · centro`.
func (e Embed) Caption() string {
	parts := []string{glyphs[e.Kind] + " " + e.Name()}
	if e.Size != nil {
		var dims []string
		for _, l := range []*Length{e.Size.Width, e.Size.Height} {
			if l == nil {
				dims = append(dims, "auto")
				continue
			}
			d := l.String()
			if !l.Percent {
				d += "px"
			}
			dims = append(dims, d)
		}
		if e.Size.Height == nil {
			dims = dims[:1]
		}
		parts = append(parts, strings.Join(dims, " × "))
	}
	if a := alignWords[e.Align]; a != "" {
		parts = append(parts, a)
	}
	return strings.Join(parts, " · ")
}

// Offset is the left padding (columns) that places a block `width`
// columns wide inside `measure` columns for the embed's alignment.
// Without an alignment a sized block is centred and an unsized one starts
// at the left (it spans the measure).
func (e Embed) Offset(width, measure int) int {
	free := max(0, measure-width)
	switch e.Align {
	case "left":
		return 0
	case "right":
		return free
	case "center":
		return free / 2
	}
	if e.Size != nil && e.Size.Width != nil {
		return free / 2
	}
	return 0
}
