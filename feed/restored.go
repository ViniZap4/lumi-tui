package feed

import (
	"context"
	"path/filepath"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
)

// A server restored from a backup. Its head is lower than one it told before,
// which nothing else does, and it no longer has what was made after the backup:
// this device may have the only copy. So the book is listed again as after a
// 410, but nothing is deleted for being absent. The cursor goes down, or this
// client would miss every change until the head is back where it was. The file of
// a note the server lacks stays and is sent to nobody until the person says that
// it is a new note: it may be one that was hidden from this account, or deleted,
// after the backup.
//
// Known limit: a server that is past the old head when this client comes back
// looks like any other.

// WentBack: head, as an answer of `/changes` or a 410 says it, is lower than the
// server's was. Never ask this of the feed's hello, which may be older than the
// last answer.
func (s *Syncer) WentBack(head int64) bool { return head < max(s.Cache.Cursor, s.Cache.Head) }

// MarkRestored is for the notes the restored server has. The ones this client
// knows and it does not list wait for an answer about each (settleMissing).
func (s *Syncer) MarkRestored(notes []account.RemoteNote) error {
	for id, e := range s.Cache.Notes {
		e.Seq = 0 // of the server before
		s.Cache.Notes[id] = e
		s.Cache.unproven(id)
	}
	s.markMissing(notes, missingRestored)
	// Until a pass is done the book is read from the start again: the head may be
	// back where it was by then, and nothing else would say so.
	s.Cache.Cursor, s.Cache.Head = 0, 0
	if s.SaveCache != nil {
		return s.SaveCache() // before the first file is touched
	}
	return nil
}

// ServerHead asks for the head of the book. ok is false when the server does not
// say it.
func (s *Syncer) ServerHead(ctx context.Context) (head int64, ok bool) {
	api, has := s.API.(interface {
		Changes(ctx context.Context, vaultID string, after int64, limit int) (*account.ChangesPage, error)
	})
	if !has {
		return 0, false
	}
	page, err := api.Changes(ctx, s.VaultID, max(s.Cache.Cursor, s.Cache.Head), 1)
	return headOf(page, err)
}

func headOf(page *account.ChangesPage, err error) (int64, bool) {
	if resync, is := asResync(err); is {
		return resync.Head, true
	}
	if err != nil || page == nil {
		return 0, false
	}
	return page.Head, true
}

// saw: the server showed the note at seq, so an older tombstone says nothing
// about it.
func (s *Syncer) saw(id string, seq int64) {
	if e, ok := s.Cache.Notes[id]; ok && seq > e.Seq {
		e.Seq = seq
		s.Cache.Notes[id] = e
	}
}

// Synced is saw for the notes of a list, read after the server's head was seq.
func (s *Syncer) Synced(notes []account.RemoteNote, seq int64) {
	for _, n := range notes {
		s.saw(n.ID, seq)
	}
}

// overtaken: what a tombstone of page says is over. The note was there after it:
// this client saw it, or the page itself lists it. A `rekeyed` one still says
// where the file of the old id belongs, whatever has that id now.
func (s *Syncer) overtaken(page *account.ChangesPage) func(account.DeletedNote) bool {
	listed := make(map[string]int64, len(page.Notes))
	for _, n := range page.Notes {
		listed[n.ID] = max(listed[n.ID], n.ChangeSeq)
	}
	return func(d account.DeletedNote) bool {
		if e, ok := s.Cache.Notes[d.ID]; ok && d.Seq > 0 && d.Seq <= e.Seq {
			return true
		}
		return d.Reason != account.ReasonRekeyed && listed[d.ID] > d.Seq
	}
}

// setAside is for a note a restored server does not have. The file, at p or where
// the cache says, stays, and what it is stays in Restored.
func (s *Syncer) setAside(id, p string, st *MirrorStats) error {
	e, ok := s.Cache.Notes[id]
	if !ok {
		e.Path = s.Cache.Stuck[id].Path
	}
	if p != "" {
		e.Path = s.rel(p)
	}
	delete(s.Cache.Notes, id)
	delete(s.Cache.Stuck, id)
	delete(s.Cache.Missing, id)
	delete(s.Cache.Unproven, id) // the text stays
	if _, n := s.fileOf(e); s.Root != "" && n != nil {
		if s.Cache.Restored == nil {
			s.Cache.Restored = map[string]NoteEntry{}
		}
		e.Seq = 0
		s.Cache.Restored[id] = e
		if st != nil {
			st.Restored = append(st.Restored, filepath.ToSlash(e.Path))
		}
	}
	return s.Bases.Delete(id)
}

