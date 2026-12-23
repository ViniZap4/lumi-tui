package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/bookclone"
	"github.com/vinizap/lumi/tui-client/booklink"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
)

// Swapped by tests.
var (
	linkStdin       io.Reader        = os.Stdin
	linkInteractive                  = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
	linkSleep       booklink.Sleeper = booklink.RealSleep
	linkAfterBatch  func(n int) error
	linkCacheDir    = feed.CacheDir
)

type linkRun struct {
	o                booksLinkOpts
	out, say, stderr io.Writer
	in               *bufio.Reader
	interactive      bool
	st               *books.Store
	abs, server      string
	acc              *account.Account
	client           *account.Client
	ctx              context.Context
}

func (r *linkRun) ask(prompt string) string {
	fmt.Fprint(r.say, prompt)
	line, _ := r.in.ReadString('\n')
	return strings.ToLower(strings.TrimSpace(line))
}

func yes(s string) bool {
	return s == "s" || s == "sim" || s == "y" || s == "yes"
}

// runBooksLinkUpload is `lumi books link <dir> --server <url> --create|--into`
// (SPEC-LIVROS-SERVIDORES §2): scan, disclose, upload with a resumable job,
// bind, seed the sync bases and report.
func runBooksLinkUpload(o booksLinkOpts, stdout, stderr io.Writer) int {
	r := &linkRun{o: o, out: stdout, say: stdout, stderr: stderr, ctx: context.Background()}
	if o.JSON {
		r.say = stderr
	}
	r.say, stderr = termsafe.Writer(r.say), termsafe.Writer(stderr) // errors name files too
	r.stderr = stderr
	r.in = bufio.NewReader(linkStdin)
	r.interactive = linkInteractive()
	st, code := loadBooks(r.say, stderr)
	if code != 0 {
		return code
	}
	r.st = st
	reg := st.Registry

	// The folder: a directory, or a registered book with a folder.
	if info, err := os.Stat(books.ExpandHome(o.Target)); err == nil && info.IsDir() {
		r.abs, _ = filepath.Abs(books.ExpandHome(o.Target))
	} else if b := reg.Find(o.Target); b != nil && b.AbsPath() != "" {
		r.abs = b.AbsPath()
	} else {
		fmt.Fprintf(stderr, i18n.T(i18n.LinkErrNotDir), o.Target)
		return 1
	}
	if err := reg.KeptBy(r.abs); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	book := reg.ByPath(r.abs)

	// An earlier job for this folder.
	cacheDir, _ := linkCacheDir()
	var job *booklink.Job
	if book != nil {
		for _, p := range []string{booklink.CachePath(cacheDir, book.ID), booklink.InBookPath(r.abs)} {
			j, err := booklink.LoadJob(p)
			if errors.Is(err, booklink.ErrNoJob) {
				continue
			}
			if err != nil {
				fmt.Fprintf(stderr, i18n.T(i18n.LinkErrJob), err)
				return 1
			}
			job = j
			break
		}
	}
	past := job // what it sent stays sent, finished or not
	if job != nil && !o.Resume {
		if job.Unfinished() {
			fmt.Fprintf(stderr, i18n.T(i18n.LinkErrJobPending), job.Path())
			return 2
		}
		job = nil
	}
	if job == nil && o.Resume {
		fmt.Fprintf(stderr, i18n.T(i18n.LinkErrNoJob), r.abs)
		return 1
	}

	// Server and account (local reads only).
	server := o.Server
	acctName := o.Account
	if job != nil {
		server = job.Server
		if acctName == "" {
			acctName = job.Account
		}
	}
	var err error
	if r.server, err = account.NormalizeServerURL(server); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 64
	}
	if !account.IsInsecureAllowed(r.server) {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrPlainHTTP), r.server)
		return 1
	}
	acc, code := lookupAccount(r.server, acctName, stderr)
	if code != 0 {
		return code
	}
	if acc.IsExpired() {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrTokenExpired), r.server, r.server)
		return 1
	}
	r.acc = acc
	if r.client, err = account.NewClient(r.server); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	r.client.SetToken(acc.Token)

	// Manifest: no network.
	man, err := booklink.Scan(r.abs, booklink.ScanOpts{})
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.LinkErrScan), err)
		return 1
	}
	if past != nil && past.Server == r.server {
		man.CopiesSent = past.CopiesSent(r.abs)
		man.Copies = max(0, man.Copies-man.CopiesSent)
	}
	if job != nil {
		job.Resumed++
		if n := job.Refresh(man); n > 0 {
			job.DryRunDone = false // edited files go through the merge rules again
		}
		man = &booklink.Manifest{Entries: job.Files, Copies: man.Copies, CopiesSent: man.CopiesSent}
	}
	totals := man.Totals()
	if totals.Count() == 0 {
		if job != nil && !job.Unfinished() && !o.DryRun {
			// all it had left was not to be sent: it ends here, or the next
			// link would ask to go on with it
			if err := os.Remove(job.Path()); err != nil && !os.IsNotExist(err) {
				fmt.Fprintf(stderr, i18n.T(i18n.LinkErrJob), err)
				return 1
			}
		}
		fmt.Fprint(stderr, i18n.T(i18n.LinkErrEmpty))
		return 1
	}

	// Merge target (read-only calls: vault list, members).
	mode := booklink.ModeCreate
	var target *account.RemoteVault
	var members []string
	switch {
	case job != nil:
		mode = job.Mode
	case o.Into != "":
		mode = booklink.ModeMerge
	}
	if mode == booklink.ModeMerge && (job == nil || job.VaultID() == "") {
		want := o.Into
		if job != nil {
			want = job.VaultID()
		}
		ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
		vaults, err := r.client.ListVaults(ctx)
		cancel()
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrListVaults), err)
			return 1
		}
		if target = matchVault(vaults, want, nil); target == nil {
			fmt.Fprintf(stderr, i18n.T(i18n.LinkErrVaultNotFound), want, r.server)
			return 1
		}
		if target.CanEdit != nil && !*target.CanEdit {
			fmt.Fprintf(stderr, i18n.T(i18n.LinkErrReadOnlyVault), target.Name)
			return 1
		}
		if ms, err := r.client.ListMembers(r.ctx, target.ID); err == nil {
			for _, m := range ms {
				members = append(members, m.Username)
			}
		}
	}

	// Disclosure (§3.4): nothing is written anywhere before this passes.
	accepted := job != nil && job.Accepted
	if !accepted {
		if code := r.disclose(book, totals, man, members); code != 0 {
			return code
		}
	} else {
		r.sayCopies(man)
	}

	name := o.Name
	if job != nil && job.Name != "" {
		name = job.Name
	}
	if name == "" {
		name = filepath.Base(r.abs)
	}
	if target != nil && o.Name == "" {
		name = target.Name
	}

	if o.DryRun {
		return r.dryRun(mode, name, man, totals, target)
	}

	// Sensitive hints: optional exclusion (interactive only).
	if !accepted && len(totals.Sensitive) > 0 && r.interactive && !o.Yes {
		if yes(r.ask(i18n.T(i18n.LinkAskExclude))) {
			skip := map[string]bool{}
			for _, e := range totals.Sensitive {
				skip[e.Path] = true
			}
			for i := range man.Entries {
				if skip[man.Entries[i].Path] && man.Entries[i].State == booklink.StatePending {
					man.Entries[i].State, man.Entries[i].Err = booklink.StateSkipped, booklink.ReasonExcluded
				}
			}
		}
	}
	if job == nil {
		r.writeIDs(man)
		totals = man.Totals() // the ids just written changed the sizes
	}

	// The book: register the folder, remember the accepted disclosure.
	reg = r.st.Registry
	if book == nil {
		nb, err := reg.Add(books.Book{ID: mustNewID(), Name: name, Kind: books.KindLocal, Path: books.EncodeHome(r.abs)})
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.LinkErrBook), err)
			return 1
		}
		book = nb
	}
	bookID := book.ID
	if book.IsBound() && book.VaultID != "" && (target == nil || !strings.EqualFold(book.VaultID, target.ID)) &&
		(job == nil || !strings.EqualFold(book.VaultID, job.VaultID())) {
		fmt.Fprintf(stderr, i18n.T(i18n.LinkErrBoundElsewhere), book.Name, bookBinding(*book))
		return 1
	}
	if !accepted {
		book.Disclosure = &books.Disclosure{Server: r.server, At: time.Now().UTC().Truncate(time.Second),
			Files: totals.Count(), Bytes: totals.Bytes}
	}
	bind := func(v account.RemoteVault) {
		b := reg.Get(bookID)
		b.Kind, b.ServerURL, b.Account = books.KindBound, r.server, acc.Username
		b.VaultID, b.Name = strings.ToLower(v.ID), v.Name
	}
	if target != nil {
		bind(*target)
	}
	if code := saveBooks(r.st, stderr); code != 0 {
		return code
	}

	// The job file.
	if job == nil {
		path := booklink.CachePath(cacheDir, bookID)
		if o.JobInBook {
			path = booklink.InBookPath(r.abs)
		}
		job = booklink.NewJob(path, r.server, acc.Username, mode, name, man)
		job.BookID = bookID
		if target != nil {
			job.SetVault(target.ID)
		}
	}
	job.Accepted = true
	if err := job.Save(); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.LinkErrJob), err)
		return 1
	}
	if job.Resumed > 0 {
		fmt.Fprintf(r.say, i18n.T(i18n.LinkResuming), job.Job, job.Remaining())
	}

	// Server limits (a read; the disclosure is accepted by now).
	if info, err := r.client.Info(r.ctx); err == nil {
		(&booklink.Manifest{Entries: job.Files}).ApplyFileLimit(info.MaxFileMB)
	}

	hooks := booklink.Hooks{Root: r.abs, Sleep: linkSleep, AfterBatch: linkAfterBatch,
		OnVault: func(v *account.RemoteVault) error {
			bind(*v)
			fmt.Fprintf(r.say, i18n.T(i18n.LinkCreated), v.Name)
			return r.st.Save()
		},
		Progress: func(p booklink.Progress) {
			if p.NotesTotal > 0 {
				fmt.Fprintf(r.say, i18n.T(i18n.LinkProgressNote), p.NotesDone, p.NotesTotal, p.BytesSent)
			} else if p.FilesTotal > 0 {
				fmt.Fprintf(r.say, i18n.T(i18n.LinkProgressFile), p.FilesDone, p.FilesTotal)
			}
		},
	}
	if r.interactive && !o.Yes {
		hooks.Resolve = r.resolve
	}
	if err := booklink.Run(r.ctx, r.client, job, hooks); err != nil {
		if booklink.IsAuth(err) {
			fmt.Fprintf(stderr, i18n.T(i18n.LinkErrNeedsLogin), r.server, r.abs)
		} else {
			fmt.Fprintf(stderr, i18n.T(i18n.LinkErrInterrupted), err, job.Path())
		}
		return 1
	}
	return r.finish(job, name)
}

