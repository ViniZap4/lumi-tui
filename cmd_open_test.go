package main

import (
	"bytes"
	"github.com/vinizap/lumi/tui-client/i18n"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
)

func withOpenHooks(t *testing.T, goos string) *[][]string {
	t.Helper()
	var calls [][]string
	oldR, oldG := openRunner, openGOOS
	openRunner = func(name string, args ...string) error {
		calls = append(calls, append([]string{name}, args...))
		return nil
	}
	openGOOS = goos
	t.Cleanup(func() { openRunner, openGOOS = oldR, oldG })
	return &calls
}

func seedOpenBooks(t *testing.T) (home, local, bound string) {
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	local = filepath.Join(home, "notas")
	bound = filepath.Join(home, "work")
	os.MkdirAll(filepath.Join(local, "dir"), 0o755)
	os.MkdirAll(bound, 0o755)
	os.WriteFile(filepath.Join(local, "dir", "ideia.md"), []byte("---\nid: ideia\ntitle: Ideia\n---\n# x\n"), 0o644)
	os.WriteFile(filepath.Join(bound, "plano.md"), []byte("---\nid: plano-id\ntitle: Plano\n---\n# y\n"), 0o644)
	st, err := books.Open()
	if err != nil {
		t.Fatal(err)
	}
	st.Registry.Add(books.Book{ID: "11111111-1111-4111-8111-111111111111", Name: "Notas", Kind: books.KindLocal, Path: local})
	st.Registry.Add(books.Book{ID: "22222222-2222-4222-8222-222222222222", Name: "Work", Kind: books.KindBound,
		ServerURL: "https://lumi-api.example.com", Account: "ana", VaultID: "33333333-3333-4333-8333-333333333333", Path: bound})
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	return
}

func TestOpenMacOSBoundNote(t *testing.T) {
	seedOpenBooks(t)
	calls := withOpenHooks(t, "darwin")
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{"Work/plano"}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	want := "lumi://open?server=https%3A%2F%2Flumi-api.example.com&account=ana&vault=33333333-3333-4333-8333-333333333333&note=plano-id"
	if len(*calls) != 1 || (*calls)[0][0] != "open" || (*calls)[0][1] != want {
		t.Fatalf("calls %v", *calls)
	}
}

func TestOpenUsesSyncCacheID(t *testing.T) {
	seedOpenBooks(t)
	dir, _ := feed.CacheDir()
	c := feed.LoadCache(dir, "22222222-2222-4222-8222-222222222222", "33333333-3333-4333-8333-333333333333", "https://lumi-api.example.com")
	c.Notes["server-note-7"] = feed.NoteEntry{Path: "plano.md"}
	if err := c.Save(dir, "22222222-2222-4222-8222-222222222222"); err != nil {
		t.Fatal(err)
	}
	withOpenHooks(t, "linux")
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{"work/plano.md", "--print"}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	if got := strings.TrimSpace(out.String()); got != "https://lumi.example.com/#/b/33333333-3333-4333-8333-333333333333/n/server-note-7" {
		t.Fatalf("url %q", got)
	}
}

func TestOpenLinuxWebAndLocalBooks(t *testing.T) {
	withLang(t, i18n.En) // asserts the English copy
	seedOpenBooks(t)
	calls := withOpenHooks(t, "linux")
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{"2"}, &out, &errb); code != 0 {
		t.Fatalf("%s", errb.String())
	}
	if (*calls)[0][0] != "xdg-open" || (*calls)[0][1] != "https://lumi.example.com/#/b/33333333-3333-4333-8333-333333333333" {
		t.Fatalf("calls %v", *calls)
	}
	*calls = nil
	errb.Reset()
	if code := runOpenCmd([]string{"Notas/dir/ideia"}, &out, &errb); code == 0 || len(*calls) != 0 || !strings.Contains(errb.String(), "local book") {
		t.Fatalf("local on linux: %d %v %s", code, *calls, errb.String())
	}
	withOpenHooks(t, "darwin")
	out.Reset()
	if code := runOpenCmd([]string{"Notas/dir/ideia", "--print"}, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	if !strings.HasPrefix(out.String(), "lumi://open?path=") || !strings.Contains(out.String(), "note=dir%2Fideia.md") {
		t.Fatalf("local app url %q", out.String())
	}
}

func TestOpenRejectsTraversalAndUnknown(t *testing.T) {
	seedOpenBooks(t)
	calls := withOpenHooks(t, "darwin")
	var out, errb bytes.Buffer
	for _, ref := range []string{"Notas/../../etc/passwd", "Nope/x", "Work/missing"} {
		errb.Reset()
		if code := runOpenCmd([]string{ref}, &out, &errb); code == 0 {
			t.Errorf("%s accepted", ref)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("opened something: %v", *calls)
	}
	if code := runOpenCmd([]string{"--bogus"}, &out, &errb); code != 64 {
		t.Fatal("bad flag")
	}
}

func TestOpenUnknownWebOriginHint(t *testing.T) {
	home, _, _ := seedOpenBooks(t)
	_ = home
	st, _ := books.Open()
	st.Registry.Books[1].ServerURL = "https://notes.example.com"
	st.Save()
	calls := withOpenHooks(t, "linux")
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{"Work"}, &out, &errb); code == 0 || !strings.Contains(errb.String(), "web_origins") || len(*calls) != 0 {
		t.Fatalf("%d %s %v", code, errb.String(), *calls)
	}
}

