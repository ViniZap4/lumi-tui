package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/attachments"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/bookclone"
	"github.com/vinizap/lumi/tui-client/booklink"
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

func syncUsage() string { return i18n.T(i18n.CliUsageSync) }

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
				return opts, errors.New(i18n.T(i18n.CliErrServerNeedsValue))
			}
			opts.Server = args[i+1]
			i += 2
			continue
		case "--slug":
			if i+1 >= len(args) {
				return opts, errors.New(i18n.T(i18n.CliErrSlugNeedsValue))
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
				return opts, fmt.Errorf(i18n.T(i18n.CliErrUnknownFlagQ), a)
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
			return opts, fmt.Errorf(i18n.T(i18n.CliErrServerConflicts), opts.Server, s)
		}
		if opts.Slug != "" && opts.Slug != sl {
			return opts, fmt.Errorf(i18n.T(i18n.CliErrSlugConflicts), opts.Slug, sl)
		}
		opts.Server = s
		opts.Slug = sl
		opts.Path = positional[1]
	default:
		return opts, fmt.Errorf(i18n.T(i18n.CliErrExtraArgs), positional[2:])
	}

	if opts.Server == "" {
		return opts, errors.New(i18n.T(i18n.CliErrServerRequired))
	}
	if opts.Slug == "" {
		return opts, errors.New(i18n.T(i18n.CliErrSlugRequired))
	}
	return opts, nil
}