// sayCopies says where the folder's conflict copies are.
func (r *linkRun) sayCopies(man *booklink.Manifest) {
	if man.Copies > 0 {
		fmt.Fprintf(r.say, i18n.T(i18n.LinkDiscCopies), man.Copies)
	}
	if man.CopiesSent > 0 {
		fmt.Fprintf(r.say, i18n.T(i18n.LinkDiscCopiesSent), man.CopiesSent)
	}
}

// disclose prints §3.4 and asks for acceptance (unless --yes).
func (r *linkRun) disclose(book *books.Book, t booklink.Totals, man *booklink.Manifest, members []string) int {
	w := r.say
	needs := true
	var prev *books.Disclosure
	if book != nil && book.Disclosure != nil {
		prev = book.Disclosure
		needs = booklink.NeedsDisclosure(true, prev.Server == r.server, prev.Files, prev.Bytes, t, nil)
	}
	fmt.Fprint(w, i18n.T(i18n.LinkDiscTitle))
	fmt.Fprintf(w, i18n.T(i18n.LinkDiscDest), books.Host(r.server), r.server, r.acc.Username)
	if len(members) > 0 {
		fmt.Fprintf(w, i18n.T(i18n.LinkDiscMembers), strings.Join(members, ", "))
	}
	fmt.Fprintf(w, i18n.T(i18n.LinkDiscCounts), t.Notes, t.Canvases, t.Files, t.Bytes)
	if t.Skipped > 0 {
		fmt.Fprintf(w, i18n.T(i18n.LinkDiscSkipped), t.Skipped)
	}
	r.sayCopies(man)
	if len(t.Largest) > 0 {
		fmt.Fprint(w, i18n.T(i18n.LinkDiscLargest))
		for _, e := range t.Largest {
			fmt.Fprintf(w, "    %10d  %s\n", e.Size, termsafe.Name(e.Path))
		}
	}
	fmt.Fprint(w, i18n.T(i18n.LinkDiscSends))
	fmt.Fprint(w, i18n.T(i18n.LinkDiscNotSent))
	if len(t.Sensitive) > 0 {
		fmt.Fprintf(w, i18n.T(i18n.LinkDiscSensitive), len(t.Sensitive))
		for _, e := range t.Sensitive {
			fmt.Fprintf(w, "    %s\n", termsafe.Name(e.Path))
		}
	}
	if !needs {
		fmt.Fprintf(w, i18n.T(i18n.LinkDiscAccepted), prev.At.Format("2006-01-02"))
		return 0
	}
	if prev != nil && prev.Server == r.server {
		fmt.Fprint(w, i18n.T(i18n.LinkDiscGrown))
	}
	if r.o.Yes {
		return 0
	}
	if !r.interactive {
		fmt.Fprint(r.stderr, i18n.T(i18n.LinkErrNoConfirm))
		return 2
	}
	if !yes(r.ask(i18n.T(i18n.LinkAskSend))) {
		fmt.Fprint(w, i18n.T(i18n.LinkDeclined))
		return 3
	}
	return 0
}

