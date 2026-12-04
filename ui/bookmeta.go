package ui

import (
	"github.com/vinizap/lumi/tui-client/i18n"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Book metadata shared by Início's Livros and the books level (HOME2,
// owner 2026-12-03): the big title column for the focused book (name,
// sync state · note count, account) and the dense rows (name · badge ·
// when it was last opened here).

// noteCountMax caps the walk of one book (a huge folder stops counting).
const noteCountMax = 20000

// noteCounts caches each book folder's note count for a minute.
var noteCounts struct {
	sync.Mutex
	m map[string]noteCountEntry
}

type noteCountEntry struct {
	n  int
	at time.Time
}

// bookNoteCount is how many notes (.md, .canvas) the folder holds;
// dot-folders are skipped. -1 when the folder is not on this device.
func bookNoteCount(root string) int {
	if root == "" {
		return -1
	}
	root = filepath.Clean(root)
	noteCounts.Lock()
	if e, ok := noteCounts.m[root]; ok && time.Since(e.at) < time.Minute {
		noteCounts.Unlock()
		return e.n
	}
	noteCounts.Unlock()
	n, seen := 0, 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		seen++
		if seen > noteCountMax {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := strings.ToLower(filepath.Ext(p)); ext == ".md" || ext == ".canvas" {
			n++
		}
		return nil
	})
	if err != nil {
		return -1
	}
	noteCounts.Lock()
	if noteCounts.m == nil {
		noteCounts.m = map[string]noteCountEntry{}
	}
	noteCounts.m[root] = noteCountEntry{n, time.Now()}
	noteCounts.Unlock()
	return n
}

// stateOf is a book's sync state (local without the feed manager).
func (m Model) stateOf(b books.Book) books.State {
	if m.bookMgr != nil {
		if v, ok := m.bookMgr.View(b.ID); ok {
			return v.Status.State
		}
	}
	return books.StateLocal
}

// bookAccountLabel is "user@host", or "este aparelho" for a local book.
func bookAccountLabel(b books.Book) string {
	if b.IsBound() {
		return b.Account + "@" + books.Host(b.ServerURL)
	}
	return i18n.T(i18n.BookThisDevice)
}

// bookBadge is the row's kind badge.
func bookBadge(b books.Book) string {
	if b.IsBound() {
		return i18n.T(i18n.BookBadgeServer)
	}
	return i18n.T(i18n.BookBadgeLocal)
}

// bookLastOpen is when a note of b (or b itself) was last opened here.
func bookLastOpen(b books.Book, list []recents.Entry) time.Time {
	at := b.LastOpenedAt
	if e := recents.Of(list, b.ID, b.AbsPath(), 1); len(e) > 0 && e[0].At.After(at) {
		at = e[0].At
	}
	return at
}

// bookWhen is the row's relative time ("" when never opened here).
func bookWhen(b books.Book, list []recents.Entry) string {
	at := bookLastOpen(b, list)
	if at.IsZero() {
		return ""
	}
	return recents.Relative(at, time.Now())
}

// bookHero is the big title column of book b: name, "● atualizado · 8
// notas", the account.
func (m Model) bookHero(b books.Book, w int) []string {
	t := theme.Current
	dim := lipgloss.NewStyle().Foreground(t.TextDim)
	st := m.stateOf(b)
	name := lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render(truncate(b.Name, max(4, w)))
	state := m.syncGlyph(st) + " " + lipgloss.NewStyle().Foreground(stateColor(st)).Render(st.Label())
	if b.Path != "" {
		if n := bookNoteCount(b.AbsPath()); n >= 0 {
			state += dim.Render(" · " + plural(n, i18n.T(i18n.BookNounNote), i18n.T(i18n.BookNounNotes)))
		}
	}
	return []string{name, cutVisual(state, 0, w), dim.Render(truncate(bookAccountLabel(b), max(4, w)))}
}

// denseRight is a row's right side: badge and a fixed-width time column
// (the times line up, as in the owner's reference).
func denseRight(badge, when string) string {
	return badge + "  " + padLeftVisual(when, 9)
}

// padLeftVisual right-aligns s in w columns.
func padLeftVisual(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return strings.Repeat(" ", w-n) + s
	}
	return s
}
