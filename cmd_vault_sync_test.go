package main

import (
	"bytes"
	"github.com/vinizap/lumi/tui-client/i18n"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

func TestParseSyncArgs(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr bool
		want    syncOpts
	}{
		{
			name: "shorthand server/slug",
			args: []string{"https://lumi.work.com/myvault"},
			want: syncOpts{Server: "https://lumi.work.com", Slug: "myvault"},
		},
		{
			name: "shorthand + path",
			args: []string{"https://lumi.work.com/myvault", "./work"},
			want: syncOpts{Server: "https://lumi.work.com", Slug: "myvault", Path: "./work"},
		},
		{
			name: "explicit flags",
			args: []string{"--server", "https://x.example", "--slug", "personal"},
			want: syncOpts{Server: "https://x.example", Slug: "personal"},
		},
		{
			name: "dry-run flag",
			args: []string{"https://x.example/v", "--dry-run"},
			want: syncOpts{Server: "https://x.example", Slug: "v", DryRun: true},
		},
		{
			name:    "missing slug",
			args:    []string{"https://lumi.work.com/"},
			wantErr: true,
		},
		{
			name:    "no scheme",
			args:    []string{"lumi.work.com/v"},
			wantErr: true,
		},
		{
			name:    "unknown flag",
			args:    []string{"https://x.example/v", "--bogus"},
			wantErr: true,
		},
		{
			name:    "no args",
			args:    nil,
			wantErr: true,
		},
		{
			name:    "server flag mismatch",
			args:    []string{"--server", "https://a.example", "https://b.example/v", "./p"},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseSyncArgs(tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestAssertSafeRelPath locks the defensive check for server-supplied
// paths. The server should never emit traversal paths, but the sync
// loop refuses them as a belt-and-suspenders guard. This is a security
// boundary — keep it tested.
func TestAssertSafeRelPath(t *testing.T) {
	good := []string{"hello.md", "sub/world.md", "deeply/nested/file.md"}
	bad := []string{"", "../escape.md", "/absolute.md", "../../etc/passwd", "..", "sub/../../escape.md"}
	for _, p := range good {
		if err := assertSafeRelPath(p); err != nil {
			t.Errorf("safe path %q rejected: %v", p, err)
		}
	}
	for _, p := range bad {
		if err := assertSafeRelPath(p); err == nil {
			t.Errorf("unsafe path %q accepted", p)
		}
	}
}

func seedAccount(t *testing.T, server string) {
	t.Helper()
	file, _ := account.Load()
	if file == nil {
		file = &account.File{}
	}
	file.Upsert(account.Account{Server: server, Username: "alice", Token: "tok",
		AddedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)})
	if err := file.Save(); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
}

func readBody(t *testing.T, path string) *domain.Note {
	t.Helper()
	n, err := filesystem.ReadNote(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return n
}

func writeBody(t *testing.T, path, body string) {
	t.Helper()
	n := readBody(t, path)
	n.Content = body
	if err := filesystem.WriteNote(n); err != nil {
		t.Fatal(err)
	}
}

// TestRunVaultSyncCmdThreeWay drives clone → concurrent remote + local
// edits → sync against a fake server with real snapshot/diff semantics.
// The remote edit must survive (vector V9a was the old LWW bug), a clean
// note picks up its remote change, a new remote note is pulled, a file
// without id is left alone, and a second sync is a no-op.
func TestRunVaultSyncCmdThreeWay(t *testing.T) {
	withLang(t, i18n.En) // asserts the English copy
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	srv := fakeserver.New("v1", "work")
	defer srv.Close()
	seedAccount(t, srv.URL)
	srv.AddNote("n1", "existing.md", "hello world")
	srv.AddNote("n3", "clean.md", "clean v1")

	vaultDir := filepath.Join(tmp, "work")
	var stdout, stderr bytes.Buffer
	if code := runVaultCloneCmd([]string{srv.URL + "/work", vaultDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("clone exit = %d, stderr = %s", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "no sync base") {
		t.Fatalf("clone did not record bases: %s", stderr.String())
	}

	srv.RemoteEdit("n1", "# hello world") // web edits while we edit locally
	srv.RemoteEdit("n3", "clean v2")
	srv.AddNote("n2", "new.md", "# New from server")
	writeBody(t, filepath.Join(vaultDir, "existing.md"), "hello brave world")
	orphan := "# Just a markdown file with no frontmatter id\n"
	if err := os.WriteFile(filepath.Join(vaultDir, "orphan.md"), []byte(orphan), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := runVaultSyncCmd([]string{srv.URL + "/work", vaultDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("sync exit = %d, stderr = %s", code, stderr.String())
	}
	if got := srv.Text("n1"); got != "# hello brave world" {
		t.Fatalf("server text = %q (remote edit lost)", got)
	}
	ex := readBody(t, filepath.Join(vaultDir, "existing.md"))
	if ex.Content != "# hello brave world" || ex.ID != "n1" {
		t.Fatalf("existing.md = %+v", ex)
	}
	raw, _ := os.ReadFile(filepath.Join(vaultDir, "existing.md"))
	if !strings.HasPrefix(string(raw), "---\n") {
		t.Fatalf("frontmatter dropped:\n%s", raw)
	}
	if readBody(t, filepath.Join(vaultDir, "clean.md")).Content != "clean v2" {
		t.Fatal("clean note did not pick up the remote change")
	}
	if readBody(t, filepath.Join(vaultDir, "new.md")).Content != "# New from server" {
		t.Fatal("new remote note not pulled")
	}
	if o, _ := os.ReadFile(filepath.Join(vaultDir, "orphan.md")); string(o) != orphan {
		t.Fatalf("orphan.md modified:\n%s", o)
	}
	// The create path (SPEC-LIVROS-SERVIDORES §2.8): a file the server does
	// not know goes through POST .../import instead of being skipped.
	if got := srv.ImportedPaths(); len(got) != 1 || got[0] != "orphan.md" {
		t.Fatalf("imported = %v", got)
	}
	if !strings.Contains(stdout.String(), "Created 1 new note") {
		t.Fatalf("create summary missing: %s", stdout.String())
	}
	d := srv.Diffs()
	if len(d) != 1 || d[0].Origin != "tui" || d[0].BaseState == "" {
		t.Fatalf("diffs = %+v", d)
	}
	if !strings.Contains(stdout.String(), "Pushed 1; pulled 2") {
		t.Fatalf("summary: %s", stdout.String())
	}
	// No base or cache file landed in the notes folder.
	if _, err := os.Stat(filepath.Join(vaultDir, ".lumi")); err == nil {
		t.Fatal("sync state written into the notes folder")
	}

	stdout.Reset()
	stderr.Reset()
	if code := runVaultSyncCmd([]string{srv.URL + "/work", vaultDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("second sync exit = %d, stderr = %s", code, stderr.String())
	}
	if len(srv.Diffs()) != 1 || !strings.Contains(stdout.String(), "Pushed 0; pulled 0") {
		t.Fatalf("second sync was not a no-op: %s", stdout.String())
	}
}

// TestRunVaultSyncCmdConflictKeepsBoth: a folder with no recorded base
// (synced by an older lumi) where both sides changed. Nothing is pushed;
// the server version lands in the note and the local one is kept.
func TestRunVaultSyncCmdConflictKeepsBoth(t *testing.T) {
	withLang(t, i18n.En) // asserts the English copy
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	srv := fakeserver.New("v1", "work")
	defer srv.Close()
	seedAccount(t, srv.URL)
	srv.AddNote("n1", "existing.md", "server body")

	vaultDir := filepath.Join(tmp, "work")
	_ = os.MkdirAll(vaultDir, 0o755)
	existing := "---\nid: n1\ntitle: Existing\n---\n\nlocal body before sync\n"
	if err := os.WriteFile(filepath.Join(vaultDir, "existing.md"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runVaultSyncCmd([]string{srv.URL + "/work", vaultDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if len(srv.Diffs()) != 0 || srv.Text("n1") != "server body" {
		t.Fatalf("server overwritten: %q", srv.Text("n1"))
	}
	if readBody(t, filepath.Join(vaultDir, "existing.md")).Content != "server body" {
		t.Fatal("note does not hold the server version")
	}
	matches, _ := filepath.Glob(filepath.Join(vaultDir, "existing.conflict-*.md"))
	if len(matches) != 1 || readBody(t, matches[0]).Content != "local body before sync" || readBody(t, matches[0]).ID != "" {
		t.Fatalf("conflict copy = %v", matches)
	}
	if !strings.Contains(stderr.String(), "Conflict: existing.md") || !strings.Contains(stdout.String(), "1 conflict(s)") {
		t.Fatalf("conflict not surfaced:\nstdout %s\nstderr %s", stdout.String(), stderr.String())
	}
	// The local edit now sits in a local-only note; the next sync is clean.
	stdout.Reset()
	stderr.Reset()
	runVaultSyncCmd([]string{srv.URL + "/work", vaultDir}, &stdout, &stderr)
	if strings.Contains(stderr.String(), "Conflict") || len(srv.Diffs()) != 0 {
		t.Fatalf("second sync: %s", stderr.String())
	}
}

// TestRunVaultSyncCmdDryRun confirms --dry-run doesn't write to disk
// and doesn't POST anything to the server.
func TestRunVaultSyncCmdDryRun(t *testing.T) {
	withLang(t, i18n.En) // asserts the English copy
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	postSeen := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			postSeen = true
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/vaults":
			_, _ = w.Write([]byte(`{"vaults":[{"id":"v1","slug":"work","name":"Work","created_by":"u1","created_at":""}]}`))
		case "/api/vaults/v1/notes":
			_, _ = w.Write([]byte(`{"notes":[{"id":"n1","vault_id":"v1","path":"a.md","title":"A","created_at":"","updated_at":""}],"limit":200,"offset":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	a := account.Account{Server: srv.URL, Username: "u", Token: "tok", AddedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	file, _ := account.Load()
	if file == nil {
		file = &account.File{}
	}
	file.Upsert(a)
	if err := file.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	vaultDir := filepath.Join(tmp, "work")
	_ = os.MkdirAll(vaultDir, 0o755)

	var stdout, stderr bytes.Buffer
	code := runVaultSyncCmd([]string{srv.URL + "/work", vaultDir, "--dry-run"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if postSeen {
		t.Error("dry-run should not POST anything")
	}
	if _, err := os.Stat(filepath.Join(vaultDir, "a.md")); err == nil {
		t.Error("dry-run should not write files")
	}
	if !strings.Contains(stdout.String(), "Dry-run") {
		t.Errorf("dry-run summary missing from stdout: %s", stdout.String())
	}
}

func TestRunVaultSyncCmdMissingAccount(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	var stdout, stderr bytes.Buffer
	code := runVaultSyncCmd([]string{"https://no-account.example/whatever"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit, got 0")
	}
	if !strings.Contains(stderr.String(), "nenhuma conta conectada") {
		t.Errorf("error message missing 'no signed-in account': %s", stderr.String())
	}
}

// A note this folder never had arrives with every property the server holds.
// When they cannot be read it is left for the next sync: without its id it
// would be sent as a new note.
func TestVaultSyncFirstPullWritesServerHeader(t *testing.T) {
	withLang(t, i18n.En)
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	srv := fakeserver.New("v1", "work")
	defer srv.Close()
	fail := true
	front, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(front)
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail && strings.HasSuffix(r.URL.Path, "/content") {
			http.Error(w, "{}", http.StatusInternalServerError)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	defer gate.Close()
	seedAccount(t, gate.URL)
	srv.AddNote("n1", "a.md", "corpo")
	srv.SetFrontmatter("n1", map[string]any{"title": "A", "due": "2026-03-01T00:00:00Z", "longform": map[string]any{"format": "scenes"}, "tags": []any{"x"}})
	srv.AddNote("sem", "sem.md", "corpo")
	srv.SetFrontmatter("sem", map[string]any{"created_at": "2020-01-02T00:00:00Z", "key": "LUMI-7"})
	dir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "a.md")
	var out, errOut bytes.Buffer
	sync := func() int { return runVaultSyncCmd([]string{gate.URL + "/work", dir}, &out, &errOut) }
	if code := sync(); code == 0 {
		t.Errorf("exit 0 with a note not pulled: %s", out.String())
	}
	if raw, err := os.ReadFile(file); err == nil {
		t.Errorf("file written with a partial header:\n%s", raw)
	}
	fail = false
	if code := sync(); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	raw, _ := os.ReadFile(file)
	want := "---\nid: n1\ntitle: A\ncreated_at: 2026-11-01T10:00:00Z\nupdated_at: 2026-11-01T10:00:00Z\ntags:\n  - x\ndue: 2026-03-01\nlongform:\n  format: scenes\n---\n\ncorpo\n"
	if string(raw) != want {
		t.Fatalf("file:\n%s\nwant:\n%s", raw, want)
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "sem.md"))
	want = "---\nid: sem\ntitle: Sem\ncreated_at: 2020-01-02\nupdated_at: 2026-11-01T10:00:00Z\nkey: LUMI-7\n---\n\ncorpo\n"
	if string(raw) != want {
		t.Fatalf("no title on the server, file:\n%s\nwant:\n%s", raw, want)
	}
	if got := srv.ImportedPaths(); len(got) != 0 {
		t.Fatalf("sent back as new: %v", got)
	}
}

// A synced note whose header has a value of another type (`tags: a`) is
// still the server's note, not a new one named after its file.
func TestVaultSyncKnowsANoteWithAnOddHeaderByItsID(t *testing.T) {
	withLang(t, i18n.En)
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	srv := fakeserver.New("v1", "work")
	defer srv.Close()
	seedAccount(t, srv.URL)
	srv.AddNote("n1", "outro-nome.md", "corpo")
	dir := filepath.Join(tmp, "work")
	var out, errOut bytes.Buffer
	if code := runVaultCloneCmd([]string{srv.URL + "/work", dir}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	file := filepath.Join(dir, "outro-nome.md")
	text := "---\nid: n1\ntitle: T\ntags: a, b\n---\n\ncorpo editado\n"
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runVaultSyncCmd([]string{srv.URL + "/work", dir}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	raw, _ := os.ReadFile(file)
	if len(srv.ImportedPaths()) != 0 || srv.Text("n1") != "corpo editado" || string(raw) != text {
		t.Fatalf("imported %v, server %q, file\n%s", srv.ImportedPaths(), srv.Text("n1"), raw)
	}
}

// syncEnv is a cloned vault with one note, n1.
func syncEnv(t *testing.T) (srv *fakeserver.Server, dir string, sync func() (int, string)) {
	t.Helper()
	withLang(t, i18n.En)
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	srv = fakeserver.New("v1", "work")
	t.Cleanup(srv.Close)
	seedAccount(t, srv.URL)
	srv.AddNote("n1", "um.md", "corpo")
	dir = filepath.Join(tmp, "work")
	var out bytes.Buffer
	if code := runVaultCloneCmd([]string{srv.URL + "/work", dir}, &out, &out); code != 0 {
		t.Fatal(out.String())
	}
	return srv, dir, func() (int, string) {
		out.Reset()
		code := runVaultSyncCmd([]string{srv.URL + "/work", dir}, &out, &out)
		return code, out.String()
	}
}

// A link in the folder never carries what it leads to to the server, and the
// server never writes through one that leaves the folder.
func TestVaultSyncNeverFollowsALinkOutOfTheFolder(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	away := t.TempDir()
	key := filepath.Join(away, "id_rsa")
	const secret = "---\nid: chave\ntitle: x\n---\n\nPRIVATE KEY\n"
	writeFile(t, away, "id_rsa", secret)
	for link, to := range map[string]string{"x.md": key, "morto.md": filepath.Join(away, "nada.md"), "fora": away, "dentro.md": "um.md"} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Skip(err)
		}
	}
	writeFile(t, dir, ".guarda/novo.md", "novo\n")
	if err := os.Symlink(filepath.Join(".guarda", "novo.md"), filepath.Join(dir, "novo.md")); err != nil {
		t.Fatal(err)
	}
	code, out := sync()
	if code != 0 || len(srv.ImportedPaths()) != 0 || len(srv.Diffs()) != 0 {
		t.Fatalf("exit %d, imported %v, sent %v\n%s", code, srv.ImportedPaths(), srv.Diffs(), out)
	}
	for _, want := range []string{"x.md: " + filesystem.ErrOutside.Error(), "morto.md: ", "novo.md (a link"} {
		if !strings.Contains(out, want) {
			t.Fatalf("no %q in\n%s", want, out)
		}
	}
	// the server now has notes with that id, that path and that folder
	srv.AddNote("chave", "outra.md", "evil")
	srv.AddNote("n2", "x.md", "evil")
	srv.AddNote("n3", "fora/n3.md", "evil")
	srv.AddNote("n4", "morto.md", "evil")
	if code, out = sync(); code != 2 || !strings.Contains(out, "fora/n3.md") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if b, _ := os.ReadFile(key); string(b) != secret {
		t.Fatalf("overwritten: %q", b)
	}
	if got, _ := os.ReadDir(away); len(got) != 1 {
		t.Fatalf("created outside: %v", got)
	}
}

// A link that stays in the folder is the way to a synced note.
func TestVaultSyncWritesThroughALinkInTheFolder(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	if err := os.Mkdir(filepath.Join(dir, ".guarda"), 0o755); err != nil {
		t.Fatal(err)
	}
	real, link := filepath.Join(dir, ".guarda", "um.md"), filepath.Join(dir, "um.md")
	if err := os.Rename(link, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(".guarda", "um.md"), link); err != nil {
		t.Skip(err)
	}
	srv.RemoteEdit("n1", "do servidor")
	if code, out := sync(); code != 0 || strings.TrimSpace(readBody(t, real).Content) != "do servidor" {
		t.Fatalf("exit %d, %q\n%s", code, readBody(t, real).Content, out)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link became a file")
	}
}

func TestVaultSyncNamesFilesWithTheSameID(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	writeFile(t, dir, "copia.md", "---\nid: n1\ntitle: X\n---\n\noutro\n")
	writeFile(t, dir, "a/leia.md", "um\n") // no header: the names look alike, the notes are two
	writeFile(t, dir, "b/leia.md", "dois\n")
	srv.RemoteEdit("n1", "do servidor")
	code, out := sync()
	if code != 2 || !strings.Contains(out, "copia.md, um.md have the same id (n1)") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := strings.Join(srv.ImportedPaths(), ","); got != "a/leia.md,b/leia.md" || len(srv.Diffs()) != 0 {
		t.Fatalf("imported %s, sent %v", got, srv.Diffs())
	}
	if strings.TrimSpace(readBody(t, filepath.Join(dir, "um.md")).Content) != "corpo" || readBody(t, filepath.Join(dir, "copia.md")).Content != "outro" {
		t.Fatal("one of them was written")
	}
	// from now on each is known by its path, not by its name
	if err := os.Remove(filepath.Join(dir, "copia.md")); err != nil {
		t.Fatal(err)
	}
	if code, out = sync(); code != 0 || len(srv.ImportedPaths()) != 2 {
		t.Fatalf("exit %d, imported %v\n%s", code, srv.ImportedPaths(), out)
	}
	writeFile(t, dir, "b/leia.md", "dois, meu\n")
	if code, out = sync(); code != 0 || len(srv.ImportedPaths()) != 2 || srv.Text("b-leia") != "dois, meu\n" || srv.Text("a-leia") != "um\n" {
		t.Fatalf("exit %d, imported %v, server %q\n%s", code, srv.ImportedPaths(), srv.Text("b-leia"), out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "b", "leia.md")); string(b) != "dois, meu\n" {
		t.Fatalf("file %q", b)
	}
}

func TestVaultSyncKeepsAPlainFileInAFolder(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	writeFile(t, dir, "sub/leia.md", "um\n")
	writeFile(t, dir, "sub/cab.md", "---\ntags: [x]\n---\n\num\n") // a header without an id
	for _, text := range []string{"", "", "meu"} {
		if text != "" {
			writeFile(t, dir, "sub/leia.md", text+"\n")
			writeFile(t, dir, "sub/cab.md", "---\ntags: [x]\n---\n\n"+text+"\n")
		}
		if code, out := sync(); code != 0 || len(srv.ImportedPaths()) != 2 {
			t.Fatalf("exit %d, imported %v\n%s", code, srv.ImportedPaths(), out)
		}
	}
	if strings.TrimSpace(srv.Text("sub-leia")) != "meu" || strings.TrimSpace(srv.Text("sub-cab")) != "meu" {
		t.Fatalf("server %q, %q", srv.Text("sub-leia"), srv.Text("sub-cab"))
	}
	srv.RemoteEdit("sub-leia", "do servidor")
	if code, out := sync(); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sub", "leia.md")); string(b) != "do servidor\n" {
		t.Fatalf("file %q", b)
	}
}

// A note this device synced is out of the list and nobody can say why: its
// text never goes back as a new note.
func TestVaultSyncNeverImportsWhatMayBeHidden(t *testing.T) {
	for _, status := range []int{410, 503} {
		srv, dir, sync := syncEnv(t)
		writeFile(t, dir, "sub/leia.md", "um\n")
		srv.AddNote("n2", "dois.md", "corpo")
		if code, out := sync(); code != 0 {
			t.Fatal(out)
		}
		writeFile(t, dir, "dois.md", "---\nid: n2\ntags: [x\n---\n\ncorpo\n") // its id cannot be read
		imported := len(srv.ImportedPaths())
		file := filepath.Join(dir, "um.md")
		before, _ := os.ReadFile(file)
		for _, id := range []string{"n1", "n2", "sub-leia"} {
			srv.RemoveNote(id, "hidden", "")
		}
		srv.FailChanges = status
		for range 2 {
			_, out := sync()
			if len(srv.ImportedPaths()) != imported || len(srv.Diffs()) != 0 {
				t.Fatalf("%d: imported %v, sent %v\n%s", status, srv.ImportedPaths(), srv.Diffs(), out)
			}
			if strings.Count(out, "no access") < 2 {
				t.Fatalf("%d: not told\n%s", status, out)
			}
		}
		if after, _ := os.ReadFile(file); string(after) != string(before) {
			t.Fatalf("%d: file changed:\n%s", status, after)
		}
	}
}

// The list is read in pages and can miss a live note: nothing happens to it.
func TestVaultSyncAsksAboutANoteTheListMissed(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	file := filepath.Join(dir, "um.md")
	srv.Unlisted = map[string]bool{"n1": true}
	srv.FailChanges = 410
	srv.RemoteEdit("n1", "corpo do servidor") // behind every cursor: 410
	for _, text := range []string{"", "corpo do servidor, meu"} {
		if text != "" {
			writeBody(t, file, text)
		}
		if code, out := sync(); code != 0 || strings.Contains(out, "no access") {
			t.Fatalf("exit %d\n%s", code, out)
		}
	}
	if srv.Text("n1") != "corpo do servidor, meu" || readBody(t, file).Content != "corpo do servidor, meu" || len(srv.ImportedPaths()) != 0 {
		t.Fatalf("server %q, imported %v", srv.Text("n1"), srv.ImportedPaths())
	}
}

// No answer about it says nothing: neither sent, nor stopped, nor imported.
// After an error of the connection nobody asks again in this run.
func TestVaultSyncLeavesAMissingNoteWithoutAnAnswer(t *testing.T) {
	for _, code := range []int{503, 403, -1} {
		srv, dir, sync := syncEnv(t)
		srv.AddNote("n2", "dois.md", "corpo")
		if c, out := sync(); c != 0 {
			t.Fatal(out)
		}
		srv.FailChanges = 410
		srv.Unlisted = map[string]bool{"n1": true, "n2": true}
		srv.FailRow = map[string]int{"n1": code, "n2": code}
		writeBody(t, filepath.Join(dir, "um.md"), "meu")
		want := 2
		if code < 0 {
			want = 1
		}
		if c, out := sync(); c != 2 || strings.Contains(out, "no access") || srv.Rows() != want {
			t.Fatalf("%d: exit %d, asked %d\n%s", code, c, srv.Rows(), out)
		}
		if len(srv.Diffs()) != 0 || len(srv.ImportedPaths()) != 0 {
			t.Fatalf("%d: sent %v, imported %v", code, srv.Diffs(), srv.ImportedPaths())
		}
		srv.FailRow = nil
		if c, out := sync(); c != 0 || srv.Text("n1") != "meu" {
			t.Fatalf("%d: exit %d, server %q\n%s", code, c, srv.Text("n1"), out)
		}
	}
}

// A hidden note that is in the list again syncs again, also a file known only
// by its path.
func TestVaultSyncResumesAHiddenNoteThatIsBack(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	writeFile(t, dir, "sub/leia.md", "um\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	imported := len(srv.ImportedPaths())
	srv.RemoveNote("n1", "hidden", "")
	srv.RemoveNote("sub-leia", "hidden", "")
	if _, out := sync(); strings.Count(out, "no access") != 2 {
		t.Fatalf("not told\n%s", out)
	}
	srv.AddNote("n1", "um.md", "corpo")
	srv.AddNote("sub-leia", "sub/leia.md", "um\n")
	if code, out := sync(); code != 0 || strings.Contains(out, "no access") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	writeBody(t, filepath.Join(dir, "um.md"), "corpo, meu")
	writeFile(t, dir, "sub/leia.md", "um, meu\n")
	if code, out := sync(); code != 0 || srv.Text("n1") != "corpo, meu" || srv.Text("sub-leia") != "um, meu\n" || len(srv.ImportedPaths()) != imported {
		t.Fatalf("exit %d, server %q and %q, imported %v\n%s", code, srv.Text("n1"), srv.Text("sub-leia"), srv.ImportedPaths(), out)
	}
}

// a/z-leia.md has no header: its name alone must not make it the note z-leia,
// whose file is z/leia.md.
func TestVaultSyncAFileNameNeverClaimsAnotherNote(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	writeFile(t, dir, "z/leia.md", "do time\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	writeFile(t, dir, "a/z-leia.md", "outra coisa\n")
	for range 2 {
		if code, out := sync(); code != 0 || srv.Text("z-leia") != "do time\n" || srv.Text("a-z-leia") != "outra coisa\n" {
			t.Fatalf("exit %d, server %q and %q\n%s", code, srv.Text("z-leia"), srv.Text("a-z-leia"), out)
		}
	}
	for rel, want := range map[string]string{"z/leia.md": "do time\n", "a/z-leia.md": "outra coisa\n"} {
		if b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); string(b) != want {
			t.Fatalf("%s: %q", rel, b)
		}
	}
}

// A cache from before the `plain` flag knows the file by the slug of its path.
func TestVaultSyncPlainFileInAnOldCache(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	writeFile(t, dir, "sub/leia.md", "um\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	old := 0
	_ = filepath.WalkDir(os.Getenv("HOME"), func(p string, d os.DirEntry, err error) error {
		if err != nil || filepath.Ext(p) != ".json" {
			return err
		}
		b, err := os.ReadFile(p)
		if s := strings.NewReplacer(`"plain": true`, `"x": 1`, `"plain":true`, `"x":1`, `"header": true`, `"x": 1`, `"header":true`, `"x":1`).Replace(string(b)); s != string(b) {
			old++
			return os.WriteFile(p, []byte(s), 0o600)
		}
		return err
	})
	if old != 1 {
		t.Fatalf("%d caches made old", old)
	}
	writeFile(t, dir, "sub/leia.md", "um, meu\n")
	for range 2 {
		if code, out := sync(); code != 0 || len(srv.ImportedPaths()) != 1 || srv.Text("sub-leia") != "um, meu\n" {
			t.Fatalf("exit %d, imported %v, server %q\n%s", code, srv.ImportedPaths(), srv.Text("sub-leia"), out)
		}
	}
}

// A header with a new id, added to a file known by its path, does not make
// another note of it.
func TestVaultSyncKeepsAPlainNoteThatGotAHeader(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	writeFile(t, dir, "sub/leia.md", "um\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	for _, text := range []string{"um", "um, meu"} {
		writeFile(t, dir, "sub/leia.md", "---\nid: novo\ntitle: Leia\n---\n\n"+text+"\n")
		if code, out := sync(); code != 0 || len(srv.ImportedPaths()) != 1 || strings.TrimSpace(srv.Text("sub-leia")) != text {
			t.Fatalf("exit %d, imported %v, server %q\n%s", code, srv.ImportedPaths(), srv.Text("sub-leia"), out)
		}
	}
	// an id the server has is that note's
	writeFile(t, dir, "sub/dois.md", "dois\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	srv.AddNote("deles", "deles.md", "deles")
	srv.Unlisted = map[string]bool{"deles": true}
	writeFile(t, dir, "sub/dois.md", "---\nid: deles\n---\n\ndois, meu\n")
	sync()
	if srv.Text("sub-dois") != "dois\n" || srv.Text("deles") != "deles" {
		t.Fatalf("server %q, %q", srv.Text("sub-dois"), srv.Text("deles"))
	}
}

// The server gave the imported note another id: the header says it, so other
// devices and tools read the same one.
func TestVaultSyncWritesTheIDOfAnImport(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op", "fluxo": "n0fl", "trava": "n0tr"}
	const body = "tags: [x]\n---\n\num\n"
	writeFile(t, dir, "novo.md", "---\nid: meu # nota\n"+body)
	writeFile(t, dir, "outro.md", "---\nid: \"fluxo\"\n"+body)
	writeFile(t, dir, "trava.md", "---\nid: &x preso\n"+body)
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	for rel, want := range map[string]string{"novo.md": "id: n0op # nota\n", "outro.md": "id: n0fl\n", "trava.md": "id: &x preso\n"} {
		if b, _ := os.ReadFile(filepath.Join(dir, rel)); string(b) != "---\n"+want+body {
			t.Fatalf("header\n%s", b)
		}
	}
	// a line lumi cannot rewrite keeps its bytes; the alias does the job
	writeFile(t, dir, "trava.md", "---\nid: &x preso\n---\n\num, meu\n")
	if code, out := sync(); code != 0 || len(srv.ImportedPaths()) != 3 || strings.TrimSpace(srv.Text("n0tr")) != "um, meu" {
		t.Fatalf("exit %d, imported %v, server %q\n%s", code, srv.ImportedPaths(), srv.Text("n0tr"), out)
	}
	// that id turns out to be a real note: they are two
	srv.AddNote("preso", "deles.md", "deles")
	writeFile(t, dir, "trava.md", "---\nid: &x preso\n---\n\num, meu, dois\n")
	if code, out := sync(); code != 0 || srv.Text("preso") != "deles" || strings.TrimSpace(srv.Text("n0tr")) != "um, meu, dois" {
		t.Fatalf("exit %d, server %q and %q\n%s", code, srv.Text("preso"), srv.Text("n0tr"), out)
	}
	if readBody(t, filepath.Join(dir, "deles.md")).Content != "deles" {
		t.Fatal("not received")
	}
}

// The same line in a file that was renamed too: nothing says which note it is
// once its id is a real one, so the file is named and neither note is touched.
func TestVaultSyncNamesAFileItCannotRelease(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"trava": "n0tr"}
	writeFile(t, dir, "trava.md", "---\nid: &x preso\n---\n\num\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	if err := os.Rename(filepath.Join(dir, "trava.md"), filepath.Join(dir, "outra.md")); err != nil {
		t.Fatal(err)
	}
	srv.AddNote("preso", "deles.md", "deles")
	code, out := sync()
	if code != 2 || !strings.Contains(out, "outra.md: the file could not be read as this note") || srv.Text("preso") != "deles" || strings.TrimSpace(srv.Text("n0tr")) != "um" {
		t.Fatalf("exit %d, server %q and %q\n%s", code, srv.Text("preso"), srv.Text("n0tr"), out)
	}
	if _, err := os.Stat(filepath.Join(dir, "deles.md")); err == nil {
		t.Fatal("received")
	}
}

// An import gave the note another id; a second file with the old one, first in
// the folder, is another note. Its text never reaches the first one.
func TestVaultSyncASecondFileWithTheOldID(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op"}
	writeFile(t, dir, "novo.md", "---\nid: meu\n---\n\num\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	srv.TakenIDs["meu"] = "n0dois"
	writeFile(t, dir, "a.md", "---\nid: meu\n---\n\noutra coisa\n")
	srv.RemoteEdit("n0op", "um, dela")
	for range 2 {
		if code, out := sync(); code != 0 || srv.Text("n0op") != "um, dela" || strings.TrimSpace(srv.Text("n0dois")) != "outra coisa" || len(srv.ImportedPaths()) != 2 {
			t.Fatalf("exit %d, server %q and %q, imported %v\n%s", code, srv.Text("n0op"), srv.Text("n0dois"), srv.ImportedPaths(), out)
		}
	}
	if a, b := readBody(t, filepath.Join(dir, "novo.md")), readBody(t, filepath.Join(dir, "a.md")); a.Content != "um, dela" || b.Content != "outra coisa" || a.ID != "n0op" || b.ID != "n0dois" {
		t.Fatalf("%+v\n%+v", a, b)
	}
	if len(srv.Diffs()) != 0 {
		t.Fatalf("sent %v", srv.Diffs())
	}
}

// The imported file was deleted, not renamed: another file from the same source,
// with the old id and another text, is a new note.
func TestVaultSyncTheOldIDAfterTheFileIsDeleted(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op"}
	writeFile(t, dir, "novo.md", "---\nid: meu\n---\n\num\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	srv.TakenIDs["meu"] = "n0dois"
	if err := os.Remove(filepath.Join(dir, "novo.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "outro.md", "---\nid: meu\n---\n\noutra coisa\n")
	if code, out := sync(); code != 0 || strings.TrimSpace(srv.Text("n0op")) != "um" || len(srv.ImportedPaths()) != 2 || len(srv.Diffs()) != 0 {
		t.Fatalf("exit %d, server %q, imported %v\n%s", code, srv.Text("n0op"), srv.ImportedPaths(), out)
	}
}

// The same, but the note was moved, edited and then hidden: the header still
// names it by the old id, so its text is not sent.
func TestVaultSyncTheOldIDAfterTheNoteIsHidden(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op"}
	writeFile(t, dir, "novo.md", "---\nid: meu\n---\n\num\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	srv.TakenIDs["meu"] = "n0dois"
	if err := os.Remove(filepath.Join(dir, "novo.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "outro.md", "---\nid: meu\n---\n\num texto bem mudado\n")
	srv.RemoveNote("n0op", "hidden", "")
	for range 2 {
		if code, out := sync(); code != 0 || len(srv.ImportedPaths()) != 1 || !strings.Contains(out, "no access   outro.md") {
			t.Fatalf("exit %d, imported %v\n%s", code, srv.ImportedPaths(), out)
		}
	}
}

// The old id is free now and a second file keeps it: when the first one's file
// goes, that file's header stays as it is.
func TestVaultSyncTheOldIDIsARealNote(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op"}
	writeFile(t, dir, "novo.md", "---\nid: meu\n---\n\num\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	srv.TakenIDs = nil
	const second = "---\nid: meu\n---\n\num\n" // the same text, too
	writeFile(t, dir, "aberta/a.md", second)
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	if err := os.Remove(filepath.Join(dir, "novo.md")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		code, out := sync()
		b, _ := os.ReadFile(filepath.Join(dir, "aberta", "a.md"))
		if code != 0 || string(b) != second || strings.TrimSpace(srv.Text("n0op")) != "um" || len(srv.ImportedPaths()) != 2 {
			t.Fatalf("exit %d, imported %v, a.md:\n%s\n%s", code, srv.ImportedPaths(), b, out)
		}
	}
}

// A plain file named after the old id is not that note either, not even when
// the note's own file is gone.
func TestVaultSyncAFileNamedAfterTheOldID(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op"}
	writeFile(t, dir, "novo.md", "---\nid: meu\n---\n\num\n")
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	srv.TakenIDs = nil
	if err := os.Remove(filepath.Join(dir, "novo.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "meu.md", "outra coisa\n")
	if code, out := sync(); code != 0 || strings.TrimSpace(srv.Text("n0op")) != "um" || len(srv.Diffs()) != 0 || strings.TrimSpace(srv.Text("meu")) != "outra coisa" {
		t.Fatalf("exit %d, server %q, imported %v\n%s", code, srv.Text("n0op"), srv.ImportedPaths(), out)
	}
}

// A file without a header loses its "no access" mark when it is moved inside
// the book: its text still does not go back as a new note.
func TestVaultSyncAMovedHiddenFileIsNotImported(t *testing.T) {
	for _, when := range []string{"after a sync", "edited, after a sync", "before any sync", "deleted"} {
		t.Run(when, func(t *testing.T) {
			srv, dir, sync := syncEnv(t)
			writeFile(t, dir, "sub/leia.md", "texto da nota\n")
			if code, out := sync(); code != 0 {
				t.Fatal(out)
			}
			reason := "hidden"
			if when == "deleted" { // the server says so: the file is the person's
				reason = "deleted"
			}
			srv.RemoveNote("sub-leia", reason, "")
			if when == "edited, after a sync" {
				writeFile(t, dir, "sub/leia.md", "texto da nota, meu\n")
			}
			if strings.HasSuffix(when, "after a sync") {
				if _, out := sync(); !strings.Contains(out, "no access") {
					t.Fatal(out)
				}
			}
			writeFile(t, dir, "outra/x", "")
			if err := os.Rename(filepath.Join(dir, "sub", "leia.md"), filepath.Join(dir, "outra", "nome.md")); err != nil {
				t.Fatal(err)
			}
			want := 1
			if when == "deleted" {
				want = 2
			}
			for range 2 {
				_, out := sync()
				if len(srv.ImportedPaths()) != want || want == 1 && !strings.Contains(out, "nome.md: it has the same text as a note you no longer have access to") {
					t.Fatalf("imported %v\n%s", srv.ImportedPaths(), out)
				}
			}
		})
	}
}

// The path of a new note is held by the file of one without access.
func TestVaultSyncSaysWhatHoldsThePath(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.RemoveNote("n1", "hidden", "")
	sync()
	srv.AddNote("n0op", "um.md", "do servidor")
	code, out := sync()
	if code != 2 || !strings.Contains(out, "um.md: a file without access holds this path; move it out of the book") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if err := os.Rename(filepath.Join(dir, "um.md"), filepath.Join(t.TempDir(), "um.md")); err != nil {
		t.Fatal(err)
	}
	if code, out = sync(); code != 0 || readBody(t, filepath.Join(dir, "um.md")).Content != "do servidor" {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestVaultSyncInAFolderWithADotName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".notas")
	writeFile(t, dir, "um.md", "---\nid: n1\n---\n\num\n")
	if notes, _, err := scanLocalNotes(dir); err != nil || notes["n1"] == nil {
		t.Fatalf("%v, %v", notes, err)
	}
}

// Hidden, given back, a dry run, hidden again: the text never goes back as a
// new note, and the dry run left no trace.
func TestVaultSyncDryRunBetweenTwoHidings(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	hide := func() {
		srv.RemoveNote("n1", "hidden", "")
		srv.FailChanges = 410
		if _, out := sync(); !strings.Contains(out, "no access") || len(srv.ImportedPaths()) != 0 {
			t.Fatalf("imported %v\n%s", srv.ImportedPaths(), out)
		}
	}
	state := func() (s string) {
		_ = filepath.WalkDir(os.Getenv("HOME"), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				b, _ := os.ReadFile(p)
				s += p + "\n" + string(b) + "\n"
			}
			return nil
		})
		return s
	}
	hide()
	srv.AddNote("n1", "um.md", "corpo")
	before := state()
	var out bytes.Buffer
	if code := runVaultSyncCmd([]string{"--dry-run", srv.URL + "/work", dir}, &out, &out); code != 0 {
		t.Fatal(out.String())
	}
	if state() != before {
		t.Fatal("the dry run changed something")
	}
	hide()
}

// An old copy of the file brings back the id it had before the import.
func TestVaultSyncKnowsAnOldCopyByItsOldID(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op"}
	const old = "---\nid: meu\n---\n\num\ndois\n"
	writeFile(t, dir, "novo.md", old)
	if code, out := sync(); code != 0 || readBody(t, filepath.Join(dir, "novo.md")).ID != "n0op" {
		t.Fatalf("exit %d\n%s", code, out)
	}
	writeFile(t, dir, "novo.md", old+"tres\n")
	for range 2 {
		if code, out := sync(); code != 0 || len(srv.ImportedPaths()) != 1 || strings.TrimSpace(srv.Text("n0op")) != "um\ndois\ntres" {
			t.Fatalf("exit %d, imported %v, server %q\n%s", code, srv.ImportedPaths(), srv.Text("n0op"), out)
		}
	}
	// the note that has that id is shown to this account: two notes, no mix
	srv.TakenIDs = nil
	srv.AddNote("meu", "deles.md", "deles")
	if code, out := sync(); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if a, b := readBody(t, filepath.Join(dir, "novo.md")), readBody(t, filepath.Join(dir, "deles.md")); a.ID != "n0op" || a.Content != "um\ndois\ntres" || b.ID != "meu" || b.Content != "deles" {
		t.Fatalf("%+v\n%+v", a, b)
	}
}

// Another note put at the path of a synced one is a new note: its text never
// replaces the other's.
func TestVaultSyncNewNoteAtAnOldPath(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	for _, moved := range []bool{false, true} {
		file := filepath.Join(dir, "um.md")
		if moved { // same text, but the note is in another file now
			if err := os.Rename(file, filepath.Join(dir, "movida.md")); err != nil {
				t.Fatal(err)
			}
			writeFile(t, dir, "um.md", "---\nid: copia\n---\n\ncorpo\n")
		} else {
			before, _ := os.ReadFile(file)
			writeFile(t, dir, "um.md", "---\nid: outra\n---\n\nnada a ver\n")
			defer os.WriteFile(file, before, 0o600)
		}
		sync()
		if srv.Text("n1") != "corpo" || len(srv.Diffs()) != 0 {
			t.Fatalf("moved %v: server %q, sent %v", moved, srv.Text("n1"), srv.Diffs())
		}
		if !moved {
			srv, dir, sync = syncEnv(t)
		}
	}
}

// A server that only answers 5xx is not asked about every note.
func TestVaultSyncStopsAskingAServerThatFails(t *testing.T) {
	srv, _, sync := syncEnv(t)
	srv.Unlisted, srv.FailRow = map[string]bool{}, map[string]int{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		srv.AddNote(id, id+".md", id)
	}
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		srv.Unlisted[id], srv.FailRow[id] = true, 503
	}
	if code, out := sync(); code != 2 || srv.Rows() != 3 || strings.Contains(out, "no access") || len(srv.ImportedPaths()) != 0 {
		t.Fatalf("exit %d, asked %d\n%s", code, srv.Rows(), out)
	}
}

// The file was renamed since the last sync when the id it still says turns out
// to be a real note.
func TestVaultSyncReleasesTheIDOfARenamedFile(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	srv.TakenIDs = map[string]string{"meu": "n0op"}
	const old = "---\nid: meu # nota\n---\n\num\n"
	writeFile(t, dir, "novo.md", old)
	if code, out := sync(); code != 0 {
		t.Fatal(out)
	}
	if err := os.Remove(filepath.Join(dir, "novo.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "outro nome.md", old)
	srv.AddNote("meu", "deles.md", "deles")
	if code, out := sync(); code != 0 || len(srv.Diffs()) != 0 {
		t.Fatalf("exit %d, sent %v\n%s", code, srv.Diffs(), out)
	}
	if a, b := readBody(t, filepath.Join(dir, "outro nome.md")), readBody(t, filepath.Join(dir, "deles.md")); a.ID != "n0op" || a.Content != "um" || b.ID != "meu" || b.Content != "deles" {
		t.Fatalf("%+v\n%+v", a, b)
	}
}

// A new file at the path of a note known by it, with an id of its own, takes
// that note over only when it is a version of its text.
func TestVaultSyncAPlainNoteIsNotReplacedByANewOne(t *testing.T) {
	long := ""
	for i := range 500 {
		long += "linha " + strconv.Itoa(i) + "\n"
	}
	const template = "# Reunião\n\n## Presentes\n\n- [ ]\n\n## Decisões\n\n---\n\n## Próximos passos\n\n"
	for name, c := range map[string]struct {
		old, now string
		same     bool
	}{
		"one shared line":       {long, "linha 7\n", false},
		"one template":          {template + "Ana e Bia\nsexta\n", template + "Caio\nsegunda\n", false},
		"the new one is longer": {"linha 1\nlinha 2\nlinha 3\n", long, false},
		"an edit":               {long, long + "mais uma\n", true},
		"the same":              {"um\n", "um\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			srv, dir, sync := syncEnv(t)
			writeFile(t, dir, "sub/nota.md", c.old)
			if code, out := sync(); code != 0 {
				t.Fatal(out)
			}
			writeFile(t, dir, "sub/nota.md", "---\nid: novo\n---\n\n"+c.now)
			sync()
			want, imported := c.old, 2
			if c.same {
				want, imported = c.now, 1
			}
			if strings.TrimSpace(srv.Text("sub-nota")) != strings.TrimSpace(want) || len(srv.ImportedPaths()) != imported {
				t.Fatalf("imported %v, server has %d bytes, want %d", srv.ImportedPaths(), len(srv.Text("sub-nota")), len(want))
			}
		})
	}
}

// Hidden, given back, and deleted before it synced again: what this account
// may not have seen never becomes a new note.
func TestVaultSyncDeletedAfterItWasGivenBack(t *testing.T) {
	srv, dir, sync := syncEnv(t)
	writeBody(t, filepath.Join(dir, "um.md"), "corpo, meu")
	srv.RemoveNote("n1", "hidden", "")
	sync()
	srv.AddNote("n1", "um.md", "corpo")
	srv.FailSnapshots = true
	if code, out := sync(); code != 2 { // resumed, not synced
		t.Fatalf("exit %d\n%s", code, out)
	}
	srv.FailSnapshots = false
	srv.RemoveNote("n1", "deleted", "")
	for range 2 {
		if _, out := sync(); !strings.Contains(out, "no access") || len(srv.ImportedPaths()) != 0 {
			t.Fatalf("imported %v\n%s", srv.ImportedPaths(), out)
		}
	}
	if readBody(t, filepath.Join(dir, "um.md")).Content != "corpo, meu" {
		t.Fatal("file changed")
	}
}
