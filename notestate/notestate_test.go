package notestate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := CacheDir
	CacheDir = func() (string, error) { return dir, nil }
	oldRecovered := RecoveredDir
	RecoveredDir = func() (string, error) { return filepath.Join(dir, "recovered"), nil }
	t.Cleanup(func() { CacheDir, RecoveredDir = old, oldRecovered; mem = map[string][]byte{} })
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

// A recovered text goes with its account or its book, and with no other.
func TestRecoveredTextsAreWiped(t *testing.T) {
	pin(t)
	now := time.Now()
	exists := func(f string) bool { _, err := os.Stat(f); return err == nil }
	files := map[string]string{}
	for name, k := range map[string]Key{
		"ana b1": {Server: "https://s", Account: "ana", Book: "b1", Note: "sub/n.md"},
		"ana b2": {Server: "https://s", Account: "ana", Book: "b2", Note: "n.md"},
		"bia b1": {Server: "https://s", Account: "bia", Book: "b1", Note: "n.md"},
		"local":  {Book: "b1", Note: "n.md"},
	} {
		f, err := Recover(k, Gen(), "texto", now)
		if err != nil {
			t.Fatal(err)
		}
		if st, err := os.Stat(f); err != nil || st.Mode().Perm()&0o077 != 0 || !strings.HasSuffix(f, "-n.md") {
			t.Fatalf("%s: %v %v", f, st, err)
		}
		files[name] = f
	}
	gone := func(names ...string) {
		t.Helper()
		for name, f := range files {
			want := true
			for _, n := range names {
				want = want && n != name
			}
			if exists(f) != want {
				t.Fatalf("%s: there %v", name, !want)
			}
		}
	}
	gen := Gen()
	if err := WipeBook("https://s", "ana", "b1"); err != nil {
		t.Fatal(err)
	}
	gone("ana b1")
	// what was open when its access went is not kept any more
	if f, err := Recover(Key{Server: "https://s", Account: "ana", Book: "b1", Note: "n.md"}, gen, "texto", now); err == nil {
		t.Fatalf("kept in %s", f)
	}
	if err := WipeAccount("https://s", "ana"); err != nil {
		t.Fatal(err)
	}
	gone("ana b1", "ana b2")
	old := now.Add(-RecoveredFor - time.Hour)
	if err := os.Chtimes(files["local"], old, old); err != nil {
		t.Fatal(err)
	}
	if _, fresh := SweepRecovered(now); fresh != 1 {
		t.Fatalf("%d to tell", fresh)
	}
	gone("ana b1", "ana b2", "local")
}

// Only lumi's own files count, and only those after the last notice. A file
// somebody else put there is not deleted either.
func TestRecoveredTextsAreToldOnce(t *testing.T) {
	pin(t)
	now := time.Now()
	k := Key{Book: "b1", Note: "n.md"}
	f, err := Recover(k, Gen(), "texto", now)
	if err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join(filepath.Dir(f), "minhas notas.md")
	if err := os.WriteFile(theirs, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-RecoveredFor - time.Hour)
	if err := os.Chtimes(theirs, old, old); err != nil {
		t.Fatal(err)
	}
	if _, fresh := SweepRecovered(now); fresh != 1 {
		t.Fatalf("%d to tell", fresh)
	}
	RecoveredTold(now.Add(time.Second))
	if _, fresh := SweepRecovered(now); fresh != 0 {
		t.Fatalf("%d told again", fresh)
	}
	f, err = Recover(k, Gen(), "outro", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(f, now, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, fresh := SweepRecovered(now); fresh != 1 {
		t.Fatalf("%d to tell after another", fresh)
	}
	if n, _ := Unsent("", "", "b1"); n != 2 {
		t.Fatalf("%d unsent", n)
	}
	// both once more in their last days
	late := now.Add(RecoveredFor - 24*time.Hour)
	RecoveredTold(now.Add(time.Hour))
	if _, fresh := SweepRecovered(now.Add(RecoveredFor / 2)); fresh != 0 {
		t.Fatalf("%d told halfway", fresh)
	}
	if _, fresh := SweepRecovered(late); fresh != 2 {
		t.Fatalf("%d to tell in the last days", fresh)
	}
	RecoveredTold(late)
	if _, fresh := SweepRecovered(late.Add(time.Hour)); fresh != 0 {
		t.Fatalf("%d told again in the last days", fresh)
	}
	if _, err := os.Stat(theirs); err != nil {
		t.Fatal("somebody else's file was deleted")
	}
}

// Two programs share the folder: what one wrote or removed counts for the
// other.
func TestTheLossDateIsReadFromTheDisk(t *testing.T) {
	pin(t)
	now := time.Now()
	file := lostFile("https://s", "ana", "b1")
	other := func(at time.Time) { // the other program's write
		t.Helper()
		b, err := json.Marshal(at)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(file), 0o700)
		}
		if err == nil {
			err = os.WriteFile(file, b, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	old := now.Add(-31 * 24 * time.Hour)

	Found("https://s", "ana", "b1")
	other(old)
	Found("https://s", "ana", "b1")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the date is still there: %v", err)
	}

	other(old)
	if at := LostSince("https://s", "ana", "b1", now); !at.Equal(old) {
		t.Fatalf("lost since %v", at)
	}
	if err := os.Remove(file); err != nil { // found again there
		t.Fatal(err)
	}
	if at := LostSince("https://s", "ana", "b1", now); !at.Equal(now) {
		t.Fatalf("lost since %v", at)
	}

	k := Key{Server: "https://s", Account: "ana", Book: "b1", Note: "n.md"}
	if err := SaveDraft(k, Draft{Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(k.file(drafts), old, old); err != nil {
		t.Fatal(err)
	}
	if n := ExpireLost("https://s", "ana", "b1", now); n != 0 {
		t.Fatal("a draft went on the day of the loss")
	}
	other(old)
	if n := ExpireLost("https://s", "ana", "b1", now); n != 1 {
		t.Fatal("the other program's date was not read")
	}
}
