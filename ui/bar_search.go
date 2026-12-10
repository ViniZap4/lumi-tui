package ui

// Full-text search for the command bar's `"` mode (docs/SPEC-COMMAND-BAR.md
// §7): a bounded scan of the book on disk (the TUI's book is its files,
// §7.3) over an in-memory per-session cache of folded note text, so a
// keystroke after the first search only re-reads notes whose mtime/size
// changed. Results stream to the UI in batches, every search is cancelled
// by the next keystroke (context), and the list is capped (§4.5).
//
// Matching (§7.1): smart case (any capital makes it case-sensitive),
// accents always folded (NFD, combining marks stripped, rune for rune so
// ranges index the raw line), words AND-ed over the note, a "quoted
// phrase" is one word. Lines are 1-based lines of the file as read
// (frontmatter included), the same numbers the server reports.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"golang.org/x/text/unicode/norm"
)

const (
	barHitCap       = 50   // rows in the `"` list (§4.5)
	barHitsPerNote  = 3    // list rows per note (§7.1)
	barScanMaxNotes = 5000 // notes scanned per request (§7.2 searchMaxNotes)
	barSnippetRunes = 240  // a hit's text (§7.2)
	barSearchRest   = 120 * time.Millisecond
	barPreviewRest  = 100 * time.Millisecond
)

// barHit is one matching line.
type barHit struct {
	path   string // absolute
	rel    string // book-relative, slash-separated
	title  string
	line   int // 1-based line of the file
	text   string
	ranges [][2]int // rune offsets of the matches inside text
}

// barQuery is a parsed `"` term.
type barQuery struct {
	words [][]rune // folded
	cased bool     // smart case: a capital letter makes it case-sensitive
}

// parseTextQuery splits term into AND-ed words; "a b" in double quotes
// is one phrase word.
func parseTextQuery(term string) barQuery {
	var q barQuery
	for _, r := range term {
		if unicode.IsUpper(r) {
			q.cased = true
			break
		}
	}
	var words []string
	rest := term
	for {
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			break
		}
		if rest[0] == '"' {
			if end := strings.IndexByte(rest[1:], '"'); end >= 0 {
				if w := rest[1 : 1+end]; strings.TrimSpace(w) != "" {
					words = append(words, w)
				}
				rest = rest[end+2:]
				continue
			}
			rest = rest[1:]
			continue
		}
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			end = len(rest)
		}
		words = append(words, rest[:end])
		rest = rest[end:]
	}
	for _, w := range words {
		q.words = append(q.words, []rune(foldString(w, !q.cased)))
	}
	return q
}

// foldTable maps the Latin-1 / Latin Extended runes to their base letter.
var foldTable = func() [0x250]rune {
	var t [0x250]rune
	for r := rune(0); r < 0x250; r++ {
		t[r] = r
		if r >= 0x80 {
			if d := []rune(norm.NFD.String(string(r))); len(d) > 0 {
				t[r] = d[0]
			}
		}
	}
	return t
}()

// foldRune strips accents (one rune in, one rune out) and lowercases.
func foldRune(r rune, lower bool) rune {
	switch {
	case r < 0x250:
		r = foldTable[r]
	case r >= 0x1E00 && r < 0x1F00: // Latin Extended Additional
		if d := []rune(norm.NFD.String(string(r))); len(d) > 0 {
			r = d[0]
		}
	}
	if lower {
		r = unicode.ToLower(r)
	}
	return r
}

// foldString folds every rune of s (same rune count as s).
func foldString(s string, lower bool) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		if lower {
			return strings.ToLower(s)
		}
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(foldRune(r, lower))
	}
	return b.String()
}

