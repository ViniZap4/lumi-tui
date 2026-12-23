package feed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// Mirror applies server changes to a book's local folder (SPEC-LIVROS §6
// T3: "pull changed notes into the mirror folder only when the note is
// not dirty").
//
// Dirty rule: a local file is clean only when its current body hashes to
// what this client last synced (BookCache.Notes). Clean notes are
// overwritten with the server text and that snapshot becomes their base.
// A dirty note whose server text also changed is merged through
// Syncer.Push (3-way on the server, or "keep both" when there is no
// usable base) — unless NoPush is set, in which case it is reported and
// left alone. A file with no record is dirty unless its body already
// equals the server text, so the first catch-up after a clone never
// clobbers anything.
type Mirror struct {
	*Syncer

	index map[string]string // note id -> absolute path
	// broken is the same for files whose header is not valid YAML (BrokenID).
	broken map[string]string
}

// MirrorStats summarises one apply pass.
type MirrorStats struct {
	Written, Deleted, Moved int
	Merged                  int      // dirty notes merged with the server (3-way)
	Dirty                   []string // relative paths left alone
	Conflicts               []Conflict
	Errors                  []string // per-note push failures (note left dirty)
	Refused                 []string // notes the server refused to serve or whose file is unreadable (kept in BookCache.Stuck)
	// Unsynced lists local files that stopped syncing because the server
	// no longer shows their note to this account (SPEC-ENTERPRISE §8.8).
	Unsynced []string
	// Restored lists files that a server restored from a backup has no note for:
	// they stay and wait for the person (BookCache.Restored).
	Restored []string
}

// Conflict is a note whose local version had to be set aside.
type Conflict struct {
	Path string // the note (now holding the server text)
	Copy string // the saved local version
	// Lineage: the note was recreated on the server (new crdt_epoch);
	// the copy is titled "(conflito offline)".
	Lineage bool
}

// Changed reports whether any file was touched.
func (s MirrorStats) Changed() bool { return s.Written+s.Deleted+s.Moved > 0 }

func (m *Mirror) buildIndex() {
	if m.index != nil {
		return
	}
	m.index, m.broken = map[string]string{}, map[string]string{}
	m.walkNotes(func(p string, n *domain.Note) bool {
		if id := m.BrokenID(p, n); id != "" {
			m.broken[id] = p
		}
		id := m.idOf(p, n)
		// the note's own file wins
		if _, dup := m.index[id]; !dup || filepath.ToSlash(m.Cache.Notes[id].Path) == m.rel(p) {
			m.index[id] = p
		}
		if !m.IsNewer(id, n) {
			m.Found(id, p)
		}
		return true
	})
}

// brokenID is the id line of a header the YAML parser refused.
var brokenID = regexp.MustCompile(`(?m)^["']?id["']?[ \t]*:[ \t]*["']?([^"'\s#]+)`)

// BrokenID is the server id of the file at absPath when its header is not valid
// YAML, by the id its text still shows; "" for any other file.
func (s *Syncer) BrokenID(absPath string, n *domain.Note) string {
	g := brokenID.FindSubmatch(n.RawFrontmatter)
	if g == nil || filesystem.HasHeaderID(n) {
		return ""
	}
	if a, ok := s.Cache.Aliases[aliasAt(string(g[1]), s.rel(absPath))]; ok {
		return a
	}
	return s.ServerID(string(g[1]))
}

// refreshIndex reads the folder again. A renamed folder costs this one walk:
// its other notes are then found, and removed ones are no longer in the
// index.
func (m *Mirror) refreshIndex() {
	old := m.index
	m.index = nil
	m.buildIndex()
	for id, p := range m.index {
		if old[id] == p {
			continue
		}
		if n, _ := filesystem.ReadNote(p); n != nil && filesystem.HasHeaderID(n) {
			m.follow(id, p)
		}
	}
}

// walkNotes calls fn for every note with an id in the book folder until it
// returns false.
func (s *Syncer) walkNotes(fn func(p string, n *domain.Note) bool) {
	s.walkFiles(func(p string, n *domain.Note) bool { return s.idOf(p, n) == "" || fn(p, n) })
}

// walkFiles is walkNotes with the files that have no id of their own too.
func (s *Syncer) walkFiles(fn func(p string, n *domain.Note) bool) {
	s.walks++
	_ = filesystem.WalkDir(s.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != s.Root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !filesystem.IsNoteFile(d.Name()) {
			return nil
		}
		if n, _ := filesystem.ReadNote(p); n != nil && !fn(p, n) {
			return filepath.SkipAll
		}
		return nil
	})
}

