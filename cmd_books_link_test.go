package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/bookclone"
	"github.com/vinizap/lumi/tui-client/booklink"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/fakeimport"
)

const mergeVault = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"

// linkEnv isolates HOME/XDG, starts the fake server, signs in, and pins
// the prompt plumbing. interactive input is fed through the returned func.
func linkEnv(t *testing.T) (home string, srv *fakeimport.Server, input func(string)) {
	t.Helper()
	withLang(t, i18n.En)
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	srv = fakeimport.New()
	t.Cleanup(srv.Close)
	seedAccount(t, srv.URL)
	oldIn, oldTTY, oldSleep, oldAfter := linkStdin, linkInteractive, linkSleep, linkAfterBatch
	linkInteractive = func() bool { return false }
	linkSleep = func(context.Context, time.Duration) error { return nil }
	linkStdin = strings.NewReader("")
	linkAfterBatch = nil
	// Crash points and backoff counts are defined for a serial sender; the
	// parallel sender is covered in package booklink.
	oldConc := booklink.Concurrency
	booklink.Concurrency = 1
	t.Cleanup(func() { booklink.Concurrency = oldConc })
	t.Cleanup(func() { linkStdin, linkInteractive, linkSleep, linkAfterBatch = oldIn, oldTTY, oldSleep, oldAfter })
	return home, srv, func(s string) {
		linkStdin = strings.NewReader(s)
		linkInteractive = func() bool { return true }
	}
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sampleBook(t *testing.T, home string) string {
	t.Helper()
	dir := filepath.Join(home, "diario")
	writeFile(t, dir, "a.md", "---\nid: a\ntitle: A\n---\n\nbody a\n")
	writeFile(t, dir, "sub/b.md", "plain note without id\n")
	writeFile(t, dir, "img.png", "PNGDATA")
	writeFile(t, dir, ".obsidian/app.md", "ignored\n")
	writeFile(t, dir, ".git/HEAD", "ref\n")
	writeFile(t, dir, "notes.txt", "unsupported attachment\n")
	return dir
}

func link(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := runBooksCmd(append([]string{"link"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

func TestBooksLinkCreateUploadsAndBinds(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := sampleBook(t, home)
	code, out, errs := link(t, dir, "--server", srv.URL, "--create", "--name", "Diário", "--yes")
	if code != 0 {
		t.Fatalf("exit %d\nout %s\nerr %s", code, out, errs)
	}
	if got := strings.Join(srv.Paths(), ","); got != "a.md,sub/b.md" {
		t.Fatalf("server notes %q (hidden dirs must not leave the device)", got)
	}
	if _, ok := srv.File("img.png"); !ok {
		t.Fatal("attachment not uploaded")
	}
	if _, ok := srv.File("notes.txt"); ok {
		t.Fatal("unsupported file uploaded")
	}
	// b.md had no id: the derived one was written locally, then uploaded.
	if b, _ := os.ReadFile(filepath.Join(dir, "sub", "b.md")); !strings.HasPrefix(string(b), "---\nid: sub-b\n---\n") {
		t.Fatalf("id not written:\n%s", b)
	}
	if n := srv.ByPath("sub/b.md"); n == nil || !strings.Contains(n.Raw, "id: sub-b") {
		t.Fatalf("server note %+v", n)
	}
	// books.yaml: the folder is the bound copy, with the accepted disclosure.
	reg := loadTestBooks(t)
	if len(reg.Books) != 1 {
		t.Fatalf("books %+v", reg.Books)
	}
	b := reg.Books[0]
	if !b.IsBound() || b.VaultID != "11111111-2222-4333-8444-555555555555" || b.Name != "Diário" || b.Account != "alice" ||
		b.Disclosure == nil || b.Disclosure.Server != srv.URL || b.Disclosure.Files != 3 || b.Disclosure.Bytes == 0 {
		t.Fatalf("book %+v disclosure %+v", b, b.Disclosure)
	}
	// Job file in the cache dir, 0600, with every file accounted for.
	cache, _ := feed.CacheDir()
	jp := booklink.CachePath(cache, b.ID)
	if info, err := os.Stat(jp); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("job file: %v %v", info, err)
	}
	job, err := booklink.LoadJob(jp)
	if err != nil || job.Unfinished() || len(job.Files) != 3 {
		t.Fatalf("job %+v err %v", job, err)
	}
	// Bases were seeded, so the next sync is 3-way, never blind.
	for _, id := range []string{"a", "sub-b"} {
		if _, ok := feed.BasesFor(cache, b.ID).Load(id); !ok {
			t.Errorf("no sync base for %s", id)
		}
	}
	if !strings.Contains(out, "linked to alice@") {
		t.Fatalf("report: %s", out)
	}
}

func TestBooksLinkDisclosureGatesTheNetwork(t *testing.T) {
	home, srv, input := linkEnv(t)
	dir := sampleBook(t, home)

	// Non-interactive without --yes: refused, nothing sent, nothing written.
	code, _, errs := link(t, dir, "--server", srv.URL, "--create")
	if code != 2 || !strings.Contains(errs, "needs confirmation") {
		t.Fatalf("exit %d err %s", code, errs)
	}
	// Interactive "no": nothing sent either.
	input("n\n")
	code, out, _ := link(t, dir, "--server", srv.URL, "--create")
	if code != 3 || !strings.Contains(out, "Nothing was uploaded") {
		t.Fatalf("decline: exit %d out %s", code, out)
	}
	if reqs := srv.Requests(); len(reqs) != 0 {
		t.Fatalf("network used before acceptance: %v", reqs)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "lumi", "books.yaml")); err == nil {
		t.Fatal("books.yaml written for a declined upload")
	}
	// The notice says what leaves the device.
	input("n\n")
	_, out, _ = link(t, dir, "--server", srv.URL, "--create")
	for _, want := range []string{"Upload this book", "Everyone with access", "frontmatter", "Does not leave", "2 note(s)"} {
		if !strings.Contains(out, want) {
			t.Errorf("disclosure missing %q:\n%s", want, out)
		}
	}
	// Merge: only reads happen before acceptance (vault list, members).
	srv.AddVault(mergeVault, "Shared")
	input("n\n")
	if code, _, _ = link(t, dir, "--server", srv.URL, "--into", "shared"); code != 3 {
		t.Fatalf("merge decline exit %d", code)
	}
	if srv.Writes() != 0 {
		t.Fatalf("writes before acceptance: %v", srv.Requests())
	}
	// A disclosure accepted once is not asked again for an unchanged book.
	input("y\n")
	if code, _, errs = link(t, dir, "--server", srv.URL, "--into", "shared"); code != 0 {
		t.Fatalf("accept exit %d %s", code, errs)
	}
	linkInteractive = func() bool { return false }
	before := len(srv.Requests())
	code, out, errs = link(t, dir, "--server", srv.URL, "--into", "shared")
	if code != 0 || !strings.Contains(out, "already accepted") || len(srv.Requests()) == before {
		t.Fatalf("second link: exit %d out %s err %s", code, out, errs)
	}
}

func TestBooksLinkMergeConflictsPerChoice(t *testing.T) {
	home, srv, input := linkEnv(t)
	dir := filepath.Join(home, "merge")
	writeFile(t, dir, "a.md", "---\nid: a\n---\n\nlocal a\n")     // id conflict -> keep local
	writeFile(t, dir, "c.md", "---\nid: c\n---\n\nlocal c\n")     // path conflict -> keep server
	writeFile(t, dir, "d.md", "---\nid: d\n---\n\nlocal d\n")     // id conflict -> skip
	writeFile(t, dir, "e.md", "---\nid: e\n---\n\nsame e\n")      // identical -> exists
	writeFile(t, dir, "f.md", "---\nid: f\n---\n\nbrand new f\n") // new
	srv.AddVault(mergeVault, "Shared")
	srv.AddNote("a.md", "---\nid: a\n---\n\nserver a\n")
	srv.AddNote("c.md", "---\nid: c2\n---\n\nserver c\n")
	srv.AddNote("d.md", "---\nid: d\n---\n\nserver d\n")
	srv.AddNote("e.md", "---\nid: e\n---\n\nsame e\n")

	input("y\nl\ns\np\n") // disclosure, then a.md, c.md, d.md
	code, out, errs := link(t, dir, "--server", srv.URL, "--into", "shared")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if n := srv.Note("a"); n == nil || !strings.Contains(n.Body, "local a") {
		t.Fatalf("keep local did not overwrite: %+v", n)
	}
	if n := srv.Note("d"); n == nil || !strings.Contains(n.Body, "server d") || srv.ByPath("d (importado).md") != nil {
		t.Fatalf("skip touched the server: %+v", n)
	}
	if srv.Note("f") == nil {
		t.Fatal("new note not created")
	}
	// keep server: the local file now holds the server text; ours is saved.
	if b, _ := os.ReadFile(filepath.Join(dir, "c.md")); !strings.Contains(string(b), "server c") {
		t.Fatalf("local c.md = %s", b)
	}
	saved, _ := filepath.Glob(filepath.Join(dir, ".lumi", "replaced", "*", "c.md"))
	if len(saved) != 1 {
		t.Fatalf("backup of the local version: %v", saved)
	}
	if b, _ := os.ReadFile(saved[0]); !strings.Contains(string(b), "local c") {
		t.Fatalf("backup content %s", b)
	}
	if !strings.Contains(out, "Conflict (id): a.md") || !strings.Contains(out, "Conflict (path): c.md") {
		t.Fatalf("conflicts not listed:\n%s", out)
	}
	if reg := loadTestBooks(t); !reg.Books[0].IsBound() || reg.Books[0].VaultID != mergeVault {
		t.Fatalf("not bound: %+v", reg.Books)
	}
}

func TestBooksLinkYesUsesKeepBothAndAppliesToAll(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := filepath.Join(home, "m2")
	writeFile(t, dir, "a.md", "---\nid: a\n---\n\nlocal a\n")
	srv.AddVault(mergeVault, "Shared")
	srv.AddNote("a.md", "---\nid: a\n---\n\nserver a\n")
	if code, out, errs := link(t, dir, "--server", srv.URL, "--into", "shared", "--yes"); code != 0 {
		t.Fatalf("exit %d %s %s", code, out, errs)
	}
	if srv.ByPath("a (importado).md") == nil || !strings.Contains(srv.Note("a").Body, "server a") {
		t.Fatalf("keep_both expected: %v", srv.Paths())
	}

	// "apply to all remaining": one answer ("L") settles every conflict.
	home2 := filepath.Join(home, "m3")
	writeFile(t, home2, "x.md", "---\nid: x\n---\n\nlocal x\n")
	writeFile(t, home2, "y.md", "---\nid: y\n---\n\nlocal y\n")
	srv.AddNote("x.md", "---\nid: x\n---\n\nserver x\n")
	srv.AddNote("y.md", "---\nid: y\n---\n\nserver y\n")
	_, _, input := func() (string, *fakeimport.Server, func(string)) {
		return "", nil, func(s string) { linkStdin = strings.NewReader(s); linkInteractive = func() bool { return true } }
	}()
	input("y\nL\n")
	if code, out, errs := link(t, home2, "--server", srv.URL, "--into", "shared"); code != 0 {
		t.Fatalf("exit %d %s %s", code, out, errs)
	}
	if !strings.Contains(srv.Note("x").Body, "local x") || !strings.Contains(srv.Note("y").Body, "local y") {
		t.Fatal("apply-to-all keep local failed")
	}
}

func TestBooksLinkResumesAfterACrash(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := filepath.Join(home, "big")
	for i := 0; i < 150; i++ {
		writeFile(t, dir, fmt.Sprintf("n%03d.md", i), fmt.Sprintf("---\nid: n%03d\n---\n\nbody %d\n", i, i))
	}
	linkAfterBatch = func(n int) error {
		if n == 1 {
			return errors.New("killed")
		}
		return nil
	}
	code, _, errs := link(t, dir, "--server", srv.URL, "--create", "--name", "Big", "--yes")
	if code != 1 || !strings.Contains(errs, "--resume") {
		t.Fatalf("crash exit %d %s", code, errs)
	}
	reg := loadTestBooks(t)
	cache, _ := feed.CacheDir()
	job, err := booklink.LoadJob(booklink.CachePath(cache, reg.Books[0].ID))
	if err != nil || job.Remaining() != 50 || !job.Unfinished() {
		t.Fatalf("job after crash: remaining=%d err=%v", job.Remaining(), err)
	}
	// A second plain link refuses to start over.
	if code, _, errs = link(t, dir, "--server", srv.URL, "--create", "--yes"); code != 2 || !strings.Contains(errs, "unfinished upload") {
		t.Fatalf("restart guard: %d %s", code, errs)
	}
	linkAfterBatch = nil
	code, out, errs := link(t, dir, "--resume")
	if code != 0 {
		t.Fatalf("resume exit %d\n%s\n%s", code, out, errs)
	}
	if len(srv.Paths()) != 150 {
		t.Fatalf("server has %d notes", len(srv.Paths()))
	}
	if len(srv.Batches) != 2 || len(srv.Batches[0]) != 100 || len(srv.Batches[1]) != 50 {
		t.Fatalf("batches %d: no note may be sent twice", len(srv.Batches))
	}
	if !strings.Contains(out, "Resuming job") {
		t.Fatalf("resume banner missing:\n%s", out)
	}
}

func TestBooksLinkRetriesAndNeedsLogin(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := sampleBook(t, home)
	srv.FailImport = []int{503, 429}
	var slept []time.Duration
	linkSleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
	if code, out, errs := link(t, dir, "--server", srv.URL, "--create", "--yes"); code != 0 {
		t.Fatalf("exit %d %s %s", code, out, errs)
	}
	if len(slept) != 2 || slept[0] != time.Second {
		t.Fatalf("backoff %v (Retry-After must be honoured)", slept)
	}

	// An expired session pauses the job with "Sign-in needed".
	dir2 := filepath.Join(home, "second")
	for i := 0; i < 120; i++ {
		writeFile(t, dir2, fmt.Sprintf("n%03d.md", i), fmt.Sprintf("---\nid: s%03d\n---\n\nx\n", i))
	}
	linkAfterBatch = func(n int) error { srv.Unauthorized = true; return nil }
	code, _, errs := link(t, dir2, "--server", srv.URL, "--create", "--name", "Two", "--yes")
	if code != 1 || !strings.Contains(errs, "Sign-in needed") {
		t.Fatalf("exit %d %s", code, errs)
	}
}

func TestBooksLinkJSONReport(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := sampleBook(t, home)
	code, out, errs := link(t, dir, "--server", srv.URL, "--create", "--yes", "--json", "--job-in-book")
	if code != 0 {
		t.Fatalf("exit %d %s", code, errs)
	}
	var rep struct {
		Mode     string         `json:"mode"`
		VaultID  string         `json:"vault_id"`
		Notes    int            `json:"notes"`
		Files    int            `json:"files"`
		Counts   map[string]int `json:"counts"`
		Problems []any          `json:"problems"`
		Epochs   []string       `json:"epoch_range"`
		JobFile  string         `json:"job_file"`
		Account  string         `json:"account"`
		Complete bool           `json:"incomplete"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, out)
	}
	if rep.Mode != "create" || rep.VaultID == "" || rep.Notes != 2 || rep.Files != 1 || rep.Counts["sent"] != 3 ||
		len(rep.Epochs) != 2 || rep.Account != "alice" || rep.Complete {
		t.Fatalf("report %+v", rep)
	}
	if !strings.HasSuffix(rep.JobFile, filepath.Join(".lumi", "link.json")) {
		t.Fatalf("job file %s (--job-in-book)", rep.JobFile)
	}
	if !strings.Contains(errs, "Upload this book") {
		t.Fatalf("human text must go to stderr under --json: %s", errs)
	}
	// The in-book job file is not itself uploaded or listed.
	for _, p := range srv.Paths() {
		if strings.Contains(p, ".lumi") {
			t.Fatalf("uploaded %s", p)
		}
	}
}

func TestBooksLinkDryRunWritesNothing(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := filepath.Join(home, "dry")
	writeFile(t, dir, "a.md", "---\nid: a\n---\n\nlocal\n")
	writeFile(t, dir, "b.md", "---\nid: b\n---\n\nnew\n")
	srv.AddVault(mergeVault, "Shared")
	srv.AddNote("a.md", "---\nid: a\n---\n\nserver\n")
	code, out, errs := link(t, dir, "--server", srv.URL, "--into", "shared", "--dry-run", "--yes")
	if code != 0 || !strings.Contains(out, "1 conflict(s)") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if srv.Writes() != 0 {
		t.Fatalf("a dry run wrote: %v", srv.Requests())
	}
	if len(srv.Paths()) != 1 {
		t.Fatalf("server changed: %v", srv.Paths())
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "lumi", "books.yaml")); err == nil {
		t.Fatal("a dry run registered the book")
	}
}

func TestBooksLinkFlagErrors(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := sampleBook(t, home)
	if code, _, errs := link(t, dir, "--server", srv.URL, "--create", "--into", "x"); code != 64 || !strings.Contains(errs, "mutually exclusive") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, errs := link(t, dir, "--create"); code != 64 || !strings.Contains(errs, "--server") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, _ := link(t, dir, "--resume"); code != 1 {
		t.Fatalf("resume without a job: %d", code)
	}
	// An unbound existing folder keeps the legacy "bind only" behaviour.
	if code, _, errs := link(t, dir, "--name", "Local"); code != 0 {
		t.Fatalf("legacy link: %d %s", code, errs)
	}
	var _ = books.KindLocal
}

// After keep_both the folder mirrors the server (local text at the
// "(importado)" path, the server's note at the original path) and the
// first sync of every file is a no-op: no .conflict- copy, nothing lost.
func TestBooksLinkKeepBothThenSyncMakesNoConflictCopy(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := filepath.Join(home, "kb")
	writeFile(t, dir, "a.md", "---\nid: a\n---\n\nlocal a\n")
	srv.AddVault(mergeVault, "Shared")
	srv.AddNote("a.md", "---\nid: a\n---\n\nserver a\n")
	if code, out, errs := link(t, dir, "--server", srv.URL, "--into", "shared", "--yes"); code != 0 {
		t.Fatalf("exit %d %s %s", code, out, errs)
	}
	mine, err := os.ReadFile(filepath.Join(dir, "a (importado).md"))
	if err != nil || !strings.Contains(string(mine), "local a") {
		t.Fatalf("local text lost: %v %s", err, mine)
	}
	theirs, err := os.ReadFile(filepath.Join(dir, "a.md"))
	if err != nil || !strings.Contains(string(theirs), "server a") {
		t.Fatalf("server note not pulled: %v %s", err, theirs)
	}

	client, _ := account.NewClient(srv.URL)
	client.SetToken("tok")
	reg := loadTestBooks(t)
	syncer, _ := bookclone.SyncerFor(client, srv.URL, mergeVault, dir, reg)
	for _, f := range []string{"a.md", "a (importado).md"} {
		if res, err := syncer.SyncNote(context.Background(), filepath.Join(dir, f)); err != nil {
			t.Fatalf("sync %s: %v", f, err)
		} else if res.Outcome == feed.PushConflict {
			t.Fatalf("sync %s conflicted: %+v", f, res)
		}
	}
	if copies, _ := filepath.Glob(filepath.Join(dir, "*.conflict-*")); len(copies) != 0 {
		t.Fatalf("conflict copies: %v", copies)
	}
	if n := srv.Note("a"); n == nil || !strings.Contains(n.Body, "server a") {
		t.Fatalf("server note changed: %+v", n)
	}
}

// LUMI-248: .lumi/ never travels in the upload manifest, so linking used
// to leave the new vault with default settings. A create now PATCHes the
// folder's book.yaml (minus issues.seq and keys the server does not take).
func TestBooksLinkCreateSendsBookSettings(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := sampleBook(t, home)
	writeFile(t, dir, ".lumi/book.yaml", "projects:\n  model: 2\n  overview: true\nissues:\n  prefix: LUMI\n  seq: 247\n  labels:\n    - {id: ui}\n"+
		"issue_types:\n  - {id: bug, name: Bug, level: 2, extra: x}\ntemplates:\n  folder: Modelos\nunknown_section: 1\n")
	code, out, errs := link(t, dir, "--server", srv.URL, "--create", "--name", "Diário", "--yes")
	if code != 0 {
		t.Fatalf("exit %d\nout %s\nerr %s", code, out, errs)
	}
	got, _ := json.Marshal(srv.Settings)
	want := `{"issue_types":[{"id":"bug","level":2,"name":"Bug"}],"issues":{"prefix":"LUMI"},"projects":{"model":2,"overview":true},"templates":{"folder":"Modelos"}}`
	if string(got) != want {
		t.Fatalf("settings patch\n got %s\nwant %s", got, want)
	}
	if !strings.Contains(out, "Book settings sent") {
		t.Fatalf("report: %s", out)
	}
	if paths := strings.Join(srv.Paths(), ","); strings.Contains(paths, ".lumi") {
		t.Fatalf(".lumi uploaded as notes: %s", paths)
	}
}

// A merge into an existing vault keeps that book's settings.
func TestBooksLinkMergeKeepsServerSettings(t *testing.T) {
	home, srv, _ := linkEnv(t)
	srv.AddVault(mergeVault, "Equipe")
	dir := sampleBook(t, home)
	writeFile(t, dir, ".lumi/book.yaml", "templates:\n  folder: Modelos\n")
	code, out, errs := link(t, dir, "--server", srv.URL, "--into", mergeVault, "--yes")
	if code != 0 {
		t.Fatalf("exit %d\nout %s\nerr %s", code, out, errs)
	}
	if srv.Settings != nil {
		t.Fatalf("merge patched settings: %v", srv.Settings)
	}
	if !strings.Contains(out, "server book keeps its own") {
		t.Fatalf("report: %s", out)
	}
}

// The copy lumi keeps when two versions collide stays on this device, notes
// and canvases like attachments, and the person is told how many.
func TestBooksLinkLeavesConflictCopies(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := sampleBook(t, home)
	copies := []string{"a.conflict-20261222-010203.md", "sub/mapa.conflict-20261222-010203.canvas", "img.conflict-20261222-010203.png"}
	for _, f := range copies {
		writeFile(t, dir, f, "{}\n")
	}
	writeFile(t, dir, "z.conflict-plano.md", "a name somebody chose\n")
	code, out, errs := link(t, dir, "--server", srv.URL, "--create", "--name", "Diário", "--yes")
	if code != 0 {
		t.Fatalf("exit %d\nout %s\nerr %s", code, out, errs)
	}
	if got := strings.Join(srv.Paths(), ","); got != "a.md,sub/b.md,z.conflict-plano.md" {
		t.Fatalf("server notes %q", got)
	}
	if !strings.Contains(out, "on this device only: 3 conflict") {
		t.Fatalf("not told:\n%s", out)
	}
	for _, f := range copies {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
}

// oldCopies gives the finished job of dir the conflict copies an older lumi
// listed, and writes them.
func oldCopies(t *testing.T, dir string, states map[string]booklink.State) *booklink.Job {
	t.Helper()
	cache, _ := feed.CacheDir()
	job, err := booklink.LoadJob(booklink.CachePath(cache, loadTestBooks(t).Books[0].ID))
	if err != nil || job.Unfinished() {
		t.Fatalf("setup: %v", err)
	}
	for p, st := range states {
		writeFile(t, dir, p, "mine\n")
		job.Files = append(job.Files, booklink.Entry{Path: p, Kind: booklink.KindNote, Key: booklink.NewULID(), State: st})
	}
	if err := job.Save(); err != nil {
		t.Fatal(err)
	}
	return job
}

// Copies an older lumi sent are not said to stay on this device only.
func TestBooksLinkTellsTheConflictCopiesAlreadySent(t *testing.T) {
	home, srv, _ := linkEnv(t)
	dir := sampleBook(t, home)
	if code, out, errs := link(t, dir, "--server", srv.URL, "--create", "--yes"); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	oldCopies(t, dir, map[string]booklink.State{
		"a.conflict-20261222-010203.md": booklink.StateSent,
		"a.conflict-20261222-010204.md": booklink.StateExists,
		"a.conflict-20261222-010205.md": booklink.StateSkipped,
	})
	writeFile(t, dir, "a.conflict-20261222-010206.md", "later\n")
	_, out, errs := link(t, dir, "--server", srv.URL, "--create", "--dry-run", "--yes")
	if !strings.Contains(out, "on this device only: 2 conflict") || !strings.Contains(out, "earlier version of lumi: 2 conflict") {
		t.Fatalf("out %s\nerr %s", out, errs)
	}
}

// All an unfinished job had left was a conflict copy, which stays here now: the
// job ends, with or without a report, and does not ask to be resumed for ever.
func TestBooksLinkEndsAJobWithOnlyConflictCopiesLeft(t *testing.T) {
	const name = "a.conflict-20261222-010203.md"
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("nothing else %v", empty), func(t *testing.T) {
			home, srv, _ := linkEnv(t)
			dir := sampleBook(t, home)
			if code, out, errs := link(t, dir, "--server", srv.URL, "--create", "--yes"); code != 0 {
				t.Fatalf("exit %d\n%s\n%s", code, out, errs)
			}
			job := oldCopies(t, dir, map[string]booklink.State{name: booklink.StatePending})
			want := 0
			if empty {
				want = 1
				job.Files = job.Files[len(job.Files)-1:]
				if err := job.Save(); err != nil {
					t.Fatal(err)
				}
				for _, f := range []string{"a.md", "sub/b.md", "img.png"} {
					if err := os.Remove(filepath.Join(dir, f)); err != nil {
						t.Fatal(err)
					}
				}
			}
			if code, _, errs := link(t, dir, "--server", srv.URL, "--create", "--yes"); code != 2 || !strings.Contains(errs, "unfinished upload") {
				t.Fatalf("setup: exit %d %s", code, errs)
			}
			if code, out, errs := link(t, dir, "--resume"); code != want {
				t.Fatalf("exit %d\n%s\n%s", code, out, errs)
			}
			left, err := booklink.LoadJob(job.Path())
			if empty != errors.Is(err, booklink.ErrNoJob) || err == nil && left.Unfinished() {
				t.Fatalf("the job is still there: %v, %+v", err, left)
			}
			if strings.Contains(strings.Join(srv.Paths(), ","), "conflict") {
				t.Fatalf("sent: %v", srv.Paths())
			}
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		})
	}
}