// dryRun reports what an upload would do, writing nothing on the server.
func (r *linkRun) dryRun(mode, name string, man *booklink.Manifest, t booklink.Totals, target *account.RemoteVault) int {
	if mode == booklink.ModeCreate || target == nil {
		if r.o.JSON {
			r.printJSON(map[string]any{"dry_run": true, "mode": mode, "name": name,
				"notes": t.Notes + t.Canvases, "files": t.Files, "bytes": t.Bytes})
		} else {
			fmt.Fprintf(r.say, i18n.T(i18n.LinkDryCreate), name, t.Notes+t.Canvases, t.Files, t.Bytes)
		}
		return 0
	}
	j := booklink.NewJob("", r.server, r.acc.Username, mode, name, man)
	j.SetVault(target.ID)
	if err := booklink.CollectConflicts(r.ctx, r.client, j, booklink.Hooks{Root: r.abs, Sleep: linkSleep}); err != nil {
		fmt.Fprintf(r.stderr, i18n.T(i18n.LinkErrJob), err)
		return 1
	}
	conflicts, fresh := 0, 0
	var probs []booklink.Problem
	for _, e := range j.Files {
		if e.State == booklink.StateConflict {
			conflicts++
			probs = append(probs, booklink.Problem{Path: e.Path, State: e.State, Reason: conflictLabel(e.Conflict)})
		} else if e.IsNote() {
			fresh++
		}
	}
	if r.o.JSON {
		r.printJSON(map[string]any{"dry_run": true, "mode": mode, "notes": fresh, "conflicts": conflicts, "problems": probs})
		return 0
	}
	fmt.Fprintf(r.say, i18n.T(i18n.LinkDryMerge), fresh, conflicts)
	for _, p := range probs {
		fmt.Fprintf(r.say, i18n.T(i18n.LinkRepProblem), p.State, termsafe.Name(p.Path), p.Reason)
	}
	return 0
}

