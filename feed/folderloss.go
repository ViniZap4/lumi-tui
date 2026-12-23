package feed

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/attachments"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Folder loss (SPEC-ENTERPRISE §8.8, threat T24). A note can leave this
// account's view without being deleted: moved into a restricted folder
// (tombstone reason "hidden"), or absent after a folder-rule change. The
// REST client then:
//
//   - drops the note's 3-way base and its cache entry (no base of hidden
//     content stays in <UserCacheDir>/lumi/books/<id>.bases/);
//   - never deletes the local file (a working tree is the user's), but
//     stops syncing it: it is never pushed, never imported as a new note
//     and is reported as "no longer synced";
//   - makes a "(conflito offline)" copy of unsent edits only when the
//     server says the note was really deleted (reason "deleted", or no
//     reason from an older server).
//
// A re-key ("rekeyed" + new_id, §8.7) is not a loss: the note keeps its
// history and moves to the new id (Rekey), unsent edits included.

// ErrNoteUnsynced is returned by Push for a note this client stopped
// syncing because the server no longer shows it to this account. It is
// final: callers report it and never retry.
var ErrNoteUnsynced error = i18n.Error(i18n.EntNoteUnsynced)

// ErrCanvasWaits is for a canvas in BookCache.Waiting.
var ErrCanvasWaits error = i18n.Error(i18n.EntCanvasWaits)

// Unsynced reasons stored in BookCache.Unsynced.
const (
	UnsyncedHidden = account.ReasonHidden
	UnsyncedDenied = "denied" // a push answered 403 folder_denied
)

// IsUnsynced reports whether the note stopped syncing (folder loss).
func (s *Syncer) IsUnsynced(noteID string) bool {
	_, ok := s.Cache.Unsynced[noteID]
	return ok
}

// StopSyncing drops everything this client derived from the server for
// the note (its cache entry and 3-way base) and marks the local file as
// no longer synced. The file itself is left alone.
func (s *Syncer) StopSyncing(noteID, reason string) error {
	rel, hash := "", ""
	if e, ok := s.Cache.Notes[noteID]; ok {
		rel, hash = e.Path, e.Hash
	} else if e, ok := s.Cache.Restored[noteID]; ok {
		rel, hash = e.Path, e.Hash
	} else if sn, ok := s.Cache.Stuck[noteID]; ok {
		rel = sn.Path
	}
	delete(s.Cache.Notes, noteID)
	delete(s.Cache.Restored, noteID)
	delete(s.Cache.Unproven, noteID)
	delete(s.Cache.Stuck, noteID)
	if s.Cache.Unsynced == nil {
		s.Cache.Unsynced = map[string]UnsyncedNote{}
	}
	prev := s.Cache.Unsynced[noteID]
	if rel == "" {
		rel = prev.Path
	}
	u := UnsyncedNote{Path: rel, Reason: reason, Since: s.now().UTC(), Hashes: prev.Hashes}
	u.addHash(hash)
	s.Cache.Unsynced[noteID] = u
	s.markHash(noteID, s.bookTexts())
	return s.Bases.Delete(noteID)
}

// maxHashes is the first text (as last synced) and the last 8 seen.
const maxHashes = 1 + 8

// addHash adds a text that is not there yet.
func (u *UnsyncedNote) addHash(h string) {
	if h == "" || h == BodyHash("") || slices.Contains(u.Hashes, h) {
		return
	}
	u.Hashes = append(slices.Clone(u.Hashes), h)
	if len(u.Hashes) > maxHashes {
		u.Hashes = slices.Delete(u.Hashes, 1, 2)
	}
}

// addText is addHash for a text. The editor has it with "\n" at the end of every
// line, whatever the file has, so that one counts too.
func (u *UnsyncedNote) addText(text string) {
	u.addHash(BodyHash(filesystem.LF(text)))
	u.addHash(BodyHash(text))
}

// hasText: text, or it with "\n" at the end of every line, is one of u's.
func (u *UnsyncedNote) hasText(text string) bool {
	return slices.Contains(u.Hashes, BodyHash(text)) || slices.Contains(u.Hashes, BodyHash(filesystem.LF(text)))
}

// markHash records the text the file of an unsynced note has now. texts is
// bookTexts.
func (s *Syncer) markHash(id string, texts func() map[string][]string) {
	u := s.Cache.Unsynced[id]
	if s.Root == "" || u.Path == "" {
		return
	}
	p, n := s.fileOf(NoteEntry{Path: u.Path})
	if n == nil || filesystem.HasHeaderID(n) && !filesystem.IsCanvas(p) && n.ID != id && s.ServerID(n.ID) != id {
		return // gone, or another note by now
	}
	if s.IsNewer(id, n) {
		u.Path = "" // a new note that got the same id, at the old path
		s.Cache.Unsynced[id] = u
		return
	}
	if !u.hasText(n.Content) && (noHeaderID(p, n) || filesystem.IsCanvas(p)) && s.elsewhere(u, texts) {
		return // moved, and this is a new file at its old path
	}
	u.addText(n.Content)
	s.Cache.Unsynced[id] = u
}

// IsNewer: the file n names the hidden note id, but its header says it was
// created after that note went out of this account's view. An id may come from
// a title, so this is a new note with the title of the old one. Without a date
// in the header (one that does not parse gives the time of the file), or with one
// still to come, nothing tells them apart.
func (s *Syncer) IsNewer(id string, n *domain.Note) bool {
	return s.isHidden(id) && s.createdAfter(n, s.Cache.Unsynced[id].Since)
}

// createdAfter: the header of n says a time after t that is not still to come.
func (s *Syncer) createdAfter(n *domain.Note, t time.Time) bool {
	if filesystem.IsCanvas(n.Path) || !filesystem.HasHeaderID(n) || len(n.RawFrontmatter) != 0 {
		return false
	}
	at, ok := filesystem.HeaderCreated(n)
	return ok && at.After(t) && !at.After(s.now())
}

// oldCopy: n says the same created_at as the file of note id, which is another.
func (s *Syncer) oldCopy(id string, n *domain.Note) bool {
	e, ok := s.Cache.Notes[id]
	if !ok || s.Root == "" {
		return false
	}
	p, own := s.fileOf(e)
	if own == nil || s.rel(p) == s.rel(n.Path) {
		return false
	}
	a, ok := filesystem.HeaderCreated(own)
	b, too := filesystem.HeaderCreated(n)
	return ok && too && a.Equal(b)
}

// aliasOf is the note that key, an alias of the id in n's header, stands for. A
// file created after the alias was made is no old copy of that note, unless both
// say the same time: its id came from the same title.
func (s *Syncer) aliasOf(key string, n *domain.Note) (id string, ok bool) {
	if id, ok = s.Cache.Aliases[key]; !ok {
		return "", false
	}
	if s.createdAfter(n, s.aliasDate(key)) && !s.oldCopy(id, n) {
		return "", false
	}
	return id, true
}

// aliasDate is when key was made; without a date, no file is later.
func (s *Syncer) aliasDate(key string) time.Time {
	if t, ok := s.Cache.AliasSince[key]; ok {
		return t
	}
	return s.now()
}

// dateAliases gives the aliases of an older cache, which kept no date, the one
// of now, and forgets the dates of those that are gone, and the old paths of
// notes that are.
func (s *Syncer) dateAliases() {
	for k := range s.Cache.Aliases {
		if _, ok := s.Cache.AliasSince[k]; !ok {
			s.dateAlias(k)
		}
	}
	maps.DeleteFunc(s.Cache.AliasSince, func(k string, _ time.Time) bool {
		_, ok := s.Cache.Aliases[k]
		return !ok
	})
	for rel := range s.Cache.Waiting {
		// One whose file is not there may be back, or have another name by now.
		if n, taken := s.canvasAt(rel); taken {
			delete(s.Cache.Waiting, rel)
		} else if n != nil {
			s.Cache.Waiting[rel] = BodyHash(n.Content)
		}
	}
	maps.DeleteFunc(s.Cache.Freed, func(_ string, at time.Time) bool { return s.now().Sub(at) > keepFreed })
	maps.DeleteFunc(s.Cache.Moved, func(_ string, f MovedFile) bool { return !s.Known(f.ID) && !s.IsUnsynced(f.ID) })
}

// keepFreed is longer than a note stays open in an editor.
const keepFreed = 30 * 24 * time.Hour

func (s *Syncer) dateAlias(key string) {
	if s.Cache.AliasSince == nil {
		s.Cache.AliasSince = map[string]time.Time{}
	}
	s.Cache.AliasSince[key] = s.now().UTC()
}

// Found is for a file that says the id of an unsynced note: a mark without a
// file (none was there, or it is gone) gets it, so that the editor shows it.
func (s *Syncer) Found(id, absPath string) {
	u, ok := s.Cache.Unsynced[id]
	if !ok || s.Root == "" {
		return
	}
	if rel, err := safeRel(u.Path); err == nil && u.Path != "" {
		if _, err := os.Lstat(filepath.Join(s.Root, rel)); !errors.Is(err, os.ErrNotExist) {
			return
		}
	}
	u.Path = s.rel(absPath)
	s.Cache.Unsynced[id] = u
}

// elsewhere: a file that is not at u's path has one of its texts.
func (s *Syncer) elsewhere(u UnsyncedNote, texts func() map[string][]string) bool {
	return len(u.Hashes) > 0 && slices.ContainsFunc(u.Hashes, func(h string) bool {
		return slices.ContainsFunc(texts()[h], func(p string) bool {
			own, _ := s.place(NoteEntry{Path: u.Path}, p)
			return !own
		})
	})
}

// bookTexts is every file of the book by the hash of its text. The book is read
// at the first call, once for all the marks that ask.
func (s *Syncer) bookTexts() func() map[string][]string {
	return sync.OnceValue(func() map[string][]string {
		texts := map[string][]string{}
		s.walkFiles(func(p string, n *domain.Note) bool {
			h := BodyHash(n.Content)
			texts[h] = append(texts[h], p)
			return true
		})
		return texts
	})
}

