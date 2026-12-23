package feed

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// Kept are the notes whose texts ForgetBases left in the cache.
type Kept struct {
	Unsent  int // something of them did not get to the server
	Unknown int // that could not be checked: the folder or the file cannot be read
}

// ForgetBases is for a sign-out (LGPD): the texts of b's notes that the cache keeps
// to merge with go, the bases and the marks of unanswered pushes. Those of a note
// with something unsent stay, for the merge after the next sign-in, and so does
// what cannot be told. The book's own files are not touched.
func ForgetBases(cacheDir string, b books.Book) (kept Kept) {
	s := &Syncer{VaultID: b.VaultID, Root: bookRoot(b), Cache: LoadCache(cacheDir, b.ID, b.VaultID, b.ServerURL), Bases: BasesFor(cacheDir, b.ID)}
	files, err := os.ReadDir(s.Bases.Dir)
	if s.Bases.Dir == "" || err != nil {
		return kept
	}
	m := &Mirror{Syncer: s}
	if s.Root != "" {
		m.buildIndex()
		if len(m.index)+len(m.broken) == 0 && len(s.Cache.Notes) > 0 {
			s.Root = "" // an empty mount point: the notes are somewhere else
		}
	}
	stems := map[string]bool{}
	for _, f := range files {
		if stem, ok := strings.CutSuffix(f.Name(), ".json"); ok && !strings.HasPrefix(stem, ".") {
			stems[stem] = true
		} else if stem, ok := strings.CutSuffix(f.Name(), ".sent"); ok {
			stems[stem] = true
		}
	}
	for stem := range stems {
		path := filepath.Join(s.Bases.Dir, stem)
		switch unsent, known := m.holdsUnsent(path); {
		case !known:
			kept.Unknown++
			continue
		case unsent:
			kept.Unsent++
			continue
		}
		_ = os.Remove(path + ".sent")
		_ = os.Remove(path + ".json")
	}
	_ = os.Remove(s.Bases.Dir) // when it is empty
	return kept
}

// holdsUnsent: the base or the mark at path (without its ending) is of a note with
// something that did not get to the server. known is false when nobody can tell.
func (m *Mirror) holdsUnsent(path string) (unsent, known bool) {
	var b Base
	if data, err := os.ReadFile(path + ".json"); err != nil || json.Unmarshal(data, &b) != nil || b.NoteID == "" {
		_, err := os.Lstat(path + ".sent")
		return false, errors.Is(err, fs.ErrNotExist)
	}
	if sent, _ := m.Bases.readSent(b.NoteID); sent != nil {
		return true, !sent.broken
	}
	if m.Root == "" || m.broken[b.NoteID] != "" {
		return false, false
	}
	if p, ok := m.index[b.NoteID]; ok {
		n, _ := filesystem.ReadNote(p)
		return n != nil && !m.IsClean(b.NoteID, n) && !sameBody(n.Content, b.Text), n != nil
	}
	e, ok := m.Cache.Notes[b.NoteID]
	if !ok {
		return false, true
	}
	_, err := os.Lstat(filepath.Join(m.Root, filepath.FromSlash(e.Path)))
	return false, errors.Is(err, fs.ErrNotExist)
}

// ForgetBases is ForgetBases for the books of an account that signed out. A book
// that is being synced follows when that ends; kept has what is known of it now.
func (m *Manager) ForgetBases(server, username string) (kept Kept) {
	m.mu.Lock()
	var now []books.Book
	for _, b := range m.store.Registry.Books {
		if !b.IsBound() || !account.SameServer(b.ServerURL, server) || !strings.EqualFold(b.Account, username) {
			continue
		}
		if bi := m.infoLocked(b); bi.running {
			bi.forget = true
			kept.Unsent += len(bi.pending)
		} else {
			now = append(now, b)
		}
	}
	m.mu.Unlock()
	m.cacheMu.Lock()
	defer m.cacheMu.Unlock()
	for _, b := range now {
		k := m.forgetBases(b, false)
		kept.Unsent += k.Unsent
		kept.Unknown += k.Unknown
	}
	return kept
}

// forgetBases needs cacheMu. What could not be checked is told, since the person
// thinks that those texts are gone from this device; with once, only when it was not
// told yet for the folder of b.
func (m *Manager) forgetBases(b books.Book, once bool) Kept {
	kept := ForgetBases(m.cacheDir, b)
	n := kept.Unknown
	c := LoadCache(m.cacheDir, b.ID, b.VaultID, b.ServerURL)
	told := ""
	if n > 0 {
		told = b.Path
		if !once || c.NotChecked != told {
			m.mu.Lock()
			m.notices = append(m.notices, i18n.N(i18n.CliFeedNotChecked, n, b.Name, n))
			m.mu.Unlock()
		}
	}
	if c.NotChecked != told && !c.broken {
		c.NotChecked = told
		_ = c.Save(m.cacheDir, b.ID) // else it is told again
	}
	return kept
}

// ForgetSignedOut is ForgetBases for every book whose account has no token here:
// the disk of its folder may have been away at the sign-out, or another program
// signed out. It is for the start, and only with accounts that were read whole: an
// account that could not be read has not signed out.
func (m *Manager) ForgetSignedOut() {
	m.mu.Lock()
	all := slices.Clone(m.store.Registry.Books)
	m.mu.Unlock()
	for _, b := range all {
		m.forgetIf(b, true, func(*bookInfo) bool {
			a, ok := m.accountFor(b)
			return !ok || a.Token == ""
		})
	}
	m.ping()
}

// forgetIf is forgetBases for a bound book of which still holds, asked under mu.
// When it is being synced it follows as that ends.
func (m *Manager) forgetIf(b books.Book, once bool, still func(*bookInfo) bool) {
	m.cacheMu.Lock()
	defer m.cacheMu.Unlock()
	m.mu.Lock()
	bi := m.infoLocked(b)
	do := b.IsBound() && still(bi)
	if do && bi.running {
		bi.forget, do = true, false
	}
	m.mu.Unlock()
	if do {
		m.forgetBases(b, once)
	}
}