func conflictLabel(c *booklink.Conflict) string {
	if c == nil {
		return ""
	}
	if c.OtherPath != "" {
		return c.Kind + ": " + c.OtherPath
	}
	return c.Kind
}

// writeIDs offers to put the id the server will derive into notes that
// carry none (decision 6: ask once per job, default yes).
func (r *linkRun) writeIDs(man *booklink.Manifest) {
	if r.o.NoWriteIDs {
		return
	}
	var idx []int
	seen := map[string]bool{}
	for i := range man.Entries {
		e := &man.Entries[i]
		if e.State == booklink.StatePending && e.Kind == booklink.KindNote {
			seen[e.NoteID] = true
		}
	}
	taken := map[string]bool{}
	for i := range man.Entries {
		e := &man.Entries[i]
		if e.State != booklink.StatePending || e.Kind != booklink.KindNote {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.abs, filepath.FromSlash(e.Path)))
		if err != nil || booklink.HasFrontmatterID(string(data)) {
			taken[e.NoteID] = true
			continue
		}
		idx = append(idx, i)
	}
	// Two files that derive the same id: only the first gets it written;
	// the server settles the other as a conflict.
	var todo []int
	for _, i := range idx {
		if id := man.Entries[i].NoteID; !taken[id] {
			taken[id] = true
			todo = append(todo, i)
		}
	}
	if len(todo) == 0 {
		return
	}
	if r.interactive && !r.o.Yes {
		if ans := r.ask(fmt.Sprintf(i18n.T(i18n.LinkAskWriteIDs), len(todo))); ans != "" && !yes(ans) {
			return
		}
	}
	n := 0
	for _, i := range todo {
		e := &man.Entries[i]
		p := filepath.Join(r.abs, filepath.FromSlash(e.Path))
		info, err := os.Stat(p)
		data, rerr := os.ReadFile(p)
		if err != nil || rerr != nil {
			continue
		}
		out := booklink.WithID(string(data), e.NoteID)
		if os.WriteFile(p, []byte(out), info.Mode().Perm()) != nil {
			continue
		}
		e.SHA256, e.Size = sha256Hex([]byte(out)), int64(len(out))
		n++
	}
	if n > 0 {
		fmt.Fprintf(r.say, i18n.T(i18n.LinkIDsWritten), n)
	}
}

