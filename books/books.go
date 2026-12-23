// Package books implements the client-side book registry of SPEC-LIVROS
// §2.3: `~/.config/lumi/books.yaml`. A "book" (livro) is the UI name for a
// vault; the file is shared byte-for-byte with the Apple client, so the
// writer here is hand-rolled to a fixed shape rather than delegated to a
// YAML library:
//
//   - fixed key order (id, name, kind, server_url, account, vault_id, path,
//     sort, added_at, last_opened_at, then the optional placement and
//     disclosure{server, at, files, bytes}, which are omitted, never
//     written as null, when absent: SPEC-LIVROS-SERVIDORES §3.1, §3.4);
//   - books ordered by `sort`, then `id`;
//   - timestamps in UTC with seconds and `Z`;
//   - a literal `null` for absent values;
//   - id, vault_id and active bare when they are canonical lowercase
//     UUIDs, otherwise double-quoted; name, server_url, account and path
//     always double-quoted; `kind`, `sort` and timestamps bare;
//   - escapes: \\ \" \n \t \r, other C0/DEL as \u00XX (uppercase hex);
//   - LF line endings and a single trailing newline.
//
// A key this lumi does not know, in the file or in a row, is written back
// after the known ones (Registry.Extra, Book.Extra, Disclosure.Extra); `keeper`
// is the last key of a row. The rows of another keeper are written back as they
// are (Registry.Others).
//
// Reading goes through yaml.v3 (tolerant of hand edits). A file whose
// `version` is newer than this build understands is loaded read-only:
// Save refuses to write it, so an older binary can never strip fields it
// does not know about — the very failure that made the spec choose a new
// file instead of a vaults.yaml v2.
package books

import (
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/internal/yamlrest"
	"gopkg.in/yaml.v3"
)

// FormatVersion is the books.yaml format this build reads and writes.
const FormatVersion = 1

// Header is the first line of every books.yaml written by a lumi client.
const Header = "# ~/.config/lumi/books.yaml — lumi book registry. Format: SPEC-LIVROS §2.3."

// SortStep is the gap between consecutive `sort` values.
const SortStep = 10

// Kind distinguishes a folder-only book from one bound to a server vault.
type Kind string

const (
	KindLocal Kind = "local"
	KindBound Kind = "bound"
)

// Book is one row of the registry.
type Book struct {
	ID           string // stable local UUID (lowercase); = vault_id when born from a clone
	Name         string
	Kind         Kind
	ServerURL    string // "" when local
	Account      string // username; "" when local
	VaultID      string // server id; "" when local or when a migrated binding is incomplete
	Path         string // as written (may be ~/-relative); "" when there is no mirror folder
	Sort         int
	AddedAt      time.Time
	LastOpenedAt time.Time // zero = never opened

	// Placement is the per-device statement about this folder
	// (SPEC-LIVROS-SERVIDORES §3.1): "local", "sync" or "" (absent).
	// Written only when set, so older files stay byte-identical.
	Placement string
	// Disclosure records the accepted first-upload disclosure (§3.4); nil
	// when none was accepted. Counts only, never content.
	Disclosure *Disclosure

	// Keeper is the program that mirrors the folder (SPEC-LIVROS §2.3.1), "" when
	// the row does not say.
	Keeper string

	// Alternates are other servers where the same vault_id is reachable
	// through one of this client's accounts (§2.4). In memory only.
	Alternates []Alternate
	// Extra is the YAML of the keys of the row this lumi does not know.
	Extra string
}

// Disclosure is the books.yaml `disclosure` block of a book entry:
//
//	disclosure:
//	  server: "https://lumi.example"
//	  at: 2026-12-06T12:00:00Z
//	  files: 120
//	  bytes: 345678
type Disclosure struct {
	Server string
	At     time.Time
	Files  int
	Bytes  int64
	// Extra is the YAML of the keys this lumi does not know.
	Extra string
}

// Alternate is another (server, account) through which a bound book's
// vault is also reachable (a federated copy).
type Alternate struct {
	ServerURL string
	Account   string
	Role      string // federation role on that server: "home", "follower" or ""
}

// IsBound reports whether the book is bound to a server vault.
func (b Book) IsBound() bool { return b.Kind == KindBound }

