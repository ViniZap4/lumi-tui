// tui-client/filesystem/parser.go
package filesystem

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/vinizap/lumi/tui-client/domain"
	"gopkg.in/yaml.v3"
)

// frontmatterFence is the literal three-dash marker. To count as a
// frontmatter fence we require the three dashes to occupy a whole line
// — i.e. either at byte 0 or immediately after a `\n`, followed by
// `\n` or `\r\n`. A horizontal rule embedded mid-document (`\n\n---\n\n`)
// must NOT be mistaken for a frontmatter close.
const frontmatterFence = "---"

// ReadNote loads a markdown file. Three branches:
//
//  1. The file starts with a frontmatter fence and we find a matching
//     closing fence on its own line: parse the YAML in between and use
//     the rest as the body. Note.HadFrontmatter = true.
//  2. The file does not start with a fence (or has no closing fence):
//     treat it as plain markdown. Synthesise ID/Title from the filename
//     and stat the file for timestamps. Note.HadFrontmatter = false.
//  3. The file looks like it has frontmatter but the YAML inside is
//     unparseable: surface a warning *and* fall back to plain-markdown
//     metadata so the note still loads. We trade a strict round-trip
//     for not silently dropping the user's note. ListNotes used to skip
//     these entirely, which the user perceived as "lumi can't see my
//     notes".
//
// In every case ReadNote returns a non-nil Note when the file is
// readable. A nil-Note error means we couldn't even read bytes (perm,
// gone) — that's the only condition a caller should treat as a hard
// failure.
func ReadNote(path string) (*domain.Note, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseNote(path, data)
}

// ParseNote is ReadNote on bytes already read from path (a caller that
// also needs the raw head reads the file once).
func ParseNote(path string, data []byte) (*domain.Note, error) {
	note := &domain.Note{Path: path}

	if IsCanvas(path) {
		// JSON Canvas: no frontmatter ever; id = file name, title = the
		// name without ".canvas" (server contract).
		fillAutoMetadata(note, path, data)
		note.ID = filepath.Base(path)
		note.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		return note, nil
	}

	yamlBytes, body, hasFrontmatter := splitFrontmatter(data)
	if !hasFrontmatter {
		fillAutoMetadata(note, path, data)
		return note, nil
	}
	note.Head, _ = splitHead(data)

	// Try to parse the frontmatter. If it fails, fall back to plain
	// metadata so the note still appears in lists — but keep the
	// original YAML bytes on the note, which marks its fields as not the
	// header's own.
	if err := yaml.Unmarshal(yamlBytes, note); err != nil {
		fillAutoMetadata(note, path, body)
		note.HadFrontmatter = true
		note.RawFrontmatter = append([]byte(nil), bytes.TrimRight(yamlBytes, "\n")...)
		note.Content = string(bytes.TrimSpace(body))
		// valid YAML with a value of another type (`tags: a`): the id and
		// the title still count. Sync knows the note by that id, never by
		// one made from the file name.
		if r, err := headerRoot(string(yamlBytes)); err == nil {
			if i := find(r, "title"); i >= 0 && r.Content[i+1].Kind == yaml.ScalarNode && r.Content[i+1].Value != "" {
				note.Title = r.Content[i+1].Value
			}
			note.ID = ""
			if i := find(r, "id"); i >= 0 && r.Content[i+1].Kind == yaml.ScalarNode && r.Content[i+1].ShortTag() != "!!null" {
				note.ID = r.Content[i+1].Value
			}
		}
		// Return the note plus a soft error so callers (e.g. a future
		// "show warnings" mode) can surface the parse problem. The
		// caller's contract: a non-nil note + non-nil error means
		// "loaded with degraded metadata".
		return note, fmt.Errorf("frontmatter parse failed for %s: %w", path, err)
	}

	note.Content = string(bytes.TrimSpace(body))
	note.HadFrontmatter = true
	return note, nil
}