// resolve asks, per conflict, what to keep (owner decision 1).
func (r *linkRun) resolve(cs []*booklink.Entry) error {
	rest := ""
	for _, e := range cs {
		if rest != "" {
			e.Resolution = rest
			continue
		}
		other := ""
		if e.Conflict != nil {
			other = e.Conflict.OtherPath
			if other == "" {
				other = e.Conflict.OtherNoteID
			}
		}
		kind := ""
		if e.Conflict != nil {
			kind = e.Conflict.Kind
		}
		fmt.Fprintf(r.say, i18n.T(i18n.LinkConflictItem), kind, termsafe.Name(e.Path), termsafe.Name(other))
		raw := strings.TrimSpace(r.askRaw(i18n.T(i18n.LinkAskConflict)))
		all := strings.HasSuffix(raw, "!")
		raw = strings.TrimSuffix(raw, "!")
		if raw != "" && raw == strings.ToUpper(raw) && raw != strings.ToLower(raw) {
			all = true
		}
		c := conflictChoice(strings.ToLower(raw))
		e.Resolution = c
		if all {
			rest = c
		}
	}
	return nil
}

func (r *linkRun) askRaw(prompt string) string {
	fmt.Fprint(r.say, prompt)
	line, _ := r.in.ReadString('\n')
	return strings.TrimSpace(line)
}

func conflictChoice(s string) string {
	switch s {
	case "l", "local":
		return booklink.KeepLocal
	case "s", "server", "servidor":
		return booklink.KeepServer
	case "p", "k", "skip", "pular":
		return booklink.Skip
	default: // b, a, both, ambos, empty
		return booklink.KeepBoth
	}
}

// finish runs the post-upload steps (keep-server pulls, sync bases) and
// prints the report.
func (r *linkRun) finish(job *booklink.Job, name string) int {
	vault := job.VaultID()
	reg := r.st.Registry
	if fresh, err := books.Open(); err == nil {
		reg = fresh.Registry
	}
	syncer, save := bookclone.SyncerFor(r.client, r.server, vault, r.abs, reg)
	syncer.Cache.MirrorFormat = feed.MirrorFormat
	missed := 0
	for i := range job.Files {
		e := &job.Files[i]
		if e.State == booklink.StateSkipped && e.Err == booklink.ReasonKeepServer && e.Conflict != nil {
			if r.takeServer(e, vault) {
				// without a snapshot there is no base: the first sync finds one
				if snap, err := r.client.GetNoteSnapshot(r.ctx, vault, e.Conflict.OtherNoteID); err == nil {
					_ = syncer.Record(e.Conflict.OtherNoteID, filepath.Join(r.abs, filepath.FromSlash(e.Path)), snap)
				}
			}
			continue
		}
		if !e.IsNote() || (e.State != booklink.StateSent && e.State != booklink.StateExists) || e.ServerID == "" {
			continue
		}
		if e.Resolved == booklink.KeepBoth && e.ServerPath != "" && e.ServerPath != e.Path {
			if !r.settleKeepBoth(e, vault, syncer) {
				missed++
			}
			continue
		}
		if (e.ServerPath != "" && e.ServerPath != e.Path) || e.Resolved == booklink.KeepBoth {
			continue
		}
		abs := filepath.Join(r.abs, filepath.FromSlash(e.Path))
		local, _ := filesystem.ReadNote(abs)
		snap, err := r.client.GetNoteSnapshot(r.ctx, vault, e.ServerID)
		if local == nil || err != nil || strings.TrimSpace(snap.Text) != strings.TrimSpace(local.Content) {
			missed++
			continue
		}
		if err := syncer.Record(e.ServerID, abs, snap); err != nil {
			missed++
		}
	}
	if err := save(); err != nil {
		fmt.Fprintf(r.stderr, i18n.T(i18n.CliSyncCacheNotSaved), err)
	}
	fb := bookclone.LoadFileBase(r.server, vault, reg)
	for _, e := range job.Files {
		if e.Kind == booklink.KindFile && (e.State == booklink.StateSent || e.State == booklink.StateExists) {
			fb.Files[e.Path] = e.SHA256
		}
	}
	_ = fb.Save()
	if missed > 0 {
		fmt.Fprintf(r.say, i18n.T(i18n.LinkSeedMissed), missed)
	}
	r.sendSettings(job, vault)

	rep := booklink.BuildReport(job)
	if r.o.JSON {
		r.printJSON(struct {
			booklink.Report
			Book    string `json:"book"`
			Account string `json:"account"`
			Folder  string `json:"folder"`
			JobFile string `json:"job_file"`
		}{rep, name, r.acc.Username, r.abs, job.Path()})
	} else {
		r.printReport(rep, name, job)
	}
	if rep.Incomplete {
		return 2
	}
	return 0
}

