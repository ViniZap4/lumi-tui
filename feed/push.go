package feed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
)

// NoteAPI is the REST surface a safe push needs (satisfied by
// *account.Client).
type NoteAPI interface {
	GetNoteSnapshot(ctx context.Context, vaultID, noteID string) (*account.NoteSnapshot, error)
	PushEdit(ctx context.Context, vaultID, noteID string, base account.EditBase, edited string) (*account.NoteSnapshot, error)
}

// Syncer is the one place that moves note bodies between a book folder
// and its server vault without ever losing an edit on either side. The
// mirror (feed catch-up), the pending-edit flush and `lumi vault sync`
// all go through it.
//
// Invariant: for every note in Cache.Notes, Hash is the body hash of the
// stored Base text (when a base exists). "Modified since base" — the
// pending-edits input of the sync state (SPEC-LIVROS §4.2) — is therefore
// BodyHash(file body) != Cache.Notes[id].Hash.
type Syncer struct {
	API     NoteAPI
	VaultID string
	Root    string
	Cache   *BookCache
	Bases   BaseStore
	// NoPush makes the mirror leave dirty notes alone instead of merging
	// them (read-only books, or an API that cannot push).
	NoPush bool
	Now    func() time.Time
	// FolderResync makes the next CatchUp relist the book first and stop
	// syncing every known note the list no longer holds (a folder-rule
	// change, SPEC-ENTERPRISE §8.8).
	FolderResync bool

	// plain is path -> id of the Plain entries of Cache.Notes (setNote).
	plain   map[string]string
	retried bool // onGone already followed one re-key for this push
	fails   int  // 5xx in a row (StillThere)
	walks   int  // reads of the whole folder (tests count them)
}

// PushOutcome is what a Push did.
type PushOutcome int

const (
	// PushNoop: the file already matches the server (nothing to send).
	PushNoop PushOutcome = iota
	// PushMerged: the local edit was merged 3-way on the server and the
	// merged text written back.
	PushMerged
	// PushConflict: the edit could not be merged (no usable base, and
	// the remote changed too). The remote text is now in the note and the
	// local version was kept in ConflictPath.
	PushConflict
	// PushPulled: the file was clean and the server text had changed;
	// the server text was written (SyncNote only).
	PushPulled
)

func (o PushOutcome) String() string {
	return [...]string{"noop", "merged", "conflict", "pulled"}[o]
}

// PushResult reports one Push.
type PushResult struct {
	Outcome      PushOutcome
	Path         string // the note, relative to Root
	ConflictPath string // the saved local copy, relative to Root (PushConflict)
	OtherCopy    string // a second one, when two local texts were saved
	// Lineage is set when the conflict was a CRDT lineage change
	// (§12.5): the note was recreated on the server, so the local text
	// was saved as "<title> (conflito offline)" instead of merged.
	Lineage bool
}

// Copies names the saved local copies, for people.
func (r PushResult) Copies() string {
	if r.OtherCopy == "" {
		return r.ConflictPath
	}
	return r.OtherCopy + ", " + r.ConflictPath
}

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Syncer) rel(p string) string { return relOrSelf(s.Root, p) }

func sameBody(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }

// newEntry is the cache entry of the file n (nil when it cannot be read) at
// rel, in step with text.
func newEntry(rel, text string, n *domain.Note) NoteEntry {
	e := NoteEntry{Path: rel, Hash: BodyHash(text)}
	if n != nil {
		e.Plain = noHeaderID(n.Path, n)
		e.Header = !e.Plain
	}
	return e
}

// Record makes snap the base of the note at absPath: the cache entry's
// hash and the stored base both point at snap.Text. Call it every time a
// server text is written to (or found in) the file. A snapshot without
// State drops the stored base; the next push then re-derives one.
func (s *Syncer) Record(noteID, absPath string, snap *account.NoteSnapshot) error {
	n, _ := filesystem.ReadNote(absPath)
	s.setNote(noteID, newEntry(s.rel(absPath), snap.Text, n))
	if n != nil && n.ID == noteID && filesystem.HasHeaderID(n) {
		delete(s.Cache.Aliases, aliasAt(noteID, s.rel(absPath))) // of a file that was here before
	}
	if snap.State == "" {
		return s.Bases.Delete(noteID)
	}
	return s.Bases.Save(Base{NoteID: noteID, CRDTEpoch: snap.CRDTEpoch, Text: snap.Text,
		VectorClock: snap.VectorClock, State: snap.State, SavedAt: s.now().UTC()})
}

