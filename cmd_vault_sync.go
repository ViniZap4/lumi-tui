package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/bookclone"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
)

// syncOpts captures parsed flags + positional args for `lumi vault sync`.
type syncOpts struct {
	Server string
	Slug   string
	Path   string // optional; defaults to the registered vault path or ./<slug>
	DryRun bool
}

const syncUsage = `lumi vault sync — push local edits and pull remote changes for a server vault

Usage:
  lumi vault sync <server-url>/<slug> [<path>] [--dry-run]
  lumi vault sync --server <url> --slug <slug> [<path>] [--dry-run]

Behaviour:
  * Push: every local *.md file (with an 'id:') modified since its base —
    the server version it was last synced with, kept in the user cache
    dir — is sent with that base to POST /api/vaults/:vault/notes/:id/diff.
    The server merges base -> local edit into its current text (3-way),
    so remote edits made meanwhile survive; the merged body is written
    back (frontmatter preserved) and becomes the new base.
  * Conflict: when there is no usable base and both sides changed, the
    server version goes into the note and yours is saved next to it as
    <note>.conflict-<timestamp>.md. Nothing is overwritten.
  * Pull: unmodified local notes get the server's newer text; remote
    notes not on disk are fetched via GET .../snapshot and written with
    synthesized frontmatter.
  * Attachments (png, jpg, gif, webp, avif, mp4, webm, mov, mp3, m4a,
    ogg, wav, pdf): server files missing or unchanged here are
    downloaded; new local files are uploaded (create-only); a local
    edit of a file the server did not change is uploaded. When both
    sides changed, the server version takes the name and yours is kept
    as <name>.conflict-<timestamp>.<ext> (never uploaded). Matching
    sha256 = nothing to do.
  * Files without an 'id:' frontmatter are skipped — sync identifies
    by id, not path. Use 'lumi vault clone' to seed a vault for the
    first time.
  * No path is provided: the vault's registered path in vaults.yaml is
    used. Falls back to ./<slug>.

Flags:
  --server <url>    Server URL (when not embedded in the first arg).
  --slug <slug>     Vault slug (when not embedded in the first arg).
  --dry-run         Print the planned push/pull/skip set without writing
                    anything (local OR remote).

Notes:
  * Sync does NOT delete files locally or remotely (an attachment
    deleted on the server is left here and not re-uploaded). Use 'rm' + a future
    'lumi note delete' for that.
  * Sync does NOT create new notes server-side. Files without 'id:' are
    skipped (write the id via your editor or 'lumi note create').
`

var errSyncHelp = errors.New("vault sync: help requested")

// parseSyncArgs parses the CLI surface. Tested directly without I/O.
func parseSyncArgs(args []string) (syncOpts, error) {
	var opts syncOpts
	positional := []string{}
	i := 0
	for i < len(args) {
		a := args[i]
		switch a {
		case "--help", "-h":
			return syncOpts{}, errSyncHelp
		case "--server":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--server requires a value")
			}
			opts.Server = args[i+1]
			i += 2
			continue
		case "--slug":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--slug requires a value")
			}
			opts.Slug = args[i+1]
			i += 2
			continue
		case "--dry-run":
			opts.DryRun = true
			i++
			continue
		default:
			if strings.HasPrefix(a, "-") {
				return opts, fmt.Errorf("unknown flag %q", a)
			}
			positional = append(positional, a)
			i++
		}
	}

	switch len(positional) {
	case 0:
		// --server + --slug must both be set.
	case 1:
		if opts.Server == "" || opts.Slug == "" {
			s, sl, err := splitServerAndSlug(positional[0])
			if err != nil {
				return opts, err
			}
			opts.Server = s
			opts.Slug = sl
		} else {
			opts.Path = positional[0]
		}
	case 2:
		s, sl, err := splitServerAndSlug(positional[0])
		if err != nil {
			return opts, err
		}
		if opts.Server != "" && opts.Server != s {
			return opts, fmt.Errorf("--server %q conflicts with positional %q", opts.Server, s)
		}
		if opts.Slug != "" && opts.Slug != sl {
			return opts, fmt.Errorf("--slug %q conflicts with positional %q", opts.Slug, sl)
		}
		opts.Server = s
		opts.Slug = sl
		opts.Path = positional[1]
	default:
		return opts, fmt.Errorf("unexpected extra arguments: %v", positional[2:])
	}

	if opts.Server == "" {
		return opts, fmt.Errorf("server URL is required (positional <url>/<slug> or --server)")
	}
	if opts.Slug == "" {
		return opts, fmt.Errorf("vault slug is required (positional <url>/<slug> or --slug)")
	}
	return opts, nil
}