// sendSettings carries the folder's .lumi/book.yaml to the vault
// (LUMI-248): `.lumi/` is never part of the upload manifest, so without
// this a linked book lost its templates, folder rules, task statuses,
// projects model, issue registries and folder styles. Only a create job
// sends them; a merge into an existing vault keeps that book's settings.
// Best effort: a failure is reported, the link itself stands.
func (r *linkRun) sendSettings(job *booklink.Job, vault string) {
	body, keys, err := booklink.SettingsPatch(r.abs)
	if err == nil && body == nil {
		return
	}
	switch {
	case err != nil:
		fmt.Fprintf(r.say, i18n.T(i18n.LinkSettingsFail), err)
	case job.Mode != booklink.ModeCreate:
		fmt.Fprint(r.say, i18n.T(i18n.LinkSettingsKept))
	default:
		if err := r.client.PatchBookSettings(r.ctx, vault, body); err != nil {
			fmt.Fprintf(r.say, i18n.T(i18n.LinkSettingsFail), err)
			return
		}
		fmt.Fprintf(r.say, i18n.T(i18n.LinkSettingsSent), strings.Join(keys, ", "))
	}
}

// settleKeepBoth makes the folder match what keep_both left on the server
// (SPEC-LIVROS-SERVIDORES §2.5): the server keeps its own note at the
// conflicting path and holds the local text as a new note at
// "<stem> (importado).md". The local file moves to that path (never
// deleted, content intact) and takes that note's id; the server's original
// is pulled into the freed path. Both are recorded as synced, so the first
// sync neither conflicts nor writes a .conflict- copy. When the folder
// does not allow it (the copy's path is taken locally) nothing is moved
// and the caller counts the entry as not seeded.
func (r *linkRun) settleKeepBoth(e *booklink.Entry, vault string, syncer *feed.Syncer) bool {
	src := filepath.Join(r.abs, filepath.FromSlash(e.Path))
	dest := filepath.Join(r.abs, filepath.FromSlash(e.ServerPath))
	if rel, err := filepath.Rel(r.abs, dest); err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	if _, err := os.Lstat(dest); err == nil {
		return false
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return false
	}
	snap, err := r.client.GetNoteSnapshot(r.ctx, vault, e.ServerID)
	if err != nil {
		return false
	}
	text := string(data)
	if !strings.HasSuffix(e.Path, ".canvas") {
		text = booklink.SetID(text, e.ServerID)
	}
	if !filesystem.Inside(r.abs, src) || !filesystem.Inside(r.abs, dest) {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return false
	}
	if err := os.WriteFile(dest, []byte(text), 0o644); err != nil {
		return false
	}
	local, _ := filesystem.ReadNote(dest)
	if local == nil || strings.TrimSpace(snap.Text) != strings.TrimSpace(local.Content) {
		_ = os.Remove(dest) // the original is untouched
		return false
	}
	if err := os.Remove(src); err != nil {
		_ = os.Remove(dest)
		return false
	}
	if syncer.Record(e.ServerID, dest, snap) != nil {
		return false
	}
	fmt.Fprintf(r.say, i18n.T(i18n.LinkKeepBothMoved), termsafe.Name(e.Path), termsafe.Name(e.ServerPath))
	if e.Conflict == nil || e.Conflict.OtherNoteID == "" {
		return true // the next sync pulls the server's note into the free path
	}
	rn := account.RemoteNote{ID: e.Conflict.OtherNoteID, Path: e.Conflict.OtherPath}
	if _, wrote, err := bookclone.DownloadNote(r.ctx, r.client, vault, rn, r.abs, false); err == nil && wrote {
		if s2, err := r.client.GetNoteSnapshot(r.ctx, vault, rn.ID); err == nil {
			_ = syncer.Record(rn.ID, filepath.Join(r.abs, filepath.FromSlash(rn.Path)), s2)
		}
	}
	return true
}

