package feed

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/filesystem"
)

// ChangesAPI is the REST surface catch-up needs (satisfied by
// *account.Client).
type ChangesAPI interface {
	Changes(ctx context.Context, vaultID string, after int64, limit int) (*account.ChangesPage, error)
	ListAllNotes(ctx context.Context, vaultID string) ([]account.RemoteNote, error)
	GetNoteSnapshot(ctx context.Context, vaultID, noteID string) (*account.NoteSnapshot, error)
	noteRowAPI
}

// ChangesPageSize is the `limit` sent to `GET .../changes`.
const ChangesPageSize = 500

// CatchUpResult reports one catch-up pass.
type CatchUpResult struct {
	Head   int64
	Resync bool // a 410 forced a full relist
	// Restored: the server went back to an older state (WentBack).
	Restored bool
	Stats    MirrorStats
}

// CatchUp advances cache.Cursor to the server head for one book
// (SPEC-LIVROS §3.5):
//
//   - pages `GET .../changes?after=cursor` until `more` is false, applying
//     notes and tombstones to the mirror folder (when root != "");
//   - the cursor only moves after a page is fully applied, so a failure
//     mid-page replays it next time (applying is idempotent);
//   - on `410 resync_required` it records the reported head FIRST, relists
//     every note, applies them, deletes clean notes the server no longer
//     has (the others stop syncing), and sets cursor = that head; changes that land in between come
//     back in the next `changes` call;
//   - when the head is lower than it was (a server restored from a backup) it
//     relists too, but deletes nothing, and the cursor goes down to that head.
//
// This form never pushes: dirty notes are reported and left alone, and no
// bases are stored. The feed manager uses Syncer.CatchUp.
func CatchUp(ctx context.Context, api ChangesAPI, vaultID, root string, cache *BookCache) (CatchUpResult, error) {
	var na NoteAPI = pullOnly{api}
	if c, ok := api.(ContentAPI); ok {
		na = pullOnlyContent{pullOnly{api}, c}
	}
	s := &Syncer{API: na, VaultID: vaultID, Root: root, Cache: cache, NoPush: true}
	return s.CatchUp(ctx, api)
}

// pullOnly adapts a ChangesAPI that cannot push.
type pullOnly struct{ ChangesAPI }

func (pullOnly) PushEdit(context.Context, string, string, account.EditBase, string) (*account.NoteSnapshot, error) {
	return nil, errors.New("push not supported")
}

// pullOnlyContent is pullOnly over an API that can also read frontmatter.
type pullOnlyContent struct {
	pullOnly
	ContentAPI
}

