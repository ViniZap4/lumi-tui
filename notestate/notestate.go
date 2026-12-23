// Package notestate keeps what one device remembers about a note's
// conversations (docs/SPEC-QUADRO-VIVO.md §10.5): the unsent comment
// draft and the read marker behind the new-activity dot (decision D4:
// per device). Both live under the user cache dir, never in the book:
//
//	<UserCacheDir>/lumi/drafts/<account>/<book>/<note>.json   the draft
//	<UserCacheDir>/lumi/seen/<account>/<book>/<note>.json     the marker
//
// and, next to lumi's state, the texts the editor could not save:
//
//	~/.config/lumi/state/recovered/<account | local>/<book>/<date>-<note>
//
// Each segment is a hash ((server, username) for the account), files
// are 0600 and folders 0700. Nothing here is synced; signing out wipes
// the account's folders and a revoked book loses its own (LGPD).
package notestate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Key names one note on one device: the account (empty for local books),
// the book and the book-relative note path.
type Key struct{ Server, Account, Book, Note string }

// Draft is an unsent comment and the comment it answers ("" a new thread).
type Draft struct {
	Body    string `json:"body"`
	ReplyTo string `json:"reply_to,omitempty"`
}

// CacheDir is the user cache dir (tests point it elsewhere).
var CacheDir = os.UserCacheDir

var (
	mu    sync.Mutex
	mem   = map[string][]byte{} // file → contents (nil: absent)
	wipes []Key                 // every wipe so far (Book "" = the account)
	lost  = map[Key]bool{}      // books out of reach now (Hide)
)

const (
	drafts    = "drafts"
	seen      = "seen"
	recovered = "recovered"
	lostSince = "lost" // when a book's loss was first confirmed
)

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:16])
}

func accountDir(kind, server, account string) string {
	if kind == recovered {
		return recoveredDir(server, account)
	}
	base, err := CacheDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "lumi", kind, hash(server+"\x00"+account))
}

func (k Key) file(kind string) string {
	dir := accountDir(kind, k.Server, k.Account)
	if dir == "" || k.Note == "" {
		return ""
	}
	return filepath.Join(dir, hash(k.Book), hash(k.Note)+".json")
}

// read is a file's contents through the memory cache.
func read(file string) []byte {
	mu.Lock()
	defer mu.Unlock()
	if b, ok := mem[file]; ok {
		return b
	}
	b, _ := os.ReadFile(file)
	mem[file] = b
	return b
}

// write stores data (nil removes the file).
func write(file string, data []byte) error {
	if file == "" {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	mem[file] = data
	if data == nil {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// Hide takes the texts of a book out of view, or puts them back. The files
// stay: the server's "no such book" can be false for a while.
func Hide(server, account, book string, on bool) {
	mu.Lock()
	defer mu.Unlock()
	if k := (Key{Server: server, Account: account, Book: book}); on {
		lost[k] = true
	} else {
		delete(lost, k)
	}
}

// LostSince is when the loss of a book was first confirmed: now, which is
// stored, if it is not known.
func LostSince(server, account, book string, now time.Time) time.Time {
	file := lostFile(server, account, book)
	if at, ok := readTime(file); ok && !at.After(now) {
		return at
	}
	b, _ := json.Marshal(now)
	_ = write(file, b)
	return now
}

// Found: the server showed the book again. Its texts are in view, and a later
// loss counts from its own date.
func Found(server, account, book string) {
	Hide(server, account, book, false)
	_ = write(lostFile(server, account, book), nil)
}

func lostFile(server, account, book string) string {
	return Key{Server: server, Account: account, Book: book, Note: lostSince}.file(lostSince)
}

// readTime reads a loss date from the disk, never from memory: another lumi may
// have written it, or removed it, since.
func readTime(file string) (at time.Time, ok bool) {
	if file == "" {
		return at, false
	}
	b, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(b, &at)
	}
	return at, err == nil && !at.IsZero()
}

// Hidden reports whether k's book is hidden: a draft written for it now would
// go over one the user does not see.
func Hidden(k Key) bool {
	mu.Lock()
	defer mu.Unlock()
	k.Note = ""
	return lost[k]
}

// LoadDraft is the note's draft (zero when none, or when its book is hidden).
func LoadDraft(k Key) Draft {
	if Hidden(k) {
		return Draft{}
	}
	return stored(k)
}

// DropDraft removes k's draft if it still holds body, which was sent, also
// when its book is hidden: else it would be back later, and sent twice.
func DropDraft(k Key, body string) {
	if stored(k).Body == body {
		_ = SaveDraft(k, Draft{})
	}
}

func stored(k Key) Draft {
	var d Draft
	if f := k.file(drafts); f != "" {
		_ = json.Unmarshal(read(f), &d)
	}
	return d
}

// SaveDraft stores the draft; an empty body removes it.
func SaveDraft(k Key, d Draft) error {
	if d.Body == "" {
		return write(k.file(drafts), nil)
	}
	b, _ := json.Marshal(d)
	return write(k.file(drafts), b)
}

// Seen is the note's read marker ("YYYY-MM-DD HH:MM"); ok=false when the
// note was never opened on this device.
func Seen(k Key) (string, bool) {
	f := k.file(seen)
	if f == "" {
		return "", false
	}
	var at string
	if json.Unmarshal(read(f), &at) != nil || at == "" {
		return "", false
	}
	return at, true
}

// MarkSeen moves the read marker to at.
func MarkSeen(k Key, at string) error {
	b, _ := json.Marshal(at)
	return write(k.file(seen), b)
}

// Opened sets the marker to at only when the note has none (its first
// open on this device: earlier comments are not news).
func Opened(k Key, at string) {
	if _, ok := Seen(k); !ok {
		_ = MarkSeen(k, at)
	}
}

// Gen counts the wipes so far: a holder of a key notes it and asks
// WipedSince before writing for the key again.
func Gen() int {
	mu.Lock()
	defer mu.Unlock()
	return len(wipes)
}

// WipedSince reports whether a wipe after gen covered k (its account, or
// its book): what was held for k must go, unsaved.
func WipedSince(k Key, gen int) bool {
	mu.Lock()
	defer mu.Unlock()
	return wipedSince(k, gen)
}

func wipedSince(k Key, gen int) bool {
	for _, w := range wipes[min(max(gen, 0), len(wipes)):] {
		if w.Server == k.Server && w.Account == k.Account && (w.Book == "" || w.Book == k.Book) {
			return true
		}
	}
	return false
}

// WipeAccount removes every draft, marker and recovered text of an account
// (sign-out).
func WipeAccount(server, account string) error {
	return wipe(Key{Server: server, Account: account}, func(kind string) string { return accountDir(kind, server, account) })
}

// WipeBook removes a book's drafts, markers and recovered texts
// (vault.revoked).
func WipeBook(server, account, book string) error {
	return wipe(Key{Server: server, Account: account, Book: book}, func(kind string) string {
		dir := accountDir(kind, server, account)
		if dir == "" {
			return ""
		}
		return filepath.Join(dir, hash(book))
	})
}

func wipe(k Key, dirOf func(kind string) string) error {
	mu.Lock()
	defer mu.Unlock()
	mem = map[string][]byte{}
	wipes = append(wipes, k)
	var errs []error
	for _, kind := range []string{drafts, seen, recovered, lostSince} {
		if dir := dirOf(kind); dir != "" {
			errs = append(errs, os.RemoveAll(dir))
		}
	}
	return errors.Join(errs...)
}
