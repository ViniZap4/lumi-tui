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
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
)

// syncOpts captures parsed flags + positional args for `lumi vault sync`.
type syncOpts struct {
	Server string
	Slug   string
	Path   string // optional; defaults to the registered vault path or ./<slug>
	DryRun bool
	// NewCanvases are files, relative to the folder, that the person says are new
	// canvases (feed.ErrCanvasWaits).
	NewCanvases []string
	// NewNotes: the person says that the files a sync listed and left here are
	// new notes (BookCache.MarksLost, BookCache.Restored).
	NewNotes bool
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
		case "--new-canvas":
			if i+1 >= len(args) || args[i+1] == "" {
				return opts, errors.New(i18n.T(i18n.CliErrNewCanvasNeedsValue))
			}
			opts.NewCanvases = append(opts.NewCanvases, args[i+1])
			i += 2
			continue
		case "--dry-run":
			opts.DryRun = true
			i++
			continue
		case "--new-notes":
			opts.NewNotes = true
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
	stdout, stderr = termsafe.Writer(stdout), termsafe.Writer(stderr) // errors name files too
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
	keptBy := (&books.Registry{}).KeptBy
	if st, err := openBooks(); err == nil {
		keptBy = st.Registry.KeptBy
	}
	if err := keptBy(absTarget); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrCreate), absTarget, err)
		return 1
	}

	syncer, saveCache := newBookSyncer(client, opts.Server, vault.ID, absTarget)
	head, headKnown := syncer.ServerHead(ctx) // before the list, which then is not older
	notes, err := client.ListAllNotes(ctx, vault.ID)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrListNotes), err)
		return 1
	}
	remoteByID := make(map[string]account.RemoteNote, len(notes))
	for _, n := range notes {
		remoteByID[n.ID] = n
	}

	if !opts.DryRun { // which changes nothing, not even what this device knows
		defer saveCache(stderr)
	}
	if headKnown && syncer.WentBack(head) {
		if opts.DryRun {
			syncer.SaveCache = nil
		}
		if err := syncer.MarkRestored(notes); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncCacheNotSaved), err)
			return 1
		}
	}

	unreleased := syncer.ResumeListed(notes, opts.DryRun) // hidden before, shown again
	syncer.RefreshMarks(true)
	syncer.AdoptHeaderIDs(ctx, true)
	for _, n := range notes {
		syncer.AdoptCanvas(n)
	}
	stats := syncStats{}
	for _, n := range notes {
		if opts.DryRun {
			break
		}
		over, err := syncer.TakeOver(ctx, n)
		if over.Copy != "" {
			stats.Conflicts++
			key := i18n.EntSyncTakenOver
			if over.Same {
				key = i18n.EntSyncHeaderKept
			}
			fmt.Fprintf(stdout, i18n.T(key), termsafe.Name(n.Path), termsafe.Name(over.Copy))
		}
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), termsafe.Name(n.Path), err)
			stats.PullFailed++
			if feed.StopsPass(err) {
				break
			}
		}
	}

	scan, err := scanLocalNotesDetail(absTarget, syncer.FileID)
	localByID, noID := scan.byID, scan.noID
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrScan), err)
		return 1
	}

	for _, p := range scan.outside {
		fmt.Fprintf(stderr, i18n.T(i18n.CliSyncLinkOutside), termsafe.Name(relTo(absTarget, p)), filesystem.ErrOutside)
	}
	// A canvas in a folder that no one here knows may be one that got another id
	// and moved: never a new one before the server was asked.
	var waiting error // of one that nobody can say yet
	said := map[string]bool{}
	saidNew := func(p string) bool {
		for _, c := range opts.NewCanvases {
			at := c
			if !filepath.IsAbs(at) {
				at = filepath.Join(absTarget, filepath.FromSlash(at))
			}
			if filesystem.IsCanvas(p) && sameFile(at, p) {
				said[c] = true
				return true
			}
		}
		return false
	}
	noID = slices.DeleteFunc(noID, func(p string) bool {
		if !filesystem.IsCanvas(p) || attachments.IsConflictCopy(filepath.ToSlash(p)) {
			return false
		}
		id, how, c, err := syncer.SettleCanvas(ctx, p, opts.DryRun)
		if errors.Is(err, feed.ErrCanvasWaits) && saidNew(p) {
			if !opts.DryRun {
				_ = syncer.NewCanvas(p, "")
			}
			return false
		}
		switch {
		case errors.Is(err, feed.ErrCanvasWaits):
			stats.PushFailed++
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncCanvasWaits), termsafe.Name(relTo(absTarget, p)), err, feed.NewCanvasCommand(opts.Server, opts.Slug, absTarget, relTo(absTarget, p)))
		case err != nil:
			waiting = err
			stats.PushFailed++
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(relTo(absTarget, p)), err)
		case how == feed.SettledUnsynced:
			stats.Unsynced++
			fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), termsafe.Name(relTo(absTarget, p)))
		case how == feed.SettledConflict:
			stats.Conflicts++
			fmt.Fprintf(stdout, i18n.T(i18n.EntSyncRekeyBoth), termsafe.Name(relTo(absTarget, p)), termsafe.Name(c.Path), termsafe.Name(c.Copy))
		case how == feed.SettledRekeyed:
			n, _ := filesystem.ReadNote(p)
			if n != nil && !opts.DryRun {
				n.ID, localByID[id] = id, n
			}
		default:
			return false
		}
		return true
	})
	// Files that say the same id: which one is the note is the person's call.
	twice := map[string]bool{}
	sameID := func(id string, paths ...string) {
		var names []string
		for _, p := range paths {
			names = append(names, termsafe.Name(relTo(absTarget, p)))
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
		settled := false
	ask:
		for range 8 { // a new id may have got another one, or be hidden by now
			if _, ok := remoteByID[sid]; ok || !syncer.Known(sid) || syncer.IsUnsynced(sid) {
				break
			}
			// The list can miss a live note: ask before doing anything to it.
			err := offline
			var n *account.RemoteNote
			if err == nil {
				n, err = syncer.StillThere(ctx, sid)
			}
			if feed.StopsPass(err) {
				offline = err
			}
			if errors.Is(err, feed.ErrCanvasWaits) {
				if saidNew(local.Path) {
					if !opts.DryRun {
						err = syncer.NewCanvas(local.Path, sid)
					}
					if opts.DryRun || err == nil {
						break // not listed, so a new one
					}
				}
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncCanvasWaits), termsafe.Name(relTo(absTarget, local.Path)), err, feed.NewCanvasCommand(opts.Server, opts.Slug, absTarget, relTo(absTarget, local.Path)))
				stats.PushFailed++
				settled = true
				break
			}
			if err != nil {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(relTo(absTarget, local.Path)), err)
				stats.PushFailed++
				settled = true
				break
			}
			if n != nil {
				remoteByID[sid] = *n
				break
			}
			if opts.DryRun {
				break
			}
			newID, how, c := syncer.SettleMissing(ctx, sid, local.Path)
			switch how {
			case feed.SettledRekeyed:
				sid = newID
			case feed.SettledConflict:
				stats.Conflicts++
				fmt.Fprintf(stdout, i18n.T(i18n.EntSyncRekeyBoth), termsafe.Name(relTo(absTarget, local.Path)), termsafe.Name(c.Path), termsafe.Name(c.Copy))
				settled = true
				break ask
			default:
				break ask
			}
		}
		if settled {
			delete(localByID, id)
			continue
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
	for _, c := range opts.NewCanvases {
		if !said[c] {
			stats.PushFailed++
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncNoCanvasWaits), termsafe.Name(c))
		}
	}
	ids := sortedKeys(localByID)
	for _, id := range ids {
		local := localByID[id]
		rel := relTo(absTarget, local.Path)
		_, listed := remoteByID[id]
		if syncer.IsUnsynced(id) && (listed || !syncer.IsNewer(id, local)) {
			// The server no longer shows this note to this account
			// (SPEC-ENTERPRISE §8.8): never push it, never re-create it.
			syncer.Found(id, local.Path)
			stats.Unsynced++
			fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), termsafe.Name(rel))
			continue
		}
		if !listed {
			fresh = append(fresh, local.Path)
			continue
		}
		if opts.DryRun {
			if syncer.Unsent(id, local) {
				stats.PushPlanned++
				fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPushPlanned), termsafe.Name(rel))
			}
			continue
		}
		// 3-way merge against the stored base (CRDT protocol §7.1/§7.2):
		// concurrent remote edits survive; with no usable base and both
		// sides changed, both versions are kept.
		res, err := syncer.SyncNote(ctx, local.Path)
		if errors.Is(err, feed.ErrNoteUnsynced) {
			stats.Unsynced++
			fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), termsafe.Name(rel))
			continue
		}
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(rel), err)
			stats.PushFailed++
			continue
		}
		switch res.Outcome {
		case feed.PushMerged:
			stats.Pushed++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPushed), termsafe.Name(rel))
		case feed.PushPulled:
			stats.Pulled++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPulled), termsafe.Name(rel))
		case feed.PushConflict:
			stats.Conflicts++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncConflict), termsafe.Name(rel))
			if res.Lineage {
				fmt.Fprintf(stderr,
					i18n.T(i18n.CliSyncConflictEpoch),
					termsafe.Name(rel), termsafe.Name(res.Copies()))
				continue
			}
			fmt.Fprintf(stderr,
				i18n.T(i18n.CliSyncConflictBoth),
				termsafe.Name(rel), termsafe.Name(rel), termsafe.Name(res.Copies()))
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
	broken := map[string]bool{} // notes a file here still names, unreadable
	kept := fresh[:0]
	var left []string // of notes a restored server does not have
	for _, p := range fresh {
		rel := relTo(absTarget, p)
		if attachments.IsConflictCopy(filepath.ToSlash(p)) {
			continue
		}
		if filesystem.IsCanvas(p) && slices.ContainsFunc(notes, func(n account.RemoteNote) bool {
			return !syncer.Known(n.ID) && assertSafeRelPath(n.Path) == nil && sameFile(p, filepath.Join(absTarget, filepath.Clean(n.Path)))
		}) {
			continue // the server has a canvas here that AdoptCanvas refused: told below, not sent as a new one
		}
		if hidden[filepath.ToSlash(rel)] {
			// The file of a note this account no longer sees, whose header
			// does not say its id any more: not a new note.
			if n, _ := filesystem.ReadNote(p); n == nil || !filesystem.HasHeaderID(n) {
				stats.Unsynced++
				fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), termsafe.Name(rel))
				continue
			}
		}
		if synced[filepath.ToSlash(rel)] {
			// A synced note whose header has a slip: its id cannot be read,
			// which does not make it a new one.
			if n, _ := filesystem.ReadNote(p); n != nil && n.HadFrontmatter && n.ID != "" && !filesystem.HasHeaderID(n) {
				stats.PushFailed++
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(rel), errors.New(i18n.T(i18n.CliFeedUnreadable)))
				continue
			}
		}
		if n, _ := filesystem.ReadNote(p); n != nil {
			if id := syncer.LeftBehind(p, n); id != "" {
				if !opts.NewNotes {
					left = append(left, rel)
					continue
				}
				if !opts.DryRun {
					if err := syncer.AsNew(id); err != nil {
						stats.PushFailed++
						fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(rel), err)
						continue
					}
				}
			}
			listed := func(id string) bool { _, ok := remoteByID[id]; return ok }
			// The same slip in a file that was moved too: the id its text
			// still shows says which note it is.
			switch id := syncer.BrokenID(p, n); {
			case id == "":
			case syncer.IsUnsynced(id):
				broken[id] = true
				stats.Unsynced++
				fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), termsafe.Name(rel))
				continue
			case syncer.Known(id) || listed(id):
				broken[id] = true
				stats.PushFailed++
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(rel), errors.New(i18n.T(i18n.CliFeedUnreadable)))
				continue
			}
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
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(rel), err)
				continue
			}
			if hiddenID {
				stats.Unsynced++
				fmt.Fprintf(stdout, i18n.T(i18n.EntSyncUnsynced), termsafe.Name(rel))
				continue
			}
			// An old id of a note: maybe that note itself, written back where it
			// was before it moved to a restricted folder.
			if id, own := syncer.AliasOf(p, n); id != "" && (listed(id) || syncer.Known(id)) {
				if own == "" {
					own = remoteByID[id].Path
				}
				stats.PushFailed++
				if _, err := os.Lstat(filepath.Join(absTarget, filepath.FromSlash(own))); own == "" || err != nil {
					fmt.Fprintf(stderr, i18n.T(i18n.CliSyncOldIDGone), termsafe.Name(rel), n.ID)
				} else {
					fmt.Fprintf(stderr, i18n.T(i18n.CliSyncOldID), termsafe.Name(rel), n.ID, termsafe.Name(own))
				}
				continue
			}
			if hiddenText {
				stats.Unsynced++
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(rel), errors.New(i18n.T(i18n.CliFeedHiddenText)))
				continue
			}
		}
		kept = append(kept, p)
	}
	fresh = kept
	if len(left) > 0 {
		fmt.Fprint(stderr, i18n.T(i18n.CliSyncRestored))
		for _, rel := range left {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncMarksLostFile), termsafe.Name(rel))
		}
		stats.CreateRefused += len(left)
	}
	if opts.NewNotes {
		syncer.Cache.MarksLost = false
	}
	if syncer.Cache.MarksLost && len(fresh) > 0 {
		// What this device knew of the notes this account no longer sees may be
		// gone: any of these may be the file of one. Nobody may be reading this (a
		// scheduled sync), so they wait until the person says that they are new.
		fmt.Fprint(stderr, i18n.T(i18n.CliSyncMarksLost))
		for _, p := range fresh {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncMarksLostFile), termsafe.Name(relTo(absTarget, p)))
		}
		stats.CreateRefused += len(fresh)
		fresh = nil
	}
	if headKnown {
		syncer.Cache.Head = head // before what is made now
	}
	createNewNotes(ctx, client, syncer, vault.ID, absTarget, fresh, opts.DryRun, &stats, stdout, stderr)

	// Pull remote notes that aren't on disk locally. Existing files were
	// handled (merged or pulled) by the pass above.
	for _, n := range notes {
		// broken: a second file would have the same id
		if _, ok := localByID[n.ID]; ok || twice[n.ID] || broken[n.ID] {
			continue
		}
		if err := unreleased[n.ID]; err != nil {
			var file *feed.UnreadableError
			if errors.As(err, &file) {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(file.Path), err)
			}
			stats.PullFailed++
			continue
		}
		if err := assertSafeRelPath(n.Path); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncRefusePull), termsafe.Name(n.Path), n.ID, err)
			stats.PullFailed++
			continue
		}
		if waiting != nil && filesystem.IsCanvas(n.Path) && !syncer.Known(n.ID) {
			// It may be the one that waits, moved: with a second file here, the
			// first would be sent as a new canvas next time.
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), termsafe.Name(n.Path), waiting)
			stats.PullFailed++
			continue
		}
		dest := filepath.Join(absTarget, filepath.Clean(n.Path))
		if !filesystem.Inside(absTarget, dest) {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncRefusePull), termsafe.Name(n.Path), n.ID, filesystem.ErrOutside)
			stats.PullFailed++
			continue
		}
		if opts.DryRun {
			stats.PullPlanned++
			fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPullPlanned), termsafe.Name(relTo(absTarget, dest)))
			continue
		}
		if _, err := os.Stat(dest); err == nil {
			// An unrelated local file sits at the path: never clobber.
			if taken := syncer.TakenBy(n, dest); taken.NoAccess || taken.NotYet {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), termsafe.Name(n.Path), taken)
			} else {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncPullExists), termsafe.Name(n.Path))
			}
			stats.PullFailed++
			continue
		}
		snap, err := client.GetNoteSnapshot(ctx, vault.ID, n.ID)
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), termsafe.Name(n.Path), err)
			stats.PullFailed++
			continue
		}
		if !filesystem.Inside(absTarget, dest) { // the server took its time
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncRefusePull), termsafe.Name(n.Path), n.ID, filesystem.ErrOutside)
			stats.PullFailed++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrMkdir), termsafe.Name(filepath.Dir(dest)), err)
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
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPull), termsafe.Name(n.Path), err)
				stats.PullFailed++
				continue
			}
			data = filesystem.MarkdownBytes(fm, snap.Text)
		}
		if _, err := filesystem.WriteIfChanged(dest, data); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrWrite), termsafe.Name(dest), err)
			stats.PullFailed++
			continue
		}
		if err := syncer.Record(n.ID, dest, snap); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncBaseNotSaved), termsafe.Name(n.Path), err)
		}
		stats.Pulled++
		fmt.Fprintf(stdout, i18n.T(i18n.CliSyncPulled), termsafe.Name(relTo(absTarget, dest)))
	}

	if headKnown {
		syncer.Synced(notes, head)
	}

	// Attachments (SPEC.md "Files"): download, upload, skip by sha256.
	fileBase := loadFileBase(opts.Server, vault.ID)
	fstats, ferr := bookclone.SyncFiles(ctx, bookclone.FileOptions{
		API: client, VaultID: vault.ID, Root: absTarget,
		Upload: true, DryRun: opts.DryRun, Base: fileBase.Files,
		Line: func(action, rel string) {
			if action != "" {
				fmt.Fprintf(stdout, "  %-29s %s\n", "file "+action, termsafe.Name(rel))
			}
		},
		Warn: func(rel string, err error) {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrFile), termsafe.Name(rel), err)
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
	if stats.PushFailed+stats.PullFailed+stats.CreateRefused+stats.Files.Failed > 0 {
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

// importRefusal says why the server did not take a file.
func importRefusal(r account.ImportResult) string {
	if r.Error == "id_retired" {
		return i18n.T(i18n.CliSyncRetired)
	}
	return r.Status + " " + r.Error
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
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncLinkNew), termsafe.Name(relTo(root, p)))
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
			fmt.Fprintf(stdout, i18n.T(i18n.SyncCreatePlan), termsafe.Name(relTo(root, p)))
		}
		return
	}
	var items []booklink.Item
	byKey := map[string]string{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(relTo(root, p)), err)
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
			syncer.Cache.Head = max(syncer.Cache.Head, resp.VaultHead)
			for _, r := range resp.Results {
				abs := byKey[r.Key]
				rel := r.Path
				switch r.Status {
				case "created", "exists", "updated":
					if r.Status == "created" {
						stats.Created++
						fmt.Fprintf(stdout, i18n.T(i18n.SyncCreated), termsafe.Name(rel))
					} else {
						stats.CreatedExisting++
						fmt.Fprintf(stdout, i18n.T(i18n.SyncCreatedLine), termsafe.Name(rel))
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
						syncer.Resume(r.NoteID) // a new note may get the id of a hidden one
						if err := syncer.Record(r.NoteID, abs, snap); err != nil {
							fmt.Fprintf(stderr, i18n.T(i18n.CliSyncBaseNotSaved), termsafe.Name(r.Path), err)
						}
					}
					var ae *account.APIError
					if errors.As(err, &ae) && ae.Status == 400 && ae.Code == "invalid_note_id" && strings.Contains(r.NoteID, "/") {
						// this server gives a canvas in a folder an id it cannot open
						fmt.Fprintf(stderr, i18n.T(i18n.CliSyncCanvasFirst), termsafe.Name(rel))
					}
				default:
					stats.CreateRefused++
					fmt.Fprintf(stderr, i18n.T(i18n.CliSyncErrPush), termsafe.Name(r.Path), importRefusal(r))
				}
			}
			return nil
		})
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.SyncCreateErr), err)
		stats.PushFailed++
	}
}