// runVaultSyncCmd implements `lumi vault sync`.
func runVaultSyncCmd(args []string, stdout, stderr io.Writer) int {
	args, accountFlag, aerr := splitAccountFlag(args)
	if aerr != nil {
		fmt.Fprintf(stderr, "Error: %v\n", aerr)
		return 64
	}
	opts, err := parseSyncArgs(args)
	if err != nil {
		if err == errSyncHelp {
			fmt.Fprint(stdout, syncUsage)
			return 0
		}
		fmt.Fprintf(stderr, "Error: %v\n\n", err)
		fmt.Fprint(stderr, syncUsage)
		return 64
	}

	acc, code := lookupAccount(opts.Server, accountFlag, stderr)
	if code != 0 {
		return 1
	}
	if acc.IsExpired() {
		fmt.Fprintf(stderr,
			"Error: account token for %s is expired. Run 'lumi login %s' to refresh.\n",
			opts.Server, opts.Server)
		return 1
	}

	client, err := account.NewClient(opts.Server)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	client.SetToken(acc.Token)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	// Resolve slug → vault.
	vaults, err := client.ListVaults(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "Error: list vaults: %v\n", err)
		return 1
	}
	var vault *account.RemoteVault
	for i, v := range vaults {
		if v.Slug == opts.Slug {
			vault = &vaults[i]
			break
		}
	}
	if vault == nil {
		fmt.Fprintf(stderr, "Error: vault slug %q not found at %s (you have %d vault(s) visible).\n",
			opts.Slug, opts.Server, len(vaults))
		return 1
	}

	absTarget, err := resolveSyncPath(opts, vault.ID)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		fmt.Fprintf(stderr, "Error: create %q: %v\n", absTarget, err)
		return 1
	}

	notes, err := client.ListAllNotes(ctx, vault.ID)
	if err != nil {
		fmt.Fprintf(stderr, "Error: list notes: %v\n", err)
		return 1
	}
	remoteByID := make(map[string]account.RemoteNote, len(notes))
	for _, n := range notes {
		remoteByID[n.ID] = n
	}

	localByID, skipped, err := scanLocalNotes(absTarget)
	if err != nil {
		fmt.Fprintf(stderr, "Error: scan local notes: %v\n", err)
		return 1
	}

	syncer, saveCache := newBookSyncer(client, opts.Server, vault.ID, absTarget)
	defer saveCache(stderr)

	stats := syncStats{}

	// Push local files that the server knows about (have matching id).
	// Files whose id is unknown to the server are skipped — sync does
	// not create. The user can use 'lumi note create' later.
	ids := make([]string, 0, len(localByID))
	for id := range localByID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		local := localByID[id]
		rel := relTo(absTarget, local.Path)
		if _, ok := remoteByID[id]; !ok {
			stats.PushSkippedUnknownID++
			fmt.Fprintf(stdout, "  skip-push (id not on server)  %s\n", rel)
			continue
		}
		if opts.DryRun {
			if !syncer.IsClean(id, local) {
				stats.PushPlanned++
				fmt.Fprintf(stdout, "  push (planned)                %s\n", rel)
			}
			continue
		}
		// 3-way merge against the stored base (CRDT protocol §7.1/§7.2):
		// concurrent remote edits survive; with no usable base and both
		// sides changed, both versions are kept.
		res, err := syncer.SyncNote(ctx, local.Path)
		if err != nil {
			fmt.Fprintf(stderr, "Error: push %s: %v\n", rel, err)
			stats.PushFailed++
			continue
		}
		switch res.Outcome {
		case feed.PushMerged:
			stats.Pushed++
			fmt.Fprintf(stdout, "  pushed                        %s\n", rel)
		case feed.PushPulled:
			stats.Pulled++
			fmt.Fprintf(stdout, "  pulled                        %s\n", rel)
		case feed.PushConflict:
			stats.Conflicts++
			fmt.Fprintf(stdout, "  conflict                      %s\n", rel)
			if res.Lineage {
				fmt.Fprintf(stderr,
					"Conflict: %s was deleted and recreated on the server (new CRDT history). Your offline edit was not merged; it was saved as %s.\n",
					rel, res.ConflictPath)
				continue
			}
			fmt.Fprintf(stderr,
				"Conflict: %s changed here and on the server. The server version is now in %s; your version was saved as %s.\n",
				rel, rel, res.ConflictPath)
		}
	}

	// Pull remote notes that aren't on disk locally. Existing files were
	// handled (merged or pulled) by the pass above.
	for _, n := range notes {
		if _, ok := localByID[n.ID]; ok {
			continue
		}
		if err := assertSafeRelPath(n.Path); err != nil {
			fmt.Fprintf(stderr, "Error: refusing to pull %s (id %s): %v\n", n.Path, n.ID, err)
			stats.PullFailed++
			continue
		}
		dest := filepath.Join(absTarget, filepath.Clean(n.Path))
		if opts.DryRun {
			stats.PullPlanned++
			fmt.Fprintf(stdout, "  pull (planned)                %s\n", relTo(absTarget, dest))
			continue
		}
		if _, err := os.Stat(dest); err == nil {
			// An unrelated local file sits at the path: never clobber.
			fmt.Fprintf(stderr, "Error: pull %s: a different local file already exists there\n", n.Path)
			stats.PullFailed++
			continue
		}
		snap, err := client.GetNoteSnapshot(ctx, vault.ID, n.ID)
		if err != nil {
			fmt.Fprintf(stderr, "Error: pull %s: %v\n", n.Path, err)
			stats.PullFailed++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintf(stderr, "Error: mkdir %s: %v\n", filepath.Dir(dest), err)
			stats.PullFailed++
			continue
		}
		note := buildNoteFromRemote(n, snap, dest)
		if err := filesystem.WriteNote(note); err != nil {
			fmt.Fprintf(stderr, "Error: write %s: %v\n", dest, err)
			stats.PullFailed++
			continue
		}
		if err := syncer.Record(n.ID, dest, snap); err != nil {
			fmt.Fprintf(stderr, "Warning: base for %s not saved: %v\n", n.Path, err)
		}
		stats.Pulled++
		fmt.Fprintf(stdout, "  pulled                        %s\n", relTo(absTarget, dest))
	}

	// Attachments (SPEC.md "Files"): download, upload, skip by sha256.
	fileBase := loadFileBase(opts.Server, vault.ID)
	fstats, ferr := bookclone.SyncFiles(ctx, bookclone.FileOptions{
		API: client, VaultID: vault.ID, Root: absTarget,
		Upload: true, DryRun: opts.DryRun, Base: fileBase.Files,
		Line: func(action, rel string) {
			if action != "" {
				fmt.Fprintf(stdout, "  %-29s %s\n", "file "+action, rel)
			}
		},
		Warn: func(rel string, err error) {
			fmt.Fprintf(stderr, "Error: file %s: %v\n", rel, err)
		},
	})
	if ferr != nil {
		fmt.Fprintf(stderr, "Error: attachments: %v\n", ferr)
		fstats.Failed++
	}
	if !opts.DryRun {
		if err := fileBase.Save(); err != nil {
			fmt.Fprintf(stderr, "Warning: attachment sync state not saved: %v\n", err)
		}
	}
	stats.Files = fstats

	if skipped > 0 {
		fmt.Fprintf(stdout,
			"  (%d local file(s) skipped — no 'id:' frontmatter; use 'lumi note create' to push as new)\n",
			skipped)
	}

	stats.SkippedNoID = skipped
	fmt.Fprint(stdout, stats.Summary(opts.DryRun))
	if stats.PushFailed+stats.PullFailed+stats.Files.Failed > 0 {
		return 2
	}
	return 0
}

