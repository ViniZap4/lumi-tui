// Package attachments holds the client side of the server's attachments
// v1 contract (SPEC.md "Files"): which local files are book attachments
// and the path rules a server path must pass before it touches the disk.
package attachments

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// mimes is the server allowlist: lower-case extension → Content-Type.
// Notes (.md, .canvas) are never attachments.
var mimes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif",
	".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".ogg": "audio/ogg", ".wav": "audio/wav",
	".pdf": "application/pdf",
}

// MIME returns the Content-Type of an allow-listed name ("" otherwise).
func MIME(name string) string { return mimes[strings.ToLower(path.Ext(name))] }

// Allowed reports whether name has an allow-listed extension.
func Allowed(name string) bool { return MIME(name) != "" }

// IsConflictCopy reports a local "<name>.conflict-<ts>.<ext>" copy that
// sync made; those are never uploaded. The date is what tells it from a
// name somebody chose ("release.conflict-notes.md").
func IsConflictCopy(name string) bool { return conflictCopy.MatchString(path.Base(name)) }

var conflictCopy = regexp.MustCompile(`\.conflict-\d{8}[T-]\d{6}Z?(-\d+)?(\.[^.]+)?$`)

// ValidRel checks a book-relative, slash-separated path the way the
// server does: relative, no empty or dot-prefixed segment (no "..", no
// hidden files, no .lumi/), no backslash or control characters, and an
// allow-listed extension. Server-supplied paths pass through it before
// any disk write ("don't trust the wire").
func ValidRel(p string) error {
	if p == "" || len(p) > 1024 || !utf8.ValidString(p) {
		return fmt.Errorf("invalid file path %q", p)
	}
	if strings.HasPrefix(p, "/") {
		return fmt.Errorf("absolute file path %q", p)
	}
	for _, r := range p {
		if r == '\\' || unicode.IsControl(r) {
			return fmt.Errorf("invalid character in file path %q", p)
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") || strings.TrimSpace(seg) != seg {
			return fmt.Errorf("invalid segment in file path %q", p)
		}
	}
	if !Allowed(p) {
		return fmt.Errorf("file type not supported: %q", p)
	}
	return nil
}

// EscapePath percent-encodes each segment for the URL
// (`attachments/colado 2.png` → `attachments/colado%202.png`).
func EscapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}
