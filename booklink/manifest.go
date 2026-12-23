// Package booklink is the client side of "link a local book to a server
// by uploading it" (docs/SPEC-LIVROS-SERVIDORES.md §2): the manifest scan,
// the resumable job file, batching against POST /api/vaults/:vault/import
// and the final report. It holds no copy: user-facing text lives in the
// command layer.
package booklink

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vinizap/lumi/tui-client/attachments"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"gopkg.in/yaml.v3"
)

// Kind is the manifest kind of a file.
type Kind string

const (
	KindNote   Kind = "note"
	KindCanvas Kind = "canvas"
	KindFile   Kind = "file"
)

// State is the per-file job state (§2.3).
type State string

const (
	StatePending  State = "pending"
	StateSent     State = "sent"
	StateExists   State = "exists"
	StateConflict State = "conflict"
	StateSkipped  State = "skipped"
	StateFailed   State = "failed"
)

// Resolution of a merge conflict (§2.5, owner decision 1).
const (
	KeepBoth   = "keep_both"
	KeepLocal  = "keep_local"
	KeepServer = "keep_server"
	Skip       = "skip"
)

// Limits that mirror the server (server/docs/IMPORT.md).
const (
	MaxNoteBytes       = 4 << 20
	DefaultMaxFileMB   = 25
	MaxBatchNotes      = 100
	MaxBatchBytes      = 7 << 20 // under the server's 8 MiB of text
	growthPercent      = 20
	ReasonTooLarge     = "too_large"
	ReasonInvalidUTF8  = "invalid_utf8"
	ReasonInvalidPath  = "invalid_path"
	ReasonExcluded     = "excluded"
	ReasonVanished     = "vanished"
	ReasonKeepServer   = "keep_server"
	ReasonUnsupported  = "unsupported"
	ReasonForbidden    = "forbidden"
	ReasonFileExists   = "file_exists"
	sensitivePatternRE = `(?i)senha|password|token|cpf|chave`
)

var sensitiveRE = regexp.MustCompile(sensitivePatternRE)

// Conflict is what a dry-run found on the server for an entry.
type Conflict struct {
	Kind        string `json:"kind"` // "id" | "path"
	OtherNoteID string `json:"other_note_id,omitempty"`
	OtherPath   string `json:"other_path,omitempty"`
}