// RefreshMarks is markHash for every unsynced note; without all, only for the
// marks of an older version, which kept no hash. The aliases get their dates.
func (s *Syncer) RefreshMarks(all bool) {
	s.dateAliases()
	texts := s.bookTexts()
	for id, u := range s.Cache.Unsynced {
		if all || len(u.Hashes) == 0 {
			s.markHash(id, texts)
		}
	}
}

// IsHiddenText says whether a file about to be sent as a new note has the text
// of a note this account no longer sees: a file known only by its path loses
// its mark when it is moved. listed says which ids are in the server's list. A
// moved file whose note went away before any sync noticed counts too, so the
// server is asked about that note; dry skips it, because it writes. After an
// error the file must wait.
//
// Known limit: only a whole text is recognized, one the mark has the hash of. A
// file changed after it was moved, or moved and changed between two syncs, and
// a part of the text in another file are new notes. Text without content (a
// blank file, an empty canvas) says nothing and is never refused.
func (s *Syncer) IsHiddenText(ctx context.Context, n *domain.Note, listed func(id string) bool, dry bool) (bool, error) {
	if blank(n) {
		return false, nil
	}
	h := BodyHash(n.Content)
	for id, u := range s.Cache.Unsynced {
		if s.isHidden(id) && u.hasText(n.Content) {
			return true, nil
		}
	}
	if dry {
		return false, nil
	}
	var same []string
	for id, e := range s.Cache.Notes {
		if e.Hash != h || listed(id) || !e.byPath(id) {
			continue
		}
		if _, gone := s.place(e, n.Path); gone {
			same = append(same, id)
		}
	}
	for _, id := range same {
		if hidden, err := s.hiddenNow(ctx, id, listed); hidden || err != nil {
			return hidden, err
		}
	}
	return false, nil
}

// hiddenNow asks the server about a known note that is not in its list, and
// settles it when it is gone. One with a new id is asked about by that one: it
// may have been hidden since.
func (s *Syncer) hiddenNow(ctx context.Context, id string, listed func(id string) bool) (bool, error) {
	for range 8 { // ids in a row; more is no answer to rely on
		there, err := s.StillThere(ctx, id)
		if err != nil || there != nil {
			return false, err
		}
		newID, _, _ := s.SettleMissing(ctx, id, "")
		if newID == "" {
			// also when its base could not be deleted, or moved to a new id
			return s.isHidden(id) || !s.Known(id), nil
		}
		if id = newID; s.isHidden(id) || listed(id) {
			return s.isHidden(id), nil
		}
	}
	return true, nil
}

// IsHiddenID is IsHiddenText for a file whose header names, by an old id, a
// note this account no longer sees: moved and edited, its text says nothing.
func (s *Syncer) IsHiddenID(ctx context.Context, n *domain.Note, listed func(id string) bool, dry bool) (bool, error) {
	id, ok := s.Cache.Aliases[n.ID]
	if !ok || filesystem.IsCanvas(n.Path) || !filesystem.HasHeaderID(n) {
		return false, nil
	}
	if s.isHidden(id) {
		return !s.IsNewer(id, n), nil
	}
	if dry || listed(id) || !s.Known(id) {
		return false, nil
	}
	return s.hiddenNow(ctx, id, listed)
}

// hasAlias: a file may name the note by an old id.
func (s *Syncer) hasAlias(id string) bool {
	for _, to := range s.Cache.Aliases {
		if to == id {
			return true
		}
	}
	return false
}

// byPath: only its path says which note the file is.
func (e NoteEntry) byPath(id string) bool {
	return e.Plain || e.maybePlain(id) || filesystem.IsCanvas(e.Path)
}

// Resume clears the unsynced mark of a note the server shows again. Its file,
// when it has no id in its header, is known by its path again: that path is
// returned. The note stays Known without a base or a hash, so it is never new
// to the server, and another text than the server's becomes a conflict copy.
func (s *Syncer) Resume(noteID string) string {
	delete(s.Cache.Missing, noteID)
	u, ok := s.Cache.Unsynced[noteID]
	delete(s.Cache.Unsynced, noteID)
	if e, left := s.Cache.Restored[noteID]; left && !ok {
		u, ok = UnsyncedNote{Path: e.Path}, true
	}
	delete(s.Cache.Restored, noteID)
	if !ok || s.Root == "" || s.Known(noteID) {
		return ""
	}
	e := NoteEntry{Path: u.Path}
	p, n := s.fileOf(e)
	if n != nil {
		e.Plain = noHeaderID(p, n)
		e.Header = !e.Plain
	}
	s.setNote(noteID, e)
	if !e.Plain {
		return ""
	}
	return p
}

// fileOf reads the file at the path of a cache entry; nil when there is none
// in the book.
func (s *Syncer) fileOf(e NoteEntry) (string, *domain.Note) {
	rel, err := safeRel(e.Path)
	if err != nil {
		return "", nil
	}
	p := filepath.Join(s.Root, rel)
	if !s.inside(p) {
		return "", nil
	}
	n, _ := filesystem.ReadNote(p)
	return p, n
}

// ReleaseAlias is for an id the server shows as a note of its own: it is no
// longer another name for one this client has (that id was taken by a note
// this account could not see). The file that says it gets its note's id. An
// error names a file that could not: the id then stays the other name, and
// the server's note is not brought until somebody sees to that file.
func (s *Syncer) ReleaseAlias(id string) error {
	to, ok := s.Cache.Aliases[id]
	if !ok {
		return nil
	}
	if id == to || s.Root == "" {
		delete(s.Cache.Aliases, id)
		return nil
	}
	if s.Known(id) {
		// A file that says id is that note's: no header is rewritten. Only to's
		// own stays to's, hidden or not: the one at its path or, when that is
		// gone, a moved one.
		at := firstNonEmpty(s.Cache.Notes[to].Path, s.Cache.Unsynced[to].Path)
		if p, n := s.fileOf(NoteEntry{Path: at}); n != nil && filesystem.HasHeaderID(n) && n.ID == id {
			if own, _ := s.place(s.Cache.Notes[id], p); !own && !s.createdAfter(n, s.aliasDate(id)) {
				s.Alias(aliasAt(id, s.rel(p)), to)
			}
		} else if n == nil {
			if err := s.keepMovedAlias(id, to, p); err != nil {
				return err
			}
		}
		delete(s.Cache.Aliases, id)
		return nil
	}
	e := s.Cache.Notes[to]
	p, n := s.fileOf(e)
	if n == nil && p != "" {
		if _, err := os.Lstat(p); err == nil {
			return s.fileError(p)
		}
	}
	switch {
	case n != nil && noHeaderID(p, n): // known by its path from now on
		e.Plain, e.Header = true, false
		s.setNote(to, e)
		p = ""
	case n != nil && !filesystem.HasHeaderID(n) && !filesystem.IsCanvas(p):
		return s.fileError(p) // its header cannot be read
	case n != nil && (filesystem.IsCanvas(p) || n.ID != id || s.Cache.Aliases[aliasAt(id, s.rel(p))] == to || s.createdAfter(n, s.aliasDate(id))):
		p = "" // its header does not say id, or cannot say another, or it is a new note
	case n == nil: // renamed since the last sync
		var found []string
		s.walkNotes(func(q string, n *domain.Note) bool {
			if filesystem.HasHeaderID(n) && n.ID == id && s.idOf(q, n) == to {
				found = append(found, q)
			}
			return len(found) < 2
		})
		if len(found) > 1 {
			return s.fileError(found[1])
		}
		p = strings.Join(found, "")
	}
	if p != "" {
		if !s.inside(p) {
			return s.fileError(p)
		}
		if ok, err := rewriteFrontmatterID(p, id, to); !ok || err != nil {
			return s.fileError(p)
		}
	}
	delete(s.Cache.Aliases, id)
	return nil
}

// keepMovedAlias decides about the files that say id and are neither at its path
// nor have its text, when the own file of note to, at p, is gone. One that is to's
// text, or a version of it and not of id's, is to's, moved. One that is a version
// of both or of neither can be anybody's edits: id loses its base and its hash, so
// that the next push keeps them in a conflict copy and sends nothing. When to is
// hidden there is no text of it left to compare, and all of them stay its own.
func (s *Syncer) keepMovedAlias(id, to, p string) error {
	if p != "" {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			return nil // it is there and cannot be read
		}
	}
	e, known := s.Cache.Notes[to]
	theirs, unsure := s.Cache.Notes[id], false
	s.walkFiles(func(q string, n *domain.Note) bool {
		if filesystem.IsCanvas(q) || !filesystem.HasHeaderID(n) || n.ID != id || s.createdAfter(n, s.aliasDate(id)) {
			return true
		}
		h := BodyHash(n.Content)
		if own, _ := s.place(theirs, q); own || h == theirs.Hash {
			return true
		}
		if !s.IsUnsynced(to) && !(known && h == e.Hash) {
			like := known && s.sameNote(to, e, n.Content)
			if like == s.sameNote(id, theirs, n.Content) {
				unsure = true
				return true
			}
			if !like {
				return true // id's, moved and edited
			}
		}
		s.Alias(aliasAt(id, s.rel(q)), to)
		return true
	})
	if !unsure {
		return nil
	}
	theirs.Hash = ""
	s.Cache.Notes[id] = theirs
	return s.Bases.Delete(id)
}

// ResumeListed is Resume for the hidden notes that are in the server's list. A
// refused push (denied) stays: the list says nothing about writing. dry: no
// file is written. The errors are ReleaseAlias's, by id: leave those notes
// alone.
func (s *Syncer) ResumeListed(notes []account.RemoteNote, dry bool) map[string]error {
	bad := map[string]error{}
	for _, n := range notes {
		if !dry {
			if err := s.ReleaseAlias(n.ID); err != nil {
				bad[n.ID] = err
				continue
			}
		}
		delete(s.Cache.Missing, n.ID)
		if _, left := s.Cache.Restored[n.ID]; left || s.isHidden(n.ID) {
			s.Resume(n.ID)
		}
	}
	return bad
}

func (s *Syncer) isHidden(id string) bool {
	u, ok := s.Cache.Unsynced[id]
	return ok && u.Reason != UnsyncedDenied
}

// Over is what TakeOver did with the file of the hidden note Old, "" for
// nothing. Same: the file is the new note's, and Copy has the header it had, ""
// when the server's says the same. Else its path is free, and Copy has the text it
// had, "" when there was none.
type Over struct {
	Old, Copy string
	Same      bool
}