func safeRel(p string) (string, error) {
	if p == "" {
		return "", fmt.Errorf("empty path")
	}
	clean := filepath.Clean(filepath.FromSlash(p))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	if !filesystem.IsNoteFile(clean) {
		clean += ".md"
	}
	return clean, nil
}

// noteIDFor is the id a file gives its note: the frontmatter id for markdown,
// the book-relative path for a canvas, which has no frontmatter. The server may
// know a canvas by another id: ask idOf.
func noteIDFor(root, absPath string, n *domain.Note) string {
	if filesystem.IsCanvas(absPath) {
		return relOrSelf(root, absPath)
	}
	return n.ID
}

// UnreadableError: the file at Path is there but cannot be read as the note
// it should hold. The catch-up keeps the note in BookCache.Stuck and tries
// again on every pass, so it is not out of date in silence.
type UnreadableError struct {
	Path string
	// Outside: the path goes through a link that leaves the book folder, so
	// nothing was read or written.
	Outside bool
	// NoAccess: it is the file of a note this account no longer sees, at the
	// path of another.
	NoAccess bool
	// NotYet: it is the file of a canvas the server cannot open until it gives
	// it another id.
	NotYet bool
}

func (e *UnreadableError) Error() string {
	if e.Outside {
		return filesystem.ErrOutside.Error()
	}
	if e.NoAccess {
		return i18n.T(i18n.CliFeedPathNoAccess)
	}
	if e.NotYet {
		return i18n.T(i18n.CliFeedCanvasNotYet)
	}
	return i18n.T(i18n.CliFeedUnreadable)
}

// fileError is the UnreadableError of the file at p.
func (s *Syncer) fileError(p string) *UnreadableError {
	return &UnreadableError{Path: s.rel(p), Outside: !s.inside(p)}
}

// TakenError is for a note whose path has another file.
func (s *Syncer) TakenError(p string) *UnreadableError {
	e := s.fileError(p)
	for id, u := range s.Cache.Unsynced {
		e.NoAccess = e.NoAccess || s.isHidden(id) && filepath.ToSlash(u.Path) == e.Path
	}
	return e
}

// TakenBy is TakenError for the note rn, whose path is p.
func (s *Syncer) TakenBy(rn account.RemoteNote, p string) *UnreadableError {
	e := s.TakenError(p)
	e.NotYet = !e.Outside && filesystem.IsCanvas(p) && strings.Contains(rn.ID, "/")
	return e
}

