package ui

// Folder rename / move on a bound book (E5, SPEC-ENTERPRISE §8.8): the
// server moves the folder's notes and its restriction rules in one
// transaction (`POST /api/vaults/:vault/folders/rename {from, to}`), then
// the local folder follows. A server without the route (404) keeps the
// older flow: rename locally and let the sync carry the moves. A move out
// of a restriction without folder.manage is refused (403
// folder_declassify) and nothing moves.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// folderMoveMsg is the server's answer to a folder rename / move.
type folderMoveMsg struct {
	fromAbs, toAbs string
	err            error
}

// folderRenameServer is the server call (tests replace it).
var folderRenameServer = func(book books.Book, from, to string) error {
	c, err := folderStyleClient(book)
	if err != nil {
		return account.ErrFolderRenameUnsupported // no session: as before
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return c.RenameFolder(ctx, book.VaultID, from, to)
}

// boundFolderMove asks the server to move fromAbs to toAbs when the open
// book is bound; nil means "not bound: rename locally now".
func (m Model) boundFolderMove(fromAbs, toAbs string) tea.Cmd {
	b := m.activeBook()
	if b == nil || !b.IsBound() || b.VaultID == "" {
		return nil
	}
	book := *b
	from, to := filepath.ToSlash(m.relOf(fromAbs)), filepath.ToSlash(m.relOf(toAbs))
	return func() tea.Msg {
		return folderMoveMsg{fromAbs: fromAbs, toAbs: toAbs, err: folderRenameServer(book, from, to)}
	}
}

// moveFolderLocal renames the folder on disk (refusing to replace one).
func (m Model) moveFolderLocal(fromAbs, toAbs string) error {
	if _, err := os.Stat(toAbs); err == nil {
		return errors.New(i18n.T(i18n.CoreErrExists, m.relOf(toAbs)))
	}
	if err := os.MkdirAll(filepath.Dir(toAbs), 0o755); err != nil {
		return err
	}
	return os.Rename(fromAbs, toAbs)
}

// onFolderMove applies the server's answer: refused → a toast and nothing
// moves; done or unsupported → the local folder follows.
func (m Model) onFolderMove(msg folderMoveMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil && !errors.Is(msg.err, account.ErrFolderRenameUnsupported) {
		var ae *account.APIError
		text := msg.err.Error()
		if errors.As(msg.err, &ae) {
			if k, ok := folderMoveErrors[ae.Code]; ok {
				text = i18n.T(k)
			}
		}
		return m.inputErr(text)
	}
	return m.finishFolderMove(msg.fromAbs, msg.toAbs)
}

// finishFolderMove renames locally and puts the cursor on the result.
func (m Model) finishFolderMove(fromAbs, toAbs string) (tea.Model, tea.Cmd) {
	if _, err := os.Stat(fromAbs); err == nil {
		if err := m.moveFolderLocal(fromAbs, toAbs); err != nil {
			return m.inputErr(err.Error())
		}
	}
	told := m.followFolderLocal(fromAbs, &toAbs)
	if dir := filepath.Dir(toAbs); dir != m.currentDir {
		m.clearFilter()
		cmd := m.navigateTo(dir, 0)
		m.pendingSelect = toAbs
		return m, tea.Batch(told, cmd)
	}
	m.pendingSelect = toAbs
	return m, tea.Batch(told, m.loadItems)
}

// folderMoveErrors are the rename route's refusals with their own copy.
var folderMoveErrors = map[string]i18n.Key{
	"folder_declassify": i18n.EntDeclassify,
	"folder_has_files":  i18n.EntFolderHasFiles,
	"rule_exists":       i18n.EntRuleExists,
	"conflict":          i18n.EntFolderConflict,
	"invalid_folder":    i18n.EntInvalidFolder,
	"not_found":         i18n.EntFolderNotFound,
}