// TakeOver is for a note this client does not know, at a path that still has the
// file of a hidden one: a folder rule gives its notes new ids (SPEC-ENTERPRISE
// §8.7), and they keep them when it is released. With the server's text the file
// is that note, and the mark goes. With another one nothing says so: the text
// stays here in a conflict copy, never sent, and the hidden note stays hidden,
// so that an old file of it that comes back is not taken for a new note. When
// the server cannot say, nothing changes.
//
// With the same text the header becomes the server's. Nothing here says which of
// the two is newer, so when they differ in more than the id (title, tags,
// properties) the one that was here stays in a conflict copy too.
func (s *Syncer) TakeOver(ctx context.Context, rn account.RemoteNote) (Over, error) {
	if len(s.Cache.Unsynced) == 0 || s.Root == "" || s.Known(rn.ID) || s.IsUnsynced(rn.ID) {
		return Over{}, nil
	}
	rel, err := safeRel(rn.Path)
	if err != nil {
		return Over{}, nil
	}
	p, n := s.fileOf(NoteEntry{Path: rel})
	old := s.hiddenAt(p, n)
	if old == "" || old == rn.ID {
		return Over{}, nil
	}
	snap, err := s.fetch(ctx, rn.ID)
	if err != nil {
		return Over{}, err
	}
	same := sameBody(snap.Text, n.Content)
	if filesystem.IsCanvas(p) && (!same || blank(n)) {
		return Over{}, nil // it says no id: written again later, nothing could tell it from the new one
	}
	if same && !blank(n) {
		fm, row, known, err := []byte(nil), []byte(nil), false, error(nil)
		if !filesystem.IsCanvas(p) {
			if fm, row, known, err = s.serverFrontmatter(ctx, rn); err != nil {
				return Over{}, headerErr(err)
			}
			if !known && n.HadFrontmatter { // none the server says: as in a new file of it
				if fm, err = filesystem.WithRow(nil, rn.ID, rn.Title, rn.CreatedAt, rn.UpdatedAt); err != nil {
					return Over{}, headerErr(err)
				}
				known = true
			}
		}
		_, now := s.fileOf(NoteEntry{Path: rel})
		if s.hiddenAt(p, now) != old || !sameBody(now.Content, n.Content) || now.Head != n.Head {
			return Over{}, nil // saved meanwhile: the next pass sees it
		}
		over := Over{Old: old, Same: true}
		if known && filesystem.OtherHeader(n.Head, fm, row) {
			cp, err := s.writeConflictCopyAs(n, "")
			if err != nil {
				return Over{}, err
			}
			over.Copy = s.rel(cp)
		}
		s.sameAsHidden(old, rn.ID)
		if filesystem.HasHeaderID(n) {
			s.TakeID(p, n.ID, rn.ID)
		}
		if known { // the title, tags and properties are what the server says now
			if _, err := filesystem.MirrorNote(p, fm, row, snap.Text); err != nil {
				s.setNote(rn.ID, NoteEntry{Path: s.rel(p)}) // it is that note all the same
				return over, err
			}
		}
		return over, s.Record(rn.ID, p, snap)
	}
	data, err := os.ReadFile(p)
	_, now := s.fileOf(NoteEntry{Path: rel})
	if err != nil || s.hiddenAt(p, now) != old || !sameBody(now.Content, n.Content) {
		return Over{}, nil
	}
	over := Over{Old: old}
	if strings.TrimSpace(now.Content) != "" {
		cp, err := s.writeConflictCopyAs(now, "")
		if err != nil {
			return Over{}, err
		}
		over.Copy = s.rel(cp)
	}
	afterCopy()
	last, err := os.ReadFile(p)
	if gone := os.IsNotExist(err); !gone {
		same := err == nil && bytes.Equal(last, data)
		if err = nil; same {
			err = removeFile(p)
		}
		if !same || err != nil && !os.IsNotExist(err) {
			// saved meanwhile, or it stays: the next pass sees it, and no copy of
			// a file that is still here is left behind
			if over.Copy != "" {
				_ = os.Remove(filepath.Join(s.Root, filepath.FromSlash(over.Copy)))
			}
			return Over{}, err
		}
	}
	at := s.now()
	if s.Cache.Freed == nil {
		s.Cache.Freed = map[string]time.Time{}
	}
	s.Cache.Freed[s.rel(p)] = at
	if s.Freed != nil {
		s.Freed(s.rel(p), at)
	}
	u := s.Cache.Unsynced[old]
	u.Path = ""
	u.addText(now.Content)
	s.Cache.Unsynced[old] = u
	return over, nil
}

// Tests write between the copy and the removal, and make that one fail.
var (
	afterCopy  = func() {}
	removeFile = os.Remove
)

// hiddenAt is the hidden note whose file n, at p, is; "" when it is not one's.
func (s *Syncer) hiddenAt(p string, n *domain.Note) string {
	if n == nil {
		return ""
	}
	if !noHeaderID(p, n) { // or a canvas
		if id := s.idOf(p, n); s.isHidden(id) && !s.IsNewer(id, n) {
			return id
		}
		return ""
	}
	for _, id := range slices.Sorted(maps.Keys(s.Cache.Unsynced)) {
		if s.isHidden(id) && filepath.ToSlash(s.Cache.Unsynced[id].Path) == s.rel(p) {
			return id
		}
	}
	return ""
}

// sameAsHidden: the hidden note old is note id, which the server shows. What
// names the first names the second from now on.
func (s *Syncer) sameAsHidden(old, id string) {
	if s.Rekeyed != nil {
		s.Rekeyed(old, id)
	}
	delete(s.Cache.Unsynced, old)
	delete(s.Cache.Aliases, id)
	for k, to := range s.Cache.Aliases {
		if to == old {
			s.Alias(k, id)
		}
	}
	for k, f := range s.Cache.Moved {
		if f.ID == old {
			f.ID = id
			s.Cache.Moved[k] = f
		}
	}
	s.Alias(old, id)
}

// blank: a text without content (nothing, an empty canvas) is no sign that two
// notes are the same.
func blank(n *domain.Note) bool {
	if strings.TrimSpace(n.Content) == "" {
		return true
	}
	if !filesystem.IsCanvas(n.Path) {
		return false
	}
	c, err := canvas.Parse([]byte(n.Content))
	return err == nil && len(c.Nodes)+len(c.Edges) == 0
}

// noteRowAPI asks for one note by its id.
type noteRowAPI interface {
	GetNote(ctx context.Context, vaultID, noteID string) (*account.RemoteNote, error)
}

// StillThere asks the server about a note its list did not have: the list is
// read in pages and can miss a live one. nil without an error is the 404 of a
// note that is gone or hidden: the server gives both the same answer
// (SPEC-ENTERPRISE §8.6). It is also for a canvas whose id has a "/" and got
// another one, which its tombstone says. An error says nothing about the note, so nothing may
// be done to it; after one that StopsPass, do not ask about others.
func (s *Syncer) StillThere(ctx context.Context, noteID string) (*account.RemoteNote, error) {
	api, ok := s.API.(noteRowAPI)
	if !ok {
		return nil, errors.New("no API to ask for one note")
	}
	n, err := api.GetNote(ctx, s.VaultID, noteID)
	var ae *account.APIError
	if errors.As(err, &ae) && ae.Status == 404 && (ae.Code == "not_found" || ae.Code == "note_not_found") {
		return nil, nil
	}
	if ae != nil && ae.Status == 400 && ae.Code == "invalid_note_id" && strings.Contains(noteID, "/") {
		// An older server gave a canvas in a folder its path as its id, and none
		// can open that. The changes say what became of it; if they do not,
		// nobody knows.
		s.fails = 0
		gone, terr := s.tombstonesNow(ctx)
		if _, ok := gone[noteID]; ok {
			return nil, nil
		}
		if terr != nil && StopsPass(terr) {
			return nil, terr
		}
		if errors.As(terr, new(*account.ResyncRequiredError)) || terr == nil {
			return nil, fmt.Errorf("%w (%w)", ErrCanvasWaits, err)
		}
		return nil, err
	}
	if err != nil && ae != nil && ae.Status >= 500 {
		if s.fails++; s.fails >= maxFails {
			return nil, serverDown{err}
		}
		return nil, err
	}
	s.fails = 0
	if err != nil {
		return nil, err
	}
	if n == nil || n.ID != noteID || n.Path == "" {
		return nil, errors.New("unexpected answer for one note")
	}
	return n, nil
}

// maxFails 5xx in a row mean the server, not the notes.
const maxFails = 3

type serverDown struct{ error }

func (e serverDown) Unwrap() error { return e.error }

// StopsPass: err is about the connection, the server or the account, not about
// one note.
func StopsPass(err error) bool {
	return err != nil && (errors.As(err, new(serverDown)) || !errors.As(headerErr(err), new(headerRefused)))
}

// What a 404 means for a note in BookCache.Missing.
const (
	missingGone   = "gone"   // after a 410: ApplyGone
	missingHidden = "hidden" // after a folder-rule change: the file stays
	// after the server was restored from a backup: setAside
	missingRestored = "restored"
)

// markMissing notes every known note that is not in the server's list.
func (s *Syncer) markMissing(notes []account.RemoteNote, why string) {
	live := make(map[string]bool, len(notes))
	for _, n := range notes {
		live[n.ID] = true
		delete(s.Cache.Missing, n.ID)
	}
	mark := func(id string) {
		if was := s.Cache.Missing[id]; live[id] || s.IsUnsynced(id) || why == missingGone && was != "" || why == missingRestored && was == missingHidden {
			return // what keeps the file wins over gone, and hidden over both
		}
		if why == missingGone && s.holdBack(id) {
			return
		}
		if s.Cache.Missing == nil {
			s.Cache.Missing = map[string]string{}
		}
		s.Cache.Missing[id] = why
	}
	for id := range s.Cache.Notes {
		mark(id)
	}
	for id := range s.Cache.Stuck {
		// may have a file too (its header had a slip): its text must not go
		// back as a new note
		mark(id)
	}
}

