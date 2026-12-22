package feed

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/canvas"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"strings"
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
	} else if sn, ok := s.Cache.Stuck[noteID]; ok {
		rel = sn.Path
	}
	delete(s.Cache.Notes, noteID)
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
	s.markHash(noteID)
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

// markHash records the text the file of an unsynced note has now.
func (s *Syncer) markHash(id string) {
	u := s.Cache.Unsynced[id]
	if s.Root == "" || u.Path == "" {
		return
	}
	p, n := s.fileOf(NoteEntry{Path: u.Path})
	if n == nil || filesystem.HasHeaderID(n) && !filesystem.IsCanvas(p) && n.ID != id && s.ServerID(n.ID) != id {
		return // gone, or another note by now
	}
	h := BodyHash(n.Content)
	if slices.Contains(u.Hashes, h) || (noHeaderID(p, n) || filesystem.IsCanvas(p)) && s.elsewhere(u) {
		return // the second: moved, and this is a new file at its old path
	}
	u.addHash(h)
	s.Cache.Unsynced[id] = u
}

// elsewhere: a file that is not at u's path has one of its texts.
func (s *Syncer) elsewhere(u UnsyncedNote) bool {
	found := false
	if len(u.Hashes) == 0 {
		return false
	}
	s.walkFiles(func(p string, n *domain.Note) bool {
		if slices.Contains(u.Hashes, BodyHash(n.Content)) {
			own, _ := s.place(NoteEntry{Path: u.Path}, p)
			found = !own
		}
		return !found
	})
	return found
}