// LeftBehind is the note, which the restored server does not have, whose file the
// one at absPath is: it says the id, or it says none and is at its path or has its
// last synced text. "" for any other.
//
// Known limit: a file without an id in its header that was both moved and edited is
// at no known path and has no known text. It is taken for a new file like any
// other, and may be sent as a new note without asking.
func (s *Syncer) LeftBehind(absPath string, n *domain.Note) string {
	rel := s.rel(absPath)
	is := func(id string, e NoteEntry) bool {
		if !filesystem.IsCanvas(absPath) && filesystem.HasHeaderID(n) {
			return n.ID == id || s.ServerID(n.ID) == id
		}
		return filepath.ToSlash(e.Path) == rel || !blank(n) && e.Hash == BodyHash(n.Content)
	}
	for id, e := range s.Cache.Restored {
		if is(id, e) {
			return id
		}
	}
	for id, why := range s.Cache.Missing {
		if e, ok := s.Cache.Notes[id]; ok && why == missingRestored && is(id, e) {
			return id
		}
	}
	return ""
}

// AsNew: the person says that the file of note id, which LeftBehind gave, is a
// new note.
func (s *Syncer) AsNew(id string) error {
	delete(s.Cache.Restored, id)
	delete(s.Cache.Missing, id)
	delete(s.Cache.Unproven, id)
	delete(s.Cache.Notes, id)
	return s.Bases.Delete(id)
}

// lostText: the server no longer has all that it had of the note when base was
// made, in the same history, so it was restored. A merge on that base would give
// it changes it cannot place, and its text would take the place of a newer one.
func lostText(base *Base, srv *ServerLineage) bool {
	if base.CRDTEpoch == "" || base.CRDTEpoch != srv.Epoch {
		return false // JudgeLineage says
	}
	covered, err := svCovers(srv.StateVector, base.VectorClock)
	return err == nil && !covered
}

// newerHere: the text here may have something that snap, of a restored server, has
// not. After a restore that holds for every note until it was applied, unless its
// base proves that the server still has all that this client knew of it: a base of
// the same epoch that is covered. Without a base, without an epoch, or with
// another one (the note was made again after the backup) nothing is proven.
func (s *Syncer) newerHere(id string, snap *account.NoteSnapshot) bool {
	base, ok := s.Bases.Load(id)
	srv := &ServerLineage{Epoch: snap.CRDTEpoch, StateVector: snap.VectorClock}
	if !s.Cache.Unproven[id] {
		return ok && lostText(base, srv)
	}
	return !ok || !proven(base, srv)
}

// holdBack: a tombstone, or an absence, says nothing about note id while what is
// here is not proven: it may be from before the backup, and about another life of
// the id. The note is asked about on its own after the last page (settleMissing).
// Nothing that takes a file away may run before this was asked. A note that waits
// as hidden stays so: its file stays too, and is never offered as a new note.
func (s *Syncer) holdBack(id string) bool {
	if !s.Cache.Unproven[id] && s.Cache.Missing[id] != missingRestored {
		return false
	}
	if s.Cache.Missing[id] == missingHidden {
		return true
	}
	if s.Cache.Missing == nil {
		s.Cache.Missing = map[string]string{}
	}
	s.Cache.Missing[id] = missingRestored
	return true
}

// saysHidden: d says that this account may no longer see the note.
func saysHidden(d account.DeletedNote) bool {
	return !d.IsDelete() && (d.Reason != account.ReasonRekeyed || d.NewID == "")
}

func proven(base *Base, srv *ServerLineage) bool {
	covered, err := svCovers(srv.StateVector, base.VectorClock)
	return base.CRDTEpoch != "" && base.CRDTEpoch == srv.Epoch && err == nil && covered
}
