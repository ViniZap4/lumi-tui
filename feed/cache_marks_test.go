package feed

import (
	"testing"
	"time"
)

// Two processes have the cache of a book open (the app and a command). The one that
// saves last does not lose the marks the other made, or a hidden note's text could
// be sent as a new one; and a mark that it took away does not come back.
func TestTheCacheKeepsTheMarksOfAnotherProcess(t *testing.T) {
	dir := t.TempDir()
	load := func() *BookCache { return LoadCache(dir, "b", "v", "s") }
	first := load()
	for _, id := range []string{"a", "b", "c"} {
		first.Notes[id] = NoteEntry{Path: id + ".md"}
	}
	first.Unsynced = map[string]UnsyncedNote{"velha": {Path: "velha.md", Reason: UnsyncedHidden}}
	save := func(c *BookCache) {
		t.Helper()
		if err := c.Save(dir, "b"); err != nil {
			t.Fatal(err)
		}
	}
	save(first)
	app, cmd := load(), load()
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	delete(cmd.Notes, "a")
	cmd.Unsynced["a"] = UnsyncedNote{Path: "a.md", Reason: UnsyncedHidden, Since: at, Hashes: []string{"h"}}
	cmd.Waiting = map[string]string{"sub/x.canvas": "h"}
	save(cmd)
	delete(app.Unsynced, "velha") // shown again
	app.Notes["velha"] = NoteEntry{Path: "velha.md"}
	app.Cursor = 9
	for range 2 {
		save(app)
		got := load()
		if u, ok := got.Unsynced["a"]; !ok || !u.Since.Equal(at) || len(u.Hashes) != 1 || len(got.Unsynced) != 1 || got.Waiting["sub/x.canvas"] != "h" || got.Cursor != 9 {
			t.Fatalf("%+v", got)
		}
		if _, ok := got.Notes["a"]; ok || len(got.Notes) != 3 {
			t.Fatalf("notes %v", got.Notes)
		}
	}
	delete(app.Unsynced, "a") // now it knows, and settles it
	delete(app.Waiting, "sub/x.canvas")
	save(app)
	if got := load(); len(got.Unsynced)+len(got.Waiting) != 0 {
		t.Fatalf("back again: %+v", got)
	}
	// another server's marks say nothing here
	save(cmd)
	other := LoadCache(dir, "b", "v", "other")
	other.Unsynced = nil
	save(other)
	if got := LoadCache(dir, "b", "v", "other"); len(got.Unsynced) != 0 {
		t.Fatalf("%+v", got)
	}
}