// IncompleteBinding is true for a bound book with no vault_id (a
// migrated vaults.yaml row whose folder had no `.lumi/vault.yaml`). Its
// sync state is "Erro: ligação incompleta" until relinked.
func (b Book) IncompleteBinding() bool { return b.IsBound() && b.VaultID == "" }

// AbsPath returns Path with a leading `~` expanded. "" when no folder.
func (b Book) AbsPath() string { return ExpandHome(b.Path) }

// Registry is the parsed books.yaml.
type Registry struct {
	Version int
	Active  string // TUI-only: id of the active book; "" = none recorded
	Books   []Book
	// Others are the rows another program looks after (Book.Keeper): they stay in
	// the file, and nothing here shows, mirrors, changes or removes them.
	Others []Book

	// ReadOnly is set when the file is newer than this build or has rows
	// this build cannot represent. Save refuses to overwrite it.
	ReadOnly bool
	// Problems lists human-readable reasons for ReadOnly.
	Problems []string
	// Damaged says that ReadOnly is because the file has no list of books,
	// which lumi always writes: it is blank or was cut short.
	Damaged bool
	// Extra is the YAML of the keys of the file this lumi does not know.
	Extra string
}

// ErrReadOnly is returned by Save on a registry that must not be
// rewritten by this build.
var ErrReadOnly = errors.New("books.yaml was written by a newer lumi or has rows this version cannot represent; refusing to overwrite it")

// ErrDamaged is ErrReadOnly for a Damaged registry. Writing would replace
// what may still be recovered, and the other programs would drop its books.
var ErrDamaged error = i18n.Error(i18n.CliErrBooksDamaged)

// Refused is why Save refuses to write r, or nil.
func (r *Registry) Refused() error {
	switch {
	case r.Damaged:
		return ErrDamaged
	case r.ReadOnly:
		return ErrReadOnly
	}
	return nil
}

// DefaultPath resolves `~/.config/lumi/books.yaml`.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home dir: %w", err)
	}
	return filepath.Join(home, ".config", "lumi", "books.yaml"), nil
}

// --- reading ---------------------------------------------------------

type rawFile struct {
	Version *int       `yaml:"version"`
	Active  *string    `yaml:"active"`
	Books   *[]rawBook `yaml:"books"` // nil: no list
}

// The keys of rawFile, rawBook and its disclosure.
var (
	fileKeys       = []string{"version", "active", "books"}
	bookKeys       = []string{"id", "name", "kind", "server_url", "account", "vault_id", "path", "sort", "added_at", "last_opened_at", "placement", "disclosure", "keeper"}
	disclosureKeys = []string{"server", "at", "files", "bytes"}
)

type rawBook struct {
	ID           *string `yaml:"id"`
	Name         *string `yaml:"name"`
	Kind         *string `yaml:"kind"`
	ServerURL    *string `yaml:"server_url"`
	Account      *string `yaml:"account"`
	VaultID      *string `yaml:"vault_id"`
	Path         *string `yaml:"path"`
	Sort         *int    `yaml:"sort"`
	AddedAt      *string `yaml:"added_at"`
	LastOpenedAt *string `yaml:"last_opened_at"`
	Placement    *string `yaml:"placement"`
	Disclosure   *struct {
		Server *string `yaml:"server"`
		At     *string `yaml:"at"`
		Files  *int    `yaml:"files"`
		Bytes  *int64  `yaml:"bytes"`
	} `yaml:"disclosure"`
	Keeper *string `yaml:"keeper"`
}

// Parse decodes a books.yaml document.
func Parse(data []byte) (*Registry, error) {
	var raw rawFile
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse books.yaml: %w", err)
	}
	r := &Registry{Version: FormatVersion}
	if raw.Version != nil {
		r.Version = *raw.Version
	}
	if r.Version > FormatVersion {
		r.ReadOnly = true
		r.Problems = append(r.Problems, fmt.Sprintf("format version %d is newer than %d", r.Version, FormatVersion))
	}
	r.Active = NormalizeID(str(raw.Active))
	if raw.Books == nil {
		if !r.ReadOnly { // a newer format may have no such list
			r.ReadOnly, r.Damaged = true, true
			r.Problems = append(r.Problems, ErrDamaged.Error())
		}
		return r, nil
	}
	root, err := yamlrest.Root(data)
	if err == nil {
		r.Extra, err = yamlrest.Rest(root, fileKeys...)
	}
	if err != nil {
		r.ReadOnly = true
		r.Problems = append(r.Problems, err.Error())
	}
	rows := yamlrest.Items(yamlrest.Child(root, "books"))
	for i, rb := range *raw.Books {
		b, err := bookFromRaw(rb)
		if err == nil {
			err = b.keepExtra(rows, i, len(*raw.Books))
		}
		if err != nil {
			r.ReadOnly = true
			r.Problems = append(r.Problems, fmt.Sprintf("book #%d: %v", i+1, err))
			continue
		}
		if b.Keeper != "" && b.Keeper != KeeperTUI {
			r.Others = append(r.Others, b)
			continue
		}
		r.Books = append(r.Books, b)
	}
	r.sortBooks()
	return r, nil
}