// splitFrontmatter inspects data for a leading YAML frontmatter block
// and returns (yaml, body, true) when it finds one. A frontmatter block
// must:
//
//   - Start at byte 0 with the literal "---".
//   - Be followed by a newline.
//   - Have a matching "---" line later in the file (also at start of
//     line and followed by a newline or EOF).
//
// Any deviation -> (nil, data, false).
//
// Crucially this rejects the case where the file simply contains a
// markdown horizontal rule mid-document: SplitN-on-"---" used to match
// that and emit garbage to the YAML parser.
func splitFrontmatter(data []byte) ([]byte, []byte, bool) {
	if !startsWithFence(data) {
		return nil, data, false
	}
	// Skip the opening fence line (3 chars + newline; account for CRLF).
	rest := skipLine(data, len(frontmatterFence))
	if rest == nil {
		return nil, data, false
	}

	// Scan rest for a closing fence at the start of a line.
	// We walk by lines so we don't get confused by `---` embedded
	// in a body paragraph.
	closeOff := findFenceLine(rest)
	if closeOff < 0 {
		// No closing fence → not frontmatter; treat as plain markdown.
		return nil, data, false
	}

	yamlBytes := rest[:closeOff]
	// Skip the closing fence line itself.
	body := skipLine(rest[closeOff:], len(frontmatterFence))
	if body == nil {
		body = []byte{}
	}
	return yamlBytes, body, true
}

// startsWithFence reports whether data begins with the literal "---"
// followed by a newline (or CRLF). Anchored at byte 0 only.
func startsWithFence(data []byte) bool {
	if !bytes.HasPrefix(data, []byte(frontmatterFence)) {
		return false
	}
	rest := data[len(frontmatterFence):]
	if len(rest) == 0 {
		return false
	}
	if rest[0] == '\n' {
		return true
	}
	if len(rest) >= 2 && rest[0] == '\r' && rest[1] == '\n' {
		return true
	}
	return false
}

// skipLine returns data with the first `prefixLen` bytes plus the
// following line terminator stripped. Returns nil if there's no line
// terminator (caller should treat as no-frontmatter or no-close).
func skipLine(data []byte, prefixLen int) []byte {
	if len(data) < prefixLen {
		return nil
	}
	rest := data[prefixLen:]
	switch {
	case len(rest) >= 2 && rest[0] == '\r' && rest[1] == '\n':
		return rest[2:]
	case len(rest) >= 1 && rest[0] == '\n':
		return rest[1:]
	default:
		return nil
	}
}

// findFenceLine scans data line-by-line and returns the byte offset
// where a "---"-only line starts (i.e. where the closing fence begins).
// Returns -1 if no such line is found.
//
// A line is the closing fence iff its content (excluding the line
// terminator) is exactly "---". Lines that begin with "---" but contain
// further characters do NOT close.
func findFenceLine(data []byte) int {
	off := 0
	for off < len(data) {
		// Find the next newline.
		nl := bytes.IndexByte(data[off:], '\n')
		var line []byte
		var lineLen int
		if nl < 0 {
			line = data[off:]
			lineLen = len(line)
		} else {
			line = data[off : off+nl]
			lineLen = nl + 1
		}
		// Strip an optional trailing CR.
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if string(line) == frontmatterFence {
			return off
		}
		off += lineLen
		if nl < 0 {
			break
		}
	}
	return -1
}

// fillAutoMetadata populates a Note from filename + content for files
// that have no (or unparseable) frontmatter. ID is generated from the
// stem; Title humanises the same. Tags are empty. Timestamps come from
// the filesystem. HadFrontmatter is left false so writers preserve the
// plain-markdown format.
func fillAutoMetadata(note *domain.Note, path string, data []byte) {
	baseName := strings.TrimSuffix(filepath.Base(path), ".md")
	note.ID = generateIDFromStem(baseName)
	note.Title = humanizeFilename(baseName)
	note.Tags = []string{}
	note.Content = string(bytes.TrimSpace(data))

	if info, err := os.Stat(path); err == nil {
		note.CreatedAt = info.ModTime()
		note.UpdatedAt = info.ModTime()
	}
}