// matchRanges is every match of the query's words in line (rune offsets,
// sorted, non-overlapping) and how many distinct words matched.
func (q barQuery) matchRanges(line string) ([][2]int, int) {
	if len(q.words) == 0 {
		return nil, 0
	}
	f := []rune(foldString(line, !q.cased))
	var out [][2]int
	words := 0
	for _, w := range q.words {
		if len(w) == 0 {
			continue
		}
		found := false
		for i := 0; i+len(w) <= len(f); i++ {
			if f[i] != w[0] || !runesEq(f[i:i+len(w)], w) {
				continue
			}
			out = append(out, [2]int{i, i + len(w)})
			found = true
			i += len(w) - 1
		}
		if found {
			words++
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	// drop overlaps (a word inside another)
	var merged [][2]int
	for _, r := range out {
		if n := len(merged); n > 0 && r[0] < merged[n-1][1] {
			if r[1] > merged[n-1][1] {
				merged[n-1][1] = r[1]
			}
			continue
		}
		merged = append(merged, r)
	}
	return merged, words
}

func runesEq(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---- the per-session text cache ---------------------------------------------

type barDoc struct {
	mod   time.Time
	size  int64
	raw   string
	low   string // foldString(raw, true): the case-insensitive prefilter
	title string
}

var barDocs = struct {
	sync.Mutex
	m map[string]*barDoc
}{m: map[string]*barDoc{}}

// barDocFor is the cached text of a note, re-read when it changed.
func barDocFor(path string, info fs.FileInfo) *barDoc {
	barDocs.Lock()
	d := barDocs.m[path]
	barDocs.Unlock()
	if d != nil && info != nil && d.mod.Equal(info.ModTime()) && d.size == info.Size() {
		return d
	}
	if info == nil {
		st, err := os.Stat(path)
		if err != nil {
			return nil
		}
		info = st
	}
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) {
		return nil
	}
	raw := string(data)
	d = &barDoc{mod: info.ModTime(), size: info.Size(), raw: raw, low: foldString(raw, true), title: noteTitleOf(path, raw)}
	barDocs.Lock()
	barDocs.m[path] = d
	barDocs.Unlock()
	return d
}

// forgetBarDocs drops the cache (sign-out, book revoked: LGPD §11).
func forgetBarDocs() {
	barDocs.Lock()
	barDocs.m = map[string]*barDoc{}
	barDocs.Unlock()
}

// noteTitleOf is the frontmatter title, else the file name.
func noteTitleOf(path, raw string) string {
	if strings.HasPrefix(raw, "---") {
		end := strings.Index(raw[3:], "\n---")
		if end > 0 {
			for _, l := range strings.Split(raw[3:3+end], "\n") {
				if v, ok := strings.CutPrefix(l, "title:"); ok {
					v = strings.Trim(strings.TrimSpace(v), `"'`)
					if v != "" {
						return v
					}
				}
			}
		}
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// ---- the scan ---------------------------------------------------------------

// barSearchMsg is one streamed batch of a search.
type barSearchMsg struct {
	gen       int
	hits      []barHit
	notes     int // notes with hits in this batch
	done      bool
	truncated bool
	ch        <-chan barSearchMsg
}

// barSearchTickMsg fires when the term rested barSearchRest.
type barSearchTickMsg struct{ gen int }

// barSearchBook scans root for q, calling emit with batches of hits (in
// path order) until the cap, the scan bound or ctx ends it. It returns
// whether the result is partial.
func barSearchBook(ctx context.Context, root string, q barQuery, emit func([]barHit, int)) bool {
	if len(q.words) == 0 {
		return false
	}
	lowWords := make([]string, len(q.words))
	for i, w := range q.words {
		lowWords[i] = foldString(string(w), true)
	}
	total, scanned := 0, 0
	truncated := false
	var batch []barHit
	batchNotes := 0
	lastEmit := time.Now()
	flush := func() {
		if len(batch) > 0 {
			emit(batch, batchNotes)
			batch, batchNotes = nil, 0
		}
		lastEmit = time.Now()
	}
	errStop := fs.SkipAll
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			return errStop
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || !filesystem.IsNoteFile(d.Name()) {
			return nil
		}
		if scanned >= barScanMaxNotes {
			truncated = true
			return errStop
		}
		scanned++
		info, _ := d.Info()
		doc := barDocFor(p, info)
		if doc == nil {
			return nil
		}
		for _, w := range lowWords {
			if !strings.Contains(doc.low, w) {
				return nil
			}
		}
		hits := barNoteHits(doc, q)
		if len(hits) == 0 {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		for i := range hits {
			hits[i].path, hits[i].rel, hits[i].title = p, rel, doc.title
		}
		if total+len(hits) > barHitCap {
			hits = hits[:barHitCap-total]
			truncated = true
		}
		batch = append(batch, hits...)
		batchNotes++
		total += len(hits)
		if total >= barHitCap {
			return errStop
		}
		if time.Since(lastEmit) > 25*time.Millisecond {
			flush()
		}
		return nil
	})
	flush()
	return truncated
}

// barNoteHits is a note's best lines: every word must appear somewhere
// in the note (case per q); lines with more words first, then by line;
// at most barHitsPerNote.
func barNoteHits(doc *barDoc, q barQuery) []barHit {
	text := doc.raw
	if q.cased {
		for _, w := range q.words {
			if !strings.Contains(foldString(text, false), string(w)) {
				return nil
			}
		}
	}
	type cand struct {
		hit   barHit
		words int
	}
	var cands []cand
	n := 0
	for line := range strings.SplitSeq(text, "\n") {
		n++
		line = strings.TrimRight(line, "\r")
		rs, words := q.matchRanges(line)
		if words == 0 {
			continue
		}
		snip, rr := snippetAround(line, rs, barSnippetRunes)
		cands = append(cands, cand{barHit{line: n, text: snip, ranges: rr}, words})
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].words > cands[j].words })
	if len(cands) > barHitsPerNote {
		cands = cands[:barHitsPerNote]
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].hit.line < cands[j].hit.line })
	out := make([]barHit, len(cands))
	for i, c := range cands {
		out[i] = c.hit
	}
	return out
}

