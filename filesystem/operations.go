package filesystem

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/domain"
)

// CreateNote creates a new lumi-managed note. New notes always carry
// frontmatter (id/title/tags/timestamps) so they integrate with the
// rest of the lumi workflow.
//
// Conflict guard: if the derived path already exists, append `-2`,
// `-3`, ... until a free filename is found. Empty/punctuation-only
// titles produce a non-empty fallback ID so we never write
// `<dir>/.md`.
func CreateNote(rootDir, title string) (*domain.Note, error) {
	id := generateIDFromStem(title)
	path, finalID, err := nextAvailablePath(rootDir, id)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	note := &domain.Note{
		ID:             finalID,
		Title:          title,
		Content:        "# " + title + "\n\n",
		Tags:           []string{},
		CreatedAt:      now,
		UpdatedAt:      now,
		Path:           path,
		HadFrontmatter: true,
	}
	if err := WriteNote(note); err != nil {
		return nil, err
	}
	return note, nil
}

// nextAvailablePath returns a path that does not yet exist, by
// appending `-N` to id when needed. Returns the final path and the
// final id (without the `.md` suffix). N caps at 999 to avoid
// runaway loops on hostile filesystems.
func nextAvailablePath(dir, id string) (string, string, error) {
	candidate := id
	for i := 1; i < 1000; i++ {
		path := filepath.Join(dir, candidate+".md")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, candidate, nil
		} else if err != nil {
			return "", "", fmt.Errorf("stat %s: %w", path, err)
		}
		candidate = fmt.Sprintf("%s-%d", id, i+1)
	}
	return "", "", fmt.Errorf("could not find available filename for %q", id)
}

// RenameNote updates the title and timestamp of an existing note in its
// file, whose text stays as it is on disk. A header that cannot be edited
// is ErrHeader. For plain-markdown notes (HadFrontmatter == false)
// the title lives in the filename and there's no metadata to mutate;
// in that case we rename the file on disk to track the new title.
func RenameNote(note *domain.Note, newTitle string) error {
	if note.HadFrontmatter {
		data, err := os.ReadFile(note.Path)
		if err != nil {
			return err
		}
		now := time.Now()
		head, _ := splitHead(data)
		next, err := renameHead(head, newTitle, now)
		if err != nil {
			return err
		}
		if _, err := WriteIfChanged(note.Path, append([]byte(next), data[len(head):]...)); err != nil {
			return err
		}
		note.Title, note.UpdatedAt, note.Head = newTitle, now, next
		return nil
	}
	// Plain markdown: there's no in-file title to update. Rename the
	// file on disk so listing reflects the new name. Title in memory
	// is recomputed at next read via humanizeFilename.
	newID := generateIDFromStem(newTitle)
	dir := filepath.Dir(note.Path)
	newPath, finalID, err := nextAvailablePath(dir, newID)
	if err != nil {
		return err
	}
	if err := os.Rename(note.Path, newPath); err != nil {
		return fmt.Errorf("rename file: %w", err)
	}
	note.Path = newPath
	note.ID = finalID
	note.Title = newTitle
	return nil
}

// CheckRename says whether RenameNote can write newTitle in a note's header
// (ErrHeader when not), without writing.
func CheckRename(note *domain.Note, newTitle string) error {
	if !note.HadFrontmatter {
		return nil
	}
	data, err := os.ReadFile(note.Path)
	if err != nil {
		return err
	}
	head, _ := splitHead(data)
	_, err = renameHead(head, newTitle, time.Now())
	return err
}

func renameHead(head, title string, now time.Time) (string, error) {
	return editHead(head, setText("title", title), setTime("updated_at", now).ifPresent())
}

// RenameTarget is the file RenameNote would move a plain markdown note
// to for newTitle ("" for frontmatter notes, which keep their file).
func RenameTarget(note *domain.Note, newTitle string) string {
	if note.HadFrontmatter {
		return ""
	}
	return RenameTargetIn(filepath.Dir(note.Path), newTitle)
}

// RenameTargetIn is the file a plain markdown note titled newTitle gets
// in dir (its slug, with a free -N suffix).
func RenameTargetIn(dir, newTitle string) string {
	p, _, err := nextAvailablePath(dir, generateIDFromStem(newTitle))
	if err != nil {
		return ""
	}
	return p
}

// DeleteNote removes the file. The caller is expected to confirm.
func DeleteNote(note *domain.Note) error {
	return os.Remove(note.Path)
}

