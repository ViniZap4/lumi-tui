package notestate

import (
	"os"
	"path/filepath"
	"testing"
)

func pin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := CacheDir
	CacheDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { CacheDir = old; mem = map[string][]byte{} })
	mem = map[string][]byte{}
	return dir
}

func TestDraftsAndMarkersAreKeyedAndPrivate(t *testing.T) {
	dir := pin(t)
	a := Key{Server: "https://s", Account: "ana", Book: "b1", Note: "Issues/WEB-1.md"}
	b := a
	b.Account = "bia"
	if err := SaveDraft(a, Draft{Body: "oi", ReplyTo: "c1"}); err != nil {
		t.Fatal(err)
	}
	if d := LoadDraft(a); d.Body != "oi" || d.ReplyTo != "c1" {
		t.Fatalf("draft %+v", d)
	}
	if d := LoadDraft(b); d.Body != "" {
		t.Fatalf("another account sees %+v", d)
	}
	mem = map[string][]byte{} // from disk
	if d := LoadDraft(a); d.Body != "oi" {
		t.Fatalf("draft after reload %+v", d)
	}
	st, err := os.Stat(a.file(drafts))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("draft file %v %v", st, err)
	}
	if _, ok := Seen(a); ok {
		t.Fatal("a marker before the first open")
	}
	Opened(a, "2026-12-11 10:00")
	Opened(a, "2026-12-11 11:00") // only the first open sets it
	if at, _ := Seen(a); at != "2026-12-11 10:00" {
		t.Fatalf("marker %q", at)
	}
	_ = MarkSeen(a, "2026-12-11 12:00")
	if at, _ := Seen(a); at != "2026-12-11 12:00" {
		t.Fatalf("marker %q", at)
	}
	if err := SaveDraft(a, Draft{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.file(drafts)); !os.IsNotExist(err) {
		t.Fatal("an empty draft stays on disk")
	}
	if filepath.Dir(filepath.Dir(filepath.Dir(a.file(seen)))) != filepath.Join(dir, "lumi", seen) {
		t.Fatalf("layout %s", a.file(seen))
	}
}

func TestWipes(t *testing.T) {
	pin(t)
	a := Key{Server: "https://s", Account: "ana", Book: "b1", Note: "n.md"}
	other := a
	other.Book = "b2"
	for _, k := range []Key{a, other} {
		_ = SaveDraft(k, Draft{Body: "x"})
		_ = MarkSeen(k, "2026-12-11 10:00")
	}
	g := Gen()
	if err := WipeBook(a.Server, a.Account, "b1"); err != nil {
		t.Fatal(err)
	}
	if LoadDraft(a).Body != "" || LoadDraft(other).Body != "x" {
		t.Fatal("WipeBook took the wrong book")
	}
	if !WipedSince(a, g) || WipedSince(other, g) || WipedSince(a, Gen()) {
		t.Fatal("WipedSince after WipeBook")
	}
	if err := WipeAccount(a.Server, a.Account); err != nil {
		t.Fatal(err)
	}
	if _, ok := Seen(other); ok || LoadDraft(other).Body != "" {
		t.Fatal("WipeAccount left state behind")
	}
	if !WipedSince(other, g) || WipedSince(Key{Book: "b1", Note: "n.md"}, g) {
		t.Fatal("WipedSince after WipeAccount (a local book is never another account's)")
	}
}