// settleMissing asks the server about each note in Missing, one by one, and
// stops at the first error of the connection, or when the server only answers
// 5xx. Those without an answer stay for the next pass, which asks in another
// order (a map's). m is nil when no folder is mirrored.
func (s *Syncer) settleMissing(ctx context.Context, m *Mirror, apply func(account.RemoteNote) error, st *MirrorStats) error {
	if len(s.Cache.Missing) == 0 {
		return nil
	}
	var gone []string
	var live []account.RemoteNote
	var stop error
	for id := range s.Cache.Missing {
		if _, stuck := s.Cache.Stuck[id]; s.IsUnsynced(id) || !stuck && !s.Known(id) {
			delete(s.Cache.Missing, id) // settled some other way
			continue
		}
		n, err := s.StillThere(ctx, id)
		down := errors.As(err, new(serverDown))
		if StopsPass(err) && !down {
			stop = err
			break
		}
		switch {
		case err != nil:
			path := firstNonEmpty(s.Cache.Notes[id].Path, s.Cache.Stuck[id].Path)
			st.Refused = append(st.Refused, path+": "+err.Error())
		case n == nil:
			gone = append(gone, id)
		default:
			live = append(live, *n)
		}
		if down { // the rest of the pass may still work
			break
		}
	}
	if m != nil {
		m.index = nil // the answers took their time: look at the folder again
		m.buildIndex()
	}
	var old map[string]account.DeletedNote
	for _, id := range gone {
		var err error
		d, ok, hidden := account.DeletedNote{}, false, false
		if s.Cache.Missing[id] == missingRestored {
			if old == nil { // all of them: the pass may have started at the head
				old = map[string]account.DeletedNote{}
				_ = s.tombstonesFrom(ctx, 0, func(d account.DeletedNote) { // (410: nobody knows)
					if was, ok := old[d.ID]; !ok || d.Seq >= was.Seq {
						old[d.ID] = d
					}
				})
			}
			was, told := old[id]
			hidden = told && saysHidden(was)
		}
		if strings.Contains(id, "/") {
			tombs, _ := s.tombstonesNow(ctx) // read by StillThere
			d, ok = tombs[id]
		}
		switch {
		case ok && d.Reason == account.ReasonRekeyed && d.NewID != "":
			why := s.Cache.Missing[id]
			if err = s.applyLoss(m, d, st); err == nil && s.Known(d.NewID) {
				s.Cache.Missing[d.NewID] = why // the next pass asks about that one
			}
		case s.Cache.Missing[id] == missingRestored && !hidden:
			p := ""
			if m != nil {
				p = m.index[id]
				delete(m.index, id)
			}
			err = s.setAside(id, p, st)
		case m == nil:
			err = s.stopHidden(id, "", st)
		case s.Cache.Missing[id] != missingGone:
			err = s.stopHidden(id, m.index[id], st)
			delete(m.index, id)
		default:
			err = m.ApplyGone(id, st)
			delete(s.Cache.Stuck, id)
		}
		if err != nil {
			return err
		}
		delete(s.Cache.Missing, id)
	}
	for _, n := range live {
		why := s.Cache.Missing[n.ID]
		delete(s.Cache.Missing, n.ID)
		if m != nil {
			if err := apply(n); err != nil {
				s.Cache.Missing[n.ID] = why
				return err
			}
		}
	}
	return stop
}

// applyLoss handles a tombstone whose reason is not a real delete:
// rekeyed → the note follows its new id (Rekey); hidden (or anything
// else, or a rekey without new_id) → stop syncing.
func (s *Syncer) applyLoss(m *Mirror, d account.DeletedNote, st *MirrorStats) error {
	path := ""
	if m != nil {
		m.buildIndex()
		if path = m.index[d.ID]; path == "" {
			path = s.canvasOfPath(d.ID)
		}
	}
	if d.Reason == account.ReasonRekeyed && d.NewID != "" {
		c, err := s.Rekey(d.ID, d.NewID, path)
		if err != nil {
			return err
		}
		if m != nil {
			delete(m.index, d.ID)
			if c != nil {
				st.Conflicts = append(st.Conflicts, *c)
			} else if path != "" {
				m.index[d.NewID] = path
			}
		}
		return nil
	}
	if path != "" {
		st.Unsynced = append(st.Unsynced, relOrSelf(s.Root, path))
		delete(m.index, d.ID)
		if filesystem.IsCanvas(path) && !s.Known(d.ID) && !s.IsUnsynced(d.ID) {
			return s.stopCanvas(d.ID, s.rel(path))
		}
	}
	return s.StopSyncing(d.ID, UnsyncedHidden)
}

// idOf is the server id of a local file: its own id (frontmatter id,
// canvas path) through the re-key aliases. "" is also for a canvas this client
// does not know: the server may have that id for one at another path
// (AdoptCanvas).
func (s *Syncer) idOf(absPath string, n *domain.Note) string {
	if id, ok := s.PlainID(absPath, n); ok {
		return id
	}
	if id := s.canvasID(absPath); id != "" {
		return id
	}
	id := noteIDFor(s.Root, absPath, n)
	if id == "" {
		return ""
	}
	// a hidden note's own text at that path is not the file the alias was for
	back := s.isHidden(id) && !s.IsNewer(id, n)
	if a, ok := s.aliasOf(aliasAt(id, s.rel(absPath)), n); ok && !back && filesystem.HasHeaderID(n) && s.aliasCounts(a, absPath, n) {
		return a
	}
	if a, ok := s.aliasOf(id, n); ok && s.aliasCounts(a, absPath, n) {
		id = a
	} else if filesystem.IsCanvas(absPath) && !s.IsUnsynced(id) && !s.isCanvasOf(id, absPath, n) {
		return ""
	}
	if s.isOther(id, absPath, n) {
		return ""
	}
	return id
}

// canvasID is the id of the canvas at absPath as the last sync left it there:
// a canvas says no id, and the server's need not be its path. A hidden one is
// still known by its path, and by its last one when its file is gone: an open
// editor may write it again. "" when no canvas was there.
func (s *Syncer) canvasID(absPath string) string {
	if !filesystem.IsCanvas(absPath) {
		return ""
	}
	rel := s.rel(absPath)
	id := s.byPlace()[rel]
	if e, ok := s.Cache.Notes[id]; ok && e.Path == rel {
		return id
	}
	for id, u := range s.Cache.Unsynced {
		if u.Path != "" && filepath.ToSlash(u.Path) == rel {
			return id
		}
	}
	for _, key := range []string{aliasAt(rel, rel), rel} {
		if id = s.Cache.Aliases[key]; s.isHidden(id) && s.Cache.Unsynced[id].Path == "" {
			return id
		}
	}
	return ""
}

// isCanvasOf: the canvas at absPath, whose path is the id of a known note, is
// that note: the same file, or the one it had moved here as it was. Any other is
// a new canvas, whose text must never replace the other's.
func (s *Syncer) isCanvasOf(id, absPath string, n *domain.Note) bool {
	e, ok := s.Cache.Notes[id]
	if !ok {
		return false
	}
	own, gone := s.place(e, absPath)
	return own || gone && e.Hash == BodyHash(n.Content)
}

// canvasAlias records that the canvas at rel is note id, and that it is no
// longer at the path it had. What was kept of rel as an id is about it too,
// unless rel is the id of a canvas at another path: the alias is then for this
// file only.
func (s *Syncer) canvasAlias(id, rel string) {
	if e, ok := s.Cache.Notes[id]; ok && e.Path != rel {
		for _, key := range []string{aliasAt(e.Path, e.Path), e.Path} {
			if s.Cache.Aliases[key] == id {
				delete(s.Cache.Aliases, key)
			}
		}
	}
	delete(s.Cache.Aliases, aliasAt(rel, rel)) // of a canvas that was here before
	if id == rel {
		delete(s.Cache.Aliases, rel)
		return
	}
	at := firstNonEmpty(s.Cache.Notes[rel].Path, s.Cache.Stuck[rel].Path)
	if at != "" && filepath.ToSlash(at) != rel {
		s.Alias(aliasAt(rel, rel), id)
		return
	}
	delete(s.Cache.Stuck, rel)
	delete(s.Cache.Missing, rel)
	s.Alias(rel, id)
}

// AdoptCanvas is for a canvas of the server that this client does not know and
// whose path has a file: a canvas says no id, so nothing else says that they are
// the same (the cache was lost, or the import was not noted). A file that is no
// other note's, not even by another name, is taken for it, without a base:
// another text than the server's becomes a conflict copy. A canvas with a "/" in
// its id cannot be opened until the server gives it another.
func (s *Syncer) AdoptCanvas(rn account.RemoteNote) bool {
	rel, err := safeRel(rn.Path)
	if err != nil || s.Root == "" || !filesystem.IsCanvas(rel) || strings.Contains(rn.ID, "/") || s.Known(rn.ID) || s.IsUnsynced(rn.ID) {
		return false
	}
	rel = s.listed(filepath.ToSlash(rel))
	if !s.freeCanvas(rel) {
		return false
	}
	s.canvasAlias(rn.ID, rel)
	s.setNote(rn.ID, NoteEntry{Path: rel})
	return true
}

// freeCanvas: there is a canvas at rel, and it is no note's that this client
// knows, not even by another name of the file.
func (s *Syncer) freeCanvas(rel string) bool {
	n, taken := s.canvasAt(rel)
	return n != nil && !taken
}

// canvasAt is the canvas at rel, nil when there is none to read; taken: it is a
// note this client knows.
func (s *Syncer) canvasAt(rel string) (n *domain.Note, taken bool) {
	abs := filepath.Join(s.Root, filepath.FromSlash(rel))
	if s.Root == "" || !filesystem.IsCanvas(rel) || !s.inside(abs) {
		return nil, false
	}
	if n, _ = filesystem.ReadNote(abs); n == nil {
		return nil, false
	}
	return n, s.idOf(abs, n) != "" || s.canvasTaken(abs)
}

// canvasTaken: the cache has a note at abs, by any name of the file.
func (s *Syncer) canvasTaken(abs string) bool {
	taken := func(path string) bool {
		own := false
		if filesystem.IsCanvas(path) {
			own, _ = s.place(NoteEntry{Path: path}, abs)
		}
		return own
	}
	for _, e := range s.Cache.Notes {
		if taken(e.Path) {
			return true
		}
	}
	for _, u := range s.Cache.Unsynced {
		if taken(u.Path) {
			return true
		}
	}
	return false
}