// runVaultSyncCmd implements `lumi vault sync`.
func runVaultSyncCmd(args []string, stdout, stderr io.Writer) int {
	args, accountFlag, aerr := splitAccountFlag(args)
	if aerr != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), aerr)
		return 64
	}
	opts, err := parseSyncArgs(args)
	if err != nil {
		if err == errSyncHelp {
			fmt.Fprint(stdout, syncUsage())
			return 0
		}
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV2), err)
		fmt.Fprint(stderr, syncUsage())
		return 64
	}

	acc, code := lookupAccount(opts.Server, accountFlag, stderr)
	if code != 0 {
		return 1
	}
	if acc.IsExpired() {
		fmt.Fprintf(stderr,
			i18n.T(i18n.CliErrTokenExpired),
			opts.Server, opts.Server)
		return 1
	}

	client, err := account.NewClient(opts.Server)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	client.SetToken(acc.Token)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	// Resolve slug → vault.
	vaults, err := client.ListVaults(ctx)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrListVaults), err)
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
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrSlugNotFound),
			opts.Slug, opts.Server, len(vaults))
		return 1
	}

	absTarget, err := resolveSyncPath(opts, vault.ID)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrCreate), absTarget, err)
		return 1
	}

	notes, err := client.ListAllNotes(ctx, vault.ID)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrListNotes), err)
		return 1
	}
	remoteByID := make(map[string]account.RemoteNote, len(notes))
	for _, n := range notes {
		remoteByID[n.ID] = n
	}

	syncer, saveCache := newBookSyncer(client, opts.Server, vault.ID, absTarget)
	if !opts.DryRun { // which changes nothing, not even what this device knows
		defer saveCache(stderr)
	}

	unreleased := syncer.ResumeListed(notes, opts.DryRun) // hidden before, shown again
	syncer.RefreshMarks(true)
	syncer.AdoptHeaderIDs(ctx, true)

	scan, err := scanLocalNotesDetail(absTarget, syncer.FileID)
	localByID, noID := scan.byID, scan.noID
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrScan), err)
		return 1
	}

	stats := syncStats{}
	for _, p := range scan.outside {
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncLinkOutside), relTo(absTarget, p), filesystem.ErrOutside)
	}
	// Files that say the same id: which one is the note is the person's call.
	twice := map[string]bool{}
	sameID := func(id string, paths ...string) {
		var names []string
		for _, p := range paths {
			names = append(names, relTo(absTarget, p))
		}
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncSameID), strings.Join(names, ", "), id)
		stats.PushFailed++
		twice[id] = true
		delete(localByID, id)
	}
	for _, id := range sortedKeys(scan.twice) {
		if _, ok := remoteByID[id]; !ok && !syncer.Known(id) && !syncer.IsUnsynced(id) && !scan.headerID[id] {
			// names that look alike, unknown to the server: new notes, each
			// at its own path
			noID = append(noID, scan.twice[id]...)
			delete(localByID, id)
			continue
		}
		sameID(id, scan.twice[id]...)
	}

	// Push local files that the server knows about (have matching id).
	// Files the server does not know (an unknown id, or no id at all) are
	// created through POST .../import below (SPEC-LIVROS-SERVIDORES §2.8).
	var fresh []string
	// Re-keys first (SPEC-ENTERPRISE §8.7): a file whose id the server
	// re-keyed (an alias from an earlier pass, or a `rekeyed` tombstone)
	// syncs under its new id like any other note.
	var offline error
	for _, id := range sortedKeys(localByID) {
		local := localByID[id]
		if local == nil {
			continue // removed below, with the one that has the same id
		}
		sid := id // the scan went through the aliases
		if _, ok := remoteByID[sid]; !ok && syncer.Known(sid) && !syncer.IsUnsynced(sid) {
			// The list can miss a live note: ask before doing anything to it.
			err := offline
			var n *account.RemoteNote
			if err == nil {
				n, err = syncer.StillThere(ctx, sid)
			}
			if feed.StopsPass(err) {
				offline = err
			}
			if err != nil {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), relTo(absTarget, local.Path), err)
				stats.PushFailed++
				delete(localByID, id)
				continue
			}
			if n != nil {
				remoteByID[sid] = *n
			}
		}
		if _, ok := remoteByID[sid]; !ok && !opts.DryRun && syncer.Known(sid) {
			newID, how, c := syncer.SettleMissing(ctx, sid, local.Path)
			switch how {
			case feed.SettledRekeyed:
				sid = newID
			case feed.SettledConflict:
				delete(localByID, id)
				stats.Conflicts++
				fmt.Fprintf(stdout, i18n.T(i18n.EntSyncRekeyBoth), relTo(absTarget, local.Path), c.Path, c.Copy)
				continue
			}
		}
		if sid != id {
			delete(localByID, id)
			if other := localByID[sid]; other != nil {
				sameID(sid, other.Path, local.Path)
				continue
			}
			if twice[sid] {
				sameID(sid, append([]string{local.Path}, scan.twice[sid]...)...)
				continue
			}
			local.ID = sid
			localByID[sid] = local
		}
	}
	ids := sortedKeys(localByID)
	for _, id := range ids {
		local := localByID[id]
		rel := relTo(absTarget, local.Path)
		if syncer.IsUnsynced(id) {
			// The server no longer shows this note to this account
			// (SPEC-ENTERPRISE §8.8): never push it, never re-create it.
			stats.Unsynced++
			fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), rel)
			continue
		}
		if _, ok := remoteByID[id]; !ok {
			fresh = append(fresh, local.Path)
			continue
		}
		if opts.DryRun {
			if !syncer.IsClean(id, local) {
				stats.PushPlanned++
				fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPushPlanned), rel)
			}
			continue
		}
		// 3-way merge against the stored base (CRDT protocol §7.1/§7.2):
		// concurrent remote edits survive; with no usable base and both
		// sides changed, both versions are kept.
		res, err := syncer.SyncNote(ctx, local.Path)
		if errors.Is(err, feed.ErrNoteUnsynced) {
			stats.Unsynced++
			fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), rel)
			continue
		}
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), rel, err)
			stats.PushFailed++
			continue
		}
		switch res.Outcome {
		case feed.PushMerged:
			stats.Pushed++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPushed), rel)
		case feed.PushPulled:
			stats.Pulled++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPulled), rel)
		case feed.PushConflict:
			stats.Conflicts++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncConflict), rel)
			if res.Lineage {
				fmt.Fprintf(stderr,
					i18n.T(i18n.CliSyncConflictEpoch),
					rel, res.Copies())
				continue
			}
			fmt.Fprintf(stderr,
				i18n.T(i18n.CliSyncConflictBoth),
				rel, rel, res.Copies())
		}
	}

	fresh = append(fresh, noID...)
	// A conflict copy ("<name>.conflict-<ts>.md") is the local half of a
	// kept-both conflict: it stays on this device.
	hidden := map[string]bool{}
	for _, u := range syncer.Cache.Unsynced {
		hidden[filepath.ToSlash(u.Path)] = true
	}
	synced := map[string]bool{}
	for _, e := range syncer.Cache.Notes {
		synced[filepath.ToSlash(e.Path)] = true
	}
	kept := fresh[:0]
	for _, p := range fresh {
		rel := relTo(absTarget, p)
		if attachments.IsConflictCopy(filepath.ToSlash(p)) {
			continue
		}
		if hidden[filepath.ToSlash(rel)] {
			// The file of a note this account no longer sees, whose header
			// does not say its id any more: not a new note.
			if n, _ := filesystem.ReadNote(p); n == nil || !filesystem.HasHeaderID(n) {
				stats.Unsynced++
				fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), rel)
				continue
			}
		}
		if synced[filepath.ToSlash(rel)] {
			// A synced note whose header has a slip: its id cannot be read,
			// which does not make it a new one.
			if n, _ := filesystem.ReadNote(p); n != nil && n.HadFrontmatter && n.ID != "" && !filesystem.HasHeaderID(n) {
				stats.PushFailed++
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), rel, errors.New(i18n.T(i18n.CliFeedUnreadable)))
				continue
			}
		}
		if n, _ := filesystem.ReadNote(p); n != nil {
			listed := func(id string) bool { _, ok := remoteByID[id]; return ok }
			hiddenID, hiddenText, err := false, false, offline
			if err == nil {
				hiddenID, err = syncer.IsHiddenID(ctx, n, listed, opts.DryRun)
			}
			if err == nil && !hiddenID {
				hiddenText, err = syncer.IsHiddenText(ctx, n, listed, opts.DryRun)
			}
			if feed.StopsPass(err) {
				offline = err
			}
			if err != nil {
				stats.PushFailed++
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), rel, err)
				continue
			}
			if hiddenID {
				stats.Unsynced++
				fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), rel)
				continue
			}
			if hiddenText {
				stats.Unsynced++
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), rel, errors.New(i18n.T(i18n.CliFeedHiddenText)))
				continue
			}
		}
		kept = append(kept, p)
	}
	fresh = kept
	createNewNotes(ctx, client, syncer, vault.ID, absTarget, fresh, opts.DryRun, &stats, stdout, stderr)

	// Pull remote notes that aren't on disk locally. Existing files were
	// handled (merged or pulled) by the pass above.
	for _, n := range notes {
		if _, ok := localByID[n.ID]; ok || twice[n.ID] {
			continue
		}
		if err := unreleased[n.ID]; err != nil {
			var file *feed.UnreadableError
			if errors.As(err, &file) {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), file.Path, err)
			}
			stats.PullFailed++
			continue
		}
		if err := assertSafeRelPath(n.Path); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncRefusePull), n.Path, n.ID, err)
			stats.PullFailed++
			continue
		}
		dest := filepath.Join(absTarget, filepath.Clean(n.Path))
		if !filesystem.Inside(absTarget, dest) {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncRefusePull), n.Path, n.ID, filesystem.ErrOutside)
			stats.PullFailed++
			continue
		}
		if opts.DryRun {
			stats.PullPlanned++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPullPlanned), relTo(absTarget, dest))
			continue
		}
		if _, err := os.Stat(dest); err == nil {
			// An unrelated local file sits at the path: never clobber.
			if taken := syncer.TakenError(dest); taken.NoAccess {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), n.Path, taken)
			} else {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncPullExists), n.Path)
			}
			stats.PullFailed++
			continue
		}
		snap, err := client.GetNoteSnapshot(ctx, vault.ID, n.ID)
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), n.Path, err)
			stats.PullFailed++
			continue
		}
		if !filesystem.Inside(absTarget, dest) { // the server took its time
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncRefusePull), n.Path, n.ID, filesystem.ErrOutside)
			stats.PullFailed++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrMkdir), filepath.Dir(dest), err)
			stats.PullFailed++
			continue
		}
		data := []byte(snap.Text) // a canvas is raw JSON
		if !filesystem.IsCanvas(dest) {
			// The server's header, every key. When it cannot be read the
			// note is left for the next sync: a file without its id would
			// be sent as a new note, and one with half its properties
			// would look complete.
			var fm []byte
			c, err := client.GetNoteContent(ctx, vault.ID, n.ID)
			if err == nil {
				// a header without title or dates gets the list's
				fm, err = filesystem.WithRow(c.Frontmatter, n.ID, n.Title, n.CreatedAt, n.UpdatedAt)
			}
			if err != nil {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), n.Path, err)
				stats.PullFailed++
				continue
			}
			data = filesystem.MarkdownBytes(fm, snap.Text)
		}
		if _, err := filesystem.WriteIfChanged(dest, data); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrWrite), dest, err)
			stats.PullFailed++
			continue
		}
		if err := syncer.Record(n.ID, dest, snap); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncBaseNotSaved), n.Path, err)
		}
		stats.Pulled++
		fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPulled), relTo(absTarget, dest))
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
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrFile), rel, err)
		},
	})
	if ferr != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrAttachments), ferr)
		fstats.Failed++
	}
	if !opts.DryRun {
		if err := fileBase.Save(); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncFileStateNotSaved), err)
		}
	}
	stats.Files = fstats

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
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncCacheNotSaved), err)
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
			return "", fmt.Errorf(i18n.T(i18n.CliErrResolvePathW), opts.Path, err)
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
	s, err := scanLocalNotesDetail(root, nil)
	return s.byID, len(s.noID), err
}