// Forget drops everything known about a note (deleted remotely).
func (s *Syncer) Forget(noteID string) error {
	delete(s.Cache.Notes, noteID)
	delete(s.Cache.Missing, noteID)
	return s.Bases.Delete(noteID)
}

// IsClean reports whether the body still equals what was last synced.
func (s *Syncer) IsClean(noteID string, n *domain.Note) bool {
	rec, ok := s.Cache.Notes[noteID]
	return ok && rec.Hash == BodyHash(n.Content)
}

// Pending lists the notes (relative paths, sorted) whose file was
// modified since its base and not yet pushed. Notes the server never
// knew (no cache entry) are not pending: sync does not create notes.
func (s *Syncer) Pending() []string {
	var out []string
	if s.Root == "" {
		return nil
	}
	for id, e := range s.Cache.Notes {
		rel, err := safeRel(e.Path)
		if err != nil {
			continue
		}
		abs := filepath.Join(s.Root, rel)
		n, _ := filesystem.ReadNote(abs)
		if n == nil || s.idOf(abs, n) != id {
			continue
		}
		if BodyHash(n.Content) != e.Hash {
			out = append(out, filepath.ToSlash(rel))
		}
	}
	sort.Strings(out)
	return out
}

// PendingPaths returns absolute paths of the Pending notes that may be sent:
// one the server's list did not have waits until the server says what it is.
func (s *Syncer) PendingPaths() []string {
	wait := map[string]bool{}
	for id := range s.Cache.Missing {
		wait[filepath.ToSlash(s.Cache.Notes[id].Path)] = true
	}
	out := []string{}
	for _, r := range s.Pending() {
		if !wait[r] {
			out = append(out, filepath.Join(s.Root, filepath.FromSlash(r)))
		}
	}
	return out
}

func (s *Syncer) fetch(ctx context.Context, id string) (*account.NoteSnapshot, error) {
	return s.API.GetNoteSnapshot(ctx, s.VaultID, id)
}

func baseFromSnap(id string, snap *account.NoteSnapshot) *Base {
	return &Base{NoteID: id, CRDTEpoch: snap.CRDTEpoch, Text: snap.Text, VectorClock: snap.VectorClock, State: snap.State}
}

// Push sends the note at absPath to the server without overwriting
// remote edits (CRDT-CLIENT-PROTOCOL §7.1/§7.2):
//
//  1. File body equals its base → nothing to do.
//  2. No stored base: fetch the snapshot. Same text → adopt it as base.
//     If the remote text is still what this client last wrote (cache
//     hash), the local edit was made on it → use the snapshot as base.
//     Otherwise both sides changed with no common base → conflict.
//  3. POST /diff {text, base_state}: the server merges base→edited into
//     its current doc, so concurrent remote edits survive. The merged
//     text is written back (frontmatter preserved) and the reply's
//     `state` becomes the base (older servers: a fresh GET /snapshot).
//  4. 409 base_required / base_mismatch / base_too_old → re-pull. If the remote text is
//     unchanged since the base, retry once on the fresh snapshot (same
//     text, so the same diff). If both changed → conflict.
//
// Lineage (§12.5): before a stored base reaches the server, its
// crdt_epoch is compared with the server's (GET /state-vector — no text,
// no full state; /snapshot on older servers). A different epoch means
// the note was deleted and recreated (or re-seeded): the base belongs to
// a history that ended, so it is never merged. The local text is saved
// as "<title> (conflito offline)", the note takes the server text and
// the base is refreshed. A base saved before epochs existed passes when
// the server's state vector covers it, and then adopts the epoch.
//
// Conflict ("keep both"): the local file is first copied to
// `<note>.conflict-<timestamp>.md` (without the note id, so it stays a
// local-only note), then the remote text is written into the note and
// recorded as its base. Nothing is ever dropped.
//
// Network and other errors leave the file and its base untouched: the
// note stays pending, nothing is queued.
func (s *Syncer) Push(ctx context.Context, absPath string) (PushResult, error) {
	res := PushResult{Path: s.rel(absPath)}
	if !s.inside(absPath) {
		return res, &UnreadableError{Path: res.Path, Outside: true}
	}
	local, err := filesystem.ReadNote(absPath)
	if local == nil {
		return PushResult{}, err
	}
	entry := newEntry(res.Path, "", local) // before the id is not the header's
	local.ID = s.idOf(absPath, local)
	id := local.ID
	if id == "" {
		return res, fmt.Errorf("%s: note has no id", res.Path)
	}
	if s.IsUnsynced(id) {
		return res, ErrNoteUnsynced
	}
	if base, ok := s.Bases.Load(id); ok && sameBody(local.Content, base.Text) {
		if !s.IsClean(id, local) {
			entry.Hash = BodyHash(base.Text)
			s.setNote(id, entry)
		}
		return res, nil
	}
	out, err := s.push(ctx, local, res)
	if err != nil && out.Outcome == PushNoop {
		return s.onGone(ctx, local, res, err)
	}
	return out, err
}