// ApplyNote brings one changed note into the folder.
func (m *Mirror) ApplyNote(ctx context.Context, rn account.RemoteNote, st *MirrorStats) error {
	m.buildIndex()
	if err := m.ReleaseAlias(rn.ID); err != nil {
		return err
	}
	if p := m.Resume(rn.ID); p != "" { // listed again: access is back
		m.index[rn.ID] = p
	}
	rel, err := safeRel(rn.Path)
	if err != nil {
		return err
	}
	dest := filepath.Join(m.Root, rel)
	if _, ok := m.index[rn.ID]; !ok && m.AdoptCanvas(rn) {
		m.index[rn.ID] = filepath.Join(m.Root, filepath.FromSlash(m.Cache.Notes[rn.ID].Path))
	}
	if _, ok := m.index[rn.ID]; !ok {
		over, err := m.TakeOver(ctx, rn)
		if err != nil {
			return err
		}
		if over.Same {
			m.index[rn.ID] = dest
		}
		if over.Old != "" {
			delete(m.index, over.Old)
		}
		if over.Copy != "" {
			st.Conflicts = append(st.Conflicts, Conflict{Path: m.rel(dest), Copy: over.Copy})
		}
	}
	localPath, exists := m.index[rn.ID]
	var local *domain.Note
	if exists && !m.inside(localPath) {
		return m.fileError(localPath)
	}
	if exists {
		if local, _ = filesystem.ReadNote(localPath); local == nil {
			// renamed or removed since the index was made
			m.refreshIndex()
			if localPath, exists = m.index[rn.ID]; exists {
				if local, _ = filesystem.ReadNote(localPath); local != nil && !filesystem.HasHeaderID(local) {
					local = nil
				}
			}
		}
		exists = local != nil
		if exists && !m.inside(localPath) { // the index was made again
			return m.fileError(localPath)
		}
	}
	// (nothing is sent from a read-only book: there a clean file takes the text)
	if exists && (!m.IsClean(rn.ID, local) || !m.NoPush && m.Unsent(rn.ID, local)) {
		snap, err := m.fetch(ctx, rn.ID)
		if err != nil {
			return err
		}
		if sameBody(snap.Text, local.Content) {
			// Same text, no record: adopt it as clean.
			return m.Record(rn.ID, localPath, snap)
		}
		if rec, ok := m.Cache.Notes[rn.ID]; ok && rec.Hash == BodyHash(snap.Text) {
			// Only the local side changed: nothing to pull. Pushing it is
			// the pending flush's job, not the mirror's.
			if m.NoPush {
				st.Dirty = append(st.Dirty, relOrSelf(m.Root, localPath))
			}
			return nil
		}
		if m.NoPush {
			st.Dirty = append(st.Dirty, relOrSelf(m.Root, localPath))
			return nil
		}
		res, err := m.Push(ctx, localPath)
		if err != nil {
			if isNetworkErr(err) || ctx.Err() != nil {
				return err
			}
			if errors.As(err, new(*UnreadableError)) {
				return err
			}
			st.Dirty = append(st.Dirty, relOrSelf(m.Root, localPath))
			st.Errors = append(st.Errors, relOrSelf(m.Root, localPath)+": "+err.Error())
			return nil
		}
		switch res.Outcome {
		case PushMerged:
			st.Written++
			st.Merged++
		case PushConflict:
			st.Written++
			st.Conflicts = append(st.Conflicts, Conflict{Path: res.Path, Copy: res.Copies(), Lineage: res.Lineage})
		}
		return nil
	}
	if !exists {
		// Another file, or this note with a header lumi cannot read, sits at
		// the path: never clobber (checked again before writing).
		if _, err := os.Lstat(dest); err == nil || !m.inside(dest) {
			return m.TakenBy(rn, dest)
		}
		// The same note under another name, its header with a slip: a second
		// file would have its id.
		if m.broken[rn.ID] != "" {
			m.refreshIndex() // it may be fixed or gone by now
			if p := firstNonEmpty(m.broken[rn.ID], m.index[rn.ID]); p != "" {
				return m.fileError(p) // the next pass retries
			}
		}
	}
	snap, err := m.fetch(ctx, rn.ID)
	if err != nil {
		return err
	}
	text := snap.Text
	canvas := filesystem.IsCanvas(dest)
	var fm, row []byte
	fmKnown := false
	var fmErr error
	if !canvas {
		fm, row, fmKnown, fmErr = m.serverFrontmatter(ctx, rn)
	}
	if exists {
		// the background pass may not write over a save made while the
		// server answered
		cur, changed := m.reread(rn.ID, local)
		if changed {
			if m.NoPush {
				st.Dirty = append(st.Dirty, relOrSelf(m.Root, cur.Path))
			}
			return nil // the next push merges it from the base it still has
		}
		if cur == nil {
			if _, err := os.Lstat(localPath); err == nil {
				// There, but unreadable as this note (half written, a slip
				// in its header): not ours to replace or to duplicate.
				return m.fileError(localPath)
			}
		}
		if exists = cur != nil; exists {
			local, localPath = cur, cur.Path
		}
	}
	if !exists && fmErr != nil {
		return headerErr(fmErr) // no file with half a header: the next pass retries
	}
	wrote := true
	if exists {
		if localPath != dest {
			link, _ := os.Lstat(localPath)
			if _, err := os.Lstat(dest); err == nil || !m.inside(dest) || link != nil && link.Mode()&os.ModeSymlink != 0 {
				// Target occupied by another file, or in a folder that is a
				// link out of the book; or the file is a link, which may be
				// relative to where it is: update in place.
				dest = localPath
			} else {
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
					return err
				}
				done := func(time.Time, error) {}
				if m.Moving != nil {
					done = m.Moving(m.rel(localPath), m.rel(dest), rn.ID)
				}
				err := os.Rename(localPath, dest)
				at := m.now()
				if done(at, err); err != nil {
					return err
				}
				st.Moved++
				m.index[rn.ID] = dest
				m.follow(rn.ID, dest) // also when the text cannot be written below
				// a canvas never has an id in it
				if n, _ := filesystem.ReadNote(dest); n == nil || !filesystem.HasHeaderID(n) {
					if m.Cache.Moved == nil {
						m.Cache.Moved = map[string]MovedFile{}
					}
					m.Cache.Moved[m.rel(localPath)] = MovedFile{ID: rn.ID, At: at}
				}
			}
		}
		if !m.inside(dest) {
			return m.fileError(dest)
		}
		// An open editor follows the file as soon as it is moved, and may have
		// saved there by now.
		if n, _ := filesystem.ReadNote(dest); n != nil && !sameBody(n.Content, local.Content) {
			if m.NoPush {
				st.Dirty = append(st.Dirty, m.rel(dest))
			}
			return nil // the next push merges it from the base it still has
		}
		if m.newerHere(rn.ID, snap) && !sameBody(text, local.Content) {
			// a restored server: what is here is newer, and maybe nowhere else
			mine := *local
			mine.Path = dest
			cp, err := m.writeConflictCopyAs(&mine, " (conflito offline)")
			if err != nil {
				return err
			}
			st.Conflicts = append(st.Conflicts, Conflict{Path: m.rel(dest), Copy: m.rel(cp), Lineage: true})
		}
		switch {
		case fmKnown:
			// The server's frontmatter, every key: Obsidian, other tools
			// and every detector (kanban-plugin, lumi-view) see what the
			// server holds. It comes as JSON, so lines that already say
			// the same keep their bytes (comments, order, spelling).
			if wrote, err = filesystem.MirrorNote(dest, fm, row, text); err != nil {
				return err
			}
		case !canvas && local.HadFrontmatter:
			// Frontmatter unknown (older server, /content failed): keep
			// the local head byte for byte. Re-marshalling it from
			// domain.Note would drop every key lumi does not model.
			if err := filesystem.WriteText(dest, text); err != nil {
				return err
			}
		default:
			local.Path = dest
			if !canvas {
				local.Title = firstNonEmpty(rn.Title, local.Title)
			}
			local.Content = text
			if t, err := time.Parse(time.RFC3339, rn.UpdatedAt); err == nil {
				local.UpdatedAt = t
			}
			if err := filesystem.WriteNote(local); err != nil {
				return err
			}
		}
	} else {
		if _, err := os.Lstat(dest); err == nil || !m.inside(dest) {
			return m.TakenError(dest)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if fmKnown {
			if _, err := filesystem.MirrorNote(dest, fm, row, text); err != nil {
				return err
			}
		} else {
			n := &domain.Note{ID: rn.ID, Title: rn.Title, Path: dest, Content: text, HadFrontmatter: !canvas}
			if t, err := time.Parse(time.RFC3339, rn.CreatedAt); err == nil {
				n.CreatedAt = t
			}
			if t, err := time.Parse(time.RFC3339, rn.UpdatedAt); err == nil {
				n.UpdatedAt = t
			}
			if err := filesystem.WriteNote(n); err != nil {
				return err
			}
		}
	}
	m.index[rn.ID] = dest
	if wrote {
		st.Written++
	}
	return m.Record(rn.ID, dest, snap)
}