// localScan is what scanLocalNotesDetail found (absolute paths).
type localScan struct {
	byID    map[string]*domain.Note
	noID    []string // notes that carry no id
	outside []string // links out of the folder; not even read
	// twice holds the files of an id more than one has; byID has the first.
	twice    map[string][]string
	headerID map[string]bool // of those, the ones a header says
}

// scanLocalNotesDetail is scanLocalNotes with the rest of what it saw.
// fileID, when not nil, says the server id of a file (Syncer.FileID).
func scanLocalNotesDetail(root string, fileID func(string, *domain.Note) (string, bool)) (localScan, error) {
	s := localScan{byID: map[string]*domain.Note{}, twice: map[string][]string{}, headerID: map[string]bool{}}
	err := filesystem.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !filesystem.IsNoteFile(d.Name()) {
			return nil
		}
		link := d.Type()&os.ModeSymlink != 0
		if link || d.Type()&os.ModeIrregular != 0 { // or a Windows junction
			if !filesystem.Inside(root, p) {
				s.outside = append(s.outside, p)
				return nil
			}
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				return nil
			}
		}
		note, readErr := filesystem.ReadNote(p)
		if note != nil && filesystem.IsCanvas(p) {
			// canvas id = its book-relative path (`<slug>.canvas`)
			if rel, err := filepath.Rel(root, p); err == nil {
				note.ID = filepath.ToSlash(rel)
			}
		}
		known := false
		if note != nil && fileID != nil {
			note.ID, known = fileID(p, note)
		}
		if readErr != nil && note == nil {
			return fmt.Errorf(i18n.T(i18n.CliErrReadW), p, readErr)
		}
		if note == nil || note.ID == "" {
			s.noID = append(s.noID, p)
			return nil
		}
		first := s.byID[note.ID]
		if first == nil {
			s.byID[note.ID] = note
			return nil
		}
		if sameFile(first.Path, p) { // a link in the book and its note
			if !link {
				s.byID[note.ID] = note
			}
			return nil
		}
		if s.twice[note.ID] == nil {
			s.twice[note.ID] = []string{first.Path}
		}
		s.twice[note.ID] = append(s.twice[note.ID], p)
		s.headerID[note.ID] = s.headerID[note.ID] || known || filesystem.HasHeaderID(note) || filesystem.HasHeaderID(first)
		return nil
	})
	return s, err
}