func (s *Syncer) push(ctx context.Context, local *domain.Note, res PushResult) (PushResult, error) {
	id := local.ID
	base, hasBase := s.Bases.Load(id)
	if hasBase {
		srv, err := s.probeLineage(ctx, id)
		if err != nil {
			return res, err
		}
		verdict, adopt := JudgeLineage(base, srv)
		if verdict == LineageChanged {
			return s.lineageConflict(ctx, local, srv.Snap, res)
		}
		if adopt {
			base.CRDTEpoch = srv.Epoch
			_ = s.Bases.Save(*base)
		}
	}
	if !hasBase {
		snap, err := s.fetch(ctx, id)
		if err != nil {
			return res, err
		}
		if sameBody(snap.Text, local.Content) {
			return res, s.Record(id, local.Path, snap)
		}
		entry, ok := s.Cache.Notes[id]
		if !ok || entry.Hash != BodyHash(snap.Text) || snap.State == "" {
			return s.conflict(local, snap, res)
		}
		base = baseFromSnap(id, snap)
	}
	return s.pushOn(ctx, local, base, res, false)
}

// SyncNote is Push for a note the caller wants fully up to date (lumi
// vault sync): when there was nothing to push, a server text that moved
// on is pulled into the (clean) file and becomes the base.
func (s *Syncer) SyncNote(ctx context.Context, absPath string) (PushResult, error) {
	res, err := s.Push(ctx, absPath)
	if err != nil || res.Outcome != PushNoop {
		return res, err
	}
	if !s.inside(absPath) { // Push may have asked the server
		return res, &UnreadableError{Path: res.Path, Outside: true}
	}
	local, err := filesystem.ReadNote(absPath)
	if local == nil {
		return res, err
	}
	id := s.idOf(absPath, local)
	if !s.IsClean(id, local) {
		return res, nil // edited since Push looked; leave it pending
	}
	snap, err := s.fetch(ctx, id)
	if err != nil {
		return res, err
	}
	cur, changed := s.reread(id, local)
	if cur == nil || changed {
		return res, nil // gone, or an edit that waits for the next push
	}
	res.Path = s.rel(cur.Path)
	if !sameBody(snap.Text, cur.Content) {
		cur.Content = snap.Text
		if err := s.replaceBody(cur); err != nil {
			return res, err
		}
		res.Outcome = PushPulled
	}
	return res, s.Record(id, cur.Path, snap)
}

// rereadWait is how long reread gives a program that is saving the file by
// removing or truncating it first.
var rereadWait = 50 * time.Millisecond

// reread is the note id as it is on disk now. Call it after the network
// answered and right before writing: was, read before the request, may have
// been saved, renamed or removed since. changed reports another body. A
// renamed file is found by the id in its header; nil means there is none now
// (gone, half written, a header lumi cannot read): it may come back with any
// text, so record no base for it.
func (s *Syncer) reread(id string, was *domain.Note) (cur *domain.Note, changed bool) {
	read := func() *domain.Note {
		if !s.inside(was.Path) {
			return nil
		}
		n, _ := filesystem.ReadNote(was.Path)
		if n == nil || s.idOf(was.Path, n) != id || was.HadFrontmatter && !n.HadFrontmatter {
			return nil
		}
		return n
	}
	if cur = read(); cur == nil {
		time.Sleep(rereadWait)
		cur = read()
	}
	if cur == nil {
		if cur = s.locate(id); cur == nil {
			return nil, false
		}
	}
	cur.ID = id
	return cur, !sameBody(cur.Content, was.Content)
}

// inside reports whether p is in the book folder with every link followed.
// It comes before anything the server drives reads a file, and again right
// before it writes one.
func (s *Syncer) inside(p string) bool { return filesystem.Inside(s.Root, p) }