// Entry is one file of the manifest and its job state.
type Entry struct {
	Path   string `json:"path"`
	Kind   Kind   `json:"kind"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	NoteID string `json:"note_id,omitempty"`
	Key    string `json:"key"`
	State  State  `json:"state"`
	Err    string `json:"err,omitempty"`
	MTime  string `json:"mtime,omitempty"`

	// Status is the server's last word (created|exists|updated|...).
	Status string `json:"status,omitempty"`
	// ServerID/ServerPath: where the server put it (a keep_both copy
	// lands at another path with another id).
	ServerID   string    `json:"server_id,omitempty"`
	ServerPath string    `json:"server_path,omitempty"`
	Epoch      string    `json:"epoch,omitempty"`
	Conflict   *Conflict `json:"conflict,omitempty"`
	Resolution string    `json:"resolution,omitempty"` // the person's choice
	Resolved   string    `json:"resolved,omitempty"`   // what the server applied

	// Sensitive is a non-blocking hint (§3.4); never persisted.
	Sensitive bool `json:"-"`
}

// IsNote reports markdown and canvas entries (the import route).
func (e Entry) IsNote() bool { return e.Kind == KindNote || e.Kind == KindCanvas }

// Manifest is the scan result.
type Manifest struct {
	Entries []Entry
	// Ignored counts files left out silently (hidden, unsupported types).
	Ignored int
	// Copies counts the local conflict copies among them: they stay on
	// this device, and the person is told.
	Copies int
	// CopiesSent counts the ones an older lumi sent (Job.CopiesSent), not in
	// Copies.
	CopiesSent int
}

// ScanOpts tunes Scan.
type ScanOpts struct {
	// MaxFileBytes caps an attachment; 0 = the server default (25 MiB).
	MaxFileBytes int64
	// Now stamps nothing today; kept for deterministic keys in tests.
	NewKey func() string
}

// Scan walks root (no network) and builds the manifest: notes (*.md,
// *.canvas) and allow-listed attachments, skipping dotfiles/dot-folders
// (.git, .obsidian, .trash, .lumi), symlinks and the app's state. The
// result is sorted by path, so every client builds the same manifest for
// the same folder.
func Scan(root string, o ScanOpts) (*Manifest, error) {
	if o.MaxFileBytes <= 0 {
		o.MaxFileBytes = DefaultMaxFileMB << 20
	}
	newKey := o.NewKey
	if newKey == nil {
		newKey = NewULID
	}
	m := &Manifest{}
	err := filesystem.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if p == root {
			return nil
		}
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			m.Ignored++
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() { // symlinks, sockets, devices
			m.Ignored++
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		lower := strings.ToLower(rel)
		var kind Kind
		switch {
		case attachments.IsConflictCopy(rel):
			m.Ignored++
			m.Copies++
			return nil
		case strings.HasSuffix(lower, ".md"):
			kind = KindNote
		case strings.HasSuffix(lower, ".canvas"):
			kind = KindCanvas
		case attachments.Allowed(rel):
			kind = KindFile
		default:
			m.Ignored++
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		e := Entry{Path: rel, Kind: kind, Size: info.Size(), Key: newKey(), State: StatePending,
			MTime: info.ModTime().UTC().Format(time.RFC3339)}
		if !validRelPath(rel) {
			e.State, e.Err = StateSkipped, ReasonInvalidPath
			e.SHA256 = ""
			m.Entries = append(m.Entries, e)
			return nil
		}
		if e.IsNote() {
			data, rerr := os.ReadFile(p)
			if rerr != nil {
				e.State, e.Err = StateFailed, rerr.Error()
				m.Entries = append(m.Entries, e)
				return nil
			}
			e.SHA256 = sum(data)
			e.Size = int64(len(data))
			switch {
			case len(data) > MaxNoteBytes:
				e.State, e.Err = StateSkipped, ReasonTooLarge
			case !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0:
				e.State, e.Err = StateSkipped, ReasonInvalidUTF8
			default:
				e.NoteID = NoteID(rel, string(data))
				e.Sensitive = sensitiveHint(rel, string(data))
			}
		} else {
			h, herr := hashFile(p)
			if herr != nil {
				e.State, e.Err = StateFailed, herr.Error()
			} else {
				e.SHA256 = h
			}
			if e.State == StatePending && e.Size > o.MaxFileBytes {
				e.State, e.Err = StateSkipped, ReasonTooLarge
			}
			e.Sensitive = sensitiveRE.MatchString(rel)
		}
		m.Entries = append(m.Entries, e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(m.Entries, func(i, j int) bool { return m.Entries[i].Path < m.Entries[j].Path })
	return m, nil
}

// ApplyFileLimit re-marks pending attachments against the server's real
// limit (`max_file_mb` of GET /api/info) once it is known.
func (m *Manifest) ApplyFileLimit(maxMB int) {
	if maxMB <= 0 {
		return
	}
	limit := int64(maxMB) << 20
	for i := range m.Entries {
		e := &m.Entries[i]
		if e.Kind == KindFile && e.State == StatePending && e.Size > limit {
			e.State, e.Err = StateSkipped, ReasonTooLarge
		}
	}
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// validRelPath is the client's mirror of the server's path rules: no empty
// or dot-prefixed segment, no backslash or control character.
func validRelPath(p string) bool {
	if p == "" || len(p) > 1024 || !utf8.ValidString(p) || strings.HasPrefix(p, "/") {
		return false
	}
	for _, r := range p {
		if r == '\\' || unicode.IsControl(r) {
			return false
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") || strings.TrimSpace(seg) != seg {
			return false
		}
	}
	return true
}

// frontmatter returns the YAML block of a markdown file ("" when none).
func frontmatter(content string) string {
	if !strings.HasPrefix(content, "---\n") && !strings.HasPrefix(content, "---\r\n") {
		return ""
	}
	rest := content[strings.Index(content, "\n")+1:]
	for off := 0; off < len(rest); {
		nl := strings.IndexByte(rest[off:], '\n')
		line := rest[off:]
		if nl >= 0 {
			line = rest[off : off+nl]
		}
		if strings.TrimRight(line, "\r") == "---" {
			return rest[:off]
		}
		if nl < 0 {
			break
		}
		off += nl + 1
	}
	return ""
}

// NoteID is the id the server will give a file: the frontmatter `id`,
// else the path-derived one (a canvas is its path; a note the slug of its
// path without `.md`). The server's answer replaces this guess.
func NoteID(rel, content string) string {
	if strings.HasSuffix(strings.ToLower(rel), ".canvas") {
		return rel
	}
	if fm := frontmatter(content); fm != "" {
		var m map[string]any
		if yaml.Unmarshal([]byte(fm), &m) == nil {
			switch v := m["id"].(type) {
			case string:
				if s := strings.TrimSpace(v); s != "" {
					return s
				}
			case int:
				return fmt.Sprint(v)
			}
		}
	}
	return slug(strings.TrimSuffix(rel, path.Ext(rel)))
}

func slug(s string) string {
	var b strings.Builder
	dash := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "note"
	}
	return out
}

// HasFrontmatterID reports whether a markdown file already carries an id.
func HasFrontmatterID(content string) bool {
	fm := frontmatter(content)
	if fm == "" {
		return false
	}
	var m map[string]any
	if yaml.Unmarshal([]byte(fm), &m) != nil {
		return true // unparseable: leave the file alone
	}
	_, ok := m["id"]
	return ok
}

// WithID returns content with `id: <id>` added to its frontmatter (a new
// block when there is none). Everything else is preserved byte for byte.
func WithID(content, id string) string {
	nl := "\n"
	if strings.Contains(content, "\r\n") {
		nl = "\r\n"
	}
	if frontmatter(content) != "" {
		i := strings.Index(content, "\n") + 1
		return content[:i] + "id: " + filesystem.YAMLID(id) + nl + content[i:]
	}
	return "---" + nl + "id: " + filesystem.YAMLID(id) + nl + "---" + nl + nl + content
}

var idLineRE = regexp.MustCompile(`(?m)^id:[^\r\n]*`)

// SetID is WithID that replaces an existing frontmatter `id:` line.
func SetID(content, id string) string {
	fm := frontmatter(content)
	if fm != "" {
		start := strings.Index(content, "\n") + 1
		if loc := idLineRE.FindStringIndex(fm); loc != nil {
			return content[:start+loc[0]] + "id: " + filesystem.YAMLID(id) + content[start+loc[1]:]
		}
	}
	return WithID(content, id)
}

func sensitiveHint(rel, content string) bool {
	if sensitiveRE.MatchString(rel) {
		return true
	}
	fm := frontmatter(content)
	return fm != "" && sensitiveRE.MatchString(fm)
}

// Totals summarises a manifest for the disclosure (§3.4).
type Totals struct {
	Notes, Canvases, Files int
	Bytes                  int64
	Skipped                int
	Largest                []Entry
	TopFolders             []string
	Sensitive              []Entry
}

// Totals counts what would be sent (skipped entries are not).
func (m *Manifest) Totals() Totals {
	var t Totals
	folders := map[string]bool{}
	var sendable []Entry
	for _, e := range m.Entries {
		if e.State == StateSkipped {
			t.Skipped++
			continue
		}
		switch e.Kind {
		case KindNote:
			t.Notes++
		case KindCanvas:
			t.Canvases++
		default:
			t.Files++
		}
		t.Bytes += e.Size
		sendable = append(sendable, e)
		if i := strings.IndexByte(e.Path, '/'); i > 0 {
			folders[e.Path[:i]] = true
		}
		if e.Sensitive {
			t.Sensitive = append(t.Sensitive, e)
		}
	}
	sort.SliceStable(sendable, func(i, j int) bool { return sendable[i].Size > sendable[j].Size })
	if len(sendable) > 5 {
		sendable = sendable[:5]
	}
	t.Largest = sendable
	for f := range folders {
		t.TopFolders = append(t.TopFolders, f)
	}
	sort.Strings(t.TopFolders)
	return t
}

// Count is the number of files in the totals.
func (t Totals) Count() int { return t.Notes + t.Canvases + t.Files }

// NeedsDisclosure applies the §3.4 re-prompt rule against the last
// accepted disclosure: never accepted, a different server, growth of more
// than 20 percent in files or bytes, or a new top-level folder. prevFolders
// is the set recorded at that time (nil: unknown, then only the counts are
// compared).
func NeedsDisclosure(accepted bool, sameServer bool, prevFiles int, prevBytes int64, t Totals, prevFolders []string) bool {
	if !accepted || !sameServer {
		return true
	}
	if grew(int64(prevFiles), int64(t.Count())) || grew(prevBytes, t.Bytes) {
		return true
	}
	if prevFolders != nil {
		known := map[string]bool{}
		for _, f := range prevFolders {
			known[f] = true
		}
		for _, f := range t.TopFolders {
			if !known[f] {
				return true
			}
		}
	}
	return false
}

func grew(prev, now int64) bool {
	if prev <= 0 {
		return now > 0
	}
	return now*100 > prev*(100+growthPercent)
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewULID mints a ULID (48-bit ms time + 80 random bits).
func NewULID() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	for i := 5; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}
	_, _ = rand.Read(b[6:])
	var out [26]byte
	// 128 bits -> 26 base32 chars, high bits first (first char carries 3 bits).
	var acc uint
	bits := 0
	idx := 25
	for i := 15; i >= 0; i-- {
		acc |= uint(b[i]) << bits
		bits += 8
		for bits >= 5 && idx >= 0 {
			out[idx] = crockford[acc&31]
			acc >>= 5
			bits -= 5
			idx--
		}
	}
	if idx >= 0 {
		out[idx] = crockford[acc&31]
	}
	return string(out[:])
}

// marshalIndent is the job file encoding.
func marshalIndent(v any) ([]byte, error) { return json.MarshalIndent(v, "", " ") }