// takeServer replaces the local file with the server's text, keeping the
// local one under .lumi/replaced/ (nothing is ever lost).
func (r *linkRun) takeServer(e *booklink.Entry, vault string) bool {
	src := filepath.Join(r.abs, filepath.FromSlash(e.Path))
	backup := filepath.Join(r.abs, ".lumi", "replaced", time.Now().UTC().Format("20060102T150405Z"), filepath.FromSlash(e.Path))
	if data, err := os.ReadFile(src); err == nil {
		if os.MkdirAll(filepath.Dir(backup), 0o700) != nil || os.WriteFile(backup, data, 0o600) != nil {
			return false
		}
	}
	rn := account.RemoteNote{ID: e.Conflict.OtherNoteID, Path: e.Path}
	if _, _, err := bookclone.DownloadNote(r.ctx, r.client, vault, rn, r.abs, true); err != nil {
		fmt.Fprintf(r.stderr, i18n.T(i18n.CliErrorV), err)
		return false
	}
	fmt.Fprintf(r.say, i18n.T(i18n.LinkKeepServer), termsafe.Name(e.Path), termsafe.Name(relTo(r.abs, backup)))
	return true
}

func (r *linkRun) printJSON(v any) {
	enc := json.NewEncoder(r.out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func (r *linkRun) printReport(rep booklink.Report, name string, job *booklink.Job) {
	w := r.say
	title := i18n.LinkRepTitleDone
	if rep.Incomplete {
		title = i18n.LinkRepTitleInc
	}
	fmt.Fprintf(w, i18n.T(title), name, r.acc.Username, books.Host(r.server), rep.Vault)
	fmt.Fprintf(w, i18n.T(i18n.LinkRepFiles), rep.Notes, rep.Canvases, rep.Files)
	c := rep.Counts
	fmt.Fprintf(w, i18n.T(i18n.LinkRepCounts), c["sent"], c["exists"], c["conflict"], c["skipped"], c["failed"], c["pending"])
	fmt.Fprintf(w, i18n.T(i18n.LinkRepBytes), rep.Bytes, rep.Elapsed)
	if len(rep.Epochs) == 2 {
		fmt.Fprintf(w, i18n.T(i18n.LinkRepEpochs), rep.Epochs[0], rep.Epochs[1])
	}
	if len(rep.Problems) > 0 {
		fmt.Fprint(w, i18n.T(i18n.LinkRepProblems))
		for _, p := range rep.Problems {
			why := p.Reason
			if p.Resolution != "" && why == "" {
				why = p.Resolution
			}
			if why == "id_retired" {
				why = i18n.T(i18n.CliSyncRetired)
			}
			fmt.Fprintf(w, i18n.T(i18n.LinkRepProblem), p.State, termsafe.Name(p.Path), why)
			if p.CopyPath != "" {
				fmt.Fprintf(w, i18n.T(i18n.LinkRepCopy), termsafe.Name(p.CopyPath))
			}
		}
	}
	n := 0
	for _, b := range r.st.Registry.Books {
		if b.Path != "" && books.SameDir(b.AbsPath(), r.abs) {
			n++
		}
	}
	if n > 1 {
		fmt.Fprint(w, i18n.T(i18n.LinkRepDupEntry))
	}
	if rep.Incomplete {
		fmt.Fprintf(w, i18n.T(i18n.LinkRepResume), r.abs)
	}
	fmt.Fprintf(w, i18n.T(i18n.LinkRepJobFile), job.Path())
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