// keepExtra notes the keys lumi does not know in row i of the n of the file.
func (b *Book) keepExtra(rows []*yaml.Node, i, n int) (err error) {
	if len(rows) != n {
		return errors.New("the list of books has rows that cannot be told apart")
	}
	if b.Extra, err = yamlrest.Rest(rows[i], bookKeys...); err != nil || b.Disclosure == nil {
		return err
	}
	b.Disclosure.Extra, err = yamlrest.Rest(yamlrest.Child(rows[i], "disclosure"), disclosureKeys...)
	return err
}

func bookFromRaw(rb rawBook) (Book, error) {
	b := Book{
		ID:        NormalizeID(str(rb.ID)),
		Name:      str(rb.Name),
		Kind:      Kind(str(rb.Kind)),
		ServerURL: normalizeServer(str(rb.ServerURL)),
		Account:   str(rb.Account),
		VaultID:   NormalizeID(str(rb.VaultID)),
		Path:      str(rb.Path),
	}
	if b.ID == "" {
		return Book{}, errors.New("missing id")
	}
	switch b.Kind {
	case KindLocal, KindBound:
	default:
		return Book{}, fmt.Errorf("unknown kind %q", b.Kind)
	}
	if rb.Sort != nil {
		b.Sort = *rb.Sort
	}
	var err error
	if b.AddedAt, err = parseTime(str(rb.AddedAt)); err != nil {
		return Book{}, fmt.Errorf("added_at: %w", err)
	}
	if b.LastOpenedAt, err = parseTime(str(rb.LastOpenedAt)); err != nil {
		return Book{}, fmt.Errorf("last_opened_at: %w", err)
	}
	b.Placement, b.Keeper = str(rb.Placement), str(rb.Keeper)
	if d := rb.Disclosure; d != nil {
		disc := &Disclosure{Server: normalizeServer(str(d.Server))}
		if disc.At, err = parseTime(str(d.At)); err != nil {
			return Book{}, fmt.Errorf("disclosure.at: %w", err)
		}
		if d.Files != nil {
			disc.Files = *d.Files
		}
		if d.Bytes != nil {
			disc.Bytes = *d.Bytes
		}
		b.Disclosure = disc
	}
	return b, nil
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Truncate(time.Second), nil
		}
	}
	return time.Time{}, fmt.Errorf("bad timestamp %q", s)
}

// Load reads books.yaml at path. A missing file yields (nil, nil) so the
// caller can decide whether to migrate.
func Load(path string) (*Registry, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return Parse(data)
}

// --- writing ---------------------------------------------------------

// Marshal renders the canonical byte form.
func (r *Registry) Marshal() []byte {
	r.sortBooks()
	rows := append(append([]Book(nil), r.Books...), r.Others...)
	bySort(rows)
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("\n")
	b.WriteString("version: " + strconv.Itoa(FormatVersion) + "\n")
	b.WriteString("active: " + idToken(r.Active) + "\n")
	if len(rows) == 0 {
		b.WriteString("books: []\n")
	} else {
		b.WriteString("books:\n")
	}
	for _, bk := range rows {
		b.WriteString("  - id: " + idToken(bk.ID) + "\n")
		b.WriteString("    name: " + quoted(bk.Name) + "\n")
		b.WriteString("    kind: " + string(bk.Kind) + "\n")
		b.WriteString("    server_url: " + quotedOrNull(bk.ServerURL) + "\n")
		b.WriteString("    account: " + quotedOrNull(bk.Account) + "\n")
		b.WriteString("    vault_id: " + idToken(bk.VaultID) + "\n")
		b.WriteString("    path: " + quotedOrNull(bk.Path) + "\n")
		b.WriteString("    sort: " + strconv.Itoa(bk.Sort) + "\n")
		b.WriteString("    added_at: " + stamp(bk.AddedAt) + "\n")
		b.WriteString("    last_opened_at: " + stamp(bk.LastOpenedAt) + "\n")
		if bk.Placement != "" {
			b.WriteString("    placement: " + quoted(bk.Placement) + "\n")
		}
		if d := bk.Disclosure; d != nil {
			b.WriteString("    disclosure:\n")
			b.WriteString("      server: " + quotedOrNull(d.Server) + "\n")
			b.WriteString("      at: " + stamp(d.At) + "\n")
			b.WriteString("      files: " + strconv.Itoa(d.Files) + "\n")
			b.WriteString("      bytes: " + strconv.FormatInt(d.Bytes, 10) + "\n")
			yamlrest.Write(&b, d.Extra, "      ")
		}
		yamlrest.Write(&b, bk.Extra, "    ")
		if bk.Keeper != "" {
			b.WriteString("    keeper: " + quoted(bk.Keeper) + "\n")
		}
	}
	yamlrest.Write(&b, r.Extra, "")
	return []byte(b.String())
}

