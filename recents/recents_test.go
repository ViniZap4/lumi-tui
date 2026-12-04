package recents

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func isolate(t *testing.T) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "state", "recents.json")
	old := FileFn
	FileFn = func() string { return f }
	t.Cleanup(func() { FileFn = old })
	return f
}

func TestOpenedOrdersDedupsAndCaps(t *testing.T) {
	f := isolate(t)
	base := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for i := 0; i < Max+3; i++ {
		if err := Opened(Entry{Root: "/b", Path: "n" + strconv.Itoa(i) + ".md", At: base.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	// reopening an older note moves it to the front, once
	if err := Opened(Entry{Root: "/b/", Path: "n5.md", Title: "Cinco", At: base.Add(3 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if len(got) != Max {
		t.Fatalf("len %d, want %d", len(got), Max)
	}
	if got[0].Path != "n5.md" || got[0].Title != "Cinco" {
		t.Fatalf("front = %+v", got[0])
	}
	seen := map[string]bool{}
	for _, e := range got {
		if seen[e.Path] {
			t.Fatalf("duplicate %s", e.Path)
		}
		seen[e.Path] = true
	}
	if st, err := os.Stat(f); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("file mode: %v %v", st, err)
	}
}

func TestForgetAndClearAccount(t *testing.T) {
	isolate(t)
	now := time.Now()
	_ = Opened(Entry{Root: "/local", Path: "a.md", At: now})
	_ = Opened(Entry{Root: "/srv", Path: "b.md", Account: "ana@lumi.example", At: now.Add(time.Second)})
	_ = Opened(Entry{Root: "/srv", Path: "c.md", Account: "ana@lumi.example", At: now.Add(2 * time.Second)})
	if err := ClearAccount("ana@lumi.example"); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if len(got) != 1 || got[0].Path != "a.md" {
		t.Fatalf("after sign-out: %+v", got)
	}
	_ = Forget("/local", "a.md")
	if len(Load()) != 0 {
		t.Fatal("forget kept the note")
	}
}

func TestDisabledWithoutFile(t *testing.T) {
	old := FileFn
	FileFn = func() string { return "" }
	defer func() { FileFn = old }()
	if err := Opened(Entry{Root: "/b", Path: "x.md"}); err != nil || Load() != nil {
		t.Fatal("no file must be a no-op")
	}
}

func TestRelative(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.Local)
	cases := []struct {
		at   time.Time
		want string
	}{
		{now.Add(-20 * time.Second), "agora"},
		{now.Add(-5 * time.Minute), "há 5 min"},
		{now.Add(-3 * time.Hour), "há 3 h"},
		{now.Add(-20 * time.Hour), "ontem"},
		{now.AddDate(0, 0, -3), "há 3 dias"},
		{time.Date(2026, 11, 2, 10, 0, 0, 0, time.Local), "2 nov"},
	}
	for _, c := range cases {
		if got := Relative(c.at, now); got != c.want {
			t.Errorf("Relative(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}

func TestOfFiltersOneBook(t *testing.T) {
	now := time.Now()
	list := []Entry{
		{BookID: "a", Root: "/a", Path: "1.md", At: now},
		{BookID: "b", Root: "/b", Path: "2.md", At: now},
		{Root: "/a/", Path: "3.md", At: now},
		{BookID: "a", Root: "/a", Path: "4.md", At: now},
	}
	if got := Of(list, "a", "/a", 0); len(got) != 3 || got[1].Path != "3.md" {
		t.Fatalf("by id or folder: %+v", got)
	}
	if got := Of(list, "a", "", 2); len(got) != 2 || got[1].Path != "4.md" {
		t.Fatalf("by id, limited: %+v", got)
	}
	if Show > Max {
		t.Fatal("Show must fit in Max")
	}
}