// replaceBody is filesystem.ReplaceBody, never through a link out of the book.
func (s *Syncer) replaceBody(n *domain.Note) error {
	if !s.inside(n.Path) {
		return s.fileError(n.Path)
	}
	return filesystem.ReplaceBody(n)
}

// locate finds the renamed file of note id by reading the book folder. Only
// an id written in a header counts, never one made from a file name. The
// cache entry follows the file and keeps its hash, so an edit in it is
// still pending.
func (s *Syncer) locate(id string) *domain.Note {
	if s.Root == "" {
		return nil
	}
	var found *domain.Note
	s.walkNotes(func(p string, n *domain.Note) bool {
		if filesystem.HasHeaderID(n) && s.idOf(p, n) == id && s.inside(p) {
			found = n
		}
		return found == nil
	})
	if found != nil {
		s.follow(id, found.Path)
	}
	return found
}

// follow points the cache entry of id at the file's new path.
func (s *Syncer) follow(id, path string) {
	if e, ok := s.Cache.Notes[id]; ok {
		e.Path = s.rel(path)
		s.setNote(id, e)
	}
}

// sendText re-attaches the base's surrounding whitespace to the edited
// body (ReadNote trims it), so an unchanged trailing newline is not sent
// as a deletion.
func sendText(baseText, body string) string {
	trimmed := strings.TrimSpace(baseText)
	if trimmed == "" {
		return body
	}
	i := strings.Index(baseText, trimmed)
	return baseText[:i] + strings.TrimSpace(body) + baseText[i+len(trimmed):]
}

func (s *Syncer) pushOn(ctx context.Context, local *domain.Note, base *Base, res PushResult, retried bool) (PushResult, error) {
	sent := sendText(base.Text, local.Content)
	merged, err := s.API.PushEdit(ctx, s.VaultID, local.ID, base.EditBase(), sent)
	if account.IsBaseConflict(err) {
		snap, ferr := s.fetch(ctx, local.ID)
		if ferr != nil {
			return res, ferr
		}
		if sameBody(snap.Text, local.Content) {
			return res, s.Record(local.ID, local.Path, snap)
		}
		if snap.CRDTEpoch != "" && base.CRDTEpoch != "" && snap.CRDTEpoch != base.CRDTEpoch {
			return s.lineageConflict(ctx, local, snap, res)
		}
		if !retried && sameBody(snap.Text, base.Text) && snap.State != "" {
			return s.pushOn(ctx, local, baseFromSnap(local.ID, snap), res, true)
		}
		return s.conflict(local, snap, res)
	}
	if err != nil {
		return res, err
	}
	res.Outcome = PushMerged
	if merged.State != "" {
		// The /diff reply carries the merged doc: it is the next base.
		return s.writeBack(local, merged, res)
	}
	// Older servers omit `state`; the next base comes from a fresh
	// snapshot (it may already include later remote edits, which is
	// fine: the file gets them too). Without it, keep the merged text and
	// drop the base — the next push re-derives it via the cache hash.
	snap, ferr := s.fetch(ctx, local.ID)
	if ferr != nil {
		snap = &account.NoteSnapshot{ID: merged.ID, CRDTEpoch: merged.CRDTEpoch, Text: merged.Text, VectorClock: merged.VectorClock}
	}
	return s.writeBack(local, snap, res)
}

// writeBack writes the merged server text into the note and records it
// as the base. If the file changed while the push was in flight, that
// newer local text is kept as a conflict copy first. A renamed file is
// written where it is now, a removed one does not come back.
func (s *Syncer) writeBack(pushed *domain.Note, snap *account.NoteSnapshot, res PushResult) (PushResult, error) {
	cur, changed := s.reread(pushed.ID, pushed)
	if cur == nil {
		return res, s.missed(pushed)
	}
	res.Path = s.rel(cur.Path)
	if changed {
		cp, err := s.writeConflictCopy(cur)
		if err != nil {
			return res, err
		}
		res.Outcome, res.ConflictPath = PushConflict, s.rel(cp)
	}
	if !sameBody(cur.Content, snap.Text) {
		cur.Content = snap.Text
		if err := s.replaceBody(cur); err != nil {
			return res, err
		}
	}
	return res, s.Record(pushed.ID, cur.Path, snap)
}