// idToken renders id/vault_id/active: bare for a canonical lowercase
// UUID, double-quoted otherwise, null when empty.
func idToken(s string) string {
	switch {
	case s == "":
		return "null"
	case isCanonicalUUID(s):
		return s
	default:
		return quoted(s)
	}
}

func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}

// NormalizeID lowercases UUID-shaped ids (so they serialise bare) and
// leaves any other id untouched.
func NormalizeID(s string) string {
	s = strings.TrimSpace(s)
	if l := strings.ToLower(s); isCanonicalUUID(l) {
		return l
	}
	return s
}

func normalizeServer(s string) string {
	if s == "" {
		return ""
	}
	if n, err := account.NormalizeServerURL(s); err == nil {
		return n
	}
	return s
}

func quotedOrNull(s string) string {
	if s == "" {
		return "null"
	}
	return quoted(s)
}

// quoted renders a YAML double-quoted scalar. Only `\`, `"` and control
// characters are escaped; everything else (including non-ASCII) is
// emitted as UTF-8.
func quoted(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return "null"
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// Save writes the registry atomically (tmpfile + rename) at 0600, creating
// the parent directory at 0700. Refuses when ReadOnly. It is a raw write of
// this in-memory registry: concurrent writers must go through Update or
// Store.Save, which hold the shared lock and merge with the file on disk.
func (r *Registry) Save(path string) error {
	if err := r.Refused(); err != nil {
		return err
	}
	return account.WriteFileAtomic(path, r.Marshal())
}

// LockPath is the advisory lock file shared with Lumi.app for books.yaml.
func LockPath(path string) string { return path + ".lock" }

// Update is the read-modify-write of books.yaml (SPEC-LIVROS §8.3): take
// the shared lock, re-read the file, apply fn to what is on disk, write
// atomically, release. A missing file starts from an empty registry. fn
// returning an error aborts without writing. The merged registry is
// returned.
func Update(path string, fn func(*Registry) error) (*Registry, error) {
	var out *Registry
	err := account.WithLock(LockPath(path), func() error {
		reg, err := Load(path)
		if err != nil {
			return err
		}
		if reg == nil {
			reg = &Registry{Version: FormatVersion}
		}
		if err := reg.Refused(); err != nil {
			return err
		}
		if err := fn(reg); err != nil {
			return err
		}
		if err := reg.Save(path); err != nil {
			return err
		}
		out = reg
		return nil
	})
	return out, err
}

// Clone deep-copies the registry (Alternates are shared slices' copies).
func (r *Registry) Clone() *Registry {
	c := *r
	c.Books = make([]Book, len(r.Books))
	for i, b := range r.Books {
		if b.Disclosure != nil {
			d := *b.Disclosure
			b.Disclosure = &d
		}
		b.Alternates = append([]Alternate(nil), b.Alternates...)
		c.Books[i] = b
	}
	c.Others = append([]Book(nil), r.Others...)
	c.Problems = append([]string(nil), r.Problems...)
	return &c
}

func sameBook(a, b Book) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Kind != b.Kind || a.ServerURL != b.ServerURL ||
		a.Account != b.Account || a.VaultID != b.VaultID || a.Path != b.Path || a.Sort != b.Sort ||
		!a.AddedAt.Equal(b.AddedAt) || !a.LastOpenedAt.Equal(b.LastOpenedAt) || a.Placement != b.Placement || a.Keeper != b.Keeper {
		return false
	}
	if (a.Disclosure == nil) != (b.Disclosure == nil) {
		return false
	}
	if a.Disclosure != nil {
		x, y := *a.Disclosure, *b.Disclosure
		return x.Server == y.Server && x.At.Equal(y.At) && x.Files == y.Files && x.Bytes == y.Bytes
	}
	return true
}

