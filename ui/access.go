package ui

import (
	"strings"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// Access level and read-only seal (docs/SPEC-PARTE2.md §2.2, LUMI-165):
// what the signed-in account may do in a server book, from the feed's
// hello / vault.access and the vault listing. Local books are full
// access and show nothing.

type accessLevel int

const (
	accessFull     accessLevel = iota // local, admin or not known yet: nothing shown
	accessEdit                        // "edição"
	accessComments                    // "comentários" (seal)
	accessRead                        // "leitura" (seal)
	accessMirror                      // "espelho" (seal)
)

// accessOf derives the level (§2.2 table; the first match wins): mirror,
// then can_edit false (Commenter: comentários; else leitura), then the
// Admin role, else edição. A role the table does not name falls back on
// can_edit; nothing known yet is full (no word, no seal).
func accessOf(bound, known, canEdit, mirror bool, role string) accessLevel {
	switch {
	case !bound:
		return accessFull
	case mirror:
		return accessMirror
	case !known:
		return accessFull
	case !canEdit && strings.EqualFold(role, "Commenter"):
		return accessComments
	case !canEdit:
		return accessRead
	case strings.EqualFold(role, "Admin"):
		return accessFull
	}
	return accessEdit
}

func accessOfView(v feed.BookView) accessLevel {
	return accessOf(v.Book.IsBound(), v.AccessKnown, v.CanEdit, v.Mirror, v.Role)
}

// readOnly: the seal shows.
func (a accessLevel) readOnly() bool {
	return a == accessMirror || a == accessComments || a == accessRead
}

// word is the level's word on an Início row ("" when nothing is said:
// full access, or plain leitura where the seal alone says it).
func (a accessLevel) word() string {
	switch a {
	case accessMirror:
		return i18n.T(i18n.AccessMirror)
	case accessComments:
		return i18n.T(i18n.AccessComments)
	case accessEdit:
		return i18n.T(i18n.AccessEdit)
	}
	return ""
}

// name is the level's word in the row menu (every level has one).
func (a accessLevel) name() string {
	switch a {
	case accessRead:
		return i18n.T(i18n.AccessRead)
	case accessFull:
		return i18n.T(i18n.AccessAdmin)
	}
	return a.word()
}

// sealGlyph is the read-only seal from the icon set: the Nerd lock
// glyph, else "RO" (SPEC-PARTE2 §2.2: never an emoji in the TUI).
func sealGlyph() string { return iconGlyph("seal.readonly") }

// bookAccess is book b's level and role name on this device.
func (m Model) bookAccess(b books.Book) (accessLevel, string) {
	if m.bookMgr == nil || !b.IsBound() {
		return accessFull, ""
	}
	v, ok := m.bookMgr.View(b.ID)
	if !ok {
		return accessFull, ""
	}
	return accessOfView(v), v.Role
}

// accessMenuLine is the row menu's read-only line, "Acesso: leitura
// (Viewer)" ("" for a local book or one whose access is not known).
func (m Model) accessMenuLine(b books.Book) string {
	if m.bookMgr == nil || !b.IsBound() {
		return ""
	}
	v, ok := m.bookMgr.View(b.ID)
	if !ok || (!v.AccessKnown && !v.Mirror) {
		return ""
	}
	lvl := accessOfView(v)
	if v.Role == "" {
		return i18n.T(i18n.AccessMenuNoRole, lvl.name())
	}
	return i18n.T(i18n.AccessMenuLine, lvl.name(), v.Role)
}