// WriteNote writes a note to disk, atomically.
//
//   - HadFrontmatter false: only the content. Plain markdown stays plain.
//   - A header that exists (in the file, else note.Head) keeps its bytes;
//     only the lines of id, title, tags and dates that differ from what was
//     read change. One lumi cannot parse is not touched at all.
//   - Neither: a new note, with a whole header from the struct.
func WriteNote(note *domain.Note) error { return writeNote(note, true, "") }

// ReplaceBody writes note.Content under the header the file has now (else
// note.Head), whatever the other fields say.
func ReplaceBody(note *domain.Note) error { return writeNote(note, false, "") }

// writeNote is WriteNote (fields) or ReplaceBody. A new file gets the mode
// of the file like, when there is one.
func writeNote(note *domain.Note, fields bool, like string) error {
	if !note.HadFrontmatter {
		return writeHeadBody(note.Path, like, "", note.Content)
	}
	head := ""
	data, err := os.ReadFile(note.Path)
	switch {
	case err == nil:
		head, _ = splitHead(data)
	case !os.IsNotExist(err):
		return err
	}
	if head == "" {
		head = note.Head
	}
	if head == "" {
		var fm bytes.Buffer
		enc := yaml.NewEncoder(&fm)
		enc.SetIndent(2)
		if err := enc.Encode(note); err != nil {
			return fmt.Errorf("encode frontmatter: %w", err)
		}
		_ = enc.Close()
		return writeHeadBody(note.Path, like, "---\n"+fm.String()+"---\n\n", note.Content)
	}
	if fields && len(note.RawFrontmatter) == 0 {
		read := note.Head
		if read == "" {
			read = head
		}
		was, err := ParseNote(note.Path, []byte(read))
		if err != nil {
			return ErrHeader
		}
		if head, err = editHead(head, fieldChanges(was, note)...); err != nil {
			return err
		}
	}
	return writeHeadBody(note.Path, like, head, note.Content)
}

// fieldChanges are the header changes that make was into now.
func fieldChanges(was, now *domain.Note) (out []headerChange) {
	if now.ID != was.ID {
		c := headerChange{key: "id"}
		if now.ID != "" {
			c = setText("id", now.ID)
		}
		out = append(out, c)
	}
	if now.Title != was.Title {
		out = append(out, setText("title", now.Title))
	}
	if !now.CreatedAt.IsZero() && !now.CreatedAt.Equal(was.CreatedAt) {
		out = append(out, setTime("created_at", now.CreatedAt))
	}
	if !now.UpdatedAt.IsZero() && !now.UpdatedAt.Equal(was.UpdatedAt) {
		out = append(out, setTime("updated_at", now.UpdatedAt))
	}
	if !slices.Equal(now.Tags, was.Tags) {
		n := &yaml.Node{}
		_ = n.Encode(append([]string{}, now.Tags...))
		out = append(out, headerChange{key: "tags", value: n})
	}
	return out
}

// RealPath is the file a symlink leads to, else path itself. A write through
// a temp file and a rename goes there, or the link would become a file.
func RealPath(path string) string {
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		return path
	}
	if real, ok := resolve(path); ok {
		return real
	}
	return path
}