// applyDiff replays on disk only what changed between base (as loaded or
// last saved) and mem (the caller's registry): books added, removed or
// edited by id, and the active pointer. The keys lumi does not know stay as
// they are on disk, and so does a row that is another program's by now, or that
// has the same book of a server.
func applyDiff(disk, base, mem *Registry) {
	baseBy := map[string]Book{}
	for _, b := range base.Books {
		baseBy[b.ID] = b
	}
	memBy := map[string]bool{}
	for _, m := range mem.Books {
		memBy[m.ID] = true
		old, had := baseBy[m.ID]
		if had && sameBook(old, m) {
			continue
		}
		if disk.other(m.ID) || m.IsBound() && disk.OtherByVaultID(m.VaultID) != nil {
			continue
		}
		m.Alternates = nil
		if d := disk.Get(m.ID); d != nil {
			m.Extra = d.Extra
			if m.Disclosure != nil && d.Disclosure != nil {
				disc := *m.Disclosure
				disc.Extra = d.Disclosure.Extra
				m.Disclosure = &disc
			}
			*d = m
		} else {
			disk.Books = append(disk.Books, m)
		}
	}
	for id := range baseBy {
		if !memBy[id] {
			disk.Remove(id)
		}
	}
	if mem.Active != base.Active {
		disk.Active = mem.Active
	}
	if disk.Active != "" && disk.Get(disk.Active) == nil {
		disk.Active = ""
	}
	disk.sortBooks()
}

// --- queries & mutations --------------------------------------------

func (r *Registry) sortBooks() { bySort(r.Books) }

func bySort(rows []Book) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Sort != rows[j].Sort {
			return rows[i].Sort < rows[j].Sort
		}
		return rows[i].ID < rows[j].ID
	})
}

// Get returns the book with id, or nil.
func (r *Registry) Get(id string) *Book {
	id = NormalizeID(id)
	for i := range r.Books {
		if r.Books[i].ID == id {
			return &r.Books[i]
		}
	}
	return nil
}

// ByVaultID returns the bound book for a server vault id, or nil.
func (r *Registry) ByVaultID(vaultID string) *Book {
	vaultID = NormalizeID(vaultID)
	if vaultID == "" {
		return nil
	}
	for i := range r.Books {
		if r.Books[i].IsBound() && r.Books[i].VaultID == vaultID {
			return &r.Books[i]
		}
	}
	return nil
}

// ByPath returns the book whose folder is absPath, or nil.
func (r *Registry) ByPath(absPath string) *Book {
	want := cleanPath(absPath)
	if want == "" {
		return nil
	}
	for i := range r.Books {
		if r.Books[i].Path != "" && cleanPath(r.Books[i].AbsPath()) == want {
			return &r.Books[i]
		}
	}
	return nil
}

// Find resolves a user-supplied reference: a book id, a 1-based position
// in picker order, a folder path, or a (case-insensitive) name. Returns
// nil when nothing or more than one book matches by name.
func (r *Registry) Find(ref string) *Book {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	if b := r.Get(ref); b != nil {
		return b
	}
	if n, err := strconv.Atoi(ref); err == nil && n >= 1 && n <= len(r.Books) {
		r.sortBooks()
		return &r.Books[n-1]
	}
	if abs, err := filepath.Abs(ExpandHome(ref)); err == nil {
		if b := r.ByPath(abs); b != nil {
			return b
		}
	}
	var hit *Book
	for i := range r.Books {
		if strings.EqualFold(r.Books[i].Name, ref) {
			if hit != nil {
				return nil
			}
			hit = &r.Books[i]
		}
	}
	return hit
}

// NextSort returns the sort value for a book appended at the end.
func (r *Registry) NextSort() int {
	max := 0
	for _, rows := range [][]Book{r.Books, r.Others} {
		for _, b := range rows {
			if b.Sort > max {
				max = b.Sort
			}
		}
	}
	return max + SortStep
}

