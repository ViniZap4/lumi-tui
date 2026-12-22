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
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"strings"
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
	rel := ""
	if e, ok := s.Cache.Notes[noteID]; ok {
		rel = e.Path
	} else if sn, ok := s.Cache.Stuck[noteID]; ok {
		rel = sn.Path
	}
	delete(s.Cache.Notes, noteID)
	delete(s.Cache.Stuck, noteID)
	if s.Cache.Unsynced == nil {
		s.Cache.Unsynced = map[string]UnsyncedNote{}
	}
	if prev, ok := s.Cache.Unsynced[noteID]; ok && rel == "" {
		rel = prev.Path
	}
	s.Cache.Unsynced[noteID] = UnsyncedNote{Path: rel, Reason: reason, Since: s.now().UTC()}
	return s.Bases.Delete(noteID)
}

// Resume clears the unsynced mark of a note the server shows again. Its file,
// when it has no id in its header, is known by its path again: that path is
// returned. There is no base any more, so another text than the server's
// becomes a conflict copy.
func (s *Syncer) Resume(noteID string) string {
	delete(s.Cache.Missing, noteID)
	u, ok := s.Cache.Unsynced[noteID]
	delete(s.Cache.Unsynced, noteID)
	rel, err := safeRel(u.Path)
	if !ok || err != nil || s.Root == "" || s.Known(noteID) {
		return ""
	}
	p := filepath.Join(s.Root, rel)
	if !s.inside(p) {
		return ""
	}
	n, _ := filesystem.ReadNote(p)
	if n == nil || !noHeaderID(p, n) {
		return ""
	}
	s.setNote(noteID, NoteEntry{Path: s.rel(p), Plain: true})
	return p
}

// ResumeListed is Resume for a hidden note that is in the server's list. A
// refused push (denied) stays: the list says nothing about writing.
func (s *Syncer) ResumeListed(noteID string) {
	delete(s.Cache.Missing, noteID)
	if u, ok := s.Cache.Unsynced[noteID]; ok && u.Reason != UnsyncedDenied {
		s.Resume(noteID)
	}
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
	if err != nil {
		return nil, err
	}
	if n == nil || n.ID != noteID || n.Path == "" {
		return nil, errors.New("unexpected answer for one note")
	}
	return n, nil
}

// StopsPass: err is about the connection or the account, not about one note.
func StopsPass(err error) bool {
	return err != nil && !errors.As(headerErr(err), new(headerRefused))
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
		if live[id] || s.IsUnsynced(id) || s.Cache.Missing[id] != "" {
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
// stops at the first error of the connection. Those without an answer stay for
// the next pass. m is nil when no folder is mirrored.
func (s *Syncer) settleMissing(ctx context.Context, m *Mirror, apply func(account.RemoteNote) error, st *MirrorStats) error {
	if len(s.Cache.Missing) == 0 {
		return nil
	}
	var gone []string
	var live []account.RemoteNote
	var stop error
	for _, id := range slices.Sorted(maps.Keys(s.Cache.Missing)) {
		if _, stuck := s.Cache.Stuck[id]; s.IsUnsynced(id) || !stuck && !s.Known(id) {
			delete(s.Cache.Missing, id) // settled some other way
			continue
		}
		n, err := s.StillThere(ctx, id)
		if StopsPass(err) {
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
		delete(s.Cache.Missing, n.ID)
		if m != nil {
			if err := apply(n); err != nil {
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
	id = s.ServerID(id)
	if s.isOther(id, absPath, n) {
		return ""
	}
	return id
}

// isOther: the id of the file at absPath was only made from its name
// (a/z-leia.md), and it is the one of another note, whose file is there
// (z/leia.md).
func (s *Syncer) isOther(id, absPath string, n *domain.Note) bool {
	e, ok := s.Cache.Notes[id]
	if !ok || filesystem.IsCanvas(absPath) || filesystem.HasHeaderID(n) || e.Path == s.rel(absPath) {
		return false
	}
	rel, err := safeRel(e.Path)
	if err != nil {
		return false
	}
	other, err := os.Stat(filepath.Join(s.Root, rel))
	if err != nil {
		return false
	}
	this, err := os.Stat(absPath)
	return err != nil || !os.SameFile(this, other)
}

// FileID is the id a file has for this client, before the aliases: "" when it
// has none of its own. known: the last sync left it at this path without an
// id in its header.
func (s *Syncer) FileID(absPath string, n *domain.Note) (id string, known bool) {
	if id, ok := s.PlainID(absPath, n); ok {
		return id, true
	}
	if s.isOther(s.ServerID(n.ID), absPath, n) {
		return "", false
	}
	return n.ID, false
}

// AdoptHeaderIDs is for the files known by their path that got a header with
// an id since: an id nobody knows, not even the server, is another name for
// the same note.
func (s *Syncer) AdoptHeaderIDs(ctx context.Context) {
	if s.Root == "" {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(s.Cache.Notes)) {
		e := s.Cache.Notes[id]
		rel, err := safeRel(e.Path)
		if !e.Plain || err != nil {
			continue
		}
		p := filepath.Join(s.Root, rel)
		if !s.inside(p) {
			continue
		}
		n, _ := filesystem.ReadNote(p)
		if n == nil || !filesystem.HasHeaderID(n) || n.ID == id || s.ServerID(n.ID) != n.ID || s.Known(n.ID) || s.IsUnsynced(n.ID) {
			continue
		}
		if _, stuck := s.Cache.Stuck[n.ID]; stuck {
			continue
		}
		there, err := s.StillThere(ctx, n.ID)
		if StopsPass(err) {
			return
		}
		if err == nil && there == nil {
			s.Alias(n.ID, id)
		}
	}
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
	if localID == oldID && s.inside(absPath) {
		ok, err := rewriteFrontmatterID(absPath, oldID, newID)
		if err != nil {
			return nil, err
		}
		if ok {
			return nil, nil
		}
	}
	s.Alias(localID, newID)
	return nil, nil
}

// TakeID gives the file at absPath, whose header says localID, the id the
// server knows it by: in the header, else as an alias.
func (s *Syncer) TakeID(absPath, localID, id string) {
	if localID == id {
		return
	}
	if s.inside(absPath) {
		if ok, err := rewriteFrontmatterID(absPath, localID, id); ok && err == nil {
			return
		}
	}
	s.Alias(localID, id)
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
			v := strings.TrimSpace(strings.TrimPrefix(trimmed, "id:"))
			v = strings.Trim(v, `"'`)
			if v != oldID {
				return false, nil
			}
			out := text[:off] + "id: " + newID + text[off+len(trimmed):]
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

// Known reports whether this client synced the note before (it has a
// cache entry): a known note missing from the server list was deleted,
// hidden or re-keyed, never "new".
func (s *Syncer) Known(noteID string) bool {
	_, ok := s.Cache.Notes[noteID]
	return ok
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
	if ok && d.IsDelete() {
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
	if !d.IsDelete() {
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
// deleted; their paths land in MirrorStats.Unsynced.
func (s *Syncer) ResyncFolders(ctx context.Context, api ChangesAPI) error {
	notes, err := api.ListAllNotes(ctx, s.VaultID)
	if err != nil {
		return err
	}
	s.markMissing(notes, missingHidden)
	return nil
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
