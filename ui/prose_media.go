package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/image"
)

// mediaChip is the one-line stand-in for a block embed the terminal
// cannot draw: icon, name, then the kind, size and alignment dimmed
// (`▣ foto.png  imagem · 480px · centro`). Chips always start at the
// margin: a column of placeholders centred or pushed right made the page
// look scattered, so the alignment is told, not drawn (a drawn image
// still takes its place, SPEC-LFM §3.14). loading: the image is being
// drawn in the background (imageasync.go).
func mediaChip(p *prosePalette, e image.Embed, width int, loading bool) string {
	icon := embedIcon(e.Kind, p.ascii)
	meta := []string{mediaKindWord(e.Kind)}
	if s := embedSizeText(e.Size); s != "" {
		meta = append(meta, s)
	}
	if a := alignWords[e.Align]; a != "" {
		meta = append(meta, i18n.T(a))
	}
	m := strings.Join(nonEmpty(meta), " · ")
	if loading {
		m += " …"
	}
	name := e.Name()
	if (e.Kind == image.KindYouTube || e.Kind == image.KindVimeo) && e.Label == "" {
		name = e.ID
	}
	room := width - strW(icon) - 1
	if m != "" && strW(name)+2+strW(m) > room {
		// the meta goes first, the name keeps what it can
		if room-2-strW(m) < 12 {
			m = ""
		} else {
			name = truncate(name, room-2-strW(m))
		}
	}
	name = truncate(name, room)
	out := pstyle{fg: p.link.fg}.render(icon) + " " + p.body.render(name)
	if m != "" {
		out += "  " + p.dim.render(m)
	}
	return out
}

var mediaKindWords = map[image.Kind]i18n.Key{
	image.KindImage: i18n.CoreMediaImage, image.KindVideo: i18n.CoreMediaVideo, image.KindAudio: i18n.CoreMediaAudio,
	image.KindNote: i18n.CoreMediaNote, image.KindLink: i18n.CoreMediaFile,
}

// mediaKindNames are never translated (formats and services).
var mediaKindNames = map[image.Kind]string{image.KindPDF: "PDF", image.KindYouTube: "YouTube", image.KindVimeo: "Vimeo"}

func mediaKindWord(k image.Kind) string {
	if n, ok := mediaKindNames[k]; ok {
		return n
	}
	if w, ok := mediaKindWords[k]; ok {
		return i18n.T(w)
	}
	return ""
}

var alignWords = map[string]i18n.Key{"left": i18n.CoreAlignLeft, "center": i18n.CoreAlignCenter, "right": i18n.CoreAlignRight}

// embedSizeText is `480px`, `640×360px` or `100%×800px`.
func embedSizeText(s *image.Size) string {
	if s == nil || (s.Width == nil && s.Height == nil) {
		return ""
	}
	side := func(l *image.Length, unit bool) string {
		if l == nil {
			return "auto"
		}
		if l.Percent {
			return l.String()
		}
		if unit {
			return l.String() + "px"
		}
		return l.String()
	}
	if s.Height == nil {
		return side(s.Width, true)
	}
	if s.Width != nil && !s.Width.Percent && !s.Height.Percent {
		return s.Width.String() + "×" + s.Height.String() + "px"
	}
	return side(s.Width, true) + "×" + side(s.Height, true)
}