// Add appends a book (assigning Sort when zero) and returns a pointer to
// it. It enforces the §2.4 invariant: at most one bound book per vault_id.
func (r *Registry) Add(b Book) (*Book, error) {
	b.ID = NormalizeID(b.ID)
	b.VaultID = NormalizeID(b.VaultID)
	if b.ID == "" {
		return nil, errors.New(i18n.T(i18n.CliBooksIDRequired))
	}
	if r.HasID(b.ID) {
		return nil, fmt.Errorf(i18n.T(i18n.CliBooksExists), b.ID)
	}
	if other := r.OtherByVaultID(b.VaultID); b.IsBound() && other != nil {
		return nil, &KeptError{Path: other.AbsPath(), Keeper: other.Keeper}
	}
	if b.IsBound() && b.VaultID != "" && r.ByVaultID(b.VaultID) != nil {
		return nil, fmt.Errorf(i18n.T(i18n.CliBooksVaultBound), b.VaultID)
	}
	if b.Sort == 0 {
		b.Sort = r.NextSort()
	}
	if b.AddedAt.IsZero() {
		b.AddedAt = time.Now().UTC()
	}
	b.AddedAt = b.AddedAt.UTC().Truncate(time.Second)
	r.Books = append(r.Books, b)
	r.sortBooks()
	return r.Get(b.ID), nil
}

// Remove drops the book with id. Returns true when a row was removed.
// Clears Active when it pointed at the removed book.
func (r *Registry) Remove(id string) bool {
	id = NormalizeID(id)
	for i := range r.Books {
		if r.Books[i].ID == id {
			r.Books = append(r.Books[:i], r.Books[i+1:]...)
			if r.Active == id {
				r.Active = ""
			}
			return true
		}
	}
	return false
}

// ActiveBook resolves the active book: the recorded one when it still
// exists, otherwise the one with the lowest sort (porvia 0033 §2). Nil
// when the registry is empty.
func (r *Registry) ActiveBook() *Book {
	if b := r.Get(r.Active); b != nil {
		return b
	}
	if len(r.Books) == 0 {
		return nil
	}
	r.sortBooks()
	return &r.Books[0]
}

// SetActive records id as the active book and bumps its last_opened_at.
func (r *Registry) SetActive(id string, now time.Time) error {
	b := r.Get(id)
	if b == nil {
		return fmt.Errorf(i18n.T(i18n.CliBooksNoBookQ), id)
	}
	r.Active = b.ID
	b.LastOpenedAt = now.UTC().Truncate(time.Second)
	return nil
}

// Move shifts a book one position up (delta<0) or down (delta>0) in picker
// order and renumbers every book in SortStep steps.
func (r *Registry) Move(id string, delta int) bool {
	r.sortBooks()
	idx := -1
	for i := range r.Books {
		if r.Books[i].ID == NormalizeID(id) {
			idx = i
			break
		}
	}
	to := idx + delta
	if idx < 0 || to < 0 || to >= len(r.Books) {
		return false
	}
	r.Books[idx], r.Books[to] = r.Books[to], r.Books[idx]
	for i := range r.Books {
		r.Books[i].Sort = (i + 1) * SortStep
	}
	return true
}

// Unbind turns a bound book into a local one (§5 "Desligar"). The server
// vault is never touched.
func (b *Book) Unbind() {
	b.Kind = KindLocal
	b.ServerURL = ""
	b.Account = ""
	b.VaultID = ""
	b.Alternates = nil
}

// ExpandHome replaces a leading `~` with the user's home directory.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p[1:], "/"))
		}
	}
	return p
}

// EncodeHome replaces a leading $HOME with `~` so stored paths are
// portable between machines with the same home layout.
func EncodeHome(abs string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return abs
	}
	home = filepath.Clean(home)
	clean := filepath.Clean(abs)
	if clean == home {
		return "~"
	}
	if strings.HasPrefix(clean, home+string(filepath.Separator)) {
		return "~/" + filepath.ToSlash(strings.TrimPrefix(clean, home+string(filepath.Separator)))
	}
	return abs
}

func cleanPath(p string) string {
	if p == "" {
		return ""
	}
	c := filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(c); err == nil {
		return r
	}
	return c
}

// SameDir reports whether two folder paths resolve to the same directory.
func SameDir(a, b string) bool { return cleanPath(a) == cleanPath(b) }