// loadFileBase opens the attachment sync history of the book bound to
// vaultID (user cache dir, keyed like the note bases).
func loadFileBase(server, vaultID string) *bookclone.FileBase {
	var reg *books.Registry
	if st, err := openBooks(); err == nil {
		reg = st.Registry
	}
	return bookclone.LoadFileBase(server, vaultID, reg)
}

// newBookSyncer opens the per-book sync state (cache + bases under
// <UserCacheDir>/lumi/books) for a vault folder, keyed like the feed
// manager keys it: the book registered for vaultID in books.yaml, or the
// vault id (the default book id of a clone) when none is. The returned
// func saves the cache.
func newBookSyncer(api feed.NoteAPI, server, vaultID, root string) (*feed.Syncer, func(io.Writer)) {
	var reg *books.Registry
	if st, err := openBooks(); err == nil {
		reg = st.Registry
	}
	s, save := bookclone.SyncerFor(api, server, vaultID, root, reg)
	return s, func(stderr io.Writer) {
		if err := save(); err != nil {
			fmt.Fprintf(stderr, "Warning: sync cache not saved: %v\n", err)
		}
	}
}

// resolveSyncPath picks the on-disk location for sync. Precedence:
//
//  1. Explicit positional <path>.
//  2. Registered vault row in vaults.yaml (matched by id).
//  3. Fallback to ./<slug> in CWD.
func resolveSyncPath(opts syncOpts, vaultID string) (string, error) {
	if opts.Path != "" {
		abs, err := filepath.Abs(opts.Path)
		if err != nil {
			return "", fmt.Errorf("resolve path %q: %w", opts.Path, err)
		}
		return abs, nil
	}
	if entries, err := account.LoadVaults(); err == nil {
		for _, e := range entries {
			if strings.EqualFold(e.ID, vaultID) && e.Path != "" {
				return e.Path, nil
			}
		}
	}
	// Last resort — assume the user wants ./<slug>.
	return filepath.Abs(opts.Slug)
}