// atomicWriteFile writes data to path via temp + rename, so readers
// never see a partially-written file. The temp file lives in the same
// directory as the target so the rename is on the same filesystem and
// therefore atomic on POSIX.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	path = RealPath(path)
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".lumi-tmp-*")
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp: %w", err)
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("chmod temp: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}

// ListNotes enumerates *.md files at dir (non-recursive). Files that
// can't be read are skipped (they wouldn't be openable from the UI
// anyway), but parse warnings are not fatal — see ReadNote for the
// graceful-fallback contract.
func ListNotes(dir string) ([]*domain.Note, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var notes []*domain.Note
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		// Skip dot-prefixed files so .DS_Store-style noise doesn't
		// surface as a "note". (.md prefixed with a dot is unusual but
		// possible on hidden-by-convention notes.)
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		note, _ := ReadNote(path) // soft errors carry a Note; only nil
		// note means the file was unreadable.
		if note == nil {
			continue
		}
		notes = append(notes, note)
	}
	return notes, nil
}

// humanizeFilename converts a filename like "my-note" or "my_note" to
// "My Note".
func humanizeFilename(name string) string {
	name = strings.NewReplacer("-", " ", "_", " ").Replace(name)
	words := strings.Fields(name)
	for i, w := range words {
		runes := []rune(w)
		if len(runes) == 0 {
			continue
		}
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}
	if len(words) == 0 {
		return name
	}
	return strings.Join(words, " ")
}

// generateIDFromStem normalises a filename stem to a slug used as
// Note.ID for plain-markdown files. Permits ASCII alnum and hyphen;
// folds whitespace/underscore to hyphen; lowercases. Unicode is folded
// to '-' (lossy by design — IDs are filesystem-friendly identifiers,
// not display names).
func generateIDFromStem(stem string) string {
	stem = strings.ToLower(strings.TrimSpace(stem))
	var b strings.Builder
	prevHyphen := true
	for _, r := range stem {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevHyphen = false
		default:
			if !prevHyphen {
				b.WriteByte('-')
				prevHyphen = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "note"
	}
	return out
}

// ListFolders enumerates immediate subdirectories at root. Hidden dirs
// (".lumi", ".git", etc.) are skipped.
func ListFolders(root string) ([]*domain.Folder, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	var folders []*domain.Folder
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		folders = append(folders, &domain.Folder{
			Name: entry.Name(),
			Path: filepath.Join(root, entry.Name()),
		})
	}

	return folders, nil
}

// ReadRaw returns a note file split into its frontmatter block (the raw
// bytes including both `---` fences and what follows up to the body,
// "" when there is none) and its body (leading/trailing whitespace
// trimmed, as ReadNote returns it).
func ReadRaw(path string) (head, body string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	h, b := splitHead(data)
	return h, string(bytes.TrimSpace(b)), nil
}

// splitHead splits data into the verbatim frontmatter head (fences and
// the blank lines after them) and the body.
func splitHead(data []byte) (string, []byte) {
	_, body, ok := splitFrontmatter(data)
	if !ok {
		return "", data
	}
	headLen := len(data) - len(body)
	trimmed := bytes.TrimLeft(body, "\r\n")
	headLen += len(body) - len(trimmed)
	return string(data[:headLen]), trimmed
}

// WriteBody replaces a note's body and keeps its frontmatter byte for
// byte. When bump is set and the frontmatter has an `updated_at:` line,
// only that value changes. Atomic.
func WriteBody(path, body string, bump bool, now time.Time) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	head, _ := splitHead(data)
	if head != "" && bump {
		head, _ = editHead(head, setTime("updated_at", now).ifPresent())
	}
	return writeHeadBody(path, "", head, body)
}

// WriteHead writes the note file of head and body, both typed by hand.
func WriteHead(path, head, body string) error { return writeHeadBody(path, "", head, body) }

// TypedHead splits a text that opens with a header: what is between its fences
// is a YAML mapping with something in it. Anything else there is text with
// rules, even if it stands at the top. The fences may have blanks after them;
// head has them without.
func TypedHead(text string) (head, body string, ok bool) {
	fixed, ok := trimFences(text)
	if !ok {
		return "", text, false
	}
	y, _, _ := splitFrontmatter([]byte(fixed))
	if r, err := headerRoot(string(y)); err != nil || r == nil {
		return "", text, false
	}
	head, b := splitHead([]byte(fixed))
	return head, string(b), true
}