// The TUI's gx on a mermaid diagram runs `lumi open <absolute note
// path>`: the book is found from the path's folder, the note from the
// rest (bound books by note id, local books by relative path).
func TestOpenAbsoluteNotePath(t *testing.T) {
	_, local, bound := seedOpenBooks(t)
	calls := withOpenHooks(t, "darwin")
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{filepath.Join(bound, "plano.md")}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	if len(*calls) != 1 || !strings.HasSuffix((*calls)[0][1], "&note=plano-id") {
		t.Fatalf("bound: calls %v", *calls)
	}
	out.Reset()
	if code := runOpenCmd([]string{filepath.Join(local, "dir", "ideia.md"), "--print"}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	if !strings.HasSuffix(strings.TrimSpace(out.String()), "&note=dir%2Fideia.md") {
		t.Fatalf("local: %q", out.String())
	}
}

// `lumi open <path>` (SPEC-NAVEGACAO §7.2): a path hands the file or folder
// to the Mac app with `open -a Lumi`, never a URL and never from a test
// (the runner is a stub); elsewhere the TUI opens it; a missing path is
// exit 2.
func TestOpenPathMacOS(t *testing.T) {
	calls := withOpenHooks(t, "darwin")
	home := t.TempDir()
	t.Setenv("HOME", home)
	f := filepath.Join(home, "ideia.md")
	os.WriteFile(f, []byte("# x\n"), 0o644)
	os.MkdirAll(filepath.Join(home, "pasta"), 0o755)
	// /private on macOS temp dirs: compare resolved paths
	real := func(p string) string { r, _ := filepath.EvalSymlinks(p); return r }
	for _, arg := range []string{f, "~/ideia.md"} {
		var out, errb bytes.Buffer
		*calls = nil
		if code := runOpenCmd([]string{arg}, &out, &errb); code != 0 {
			t.Fatalf("%s: exit %d %s", arg, code, errb.String())
		}
		if len(*calls) != 1 || strings.Join((*calls)[0][:3], " ") != "open -a Lumi" || (*calls)[0][3] != real(f) {
			t.Fatalf("%s: calls %v", arg, *calls)
		}
	}
	// a folder, and --path forcing a relative name
	*calls = nil
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{"--path", filepath.Join(home, "pasta")}, &out, &errb); code != 0 || len(*calls) != 1 {
		t.Fatalf("folder: %d %v %s", code, *calls, errb.String())
	}
	// --print shows the command and runs nothing
	*calls = nil
	out.Reset()
	if code := runOpenCmd([]string{"--print", f}, &out, &errb); code != 0 || len(*calls) != 0 || !strings.HasPrefix(out.String(), "open -a Lumi ") {
		t.Fatalf("print: %d %v %q", code, *calls, out.String())
	}
	// missing path and a file type the app refuses: exit 2, nothing runs
	for _, arg := range []string{filepath.Join(home, "nada.md"), "./nada"} {
		errb.Reset()
		if code := runOpenCmd([]string{arg}, &out, &errb); code != 2 || len(*calls) != 0 || errb.Len() == 0 {
			t.Fatalf("%s: exit %d calls %v", arg, code, *calls)
		}
	}
	png := filepath.Join(home, "x.png")
	os.WriteFile(png, []byte("x"), 0o644)
	if code := runOpenCmd([]string{png}, &out, &errb); code != 2 {
		t.Fatalf("png: exit %d", code)
	}
}

func TestOpenPathElsewhereFallsThroughToTheTUI(t *testing.T) {
	calls := withOpenHooks(t, "linux")
	home := t.TempDir()
	t.Setenv("HOME", home)
	f := filepath.Join(home, "ideia.md")
	os.WriteFile(f, []byte("# x\n"), 0o644)
	openTUIPath = ""
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{f}, &out, &errb); code != openFallThrough || openTUIPath == "" || len(*calls) != 0 {
		t.Fatalf("exit %d path %q calls %v", code, openTUIPath, *calls)
	}
}

// --book keeps the old meaning for an argument that looks like a path.
func TestOpenBookFlagKeepsBookMeaning(t *testing.T) {
	withOpenHooks(t, "darwin")
	seedOpenBooks(t)
	var out, errb bytes.Buffer
	if code := runOpenCmd([]string{"--book", "--print", "Notas"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "lumi://") {
		t.Fatalf("exit %d %q %q", code, out.String(), errb.String())
	}
}
