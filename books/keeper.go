package books

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// One program looks after a mirrored folder (SPEC-LIVROS §2.3.1): two that write
// in it would each read what the other wrote as an edit of the person. It says so
// in `<book>/.lumi/mirror.json` and in the `keeper` of the row in books.yaml. The
// terminal writes neither yet, so every mark it finds is another's, even one that
// says "tui": a copy of a folder carries its mark along.

// KeeperTUI is this program in Book.Keeper.
const KeeperTUI = "tui"

// markVersion is the newest mirror.json this lumi reads.
const markVersion = 1

// KeptError: the folder Path, which is the one asked about, one above it or one
// in it, is looked after by another program.
type KeptError struct {
	Path string
	// Keeper is that program, "" when the mark cannot be read or is newer than
	// this lumi knows. Since is when it was linked, zero when not known.
	Keeper string
	Since  time.Time
}

func (e *KeptError) Error() string {
	if e.Since.IsZero() {
		return i18n.T(i18n.CliBooksKept, e.Path, keeperName(e.Keeper))
	}
	return i18n.T(i18n.CliBooksKeptSince, e.Path, keeperName(e.Keeper), e.Since.Local().Format("2006-01-02"))
}

// keeperName is for the person. Any program can write any name.
func keeperName(k string) string {
	switch k = strings.TrimSpace(clean(k)); k {
	case "":
		return i18n.T(i18n.CliBooksKeeperOther)
	case "apple":
		return "Lumi.app"
	case KeeperTUI:
		return i18n.T(i18n.CliBooksKeeperTUI)
	case "desktop":
		return "lumi desktop"
	}
	return strconv.Quote(k)
}

// Marked is the KeptError of the mark in dir itself, nil when there is none.
func Marked(dir string) *KeptError {
	data, err := os.ReadFile(filepath.Join(dir, ".lumi", "mirror.json"))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	e := &KeptError{Path: dir}
	var m struct {
		V      int       `json:"v"`
		Keeper string    `json:"keeper"`
		Since  time.Time `json:"since"`
	}
	if err == nil && json.Unmarshal(data, &m) == nil && m.V <= markVersion {
		e.Keeper, e.Since = m.Keeper, m.Since
	}
	return e
}

// KeptBy says who looks after dir, a folder in it or one around it: ask before
// linking dir. It goes by the marks, with every link resolved, and by the rows of
// books.yaml. nil when nobody does.
func (r *Registry) KeptBy(dir string) error {
	dir = resolve(dir)
	for d := dir; ; d = filepath.Dir(d) {
		if e := Marked(d); e != nil {
			return e
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	for _, b := range r.Others {
		if b.Path == "" {
			continue
		}
		if p := resolve(b.AbsPath()); within(p, dir) || within(dir, p) {
			return &KeptError{Path: p, Keeper: b.Keeper}
		}
	}
	var found *KeptError
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir // cannot be read, so it is not mirrored either
			}
			return nil
		}
		if !d.IsDir() || p == dir {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir // lumi never goes there
		}
		if found = Marked(p); found != nil {
			return filepath.SkipAll
		}
		return nil
	})
	if found != nil {
		return found
	}
	return nil
}

// resolve is the absolute p with the links of the part of it that exists
// resolved.
func resolve(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = filepath.Clean(p)
	rest := ""
	for d := p; ; d = filepath.Dir(d) {
		if real, err := filepath.EvalSymlinks(d); err == nil {
			return filepath.Join(real, rest)
		}
		if filepath.Dir(d) == d {
			return p
		}
		rest = filepath.Join(filepath.Base(d), rest)
	}
}

// within: p is dir or is in it.
func within(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// OtherByVaultID is the row of another program for a server's book, or nil. It
// counts for the rule of one book per vault_id (§2.4).
func (r *Registry) OtherByVaultID(vaultID string) *Book {
	vaultID = NormalizeID(vaultID)
	for i := range r.Others {
		if b := &r.Others[i]; vaultID != "" && b.IsBound() && b.VaultID == vaultID {
			return b
		}
	}
	return nil
}

// HasID: some row, of any program, has the id.
func (r *Registry) HasID(id string) bool { return r.Get(id) != nil || r.other(id) }

func (r *Registry) other(id string) bool {
	id = NormalizeID(id)
	for _, b := range r.Others {
		if b.ID == id {
			return true
		}
	}
	return false
}