// canvasOfPath is the file of a canvas this client never synced, whose id was
// its whole path: an older server gave such ids to the ones in a folder, and
// could not open them. "" when it is not there or is another note's. An id
// without a "/" may be the one of a canvas anywhere, so it finds nothing.
func (s *Syncer) canvasOfPath(id string) string {
	if s.Root == "" || !strings.Contains(id, "/") || s.Known(id) || s.IsUnsynced(id) {
		return ""
	}
	rel, err := safeRel(id)
	if err != nil || filepath.ToSlash(rel) != id || s.listed(id) != id || !s.freeCanvas(id) {
		return ""
	}
	return filepath.Join(s.Root, rel)
}

// SettleCanvas asks what became of the canvas at absPath, in a folder, before it
// goes to the server as a new one: it may be one whose id was its path, which got
// another id and moved since, maybe to where this account cannot see it.
// Re-keyed, the file is that note (id); hidden, it stops syncing; SettledNone, the
// server says nothing of it, or that it was deleted. With an error nobody knows,
// and the file must wait. dry changes nothing.
func (s *Syncer) SettleCanvas(ctx context.Context, absPath string, dry bool) (id string, how Settled, c *Conflict, err error) {
	old := s.rel(absPath)
	if s.canvasWaits(old, dry) {
		return "", SettledNone, nil, ErrCanvasWaits
	}
	if s.canvasOfPath(old) == "" {
		return "", SettledNone, nil, nil
	}
	gone, err := s.tombstonesNow(ctx)
	if errors.As(err, new(*account.ResyncRequiredError)) {
		if !dry {
			s.holdCanvas(old)
		}
		return "", SettledNone, nil, ErrCanvasWaits
	}
	if err != nil {
		return "", SettledNone, nil, err
	}
	d, ok := gone[old]
	if !ok {
		return "", SettledNone, nil, nil
	}
	for range len(gone) { // the note may have got more ids since
		if d.IsDelete() {
			return "", SettledNone, nil, nil
		}
		if d.Reason != account.ReasonRekeyed || d.NewID == "" {
			if !dry {
				err = s.stopCanvas(old, old)
			}
			return "", SettledUnsynced, nil, err
		}
		if id = d.NewID; s.Known(id) || s.IsUnsynced(id) {
			return "", SettledNone, nil, nil // followed before: this is a file made at its old path
		}
		next, more := gone[id]
		if !more {
			break
		}
		d = next
	}
	if dry {
		return id, SettledRekeyed, nil, nil
	}
	if c, err = s.Rekey(old, id, absPath); c != nil {
		return id, SettledConflict, c, err
	}
	return id, SettledRekeyed, nil, err
}

func (s *Syncer) holdCanvas(rel string) {
	n, _ := s.canvasAt(rel)
	if n == nil {
		return
	}
	if s.Cache.Waiting == nil {
		s.Cache.Waiting = map[string]string{}
	}
	s.Cache.Waiting[rel] = BodyHash(n.Content)
}

// canvasWaits: the canvas at rel waits for the person's word, under this name or
// the one it had when it was last looked at, which is free now. dry changes
// nothing.
//
// Known limit: renamed and edited between two syncs, it is a new canvas.
func (s *Syncer) canvasWaits(rel string, dry bool) bool {
	if _, ok := s.Cache.Waiting[rel]; ok {
		return true
	}
	n, taken := s.canvasAt(rel)
	if n == nil || taken {
		return false
	}
	h := BodyHash(n.Content)
	for was, hash := range s.Cache.Waiting {
		if hash != h {
			continue
		}
		if _, err := os.Lstat(filepath.Join(s.Root, filepath.FromSlash(was))); !errors.Is(err, os.ErrNotExist) {
			continue // a copy of it
		}
		if !dry {
			delete(s.Cache.Waiting, was)
			s.holdCanvas(rel)
		}
		return true
	}
	return false
}

// holdCanvases makes every canvas in a folder that this client does not know wait:
// the changes are gone, so nobody can say that it is new. Called when the notes of
// the server's list are known here.
func (s *Syncer) holdCanvases() {
	s.walkFiles(func(p string, _ *domain.Note) bool {
		rel := filepath.ToSlash(s.rel(p))
		if filesystem.IsCanvas(p) && !attachments.IsConflictCopy(rel) && !s.canvasWaits(rel, false) && s.canvasOfPath(rel) != "" {
			s.holdCanvas(rel)
		}
		return true
	})
}

// NewCanvas is the person's word that the canvas at absPath is a new one: it waits
// no more. One known by its path (id), which the server cannot open and says
// nothing about, is forgotten.
func (s *Syncer) NewCanvas(absPath, id string) error {
	delete(s.Cache.Waiting, filepath.ToSlash(s.rel(absPath)))
	if id == "" {
		return nil
	}
	return s.Forget(id)
}

// tombstonesNow is the newest tombstone of each id since the last sync, read once
// for all of a pass.
func (s *Syncer) tombstonesNow(ctx context.Context) (map[string]account.DeletedNote, error) {
	if s.gone == nil {
		s.gone = sync.OnceValues(func() (map[string]account.DeletedNote, error) {
			gone := map[string]account.DeletedNote{}
			err := s.tombstones(ctx, func(d account.DeletedNote) {
				if was, ok := gone[d.ID]; !ok || d.Seq >= was.Seq {
					gone[d.ID] = d
				}
			})
			return gone, err
		})
	}
	return s.gone()
}

// stopCanvas is StopSyncing for a canvas that was never synced: the mark gets its
// file.
func (s *Syncer) stopCanvas(id, rel string) error {
	s.setNote(id, NoteEntry{Path: rel})
	return s.StopSyncing(id, UnsyncedHidden)
}

// listed is rel as the folder lists it: a disk may find a file by another
// spelling of its name (case, accents), but a walk only gives the one it has.
func (s *Syncer) listed(rel string) string {
	dir, names := s.Root, strings.Split(rel, "/")
	for i, name := range names {
		files, err := os.ReadDir(dir)
		if err != nil {
			return rel
		}
		if !slices.ContainsFunc(files, func(f os.DirEntry) bool { return f.Name() == name }) {
			want, err := os.Lstat(filepath.Join(dir, name))
			if err != nil {
				return rel
			}
			for _, f := range files {
				if info, err := f.Info(); err == nil && os.SameFile(info, want) {
					names[i] = f.Name()
					break
				}
			}
		}
		dir = filepath.Join(dir, names[i])
	}
	return strings.Join(names, "/")
}

// AliasOf is for a file that is no note's own (idOf) but whose header says an
// old id of one: maybe an open editor that wrote the note where it was before it
// moved. id is that note, rel where its file is or was ("" when not known).
func (s *Syncer) AliasOf(absPath string, n *domain.Note) (id, rel string) {
	if filesystem.IsCanvas(absPath) || !filesystem.HasHeaderID(n) {
		return "", ""
	}
	id, ok := s.aliasOf(aliasAt(n.ID, s.rel(absPath)), n)
	if !ok {
		id, ok = s.aliasOf(n.ID, n)
	}
	if !ok {
		return "", ""
	}
	e := s.Cache.Notes[id]
	if own, _ := s.place(e, absPath); own {
		return "", ""
	}
	return id, filepath.ToSlash(e.Path)
}

// aliasCounts: the file at absPath, whose own id is another name for id, is
// that note's file. The one at the note's path is. One elsewhere is only when
// its header says so, the note's file is gone and the text is still that
// note's (a rename, sameNote); else it is a note of its own, whose text must
// never replace the other's. A note without a cache entry (hidden, say) has
// nothing to compare: its name keeps the text from being sent. One given back
// and not synced since has no text either, and no base to send anything on.
func (s *Syncer) aliasCounts(id, absPath string, n *domain.Note) bool {
	e, known := s.Cache.Notes[id]
	if !known {
		e.Path = firstNonEmpty(s.Cache.Unsynced[id].Path, s.Cache.Stuck[id].Path)
	}
	own, gone := s.place(e, absPath)
	if own || filesystem.IsCanvas(absPath) || !filesystem.HasHeaderID(n) {
		return own
	}
	return !known || gone && (s.unsettled(id) || s.sameNote(id, e, n.Content))
}

// place compares the file at absPath with the one of a cache entry: own when
// it is that one (links and other spellings of the name included), gone when
// there is none at the entry's path.
func (s *Syncer) place(e NoteEntry, absPath string) (own, gone bool) {
	if filepath.ToSlash(e.Path) == s.rel(absPath) {
		return true, false
	}
	rel, err := safeRel(e.Path)
	if err != nil {
		return false, true
	}
	other, err := os.Stat(filepath.Join(s.Root, rel))
	if err != nil {
		return false, errors.Is(err, os.ErrNotExist)
	}
	this, err := os.Stat(absPath)
	return err == nil && os.SameFile(this, other), false
}

// isOther: the id of the file at absPath was only made from its name
// (a/z-leia.md), and it is the one of another note, whose file is there
// (z/leia.md).
func (s *Syncer) isOther(id, absPath string, n *domain.Note) bool {
	e, ok := s.Cache.Notes[id]
	if !ok || filesystem.IsCanvas(absPath) || filesystem.HasHeaderID(n) {
		return false
	}
	own, gone := s.place(e, absPath)
	return !own && !gone
}

// FileID is the server id of a file (idOf): "" when it has none of its own.
// known: the last sync left it at this path without an id in its header.
func (s *Syncer) FileID(absPath string, n *domain.Note) (id string, known bool) {
	_, known = s.PlainID(absPath, n)
	return s.idOf(absPath, n), known
}