// lineageConflict handles a base from an ended CRDT history: the local
// text becomes a "(conflito offline)" copy, the note takes the text of
// the new history and its snapshot becomes the base. snap may be nil
// (fetched here). When the texts already agree nothing is copied.
func (s *Syncer) lineageConflict(ctx context.Context, local *domain.Note, snap *account.NoteSnapshot, res PushResult) (PushResult, error) {
	if snap == nil {
		var err error
		if snap, err = s.fetch(ctx, local.ID); err != nil {
			return res, err
		}
	}
	if sameBody(snap.Text, local.Content) {
		return res, s.Record(local.ID, local.Path, snap)
	}
	res.Lineage = true
	return s.conflictAs(local, snap, res, " (conflito offline)")
}

func (s *Syncer) conflict(local *domain.Note, snap *account.NoteSnapshot, res PushResult) (PushResult, error) {
	return s.conflictAs(local, snap, res, "")
}

// conflictAs is conflict with an explicit title suffix for the copy
// ("" = the default "(conflito <date>)"). The copy is made from the file as
// it is now. The unsent text read before gets one too when that file is gone
// or is another one, found by its id.
func (s *Syncer) conflictAs(local *domain.Note, snap *account.NoteSnapshot, res PushResult, suffix string) (PushResult, error) {
	cur, cp, err := s.keepLocal(local, suffix)
	if err != nil {
		return res, err
	}
	if cp != "" {
		res.Outcome, res.ConflictPath = PushConflict, s.rel(cp)
		if cur != nil {
			res.OtherCopy = res.ConflictPath
		}
	}
	if cur == nil {
		return res, s.missed(local)
	}
	res.Path = s.rel(cur.Path)
	if sameBody(cur.Content, snap.Text) { // it became the server's text meanwhile
		res.OtherCopy = ""
		res.Lineage = res.Lineage && cp != ""
		return res, s.Record(local.ID, cur.Path, snap)
	}
	if cp, err = s.writeConflictCopyAs(cur, suffix); err != nil {
		return res, err
	}
	res.Outcome, res.ConflictPath = PushConflict, s.rel(cp)
	cur.Content = snap.Text
	if err := s.replaceBody(cur); err != nil {
		return res, err
	}
	return res, s.Record(local.ID, cur.Path, snap)
}

// missed is for a note whose file received nothing of the server's answer:
// no base is kept, and the next catch-up brings the note again.
func (s *Syncer) missed(n *domain.Note) error {
	if s.Cache.Stuck == nil {
		s.Cache.Stuck = map[string]StuckNote{}
	}
	sn := StuckNote{Path: s.rel(n.Path), Title: n.Title, Err: s.fileError(n.Path).Error()}
	if filesystem.IsCanvas(n.Path) {
		sn.Kind = "canvas"
	}
	s.Cache.Stuck[n.ID] = sn
	return s.Forget(n.ID)
}

// keepLocal reads the file of local again. When it is gone (cur nil), or a
// renamed one with another body was found, the text of local is in no file:
// it is saved as a copy (cp).
func (s *Syncer) keepLocal(local *domain.Note, suffix string) (cur *domain.Note, cp string, err error) {
	cur, changed := s.reread(local.ID, local)
	if cur != nil && (!changed || cur.Path == local.Path) {
		return cur, "", nil
	}
	mine := *local
	if cur != nil {
		mine.Path = cur.Path // its folder may have moved with it
	} else if !s.inside(filepath.Dir(mine.Path)) {
		return nil, "", s.fileError(mine.Path)
	} else if err := os.MkdirAll(filepath.Dir(mine.Path), 0o755); err != nil {
		return nil, "", err
	}
	cp, err = s.writeConflictCopyAs(&mine, suffix)
	return cur, cp, err
}

// ConflictSuffix marks conflict copies: `<stem>.conflict-<ts>.md`.
const ConflictSuffix = filesystem.ConflictSuffix

// writeConflictCopy saves n next to itself as a local-only note: same
// body and header, a "(conflito …)" title and no `id`, so neither sync nor
// the mirror ever mistakes it for the server note.
func (s *Syncer) writeConflictCopy(n *domain.Note) (string, error) {
	return s.writeConflictCopyAs(n, "")
}

// writeConflictCopyAs is writeConflictCopy with a title suffix; "" uses
// " (conflito <date>)". A note without a title gets one from its file
// name so the suffix is always visible.
func (s *Syncer) writeConflictCopyAs(n *domain.Note, suffix string) (string, error) {
	if dir := filepath.Dir(n.Path); !s.inside(dir) {
		return "", s.fileError(dir)
	}
	return filesystem.KeepConflict(n, suffix, s.now())
}