// scanLocalNotes walks `root` for *.md files, parses each one's
// frontmatter, and returns the map of id→note for files that carry an
// id. Files without an id are counted in `skipped` so the user knows
// how many were ignored. Hidden directories (.git, .lumi, etc.) are
// skipped wholesale.
func scanLocalNotes(root string) (map[string]*domain.Note, int, error) {
	out := make(map[string]*domain.Note)
	skipped := 0
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name != "." && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !filesystem.IsNoteFile(d.Name()) {
			return nil
		}
		note, readErr := filesystem.ReadNote(p)
		if note != nil && filesystem.IsCanvas(p) {
			// canvas id = its book-relative path (`<slug>.canvas`)
			if rel, err := filepath.Rel(root, p); err == nil {
				note.ID = filepath.ToSlash(rel)
			}
		}
		if readErr != nil && note == nil {
			return fmt.Errorf("read %s: %w", p, readErr)
		}
		if note == nil || note.ID == "" {
			skipped++
			return nil
		}
		out[note.ID] = note
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return out, skipped, nil
}

// buildNoteFromRemote constructs a fresh domain.Note ready for a first
// write to disk. Frontmatter is synthesized from the list-row metadata
// (we have id/title/timestamps) plus the snapshot body.
func buildNoteFromRemote(meta account.RemoteNote, snap *account.NoteSnapshot, dest string) *domain.Note {
	note := &domain.Note{
		ID:             meta.ID,
		Title:          meta.Title,
		Path:           dest,
		Content:        snap.Text,
		HadFrontmatter: !filesystem.IsCanvas(dest), // canvases are raw JSON
	}
	if t, err := time.Parse(time.RFC3339, meta.CreatedAt); err == nil {
		note.CreatedAt = t
	}
	if t, err := time.Parse(time.RFC3339, meta.UpdatedAt); err == nil {
		note.UpdatedAt = t
	}
	return note
}

// assertSafeRelPath rejects server-supplied paths that would escape the
// vault root (..) or be absolute. Mirrors the defensive check inside
// cmd_vault_clone.go's downloadNote — the server should never emit
// such paths, but don't trust the wire.
func assertSafeRelPath(p string) error {
	if p == "" {
		return fmt.Errorf("empty path")
	}
	clean := filepath.Clean(p)
	if filepath.IsAbs(clean) {
		return fmt.Errorf("absolute path %q rejected", p)
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("traversal path %q rejected", p)
	}
	return nil
}

// relTo returns the path of `target` relative to `root` for display
// purposes. Falls back to the full path when the relative computation
// fails (cross-volume on weird filesystems).
func relTo(root, target string) string {
	if rel, err := filepath.Rel(root, target); err == nil {
		return rel
	}
	return target
}

// syncStats accumulates push/pull counters for the end-of-run summary.
type syncStats struct {
	Pushed               int
	PushPlanned          int
	PushSkippedUnknownID int
	PushFailed           int
	Conflicts            int
	Pulled               int
	PullPlanned          int
	PullFailed           int
	SkippedNoID          int
	Files                bookclone.FileStats
}

func (s syncStats) Summary(dry bool) string {
	if dry {
		out := fmt.Sprintf("Dry-run: %d push, %d pull, %d skip (unknown id), %d skip (no id).\n",
			s.PushPlanned, s.PullPlanned, s.PushSkippedUnknownID, s.SkippedNoID)
		if s.Files.Planned > 0 {
			out += fmt.Sprintf("Dry-run: %d attachment transfer(s).\n", s.Files.Planned)
		}
		return out
	}
	out := fmt.Sprintf("Pushed %d; pulled %d; skipped %d (no id), %d (unknown id); %d push errors, %d pull errors.\n",
		s.Pushed, s.Pulled, s.SkippedNoID, s.PushSkippedUnknownID, s.PushFailed, s.PullFailed)
	if s.Conflicts > 0 {
		out += fmt.Sprintf("%d conflict(s): both versions kept (see *.conflict-*.md).\n", s.Conflicts)
	}
	if f := s.Files; f.Downloaded+f.Uploaded+f.Conflicts+f.Failed > 0 {
		out += fmt.Sprintf("Attachments: %d downloaded, %d uploaded, %d errors.\n", f.Downloaded, f.Uploaded, f.Failed)
		if f.Conflicts > 0 {
			out += fmt.Sprintf("%d attachment conflict(s): your version kept as *.conflict-*.\n", f.Conflicts)
		}
	}
	return out
}