// AdoptHeaderIDs is for the files known by their path that got a header with
// an id since: an id nobody knows, not even the server, is another name for
// the same note, as long as the text is still that note's and no other file is
// it. Else the file is a new note at an old path: a copy too many is better
// than its text over everybody's. all: read also the files whose size and time
// are those of the last pass.
func (s *Syncer) AdoptHeaderIDs(ctx context.Context, all bool) {
	if s.Root == "" {
		return
	}
	var ids map[string]string // header id -> file
	var moved map[string]bool // body hashes of files without an id
	for _, id := range slices.Sorted(maps.Keys(s.Cache.Notes)) {
		e := s.Cache.Notes[id]
		rel, err := safeRel(e.Path)
		if !e.Plain || err != nil {
			continue
		}
		info, err := os.Stat(filepath.Join(s.Root, rel))
		if err != nil || !all && e.MTime != 0 && info.Size() == e.Size && info.ModTime().UnixNano() == e.MTime {
			continue
		}
		_, n := s.fileOf(e)
		if n == nil {
			continue
		}
		if time.Since(info.ModTime()) > mtimeStep {
			e.Size, e.MTime = info.Size(), info.ModTime().UnixNano()
		} else {
			e.Size, e.MTime = 0, 0 // may be saved again within the same time
		}
		s.Cache.Notes[id] = e
		if !filesystem.HasHeaderID(n) || s.ServerID(n.ID) != n.ID || n.ID == id || s.Known(n.ID) || s.IsUnsynced(n.ID) {
			continue
		}
		if _, stuck := s.Cache.Stuck[n.ID]; stuck || !s.sameNote(id, e, n.Content) {
			continue
		}
		if ids == nil {
			ids, moved = map[string]string{}, map[string]bool{}
			s.walkNotes(func(p string, n *domain.Note) bool {
				if filesystem.HasHeaderID(n) {
					ids[s.idOf(p, n)] = p
				} else if _, known := s.PlainID(p, n); !known {
					moved[BodyHash(n.Content)] = true
				}
				return true
			})
		}
		if ids[id] != "" || moved[e.Hash] {
			continue
		}
		there, err := s.StillThere(ctx, n.ID)
		switch {
		case err != nil: // ask again
			e.Size, e.MTime = 0, 0
			s.Cache.Notes[id] = e
			if StopsPass(err) {
				return
			}
		case there == nil:
			s.Alias(n.ID, id)
		}
	}
}

// mtimeStep is the coarsest file time in use (FAT).
const mtimeStep = 2 * time.Second

// sameNote: body is the note's last synced text or a version of it. Half of
// the lines of each are in the other, and at least three of those say
// something: headings and marks alone may come from a template.
func (s *Syncer) sameNote(id string, e NoteEntry, body string) bool {
	if BodyHash(body) == e.Hash {
		return true
	}
	base, ok := s.Bases.Load(id)
	if !ok {
		return false
	}
	lines := func(text string) (all []string, set map[string]bool) {
		set = map[string]bool{}
		for l := range strings.Lines(text) {
			if l = strings.TrimSpace(l); l != "" {
				all = append(all, l)
				set[l] = true
			}
		}
		return all, set
	}
	mine, inMine := lines(body)
	theirs, inTheirs := lines(base.Text)
	half := func(of []string, in map[string]bool) bool {
		n := 0
		for _, l := range of {
			if in[l] {
				n++
			}
		}
		return n*2 >= len(of)
	}
	shared := 0
	for l := range inMine {
		if inTheirs[l] && !strings.HasPrefix(l, "#") && strings.ContainsFunc(l, unicode.IsLetter) {
			shared++
		}
	}
	return shared >= 3 && half(mine, inTheirs) && half(theirs, inMine)
}

// noHeaderID: only the file's path can say which note it is. A header that is
// not valid YAML is another case: it may well say an id.
func noHeaderID(absPath string, n *domain.Note) bool {
	return !filesystem.IsCanvas(absPath) && (!n.HadFrontmatter || n.ID == "")
}

// PlainID is the id of a file without one in its header, by its path: the
// server made that id from the whole path, never from the file name alone.
// ok is false when the last sync did not leave such a file there; a header
// cut by a half-done save must not make one.
func (s *Syncer) PlainID(absPath string, n *domain.Note) (id string, ok bool) {
	if !noHeaderID(absPath, n) {
		return "", false
	}
	rel := s.rel(absPath)
	id = s.byPlace()[rel]
	e, ok := s.Cache.Notes[id]
	return id, ok && e.Path == rel && (e.Plain || e.maybePlain(id) && !n.HadFrontmatter)
}

// byPlace is path -> id of the notes that only their path tells (byPath).
func (s *Syncer) byPlace() map[string]string {
	if s.plain == nil {
		s.plain = map[string]string{}
		for id, e := range s.Cache.Notes {
			if e.byPath(id) && (id != e.Path || s.plain[e.Path] == "") {
				s.plain[e.Path] = id // the server's own id before the path as id
			}
		}
	}
	return s.plain
}

// maybePlain: an entry of an older version, which did not record whether the
// file had a header, with the id the server makes from the path.
func (e NoteEntry) maybePlain(id string) bool {
	return !e.Plain && !e.Header && id == pathSlug(e.Path)
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// pathSlug is the server's id for an imported file without one.
func pathSlug(rel string) string {
	s := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(rel, ".md")))
	s = strings.Trim(notSlug.ReplaceAllString(s, "-"), "-")
	if len(s) > 80 {
		s = strings.TrimRight(s[:80], "-")
	}
	if s == "" {
		return "untitled"
	}
	return s
}

// setNote writes a cache entry.
func (s *Syncer) setNote(id string, e NoteEntry) {
	if e.Seq == 0 {
		e.Seq = s.Cache.Notes[id].Seq
	}
	delete(s.Cache.Restored, id)
	s.Cache.Notes[id] = e
	delete(s.Cache.Moved, filepath.ToSlash(e.Path)) // that path has a note again
	if s.plain != nil && (e.Plain || filesystem.IsCanvas(e.Path)) {
		s.plain[e.Path] = id
	}
}

// Alias records that the file whose header says localID is the server's note
// id (it gave another one, e.g. because that id was taken).
func (s *Syncer) Alias(localID, id string) {
	if localID == "" || localID == id {
		return
	}
	if s.Cache.Aliases == nil {
		s.Cache.Aliases = map[string]string{}
	}
	if was, ok := s.Cache.Aliases[localID]; !ok || was != id {
		s.dateAlias(localID)
	}
	s.Cache.Aliases[localID] = id
}

// aliasAt is the key of an alias for one file only: the one at rel, whose
// header says localID and could not be rewritten.
func aliasAt(localID, rel string) string { return localID + "\n" + rel }

// takeAlias records that the file at absPath, whose header says (or said)
// localID, is note id. rewritten: the header says id now, and localID is only
// what an old copy may bring back; the first note that had it keeps it.
func (s *Syncer) takeAlias(absPath, localID, id string, rewritten bool) {
	if localID == "" || localID == id {
		return
	}
	if !rewritten {
		s.Alias(aliasAt(localID, s.rel(absPath)), id)
	}
	if s.isHidden(localID) {
		return // what comes back with it is the hidden note
	}
	if a, ok := s.Cache.Aliases[localID]; !ok || !s.Known(a) && !s.IsUnsynced(a) {
		s.Alias(localID, id)
	}
}

// ServerID maps a local id through the re-key aliases.
func (s *Syncer) ServerID(localID string) string {
	if a, ok := s.Cache.Aliases[localID]; ok {
		return a
	}
	return localID
}

// Rekey moves a note to the opaque id the server gave it
// (SPEC-ENTERPRISE §8.7: same CRDT history, same crdt_epoch). The cache
// entry and the stored 3-way base move to newID, and the local file's
// frontmatter `id:` line is rewritten in place (only that line); a file
// without one gets an alias instead. Unsent edits stay and sync
// normally under the new id.
//
// absPath is the local file ("" = look it up in the cache). When another
// local file already holds newID, both are kept: this file is saved as a
// conflict copy and the returned Conflict says so. A file reached through a
// link out of the book is neither read nor written: it gets the alias.
func (s *Syncer) Rekey(oldID, newID, absPath string) (*Conflict, error) {
	if oldID == newID || oldID == "" || newID == "" {
		return nil, nil
	}
	if absPath == "" && s.Root != "" {
		if e, ok := s.Cache.Notes[oldID]; ok && e.Path != "" {
			if rel, err := safeRel(e.Path); err == nil {
				absPath = filepath.Join(s.Root, rel)
			}
		}
	}
	var local *domain.Note
	outside := absPath != "" && !s.inside(absPath)
	if absPath != "" && !outside {
		local, _ = filesystem.ReadNote(absPath)
	}
	if local != nil {
		if e, ok := s.Cache.Notes[newID]; ok && e.Path != "" && filepath.ToSlash(e.Path) != filepath.ToSlash(s.rel(absPath)) {
			if rel, err := safeRel(e.Path); err == nil {
				if _, err := os.Stat(filepath.Join(s.Root, rel)); err == nil {
					// Another file already is newID: keep both.
					cp, err := s.writeConflictCopyAs(local, "")
					if err != nil {
						return nil, err
					}
					if err := os.Remove(absPath); err != nil && !os.IsNotExist(err) {
						return nil, err
					}
					if err := s.Forget(oldID); err != nil {
						return nil, err
					}
					return &Conflict{Path: filepath.ToSlash(e.Path), Copy: s.rel(cp)}, nil
				}
			}
		}
	}
	if s.Rekeyed != nil {
		s.Rekeyed(oldID, newID)
	}
	was, ok := s.Cache.Notes[oldID]
	if ok {
		s.setNote(newID, was)
		delete(s.Cache.Notes, oldID)
		if s.Cache.Unproven[oldID] {
			delete(s.Cache.Unproven, oldID)
			s.Cache.unproven(newID)
		}
	} else if local != nil && filesystem.IsCanvas(absPath) && !s.Known(newID) && s.rel(absPath) == oldID {
		// never synced: its path was the id, and says nothing from now on
		s.setNote(newID, NoteEntry{Path: oldID})
	}
	delete(s.Cache.Unsynced, oldID)
	if sn, ok := s.Cache.Stuck[oldID]; ok {
		delete(s.Cache.Stuck, oldID)
		s.Cache.Stuck[newID] = sn
	}
	if b, ok := s.Bases.Load(oldID); ok {
		b.NoteID = newID
		if err := s.Bases.Save(*b); err != nil {
			return nil, err
		}
	}
	if err := s.Bases.moveSent(oldID, newID); err != nil {
		return nil, err
	}
	if err := s.Bases.Delete(oldID); err != nil {
		return nil, err
	}
	for k, v := range s.Cache.Aliases {
		if v == oldID {
			s.Cache.Aliases[k] = newID
		}
	}
	for k, v := range s.Cache.Moved {
		if v.ID == oldID {
			v.ID = newID
			s.Cache.Moved[k] = v
		}
	}
	if local == nil && !outside {
		if was.Header && !filesystem.IsCanvas(was.Path) { // its file is gone: a copy may come back
			s.takeAlias(absPath, oldID, newID, true)
		}
		return nil, nil
	}
	localID := oldID
	if local != nil {
		if _, ok := s.PlainID(absPath, local); ok {
			return nil, nil // known by its path, which did not change
		}
		if localID = noteIDFor(s.Root, absPath, local); localID == "" {
			return nil, nil // an alias of "" would take every note without an id
		}
	}
	if filesystem.IsCanvas(absPath) {
		s.canvasAlias(newID, s.rel(absPath)) // it says no id
		return nil, nil
	}
	ok = false
	if localID == oldID && s.inside(absPath) {
		var err error
		if ok, err = rewriteFrontmatterID(absPath, oldID, newID); err != nil {
			return nil, err
		}
	}
	s.takeAlias(absPath, localID, newID, ok)
	return nil, nil
}