// ContentAPI reads a note's frontmatter (GET .../content; satisfied by
// *account.Client). Optional: a Syncer whose API lacks it mirrors the
// way older clients did (lumi's own id/title/timestamps only).
type ContentAPI interface {
	GetNoteContent(ctx context.Context, vaultID, noteID string) (*account.NoteContent, error)
}

// serverFrontmatter is the YAML of the note's frontmatter on the server,
// with its id; row is the title and dates only the note list has. ok is
// false when it is unknown (no ContentAPI, or err: the request failed) or
// the server file has none: the caller then keeps the local head.
func (s *Syncer) serverFrontmatter(ctx context.Context, rn account.RemoteNote) (fm, row []byte, ok bool, err error) {
	api, ok := s.API.(ContentAPI)
	if !ok {
		return nil, nil, false, nil
	}
	c, err := api.GetNoteContent(ctx, s.VaultID, rn.ID)
	if ae := (*account.APIError)(nil); errors.As(err, &ae) && ae.Status == 404 {
		return nil, nil, false, nil // a server without the route: the text just came
	}
	if err != nil || c == nil || len(c.Frontmatter) == 0 {
		return nil, nil, false, err
	}
	fm, err = filesystem.RenderFrontmatter(c.Frontmatter, rn.ID)
	if err != nil {
		return nil, nil, false, err
	}
	if missing := filesystem.MissingFromRow(c.Frontmatter, rn.Title, rn.CreatedAt, rn.UpdatedAt); len(missing) > 0 {
		if row, err = filesystem.RenderFrontmatter(missing, ""); err != nil {
			return nil, nil, false, err
		}
	}
	return fm, row, true, nil
}

// headerRefused: the server answered the text of one note but not its header
// (a 5xx, or a header lumi cannot write). Trying that note again on the next
// pass is enough; the others go on.
type headerRefused struct{ error }