// trimFences reports a block between two fences at the top of text, and is text
// without the blanks after them. LFM §2.2 wants a bare `---`, but Lumi.app and
// parts of the web client also take `--- ` as a fence.
func trimFences(text string) (string, bool) {
	if !strings.HasPrefix(text, frontmatterFence) {
		return text, false
	}
	lines := strings.SplitAfter(text, "\n")
	fence := func(l string) bool { return strings.TrimRight(l, " \t\r\n") == frontmatterFence }
	if !fence(lines[0]) {
		return text, false
	}
	for i := 1; i < len(lines); i++ {
		if fence(lines[i]) {
			for _, j := range []int{0, i} {
				lines[j] = frontmatterFence + strings.TrimLeft(lines[j][len(frontmatterFence):], " \t")
			}
			return strings.Join(lines, ""), true
		}
	}
	return text, false
}

// looseHead: only the programs that allow blanks after a fence read a header at
// the top of text.
func looseHead(text string) bool {
	_, block := trimFences(text)
	_, _, exact := splitFrontmatter([]byte(text))
	return block && !exact
}

// plainText is the file of a note without a header. A body that opens with a
// `---` rule gets a blank line first, so that what follows is not read as one.
func plainText(body string) string {
	out := strings.TrimRight(body, "\n") + "\n"
	if _, ok := trimFences(out); ok {
		return "\n" + out
	}
	return out
}

// joinBody is the note file of head and body. The blank lines after the
// closing fence are head's (splitHead), so the ones body starts with (a
// server text may) are not added to them on every write.
func joinBody(head, body string) string {
	if head == "" {
		return plainText(body)
	}
	if !strings.HasSuffix(head, "\n") {
		head += "\n"
	}
	body = strings.TrimRight(strings.TrimLeft(body, "\r\n"), "\n")
	if body == "" {
		return head
	}
	return head + body + "\n"
}

// writeHeadBody writes a note file with the mode it has, else the mode of
// the file like.
func writeHeadBody(path, like, head, body string) error {
	out := joinBody(head, body)
	if head == "" && looseHead(body) {
		// A block that Lumi.app reads as this file's header stays one there.
		if data, err := os.ReadFile(path); err == nil && looseHead(string(data)) {
			out = strings.TrimPrefix(out, "\n")
		}
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	} else if info, err := os.Stat(like); err == nil {
		perm = info.Mode().Perm()
	}
	return atomicWriteFile(path, []byte(out), perm)
}

// IsCanvas reports a JSON Canvas file (`.canvas`).
func IsCanvas(path string) bool { return strings.HasSuffix(strings.ToLower(path), ".canvas") }

// IsNoteFile reports the files a book holds: markdown notes and canvases.
func IsNoteFile(name string) bool {
	l := strings.ToLower(name)
	return strings.HasSuffix(l, ".md") || strings.HasSuffix(l, ".canvas")
}

var plainYAML = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)

// YAMLID is id as the value of a header's `id:` line, quoted by the server's
// rule: a bare 2026-12-22 is a date, and `no` a boolean.
func YAMLID(id string) string {
	switch strings.ToLower(id) {
	case "true", "false", "null", "yes", "no", "on", "off", "y", "n":
		return strconv.Quote(id)
	}
	if !plainYAML.MatchString(id) {
		return strconv.Quote(id)
	}
	return id
}

// HasHeaderID reports whether n.ID is the id its header says, not one made
// from the file name. A header with a value of another type still says it.
func HasHeaderID(n *domain.Note) bool {
	if !n.HadFrontmatter || n.ID == "" {
		return false
	}
	if len(n.RawFrontmatter) == 0 {
		return true
	}
	_, err := headerRoot(string(n.RawFrontmatter))
	return err == nil
}