// TakeID gives the file at absPath, whose header says localID, the id the
// server knows it by, in the header when possible. The old id stays another
// name for it: an old copy (an open editor, git, a sync tool) may bring it back.
func (s *Syncer) TakeID(absPath, localID, id string) {
	if localID == id { // its own id: no longer another name for a note
		delete(s.Cache.Aliases, id)
		delete(s.Cache.Aliases, aliasAt(id, s.rel(absPath)))
		return
	}
	ok := false
	if s.inside(absPath) {
		ok, _ = rewriteFrontmatterID(absPath, localID, id)
	}
	s.takeAlias(absPath, localID, id, ok)
}

// rewriteFrontmatterID replaces the value of the top-level `id:` line of
// the file's YAML frontmatter when it is oldID, touching nothing else
// (a minimal one-line edit). ok is false when there is no such line.
func rewriteFrontmatterID(path, oldID, newID string) (bool, error) {
	path = filesystem.RealPath(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text := string(data)
	nl := "\n"
	if strings.HasPrefix(text, "---\r\n") {
		nl = "\r\n"
	} else if !strings.HasPrefix(text, "---\n") {
		return false, nil
	}
	head := len("---" + nl)
	end := strings.Index(text[head:], nl+"---")
	if end < 0 {
		return false, nil
	}
	fm := text[head : head+end]
	off := head
	for _, line := range strings.SplitAfter(fm, "\n") {
		trimmed := strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(trimmed, "id:") {
			v, rest := idValue(strings.TrimPrefix(trimmed, "id:"))
			if v != oldID {
				return false, nil
			}
			out := text[:off] + "id: " + filesystem.YAMLID(newID) + rest + text[off+len(trimmed):]
			info, err := os.Stat(path)
			if err != nil {
				return false, err
			}
			tmp, err := os.CreateTemp(filepath.Dir(path), ".rekey-*")
			if err != nil {
				return false, err
			}
			defer os.Remove(tmp.Name())
			if _, err := tmp.WriteString(out); err != nil {
				tmp.Close()
				return false, err
			}
			if err := tmp.Chmod(info.Mode().Perm()); err != nil {
				tmp.Close()
				return false, err
			}
			if err := tmp.Close(); err != nil {
				return false, err
			}
			return true, os.Rename(tmp.Name(), path)
		}
		off += len(line)
	}
	return false, nil
}

// idValue splits what follows `id:` into the value and the rest of the line (a
// comment).
func idValue(s string) (v, rest string) {
	s = strings.TrimLeft(s, " \t")
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		if i := strings.IndexByte(s[1:], s[0]); i >= 0 {
			return s[1 : 1+i], s[i+2:]
		}
		return "", ""
	}
	end := len(s)
	for i := 1; i < len(s); i++ {
		if s[i] == '#' && (s[i-1] == ' ' || s[i-1] == '\t') {
			end = i
			break
		}
	}
	v = strings.TrimRight(s[:end], " \t")
	return v, s[len(v):]
}

// Known reports whether this client synced the note before (it has a
// cache entry): a known note missing from the server list was deleted,
// hidden or re-keyed, never "new".
func (s *Syncer) Known(noteID string) bool {
	_, ok := s.Cache.Notes[noteID]
	return ok
}

// unsettled: the note was given back after it was hidden and has not synced
// since. Its file may hold what this account may not see: when the note goes,
// it stops syncing and never becomes a new one.
func (s *Syncer) unsettled(noteID string) bool {
	e, ok := s.Cache.Notes[noteID]
	return ok && e.Hash == ""
}

// Settled is what SettleMissing did.
type Settled int

const (
	SettledNone     Settled = iota // a real delete, or nothing known: unchanged
	SettledUnsynced                // hidden: stopped syncing
	SettledRekeyed                 // moved to a new id (returned)
	SettledConflict                // re-keyed onto a file that exists: kept both
	SettledRestored                // a restored server lacks it: waits for the person
)

// SettleMissing is for a known note the server list no longer holds
// (`lumi vault sync`): it reads the tombstone; hidden stops syncing,
// rekeyed moves the note to its new id (then sync it as usual). No tombstone,
// or no answer, reads as hidden too (§8.8): a real delete says so. A server that
// was restored has none that counts, but one that says hidden: the text of a note
// that this account may no longer see is not offered as a new one.
func (s *Syncer) SettleMissing(ctx context.Context, noteID, absPath string) (string, Settled, *Conflict) {
	d, ok, _ := s.tombstoneFor(ctx, noteID)
	hidden := s.Cache.Missing[noteID] == missingHidden && s.Cache.Unproven[noteID] || ok && saysHidden(d)
	if !hidden && s.holdBack(noteID) {
		if s.setAside(noteID, absPath, nil) != nil {
			return "", SettledNone, nil
		}
		return "", SettledRestored, nil
	}
	if !hidden && ok && d.IsDelete() && !s.unsettled(noteID) {
		return "", SettledNone, nil
	}
	if ok && d.Reason == account.ReasonRekeyed && d.NewID != "" {
		c, err := s.Rekey(noteID, d.NewID, absPath)
		switch {
		case err != nil:
			return "", SettledNone, nil
		case c != nil:
			return d.NewID, SettledConflict, c
		}
		return d.NewID, SettledRekeyed, nil
	}
	if s.StopSyncing(noteID, UnsyncedHidden) != nil {
		return "", SettledNone, nil
	}
	return "", SettledUnsynced, nil
}

// tombstoneFor is the newest tombstone for noteID; found is false when there is
// none, and err says that the server could not tell (410, no feed).
func (s *Syncer) tombstoneFor(ctx context.Context, noteID string) (found account.DeletedNote, hit bool, err error) {
	err = s.tombstones(ctx, func(d account.DeletedNote) {
		if d.ID == noteID && (!hit || d.Seq >= found.Seq) {
			found, hit = d, true
		}
	})
	return found, hit, err
}

// tombstones reads `/changes` from the cache cursor to its end, without what is
// over (overtaken): the cursor stays at 0 where only `lumi vault sync` runs. After
// an error each has had only some.
func (s *Syncer) tombstones(ctx context.Context, each func(account.DeletedNote)) error {
	return s.tombstonesFrom(ctx, s.Cache.Cursor, each)
}

func (s *Syncer) tombstonesFrom(ctx context.Context, after int64, each func(account.DeletedNote)) error {
	api, ok := s.API.(interface {
		Changes(ctx context.Context, vaultID string, after int64, limit int) (*account.ChangesPage, error)
	})
	if !ok {
		return errors.New("no API to read the changes")
	}
	for range 100 { // hard cap: 50 000 entries
		page, err := api.Changes(ctx, s.VaultID, after, ChangesPageSize)
		if err != nil {
			return err
		}
		over := s.overtaken(page)
		for _, d := range page.Deleted {
			if !over(d) {
				each(d)
			}
		}
		if !page.More {
			return nil
		}
		next := page.MaxSeq()
		if next <= after {
			break
		}
		after = next
	}
	return errors.New("the changes have no end")
}

// notVisible reports a push-side answer that means "this note is not
// (or no longer) visible to you": 404 not_found, or 403 folder_denied.
func notVisible(err error) (denied, missing bool) {
	var ae *account.APIError
	if !errors.As(err, &ae) {
		return false, false
	}
	switch {
	case ae.Status == 403 && ae.Code == "folder_denied":
		return true, false
	case ae.Status == 404:
		return false, true
	}
	return false, false
}

// onGone decides what a push does when the server answered that the
// note is not there (SPEC-ENTERPRISE §8.8 "Before a conflict copy"):
//
//   - 403 folder_denied → stop syncing, no copy, never retry;
//   - 404 and /changes says deleted (or no reason) → the local text is
//     kept as "<title> (conflito offline)" (a local-only copy) and the
//     original file, whose note no longer exists, is removed;
//   - 404 and /changes says rekeyed → the note moves to new_id and the
//     push is retried there once;
//   - 404 and /changes says hidden → stop syncing, no copy;
//   - 404 and /changes says nothing → the error stands (the note stays
//     pending; the next catch-up brings the tombstone).
func (s *Syncer) onGone(ctx context.Context, local *domain.Note, res PushResult, cause error) (PushResult, error) {
	denied, missing := notVisible(cause)
	if denied {
		if err := s.StopSyncing(local.ID, UnsyncedDenied); err != nil {
			return res, err
		}
		return res, fmt.Errorf("%w (%v)", ErrNoteUnsynced, cause)
	}
	if !missing {
		return res, cause
	}
	d, ok, _ := s.tombstoneFor(ctx, local.ID)
	if !ok {
		return res, cause
	}
	if d.Reason == account.ReasonRekeyed && d.NewID != "" && !s.retried {
		// The note lives on under its new id: move, then push there.
		c, err := s.Rekey(local.ID, d.NewID, local.Path)
		if err != nil {
			return res, err
		}
		if c != nil {
			res.Outcome, res.ConflictPath = PushConflict, c.Copy
			return res, nil
		}
		if n, _ := filesystem.ReadNote(local.Path); n == nil || s.idOf(local.Path, n) != d.NewID {
			return res, cause // the file is not that note any more: it stays, pending
		}
		s.retried = true
		defer func() { s.retried = false }()
		return s.Push(ctx, local.Path)
	}
	if !d.IsDelete() || s.unsettled(local.ID) {
		if err := s.StopSyncing(local.ID, UnsyncedHidden); err != nil {
			return res, err
		}
		return res, ErrNoteUnsynced
	}
	cur, cp, err := s.keepLocal(local, " (conflito offline)")
	if err != nil {
		return res, err
	}
	if cur != nil {
		if cp != "" {
			res.OtherCopy = s.rel(cp)
		}
		if cp, err = s.writeConflictCopyAs(cur, " (conflito offline)"); err != nil {
			return res, err
		}
		if err := os.Remove(cur.Path); err != nil && !os.IsNotExist(err) {
			return res, err
		}
	}
	res.Outcome, res.ConflictPath, res.Lineage = PushConflict, s.rel(cp), true
	return res, s.Forget(local.ID)
}