// snippetAround trims line to at most n runes keeping the first match in
// view, shifting the ranges to the trimmed text.
func snippetAround(line string, rs [][2]int, n int) (string, [][2]int) {
	r := []rune(line)
	start := 0
	// leading indentation never helps a snippet
	for start < len(r) && (r[start] == ' ' || r[start] == '\t') {
		start++
	}
	if len(rs) > 0 && rs[0][0] < start {
		start = rs[0][0]
	}
	if len(r)-start > n && len(rs) > 0 && rs[0][1] > start+n {
		start = max(0, rs[0][0]-n/4)
	}
	end := min(len(r), start+n)
	var out [][2]int
	for _, x := range rs {
		a, b := x[0]-start, x[1]-start
		if b <= 0 || a >= end-start {
			continue
		}
		out = append(out, [2]int{max(0, a), min(end-start, b)})
	}
	return string(r[start:end]), out
}

// startBarSearch runs the scan in the background, streaming batches on a
// channel; the returned cmd reads the first one.
func startBarSearch(ctx context.Context, root, term string, gen int) tea.Cmd {
	ch := make(chan barSearchMsg, 8)
	q := parseTextQuery(term)
	go func() {
		defer close(ch)
		send := func(m barSearchMsg) bool {
			m.gen, m.ch = gen, ch
			select {
			case ch <- m:
				return true
			case <-ctx.Done():
				return false
			}
		}
		trunc := barSearchBook(ctx, root, q, func(h []barHit, notes int) {
			send(barSearchMsg{hits: h, notes: notes})
		})
		if ctx.Err() == nil {
			send(barSearchMsg{done: true, truncated: trunc})
		}
	}()
	return waitBarSearch(ch)
}

func waitBarSearch(ch <-chan barSearchMsg) tea.Cmd {
	return func() tea.Msg {
		m, ok := <-ch
		if !ok {
			return nil
		}
		return m
	}
}