// RefreshMarks is markHash for every unsynced note; without all, only for the
// marks of an older version, which kept no hash.
func (s *Syncer) RefreshMarks(all bool) {
	for id, u := range s.Cache.Unsynced {
		if all || len(u.Hashes) == 0 {
			s.markHash(id)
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
	if strings.TrimSpace(n.Content) == "" {
		return false, nil
	}
	if filesystem.IsCanvas(n.Path) {
		if c, err := canvas.Parse([]byte(n.Content)); err == nil && len(c.Nodes)+len(c.Edges) == 0 {
			return false, nil
		}
	}
	h := BodyHash(n.Content)
	for id, u := range s.Cache.Unsynced {
		if s.isHidden(id) && slices.Contains(u.Hashes, h) {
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
		if hidden, err := s.hiddenNow(ctx, id); hidden || err != nil {
			return hidden, err
		}
	}
	return false, nil
}

// hiddenNow asks the server about a known note that is not in its list, and
// settles it when it is gone.
func (s *Syncer) hiddenNow(ctx context.Context, id string) (bool, error) {
	there, err := s.StillThere(ctx, id)
	if err != nil || there != nil {
		return false, err
	}
	s.SettleMissing(ctx, id, "")
	return s.isHidden(id), nil // also when its base could not be deleted
}

// IsHiddenID is IsHiddenText for a file whose header names, by an old id, a
// note this account no longer sees: moved and edited, its text says nothing.
func (s *Syncer) IsHiddenID(ctx context.Context, n *domain.Note, listed func(id string) bool, dry bool) (bool, error) {
	id, ok := s.Cache.Aliases[n.ID]
	if !ok || filesystem.IsCanvas(n.Path) || !filesystem.HasHeaderID(n) {
		return false, nil
	}
	if s.isHidden(id) {
		return true, nil
	}
	if dry || listed(id) || !s.Known(id) {
		return false, nil
	}
	return s.hiddenNow(ctx, id)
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
		// A file that says id is that note's: no header is rewritten. Only the
		// one at to's own path stays to's, hidden or not.
		at := firstNonEmpty(s.Cache.Notes[to].Path, s.Cache.Unsynced[to].Path)
		if p, n := s.fileOf(NoteEntry{Path: at}); n != nil && filesystem.HasHeaderID(n) && n.ID == id {
			if own, _ := s.place(s.Cache.Notes[id], p); !own {
				s.Alias(aliasAt(id, s.rel(p)), to)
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
	case n != nil && (n.ID != id || s.Cache.Aliases[aliasAt(id, s.rel(p))] == to):
		p = "" // its header does not say id, or cannot say another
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
		if s.isHidden(n.ID) {
			s.Resume(n.ID)
		}
	}
	return bad
}

func (s *Syncer) isHidden(id string) bool {
	u, ok := s.Cache.Unsynced[id]
	return ok && u.Reason != UnsyncedDenied
}

// noteRowAPI asks for one note by its id.
type noteRowAPI interface {
	GetNote(ctx context.Context, vaultID, noteID string) (*account.RemoteNote, error)
}

// StillThere asks the server about a note its list did not have: the list is
// read in pages and can miss a live one. nil without an error is the 404 of a
// note that is gone or hidden: the server gives both the same answer
// (SPEC-ENTERPRISE §8.6). An error says nothing about the note, so nothing may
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
)

// markMissing notes every known note that is not in the server's list.
func (s *Syncer) markMissing(notes []account.RemoteNote, why string) {
	live := make(map[string]bool, len(notes))
	for _, n := range notes {
		live[n.ID] = true
		delete(s.Cache.Missing, n.ID)
	}
	mark := func(id string) {
		if live[id] || s.IsUnsynced(id) || why == missingGone && s.Cache.Missing[id] != "" {
			return // hidden wins over gone: the file stays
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
	for _, id := range gone {
		var err error
		switch {
		case m == nil:
			err = s.stopHidden(id, "", st)
		case s.Cache.Missing[id] == missingHidden:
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
		path = m.index[d.ID]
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
	}
	return s.StopSyncing(d.ID, UnsyncedHidden)
}

// idOf is the server id of a local file: its own id (frontmatter id,
// canvas path) through the re-key aliases.
func (s *Syncer) idOf(absPath string, n *domain.Note) string {
	if id, ok := s.PlainID(absPath, n); ok {
		return id
	}
	id := noteIDFor(s.Root, absPath, n)
	if id == "" {
		return ""
	}
	if a, ok := s.Cache.Aliases[aliasAt(id, s.rel(absPath))]; ok && filesystem.HasHeaderID(n) && s.aliasCounts(a, absPath, n) {
		return a
	}
	if a, ok := s.Cache.Aliases[id]; ok && s.aliasCounts(a, absPath, n) {
		id = a
	}
	if s.isOther(id, absPath, n) {
		return ""
	}
	return id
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
	if s.plain == nil {
		s.plain = map[string]string{}
		for id, e := range s.Cache.Notes {
			if e.Plain || e.maybePlain(id) {
				s.plain[e.Path] = id
			}
		}
	}
	rel := s.rel(absPath)
	id = s.plain[rel]
	e, ok := s.Cache.Notes[id]
	return id, ok && e.Path == rel && (e.Plain || e.maybePlain(id) && !n.HadFrontmatter)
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
	s.Cache.Notes[id] = e
	if e.Plain && s.plain != nil {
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
	if e, ok := s.Cache.Notes[oldID]; ok {
		s.setNote(newID, e)
		delete(s.Cache.Notes, oldID)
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
	if err := s.Bases.Delete(oldID); err != nil {
		return nil, err
	}
	for k, v := range s.Cache.Aliases {
		if v == oldID {
			s.Cache.Aliases[k] = newID
		}
	}
	if local == nil && !outside {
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
	ok := false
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
)

// SettleMissing is for a known note the server list no longer holds
// (`lumi vault sync`): it reads the tombstone; hidden stops syncing,
// rekeyed moves the note to its new id (then sync it as usual). No tombstone,
// or no answer, reads as hidden too (§8.8): a real delete says so.
func (s *Syncer) SettleMissing(ctx context.Context, noteID, absPath string) (string, Settled, *Conflict) {
	d, ok := s.tombstoneFor(ctx, noteID)
	if ok && d.IsDelete() && !s.unsettled(noteID) {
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

// tombstoneFor reads `/changes` from the cache cursor and returns the
// newest tombstone for noteID (found false when there is none, or the
// server cannot tell: 410, no feed).
func (s *Syncer) tombstoneFor(ctx context.Context, noteID string) (account.DeletedNote, bool) {
	api, ok := s.API.(interface {
		Changes(ctx context.Context, vaultID string, after int64, limit int) (*account.ChangesPage, error)
	})
	if !ok {
		return account.DeletedNote{}, false
	}
	var found account.DeletedNote
	hit := false
	after := s.Cache.Cursor
	for range 100 { // hard cap: 50 000 entries
		page, err := api.Changes(ctx, s.VaultID, after, ChangesPageSize)
		if err != nil {
			return found, hit
		}
		for _, d := range page.Deleted {
			if d.ID == noteID && (!hit || d.Seq >= found.Seq) {
				found, hit = d, true
			}
		}
		next := page.MaxSeq()
		if !page.More || next <= after {
			break
		}
		after = next
	}
	return found, hit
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
	d, ok := s.tombstoneFor(ctx, local.ID)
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
