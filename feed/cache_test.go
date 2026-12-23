package feed

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// damaged is what LoadCache gives of a sound cache whose file has now in the
// place of old.
func damaged(t *testing.T, old, now string) *BookCache {
	t.Helper()
	dir := t.TempDir()
	at := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	sound := &BookCache{VaultID: "v", ServerURL: "https://s.example", Cursor: 7, LastSyncedAt: at,
		Notes: map[string]NoteEntry{"a": {Path: "a.md", Hash: "h", Header: true}},
		Unsynced: map[string]UnsyncedNote{
			"h1": {Path: "h1.md", Reason: UnsyncedHidden, Since: at, Hashes: []string{"x1"}},
			"h2": {Path: "h2.md", Reason: UnsyncedDenied, Since: at.Add(time.Hour), Hashes: []string{"x2"}}},
		Aliases: map[string]string{"h0": "h1"},
		Missing: map[string]string{"a": missingGone}}
	if err := sound.Save(dir, "b"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "b.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), old); n != 1 {
		t.Fatalf("setup: %q is there %d times in\n%s", old, n, data)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(data), old, now, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	return LoadCache(dir, "b", "v", "https://s.example")
}

// A value of the wrong type in one field loses that field, never the marks of
// the notes this account no longer sees: without them their files would be sent
// as new notes.
func TestDamagedCacheKeepsTheMarks(t *testing.T) {
	for name, c := range map[string]struct {
		old, now string
		lost     bool
	}{
		"cursor":           {`"cursor": 7`, `"cursor": "sete"`, false},
		"time":             {`"last_synced_at": "2026-11-22T12:00:00Z"`, `"last_synced_at": "ontem"`, false},
		"server":           {`"server_url": "https://s.example"`, `"server_url": 1`, false},
		"a note":           {`"hash": "h"`, `"hash": 1`, true},
		"an alias":         {`"h0": "h1"`, `"h0": 1`, true},
		"what was missing": {`"a": "gone"`, `"a": 1`, true},
		"a mark's reason":  {`"reason": "hidden"`, `"reason": 1`, true},
		"a mark's date":    {`"since": "2026-11-22T12:00:00Z"`, `"since": 3`, true},
	} {
		t.Run(name, func(t *testing.T) {
			got := damaged(t, c.old, c.now)
			h1, h2 := got.Unsynced["h1"], got.Unsynced["h2"]
			if len(got.Unsynced) != 2 || h1.Path != "h1.md" || h1.Reason != UnsyncedHidden || len(h1.Hashes) != 1 || h1.Since.IsZero() || h2.Reason != UnsyncedDenied {
				t.Fatalf("marks %+v", got.Unsynced)
			}
			if got.Notes["a"].Path != "a.md" || got.MarksLost != c.lost {
				t.Fatalf("notes %+v, lost %v", got.Notes, got.MarksLost)
			}
			if name == "what was missing" && got.Missing["a"] != missingHidden {
				t.Fatalf("missing %v", got.Missing)
			}
			if name == "a mark's date" && time.Since(h1.Since) > time.Minute {
				t.Fatalf("a file that is here would be newer than the mark: %v", h1.Since)
			}
		})
	}
	if got := damaged(t, `"unsynced": {`, `"unsynced": 1, "x": {`); !got.MarksLost || got.Notes["a"].Path != "a.md" {
		t.Fatalf("all the marks: %+v", got)
	}
}

// A file that is no cache at all is kept aside by the first save, and that it
// lost something is known until somebody was told.
func TestBrokenCacheIsKeptAside(t *testing.T) {
	for _, now := range []string{"", "[", "null", "[]"} {
		dir := t.TempDir()
		file := filepath.Join(dir, "b.json")
		if err := os.WriteFile(file, []byte(now), 0o600); err != nil {
			t.Fatal(err)
		}
		load := func() *BookCache { return LoadCache(dir, "b", "v", "s") }
		one, two := load(), load() // reading changes nothing: both see it
		for _, c := range []*BookCache{one, two} {
			if !c.MarksLost || c.Notes == nil {
				t.Fatalf("%q: %+v", now, c)
			}
			if err := c.Save(dir, "b"); err != nil { // the second finds a sound one
				t.Fatal(err)
			}
		}
		aside, _ := filepath.Glob(filepath.Join(dir, "b.broken-*.json"))
		if len(aside) != 1 {
			t.Fatalf("%q: aside %v", now, aside)
		}
		if data, err := os.ReadFile(aside[0]); err != nil || string(data) != now {
			t.Fatalf("aside has %q, %v, want %q", data, err, now)
		}
		if c := load(); !c.MarksLost || c.broken {
			t.Fatalf("%q: after the save %+v", now, c)
		}
	}
	if LoadCache(t.TempDir(), "b", "v", "s").MarksLost {
		t.Fatal("no cache yet is nothing lost")
	}
}

// The file says "hidden" for all that a restored server lacks: an older lumi drops
// the keys it does not know, and would delete the files or send them as new notes.
func TestTheCacheTellsAnOlderLumiToLeaveRestoredFilesAlone(t *testing.T) {
	dir := t.TempDir()
	c := LoadCache(dir, "b", "v", "s")
	c.Notes["m"] = NoteEntry{Path: "m.md", Hash: "h"}
	c.Missing = map[string]string{"m": missingRestored, "g": missingGone, "h": missingHidden}
	c.Restored = map[string]NoteEntry{"r": {Path: "r.md", Hash: "hr"}}
	c.Unsynced = map[string]UnsyncedNote{"u": {Path: "u.md", Reason: UnsyncedDenied}}
	if err := c.Save(dir, "b"); err != nil {
		t.Fatal(err)
	}
	if c.Missing["m"] != missingRestored || len(c.Unsynced) != 1 {
		t.Fatalf("saving changed it: %+v", c)
	}
	file := filepath.Join(dir, "b.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var old map[string]any
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	missing, unsynced := old["missing"].(map[string]any), old["unsynced"].(map[string]any)
	if r, _ := unsynced["r"].(map[string]any); missing["m"] != "hidden" || missing["g"] != "gone" || r["path"] != "r.md" || r["reason"] != "hidden" {
		t.Fatalf("%s", data)
	}
	got := LoadCache(dir, "b", "v", "s")
	if got.Missing["m"] != missingRestored || got.Missing["h"] != missingHidden || got.Restored["r"].Path != "r.md" || unsyncedIn(got, "r") || !unsyncedIn(got, "u") {
		t.Fatalf("%+v", got)
	}
	// the older one saved it
	delete(old, "missing_restored")
	delete(old, "restored")
	delete(old, "unproven")
	if data, err = json.Marshal(old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got = LoadCache(dir, "b", "v", "s"); got.Missing["m"] != missingHidden || !unsyncedIn(got, "r") {
		t.Fatalf("%+v", got)
	}
}

func unsyncedIn(c *BookCache, id string) bool { _, ok := c.Unsynced[id]; return ok }