// ResyncFolders is the client half of a folder-rule change
// (`vault.updated{fields:["folders"]}`, §8.8): relist every note and mark
// each one this client knew that the list no longer holds; settleMissing
// then stops syncing those the server does not show. Files are never
// deleted; their paths land in MirrorStats.Unsynced. back are the notes a
// released folder gives (hidden before, or new to this client): the server
// marks no change on them, so /changes never brings them.
func (s *Syncer) ResyncFolders(ctx context.Context, api ChangesAPI) (back []account.RemoteNote, err error) {
	notes, err := api.ListAllNotes(ctx, s.VaultID)
	if err != nil {
		return nil, err
	}
	s.markMissing(notes, missingHidden)
	for _, n := range notes {
		// no hash: resumed, and not synced since
		if s.isHidden(n.ID) || !s.IsUnsynced(n.ID) && s.Cache.Notes[n.ID].Hash == "" {
			back = append(back, n)
		}
	}
	return back, nil
}

// UnsyncedPaths are the book-relative paths (slash-separated) of the
// notes this client stopped syncing because the server no longer shows
// them to this account (§8.8): the explorer marks them "sem acesso" and
// links to them render unresolved. nil for a local book.
func (m *Manager) UnsyncedPaths(bookID string) []string {
	m.mu.Lock()
	b := m.store.Registry.Get(bookID)
	dir := m.cacheDir
	m.mu.Unlock()
	if b == nil || !b.IsBound() || b.VaultID == "" {
		return nil
	}
	c := LoadCache(dir, b.ID, b.VaultID, b.ServerURL)
	var out []string
	for _, u := range c.Unsynced {
		if u.Path != "" {
			out = append(out, filepath.ToSlash(u.Path))
		}
	}
	return out
}

// boundCache is the book of bookID and its cache file; nil when the book is not
// bound or has no cache.
func (m *Manager) boundCache(bookID string) (*books.Book, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.store.Registry.Get(bookID)
	if b == nil || !b.IsBound() || b.VaultID == "" || m.cacheDir == "" {
		return nil, ""
	}
	c := *b
	return &c, m.cacheDir
}

// NotePath is where the sync left the note with the header of n, relative to the
// book, and the id it has now; rel is the path of the file that said it. "" when
// it is not known. Without an id in the header only the old path says which note
// it was, and only when that file was read there before it was moved: read is
// when. One that came later is another note.
func (m *Manager) NotePath(bookID string, n *domain.Note, rel string, read time.Time) (at, now string) {
	b, dir := m.boundCache(bookID)
	if b == nil {
		return "", ""
	}
	var rekeyed map[string]string // by the pass that runs, too
	m.mu.Lock()
	if bi := m.bstate[bookID]; bi != nil {
		rekeyed = maps.Clone(bi.rekeyed)
		if mv, ok := bi.moving[rel]; ok && (mv.at.IsZero() || !read.After(mv.at)) { // by the pass that runs, not in the cache yet
			m.mu.Unlock()
			return mv.to, mv.id
		}
	}
	m.mu.Unlock()
	c := LoadCache(dir, b.ID, b.VaultID, b.ServerURL)
	if !filesystem.HasHeaderID(n) {
		f, ok := c.Moved[rel]
		if !ok || read.After(f.At) {
			return "", ""
		}
		id := f.ID
		return filepath.ToSlash(firstNonEmpty(c.Notes[id].Path, c.Unsynced[id].Path)), id
	}
	s, id := &Syncer{Root: bookRoot(*b), Cache: c, Now: m.Now}, n.ID
	for _, k := range []string{aliasAt(id, rel), id} {
		if a, ok := s.aliasOf(k, n); ok {
			id = a
			break
		}
	}
	at = filepath.ToSlash(firstNonEmpty(c.Notes[id].Path, c.Unsynced[id].Path))
	for range len(rekeyed) {
		next, ok := rekeyed[id]
		if !ok {
			break
		}
		id = next
	}
	return at, id
}

// Freed: the file at rel, read there at that time, was the one of a note this
// account no longer sees, and was taken away since (TakeOver). What is there now
// is another note.
func (m *Manager) Freed(bookID, rel string, read time.Time) bool {
	b, dir := m.boundCache(bookID)
	if b == nil {
		return false
	}
	m.mu.Lock()
	if bi := m.bstate[bookID]; bi != nil {
		if at, ok := bi.freed[rel]; ok {
			m.mu.Unlock()
			return !read.After(at)
		}
	}
	m.mu.Unlock()
	// asked at every save of a note without an id: do not read it all for nothing
	data, err := os.ReadFile(filepath.Join(dir, b.ID+".json"))
	if err != nil || !bytes.Contains(data, []byte(`"freed"`)) {
		return false
	}
	at, ok := LoadCache(dir, b.ID, b.VaultID, b.ServerURL).Freed[rel]
	return ok && !read.After(at)
}

// CanvasID is the id of the canvas at rel, "" when no sync knows it.
func (m *Manager) CanvasID(bookID, rel string) string {
	b, dir := m.boundCache(bookID)
	if b == nil {
		return ""
	}
	for id, e := range LoadCache(dir, b.ID, b.VaultID, b.ServerURL).Notes {
		if filepath.ToSlash(e.Path) == rel {
			return id
		}
	}
	return ""
}

// CanvasPath is where the sync left the canvas id that was at rel; "" when it is
// not known. A canvas has no id in its file: whoever has it open remembers it. With
// id "" only the old path says which one it was, as in NotePath.
func (m *Manager) CanvasPath(bookID, id, rel string, read time.Time) string {
	b, dir := m.boundCache(bookID)
	if b == nil {
		return ""
	}
	m.mu.Lock()
	if bi := m.bstate[bookID]; bi != nil { // the pass that runs, not in the cache yet
		for from, mv := range bi.moving {
			if id != "" && mv.id == id || id == "" && from == rel && (mv.at.IsZero() || !read.After(mv.at)) {
				m.mu.Unlock()
				return mv.to
			}
		}
	}
	m.mu.Unlock()
	c := LoadCache(dir, b.ID, b.VaultID, b.ServerURL)
	was := ""
	if f, ok := c.Moved[rel]; ok && !read.After(f.At) {
		was = f.ID
	}
	for _, k := range []string{id, c.Aliases[id], was} {
		if at := filepath.ToSlash(firstNonEmpty(c.Notes[k].Path, c.Unsynced[k].Path)); k != "" && at != "" && at != rel {
			return at
		}
	}
	return ""
}

// Wrote is a file the editor wrote, for the marks of hidden notes.
type Wrote struct {
	Path     string // relative to the book
	ID       string // the id in its header, "" for none
	Was, Now string // its text before, as the editor had it, and now
}

// Wrote tells the marks what the editor wrote: a hidden note without an id in
// its header is known by its text only, and the next sync would take the edited
// one for a new note. Known by its id, the mark gets the file when it has none.
// It reports whether the file is a hidden note's.
func (m *Manager) Wrote(bookID string, w Wrote) bool {
	b, dir := m.boundCache(bookID)
	if b == nil {
		return false
	}
	m.cacheMu.Lock()
	defer m.cacheMu.Unlock()
	// most books have no marks: do not read the whole cache for nothing
	data, err := os.ReadFile(filepath.Join(dir, b.ID+".json"))
	if err != nil || !bytes.Contains(data, []byte(`"unsynced"`)) {
		m.keepWrote(bookID, w)
		return false
	}
	c := LoadCache(dir, b.ID, b.VaultID, b.ServerURL)
	hit := c.wrote(bookRoot(*b), w)
	m.keepWrote(bookID, w)
	if hit {
		_ = c.Save(dir, b.ID)
	}
	return hit
}

// keepWrote: a running pass read the cache before w and saves it after.
func (m *Manager) keepWrote(bookID string, w Wrote) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if bi := m.bstate[bookID]; bi != nil && bi.running {
		bi.wrote = append(bi.wrote, w)
	}
}

// wrote brings w to the mark of its note.
func (c *BookCache) wrote(root string, w Wrote) (hit bool) {
	s := &Syncer{Root: root, Cache: c}
	// Was has "\n" endings; a mark of an older version has only the file's
	was := []string{BodyHash(w.Was), BodyHash(strings.ReplaceAll(filesystem.LF(w.Was), "\n", "\r\n"))}
	for id, u := range c.Unsynced {
		if !s.isHidden(id) {
			continue
		}
		if w.ID != "" {
			if id == s.ServerID(w.ID) {
				s.Found(id, filepath.Join(root, filepath.FromSlash(w.Path)))
				hit = true
			}
			continue
		}
		if strings.TrimSpace(w.Was) == "" || !slices.ContainsFunc(u.Hashes, func(h string) bool { return slices.Contains(was, h) }) {
			continue
		}
		u.addText(w.Now)
		c.Unsynced[id] = u
		s.Found(id, filepath.Join(root, filepath.FromSlash(w.Path)))
		hit = true
	}
	return hit
}