func (e headerRefused) Unwrap() error { return e.error }

// headerErr is err as a headerRefused, unless it is about the connection or
// the account and so stops the whole pass.
func headerErr(err error) error {
	var ae *account.APIError
	if isNetworkErr(err) || errors.Is(err, context.Canceled) || errors.Is(err, account.ErrUnauthorized) ||
		errors.As(err, &ae) && (ae.Status == 401 || ae.Status == 408 || ae.Status == 429) {
		return err
	}
	return headerRefused{err}
}

// ApplyDelete removes a tombstoned note when it is clean.
func (m *Mirror) ApplyDelete(id string, st *MirrorStats) error {
	m.buildIndex()
	if m.IsUnsynced(id) {
		// Already handed to the user (folder loss): never delete it.
		delete(m.index, id)
		return nil
	}
	if m.holdBack(id) {
		return nil
	}
	delete(m.Cache.Stuck, id)
	p, ok := m.index[id]
	if !ok {
		return m.Forget(id)
	}
	n, _ := filesystem.ReadNote(p)
	if n == nil {
		return nil
	}
	if m.unsettled(id) {
		delete(m.index, id)
		return m.stopHidden(id, p, st)
	}
	if !m.IsClean(id, n) || !m.inside(p) {
		st.Dirty = append(st.Dirty, relOrSelf(m.Root, p))
		return m.Forget(id) // now a local-only note
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	delete(m.index, id)
	st.Deleted++
	return m.Forget(id)
}

// ApplyGone is for a note that is not in the server's list, with no word on
// why (the tombstones are gone: 410). What this client cannot tell from a
// hidden note (SPEC-ENTERPRISE §8.8) stops syncing instead of becoming a
// local note, which would go back to the server as a new one: a file with
// edits, or one that cannot be read. A clean file goes, as with a tombstone, but
// the mark stays: an editor may still have the note open and write it again.
func (m *Mirror) ApplyGone(id string, st *MirrorStats) error {
	m.buildIndex()
	if m.Cache.Unproven[id] {
		p := m.index[id]
		delete(m.index, id)
		return m.setAside(id, p, st)
	}
	p, ok := m.index[id]
	if ok {
		if n, _ := filesystem.ReadNote(p); n != nil && m.IsClean(id, n) && m.inside(p) && !m.unsettled(id) {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return err
			}
			delete(m.index, id)
			st.Deleted++
			return m.stopWithoutFile(id)
		}
	}
	delete(m.index, id)
	return m.stopHidden(id, p, st)
}

// stopHidden is StopSyncing for a note that is out of the server's list; the
// file it leaves, at p or where the cache says, goes to st.Unsynced. Without
// a file there is nothing to mark.
func (s *Syncer) stopHidden(id, p string, st *MirrorStats) error {
	if p == "" && s.Root != "" {
		rel, err := safeRel(firstNonEmpty(s.Cache.Notes[id].Path, s.Cache.Stuck[id].Path))
		if err == nil {
			_, err = os.Lstat(filepath.Join(s.Root, rel))
		}
		if errors.Is(err, os.ErrNotExist) {
			if e := s.Cache.Notes[id]; !e.byPath(id) && !s.hasAlias(id) {
				delete(s.Cache.Stuck, id)
				return s.Forget(id)
			}
			// maybe moved, and its header does not say this id: its text must
			// not come back as a new note
			return s.stopWithoutFile(id)
		}
	}
	if err := s.StopSyncing(id, UnsyncedHidden); err != nil {
		return err
	}
	u := s.Cache.Unsynced[id]
	if p != "" {
		u.Path = s.rel(p)
		s.Cache.Unsynced[id] = u
		s.markHash(id, s.bookTexts())
	}
	if rel, err := safeRel(u.Path); err == nil && s.Root != "" {
		if _, err := os.Lstat(filepath.Join(s.Root, rel)); err == nil {
			st.Unsynced = append(st.Unsynced, filepath.ToSlash(rel))
		}
	}
	return nil
}

// stopWithoutFile is StopSyncing for a hidden note whose file is not there: its
// id and its text are remembered, and its path is free for another note.
func (s *Syncer) stopWithoutFile(id string) error {
	err := s.StopSyncing(id, UnsyncedHidden)
	u := s.Cache.Unsynced[id]
	u.Path = "" // also when its base could not be deleted
	s.Cache.Unsynced[id] = u
	return err
}

func relOrSelf(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
