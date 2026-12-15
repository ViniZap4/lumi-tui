package ui

// Restricted folders on a bound book (SPEC-ENTERPRISE §8.5, §8.8, §8.9):
//
//   - the explorer columns and the command bar draw a lock on the
//     restricted folders this account can see (kind folder.restricted,
//     icon folder.lock, tone warning; kindstyle.Restricted), from
//     `GET /api/vaults/:vault/folders`, cached per book on disk (0600:
//     folder names are private);
//   - notes this account cannot see never reach the mirror (the server
//     filters every list), so they are absent;
//   - a note that left this account's view (a folder rule, a move into a
//     restricted folder) keeps its local file, which no longer syncs
//     (feed/folderloss.go): its explorer row says "sem acesso", opening
//     it says so, and links to it render unresolved like a missing note.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/text/unicode/norm"
)

// boundRestricted is each bound book's restricted folders (memory, then
// the disk cache).
var boundRestricted sync.Map // bookID → []string

// lostNotes is each book root's set of notes that no longer sync.
var lostNotes sync.Map // root → map[string]bool (book-relative, NFC, slashes)

type restrictedMsg struct {
	bookID string
	list   []string
	ok     bool // the server answered (else the cached list stays)
}

func restrictedCachePath(bookID string) (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "lumi", "books", bookID+".restricted.json"), nil
}

// restrictedList is a bound book's restricted folders: memory, else the
// disk cache (nil when unknown).
func restrictedList(bookID string) []string {
	if bookID == "" {
		return nil
	}
	if v, ok := boundRestricted.Load(bookID); ok {
		return v.([]string)
	}
	var list []string
	if p, err := restrictedCachePath(bookID); err == nil {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &list)
		}
	}
	boundRestricted.Store(bookID, list)
	return list
}

func saveRestricted(bookID string, list []string) {
	p, err := restrictedCachePath(bookID)
	if err != nil {
		return
	}
	if len(list) == 0 {
		_ = os.Remove(p)
		return
	}
	if os.MkdirAll(filepath.Dir(p), 0o700) != nil {
		return
	}
	b, _ := json.Marshal(list)
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, p)
	}
}

// refreshRestrictedCmd reads the active bound book's restricted folders
// in the background (an error keeps the cached list).
func (m Model) refreshRestrictedCmd() tea.Cmd {
	b := m.activeBook()
	if b == nil || !b.IsBound() || b.VaultID == "" {
		return nil
	}
	book := *b
	return func() tea.Msg {
		c, err := folderStyleClient(book)
		if err != nil {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		list, err := c.ListRestrictedFolders(ctx, book.VaultID)
		if err != nil {
			return nil
		}
		return restrictedMsg{bookID: book.ID, list: list, ok: true}
	}
}

func (m Model) onRestricted(msg restrictedMsg) (tea.Model, tea.Cmd) {
	if msg.ok {
		boundRestricted.Store(msg.bookID, msg.list)
		saveRestricted(msg.bookID, msg.list)
	}
	return m, nil
}

// refreshLostNotes re-reads which notes of the active book no longer
// sync (the feed's cache).
func (m Model) refreshLostNotes() {
	if m.rootDir == "" {
		return
	}
	b := m.activeBook()
	if b == nil || !b.IsBound() || m.bookMgr == nil {
		lostNotes.Delete(m.rootDir)
		return
	}
	paths := m.bookMgr.UnsyncedPaths(b.ID)
	if len(paths) == 0 {
		lostNotes.Delete(m.rootDir)
		return
	}
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		set[norm.NFC.String(strings.Trim(filepath.ToSlash(p), "/"))] = true
	}
	lostNotes.Store(m.rootDir, set)
}

// isLostNote reports a file under root whose note left this account's
// view (§8.8): "sem acesso", never a link target.
func isLostNote(root, abs string) bool {
	v, ok := lostNotes.Load(root)
	if !ok || root == "" {
		return false
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	return v.(map[string]bool)[norm.NFC.String(filepath.ToSlash(rel))]
}

// lostRel reports a book-relative path (slashes, NFC) of a lost note.
func lostRel(root, rel string) bool {
	v, ok := lostNotes.Load(root)
	return ok && v.(map[string]bool)[rel]
}

// resetRestrictedState forgets every book's locks and lost notes (tests:
// each fixture starts from nothing, whatever ran before it).
func resetRestrictedState() {
	boundRestricted.Range(func(k, _ any) bool { boundRestricted.Delete(k); return true })
	lostNotes.Range(func(k, _ any) bool { lostNotes.Delete(k); return true })
}