// assertSafeRelPath rejects server-supplied paths that would escape the
// vault root (..) or be absolute. Mirrors the defensive check inside
// cmd_vault_clone.go's downloadNote — the server should never emit
// such paths, but don't trust the wire.
func assertSafeRelPath(p string) error {
	if p == "" {
		return errors.New(i18n.T(i18n.CliErrEmptyPath))
	}
	clean := filepath.Clean(p)
	if filepath.IsAbs(clean) {
		return fmt.Errorf(i18n.T(i18n.CliErrAbsPath), p)
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf(i18n.T(i18n.CliErrTraversal), p)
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
	Unsynced             int // notes no longer visible to this account (folder loss)
	Conflicts            int
	Pulled               int
	PullPlanned          int
	PullFailed           int
	SkippedNoID          int
	Files                bookclone.FileStats
	// The create path (§2.8): notes the server did not know.
	Created, CreatedExisting, CreateRefused, CreatePlanned int
}

func (s syncStats) Summary(dry bool) string {
	out := s.summary(dry)
	if s.Created+s.CreatedExisting+s.CreateRefused > 0 {
		out += fmt.Sprintf(i18n.T(i18n.SyncCreatedSum), s.Created, s.CreatedExisting, s.CreateRefused)
	}
	return out
}

func (s syncStats) summary(dry bool) string {
	if dry {
		out := fmt.Sprintf(i18n.T(i18n.CliSyncDryRun),
			s.PushPlanned, s.PullPlanned, s.PushSkippedUnknownID, s.SkippedNoID)
		if s.Files.Planned > 0 {
			out += fmt.Sprintf(i18n.T(i18n.CliSyncDryRunFiles), s.Files.Planned)
		}
		return out
	}
	out := fmt.Sprintf(i18n.T(i18n.CliSyncSummary),
		s.Pushed, s.Pulled, s.SkippedNoID, s.PushSkippedUnknownID, s.PushFailed, s.PullFailed)
	if s.Conflicts > 0 {
		out += fmt.Sprintf(i18n.T(i18n.CliSyncConflicts), s.Conflicts)
	}
	if f := s.Files; f.Downloaded+f.Uploaded+f.Conflicts+f.Failed > 0 {
		out += fmt.Sprintf(i18n.T(i18n.CliSyncFilesSummary), f.Downloaded, f.Uploaded, f.Failed)
		if f.Conflicts > 0 {
			out += fmt.Sprintf(i18n.T(i18n.CliSyncFileConflicts), f.Conflicts)
		}
	}
	return out
}

// createNewNotes sends the local notes the server does not know through
// the batch import (on_conflict=keep_both, idempotent per key) and records
// a sync base for each one that landed at its own path. Dry runs only list
// them.
func createNewNotes(ctx context.Context, client *account.Client, syncer *feed.Syncer, vaultID, root string,
	paths []string, dry bool, stats *syncStats, stdout, stderr io.Writer) {
	// A link is not a note of its own, as in `lumi books link`, and what it
	// leads to may not be meant for the server.
	paths = slices.DeleteFunc(paths, func(p string) bool {
		info, err := os.Lstat(p)
		link := err == nil && info.Mode()&os.ModeSymlink != 0
		if link {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncLinkNew), relTo(root, p))
		}
		return link || !filesystem.Inside(root, p)
	})
	if len(paths) == 0 {
		return
	}
	sort.Strings(paths)
	if dry {
		for _, p := range paths {
			stats.CreatePlanned++
			fmt.Fprintf(stdout, i18n.T(i18n.SyncCreatePlan), relTo(root, p))
		}
		return
	}
	var items []booklink.Item
	byKey := map[string]string{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), relTo(root, p), err)
			stats.PushFailed++
			continue
		}
		it := booklink.Item{Key: booklink.NewULID(), Path: filepath.ToSlash(relTo(root, p)), Content: string(data)}
		if info, err := os.Stat(p); err == nil {
			it.MTime = info.ModTime().UTC().Format(time.RFC3339)
		}
		items = append(items, it)
		byKey[it.Key] = p
	}
	fmt.Fprintf(stdout, i18n.T(i18n.SyncCreating), len(items))
	err := booklink.SendBatches(ctx, client, vaultID, booklink.NewULID(), "keep_both", false, items, linkSleep,
		func(_ []booklink.Item, resp *account.ImportResponse) error {
			for _, r := range resp.Results {
				abs := byKey[r.Key]
				rel := r.Path
				switch r.Status {
				case "created", "exists", "updated":
					if r.Status == "created" {
						stats.Created++
						fmt.Fprintf(stdout, i18n.T(i18n.SyncCreated), rel)
					} else {
						stats.CreatedExisting++
						fmt.Fprintf(stdout, i18n.T(i18n.SyncCreatedLine), rel)
					}
					if abs == "" || filepath.ToSlash(relTo(root, abs)) != r.Path {
						continue // a keep_both copy: the local file is not that note
					}
					local, _ := filesystem.ReadNote(abs)
					snap, err := client.GetNoteSnapshot(ctx, vaultID, r.NoteID)
					if local != nil && err == nil && strings.TrimSpace(snap.Text) == strings.TrimSpace(local.Content) {
						if filesystem.HasHeaderID(local) {
							syncer.TakeID(abs, local.ID, r.NoteID)
						}
						if err := syncer.Record(r.NoteID, abs, snap); err != nil {
							fmt.Fprintf(stderr, i18n.T(i18n.CliSyncBaseNotSaved), r.Path, err)
						}
					}
				default:
					stats.CreateRefused++
					fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), r.Path, r.Status+" "+r.Error)
				}
			}
			return nil
		})
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.SyncCreateErr), err)
		stats.PushFailed++
	}
}