// CopyNote writes src as a new note titled title in dir. The copy keeps
// the header of src line by line, with an id, a title and dates of its own.
func CopyNote(src *domain.Note, dir, title string) (*domain.Note, error) {
	path, id, err := nextAvailablePath(dir, generateIDFromStem(title))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	n := &domain.Note{ID: id, Title: title, Tags: append([]string{}, src.Tags...), CreatedAt: now, UpdatedAt: now,
		Path: path, Content: src.Content, HadFrontmatter: true}
	if src.Head == "" {
		return n, writeNote(n, true, src.Path)
	}
	n.Head = copyHead(src.Head, id, title, setTime("created_at", now).ifPresent(), setTime("updated_at", now).ifPresent())
	return n, writeNote(n, false, src.Path)
}

// ConflictSuffix marks conflict copies: `<stem>.conflict-<ts>.md`.
const ConflictSuffix = ".conflict-"

// KeepConflict saves n next to itself as `<stem>.conflict-<ts>.md`: a note
// that stays on this device, with n's body and header, no id, and its title
// plus suffix ("" = " (conflito <date>)"). A note without a title gets one
// from its file name, so the suffix is always visible.
func KeepConflict(n *domain.Note, suffix string, now time.Time) (string, error) {
	ts := now.Format("20060102-150405")
	stem := strings.TrimSuffix(n.Path, filepath.Ext(n.Path))
	ext := ".md"
	if IsCanvas(n.Path) {
		ext = ".canvas" // a canvas copy stays raw JSON, never frontmatter
	}
	dest := stem + ConflictSuffix + ts + ext
	for i := 2; ; i++ {
		if _, err := os.Lstat(dest); err != nil {
			break
		}
		dest = fmt.Sprintf("%s%s%s-%d%s", stem, ConflictSuffix, ts, i, ext)
	}
	if suffix == "" {
		suffix = " (conflito " + now.Format("2006-01-02 15:04") + ")"
	}
	cp := *n
	cp.Path, cp.ID, cp.Title = dest, "", n.Title+suffix
	if n.Title == "" {
		cp.Title = filepath.Base(stem) + suffix
	}
	if cp.Head != "" {
		cp.Head = copyHead(cp.Head, "", cp.Title)
	}
	if err := writeNote(&cp, false, n.Path); err != nil {
		return "", fmt.Errorf("save conflict copy: %w", err)
	}
	return dest, nil
}

// KeptCopy is the conflict copy of n that is already there, with the text and the
// header KeepConflict would give it but for the title; "" when there is none. A
// save that fails after its copy was made would add one at every try.
func KeptCopy(n *domain.Note) string {
	stem := strings.TrimSuffix(filepath.Base(n.Path), filepath.Ext(n.Path)) + ConflictSuffix
	ext := ".md"
	if IsCanvas(n.Path) {
		ext = ".canvas"
	}
	entries, _ := os.ReadDir(filepath.Dir(n.Path))
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasPrefix(e.Name(), stem) || filepath.Ext(e.Name()) != ext {
			continue
		}
		p := filepath.Join(filepath.Dir(n.Path), e.Name())
		c, _ := ReadNote(p)
		if c != nil && c.HadFrontmatter == n.HadFrontmatter && c.Content == n.Content && untitled(c.Head) == untitled(n.Head) {
			return p
		}
	}
	return ""
}

func untitled(head string) string {
	if head == "" {
		return ""
	}
	return copyHead(head, "", "")
}

// MoveFolder moves a directory tree to a new parent. Refuses
// circular moves (folder into itself or a subfolder).
func MoveFolder(oldPath, destDir string) error {
	newPath := filepath.Join(destDir, filepath.Base(oldPath))
	if strings.HasPrefix(newPath+string(os.PathSeparator), oldPath+string(os.PathSeparator)) {
		return fmt.Errorf("cannot move folder into itself")
	}
	return os.Rename(oldPath, newPath)
}

// MoveNote moves a note file to a new directory; the in-memory
// note.Path is updated on success.
func MoveNote(note *domain.Note, destDir string) error {
	newPath := filepath.Join(destDir, filepath.Base(note.Path))
	if err := os.Rename(note.Path, newPath); err != nil {
		return err
	}
	note.Path = newPath
	return nil
}

func CreateFolder(parentDir, name string) error {
	path := filepath.Join(parentDir, name)
	return os.MkdirAll(path, 0755)
}

func RenameFolder(oldPath, newName string) error {
	newPath := filepath.Join(filepath.Dir(oldPath), newName)
	return os.Rename(oldPath, newPath)
}

func DeleteFolder(path string) error {
	return os.RemoveAll(path)
}

func IsFolderEmpty(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			return false, nil
		}
	}
	return true, nil
}

// generateID is kept as a back-compat alias for callers that still
// reference it. New code should use generateIDFromStem (parser.go) or
// nextAvailablePath above.
func generateID(title string) string {
	return generateIDFromStem(title)
}