func nonEmpty(ss []string) []string {
	out := ss[:0]
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// --- where an embedded file lives ------------------------------------------

// resolveEmbedFile is the local file an embed names, or "" (external,
// missing, outside the book). The rules are the shared link resolver's
// (web link-resolve.ts, SPEC-LFM §3.7, ATTACHMENTS.md "Resolution"):
//
//   - `![[x]]` (wiki): relative to the note's folder, then from the
//     book root, then the unique path suffix anywhere in the book
//     (`![[x.png]]` finds `attachments/x.png`); each stage exact first,
//     then ignoring case; an ambiguous suffix prefers the file sharing
//     the most leading folders with the note, then the fewest segments,
//     then the first path;
//   - `![](x)` (markdown): exact, relative to the note's folder, a
//     leading / being the book root.
//
// root is the book's folder ("" when unknown: note-relative only).
func resolveEmbedFile(root, notePath, src string, wiki bool) string {
	t := strings.TrimSpace(strings.SplitN(src, "|", 2)[0])
	if wiki {
		t = strings.SplitN(t, "#", 2)[0]
	} else {
		t = strings.TrimSuffix(strings.TrimPrefix(t, "<"), ">")
		if i := strings.IndexAny(t, "?#"); i >= 0 {
			t = t[:i]
		}
		if dec, err := url.PathUnescape(t); err == nil {
			t = dec
		}
	}
	t = filepath.ToSlash(strings.TrimSpace(t))
	if t == "" || strings.HasPrefix(t, "//") || reScheme.MatchString(t) {
		return ""
	}
	noteDir := filepath.Dir(notePath)
	inside := func(p string) bool { return root == "" || pathIsInsideVault(root, p) }
	exists := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir() && inside(p)
	}
	explicit := !wiki || strings.HasPrefix(t, "./") || strings.HasPrefix(t, "../") || strings.Contains(t, "/../")
	var cands []string
	if strings.HasPrefix(t, "/") {
		if root == "" {
			return ""
		}
		cands = []string{filepath.Join(root, filepath.FromSlash(t))}
	} else {
		cands = []string{filepath.Join(noteDir, filepath.FromSlash(t))}
		if wiki && root != "" {
			cands = append(cands, filepath.Join(root, filepath.FromSlash(t)))
		}
	}
	for _, c := range cands {
		if exists(c) {
			return c
		}
	}
	if root == "" {
		return ""
	}
	// ignoring case: the same candidates, folder by folder
	for _, c := range cands {
		if p := foldPath(root, c); p != "" && exists(p) {
			return p
		}
	}
	if explicit {
		return ""
	}
	return suffixMatch(root, notePath, strings.TrimPrefix(t, "/"))
}

var reScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// foldPath finds abs (under root) ignoring case, one folder at a time.
func foldPath(root, abs string) string {
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	cur := root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		ents, err := os.ReadDir(cur)
		if err != nil {
			return ""
		}
		next := ""
		for _, e := range ents {
			if e.Name() == part {
				next = e.Name()
				break
			}
			if next == "" && strings.EqualFold(norm.NFC.String(e.Name()), norm.NFC.String(part)) {
				next = e.Name()
			}
		}
		if next == "" {
			return ""
		}
		cur = filepath.Join(cur, next)
	}
	return cur
}

// bookFiles lists a book's files (relative, slash-separated, NFC),
// cached for a few seconds: the suffix stage runs on renders.
var bookFiles = struct {
	sync.Mutex
	m map[string]bookFileList
}{m: map[string]bookFileList{}}

type bookFileList struct {
	at    time.Time
	files []string
}

const bookFilesTTL = 5 * time.Second

func listBookFiles(root string) []string {
	bookFiles.Lock()
	defer bookFiles.Unlock()
	if l, ok := bookFiles.m[root]; ok && time.Since(l.at) < bookFilesTTL {
		return l.files
	}
	var files []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if rel, err := filepath.Rel(root, p); err == nil {
			files = append(files, norm.NFC.String(filepath.ToSlash(rel)))
		}
		return nil
	})
	sort.Strings(files)
	bookFiles.m[root] = bookFileList{at: time.Now(), files: files}
	return files
}

// suffixMatch is the unique-suffix stage: files whose path ends with
// /t (or is t), exact first, then ignoring case.
func suffixMatch(root, notePath, t string) string {
	t = norm.NFC.String(t)
	files := listBookFiles(root)
	noteRel, _ := filepath.Rel(root, filepath.Dir(notePath))
	noteParts := strings.Split(filepath.ToSlash(noteRel), "/")
	for _, fold := range []bool{false, true} {
		var hits []string
		for _, f := range files {
			a, b := f, t
			if fold {
				a, b = strings.ToLower(f), strings.ToLower(t)
			}
			if a == b || strings.HasSuffix(a, "/"+b) {
				hits = append(hits, f)
			}
		}
		if len(hits) == 0 {
			continue
		}
		shared := func(f string) int {
			parts := strings.Split(f, "/")
			n := 0
			for n < len(parts)-1 && n < len(noteParts) && parts[n] == noteParts[n] {
				n++
			}
			return n
		}
		sort.SliceStable(hits, func(i, j int) bool {
			si, sj := shared(hits[i]), shared(hits[j])
			if si != sj {
				return si > sj
			}
			ni, nj := strings.Count(hits[i], "/"), strings.Count(hits[j], "/")
			if ni != nj {
				return ni < nj
			}
			return hits[i] < hits[j]
		})
		p := filepath.Join(root, filepath.FromSlash(hits[0]))
		if pathIsInsideVault(root, p) {
			return p
		}
		return ""
	}
	return ""
}