// CatchUp is CatchUp with this syncer's bases and push policy: clean
// notes are pulled and their snapshot stored as base; dirty notes the
// server also changed are merged (Syncer.Push) unless NoPush.
func (s *Syncer) CatchUp(ctx context.Context, api ChangesAPI) (CatchUpResult, error) {
	var res CatchUpResult
	var m *Mirror
	vaultID, cache := s.VaultID, s.Cache
	if s.Root != "" {
		m = &Mirror{Syncer: s}
	}
	// A book this client has never mirrored gets every note (with its
	// frontmatter) from the first pass: nothing to heal.
	fresh := cache.Cursor == 0 && len(cache.Notes) == 0
	apply := func(n account.RemoteNote) error {
		was, stuck := cache.Stuck[n.ID]
		delete(cache.Stuck, n.ID) // a push in ApplyNote may put it back
		failed := len(res.Stats.Errors)
		err := m.ApplyNote(ctx, n, &res.Stats)
		if err == nil {
			// its push failed: the file still lacks the server's text
			if _, again := cache.Stuck[n.ID]; stuck && !again && len(res.Stats.Errors) > failed && !s.IsUnsynced(n.ID) {
				cache.Stuck[n.ID] = was
			}
			return nil
		}
		path := n.Path
		var unreadable *UnreadableError
		if errors.As(err, &unreadable) {
			path = unreadable.Path
		} else if !noteRefused(err) && !errors.As(err, new(headerRefused)) {
			if stuck {
				cache.Stuck[n.ID] = was
			}
			return err
		}
		// The server refused this one note, or its file cannot be read:
		// record it, retry it on the next pass, and keep mirroring the
		// rest (LUMI-254).
		if cache.Stuck == nil {
			cache.Stuck = map[string]StuckNote{}
		}
		cache.Stuck[n.ID] = StuckNote{Path: n.Path, Title: n.Title, Kind: n.Kind, Err: err.Error(), CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt}
		// (the retry and the page may both bring the note)
		if line := path + ": " + err.Error(); !slices.Contains(res.Stats.Refused, line) {
			res.Stats.Refused = append(res.Stats.Refused, line)
		}
		return nil
	}
	s.RefreshMarks(false)
	s.AdoptHeaderIDs(ctx, false)
	if m != nil {
		for id, sn := range maps.Clone(cache.Stuck) {
			if cache.Missing[id] != "" {
				continue // settled after the last page
			}
			if err := apply(account.RemoteNote{ID: id, Path: sn.Path, Title: sn.Title, Kind: sn.Kind, CreatedAt: sn.CreatedAt, UpdatedAt: sn.UpdatedAt}); err != nil {
				return res, err
			}
		}
	}
	resyncs := 0
	for {
		page, err := api.Changes(ctx, vaultID, cache.Cursor, ChangesPageSize)
		if head, ok := headOf(page, err); ok && s.WentBack(head) {
			if res.Restored {
				return res, errors.New("changes: the server went back twice")
			}
			res.Restored, res.Head = true, head
			notes, err := api.ListAllNotes(ctx, vaultID)
			if err != nil {
				return res, err
			}
			if err := s.MarkRestored(notes); err != nil { // settled after the last page
				return res, err
			}
			if m != nil {
				for _, n := range notes {
					if err := apply(n); err != nil {
						return res, err // the next pass starts over
					}
				}
			}
			cache.Cursor, cache.Head = head, head
			s.Synced(notes, head)
			continue
		}
		if resync, ok := asResync(err); ok {
			if resyncs++; resyncs > 1 {
				return res, errors.New("changes: 410 again right after a resync")
			}
			res.Resync = true
			head := resync.Head
			notes, err := api.ListAllNotes(ctx, vaultID)
			if err != nil {
				return res, err
			}
			if m != nil {
				for _, n := range notes {
					if err := apply(n); err != nil {
						return res, err
					}
				}
				s.markMissing(notes, missingGone) // settled after the last page
				s.holdCanvases()
			}
			cache.Cursor, cache.Head = head, head
			res.Head = head
			s.Synced(notes, head)
			// Pick up whatever changed while we were relisting.
			continue
		}
		if err != nil {
			return res, err
		}
		// Folder loss first (SPEC-ENTERPRISE §8.8): a hidden or re-keyed
		// note drops its base whether or not a folder is mirrored, and a
		// re-keyed clean file must follow its note before the new id is
		// applied below.
		over := s.overtaken(page)
		for _, d := range page.Deleted {
			if !d.IsDelete() && !over(d) {
				if err := s.applyLoss(m, d, &res.Stats); err != nil {
					return res, err
				}
			}
		}
		if m != nil {
			for _, n := range page.Notes {
				if err := apply(n.RemoteNote); err != nil {
					return res, err
				}
				s.saw(n.ID, n.ChangeSeq)
			}
			for _, d := range page.Deleted {
				if !d.IsDelete() || over(d) {
					continue
				}
				if err := m.ApplyDelete(d.ID, &res.Stats); err != nil {
					return res, err
				}
			}
		}
		// File entries (attachments) advance the cursor too; the files
		// themselves are fetched by `lumi vault sync`.
		next := max(cache.Cursor, page.MaxSeq())
		if !page.More && page.Head > next {
			next = page.Head
		}
		res.Head, cache.Head = page.Head, page.Head
		if next <= cache.Cursor && page.More {
			return res, errors.New("changes: server returned more=true without progress")
		}
		cache.Cursor = next
		if !page.More && s.FolderResync {
			// A folder-rule change (§8.8): relist only after every pending
			// page is applied, so a real `deleted` tombstone still deletes
			// (a clean file goes) instead of being taken for "hidden".
			back, err := s.ResyncFolders(ctx, api)
			if err != nil {
				return res, err
			}
			if m == nil {
				s.ResumeListed(back, false)
				back = nil
			}
			for _, n := range back {
				if err := apply(n); err != nil {
					return res, err
				}
			}
			s.FolderResync = false
		}
		if !page.More {
			if err := s.settleMissing(ctx, m, apply, &res.Stats); err != nil {
				return res, err
			}
			if m != nil && cache.MirrorFormat < MirrorFormat {
				if fresh {
					cache.MirrorFormat = MirrorFormat
				} else {
					m.heal(ctx, api, &res.Stats)
				}
			}
			return res, nil
		}
	}
}

func asResync(err error) (*account.ResyncRequiredError, bool) {
	var resync *account.ResyncRequiredError
	return resync, errors.As(err, &resync)
}

// noteRefused reports a per-note refusal by the server (a 4xx other than
// 401, 408, 410 and 429): retrying the whole page cannot fix it, so the
// catch-up records the note as stuck instead of stopping. Network errors,
// 5xx and auth failures still stop the pass and keep the cursor (a 5xx for
// the header alone is a headerRefused).
func noteRefused(err error) bool {
	var ae *account.APIError
	if !errors.As(err, &ae) || errors.Is(err, account.ErrUnauthorized) {
		return false
	}
	switch ae.Status {
	case 401, 408, 410, 429:
		return false
	}
	return ae.Status >= 400 && ae.Status < 500
}

// MirrorFormat is the mirror's on-disk format version (BookCache.MirrorFormat):
//
//	0: clone and mirror wrote the CRDT body with lumi's own id/title/
//	   timestamps at most (clone: no frontmatter at all), so a board's
//	   `kanban-plugin` and every other server key were missing on disk;
//	1: markdown notes carry the server's frontmatter.
const MirrorFormat = 1

// heal brings a mirror written by an older client up to MirrorFormat:
// every clean note (body unchanged since this client last synced it) is
// pulled again, which rewrites its frontmatter from the server. Dirty
// notes are left alone (their next push/pull keeps the local head) and a
// file whose bytes already match is not touched. Best effort: on a
// failure the format stays old and the next catch-up retries.
func (m *Mirror) heal(ctx context.Context, api ChangesAPI, st *MirrorStats) {
	if _, ok := m.API.(ContentAPI); !ok {
		return
	}
	notes, err := api.ListAllNotes(ctx, m.VaultID)
	if err != nil {
		return
	}
	m.buildIndex()
	for _, n := range notes {
		if n.Kind == "canvas" {
			continue
		}
		p, ok := m.index[n.ID]
		if !ok || filesystem.IsCanvas(p) {
			continue
		}
		local, _ := filesystem.ReadNote(p)
		if local == nil || !m.IsClean(n.ID, local) {
			continue
		}
		err := m.ApplyNote(ctx, n, st)
		if errors.As(err, new(*UnreadableError)) {
			continue
		}
		if err != nil {
			return
		}
	}
	m.Cache.MirrorFormat = MirrorFormat
}
