package feed

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// MovedFile is the note of a file the mirror moved, and when.
type MovedFile struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// BookCache is the per-book sync state that must NOT live in books.yaml
// (SPEC-LIVROS §4.2): the cursor, last_synced_at, and the hash of every
// note body this client last wrote into the mirror folder — the basis of
// the "never overwrite a dirty note" rule.
//
// It lives in the user cache dir (`<UserCacheDir>/lumi/books/<id>.json`,
// 0600), not in the notes folder, so it never travels through iCloud /
// Syncthing / Git with the notes.
type BookCache struct {
	VaultID   string `json:"vault_id"`
	ServerURL string `json:"server_url"` // cursor is per server (§2.4.5)
	Cursor    int64  `json:"cursor"`
	// Head is the head the server last said. A lower one: see WentBack.
	Head         int64                `json:"head,omitempty"`
	LastSyncedAt time.Time            `json:"last_synced_at,omitempty"`
	Notes        map[string]NoteEntry `json:"notes"`
	// MirrorFormat is the on-disk format the folder was last brought to
	// (see MirrorFormat); older mirrors are healed once.
	MirrorFormat int `json:"mirror_format,omitempty"`
	// Stuck holds notes whose file did not receive the server's text: it
	// could not be read, or the server listed but refused to serve them (a 4xx on
	// snapshot/content, e.g. the 404 of LUMI-256). The cursor moves past
	// them so one bad note never freezes the whole mirror (LUMI-254);
	// every later catch-up retries them first.
	Stuck map[string]StuckNote `json:"stuck,omitempty"`
	// Unsynced holds notes this client stopped syncing because the
	// server no longer shows them to this account (a tombstone with
	// reason hidden, a 403 folder_denied, or absent after a
	// folder-rule resync; SPEC-ENTERPRISE §8.8). Their base is gone, the
	// local file is the user's and is never deleted, pushed or imported.
	Unsynced map[string]UnsyncedNote `json:"unsynced,omitempty"`
	// Aliases maps a local id to the server id a re-key gave the note
	// (SPEC-ENTERPRISE §8.7) when the file carries no `id:` line to
	// rewrite (no frontmatter, a canvas).
	Aliases map[string]string `json:"aliases,omitempty"`
	// AliasSince is when each alias was made, by its key: a file with the old id
	// created later is a note of its own.
	AliasSince map[string]time.Time `json:"alias_since,omitempty"`
	// Moved is the old path of a file without an id in its header that the
	// mirror moved -> its note: an editor may still have it open there. The path
	// itself is free for another note.
	Moved map[string]MovedFile `json:"moved_files,omitempty"`
	// Freed is when TakeOver took the file of a hidden note away from a path, by
	// that path: an editor that read it before has another note than the one that
	// is there now.
	Freed map[string]time.Time `json:"freed,omitempty"`
	// Missing holds known notes that were not in the server's list, until the
	// server is asked about each one (a list can miss a live note). The value
	// is what to do when it says 404: missingGone, missingHidden or
	// missingRestored, which the file spells in MissingRestored (forDisk).
	Missing map[string]string `json:"missing,omitempty"`
	// MissingRestored, only in the file, are the notes of Missing whose reason is
	// missingRestored; Missing itself says missingHidden there.
	MissingRestored []string `json:"missing_restored,omitempty"`
	// Waiting are the files of canvases in folders that nobody can tell from new
	// ones: they may be canvases that got another id and moved, and the changes
	// that said so are gone (410). They are sent only when the person says so.
	// The value is the hash of its text (BodyHash): renamed, it still waits.
	Waiting map[string]string `json:"waiting,omitempty"`
	// Restored are the notes with a file here that a server restored from a
	// backup does not have (setAside).
	Restored map[string]NoteEntry `json:"restored,omitempty"`
	// Unproven are the notes whose text here may be newer than the server's, which
	// was restored from a backup: until each was applied, the text here is copied
	// before another takes its place (newerHere).
	Unproven map[string]bool `json:"unproven,omitempty"`
	// NotChecked is the book's folder when ForgetBases last left texts that it could
	// not check and told so (forgetBases).
	NotChecked string `json:"not_checked,omitempty"`
	// MarksLost: the cache on disk was damaged, and with it maybe what says that
	// a file here is of a note this account no longer sees, or of one the server
	// has. `lumi vault sync` creates no note until the person says that the files
	// it lists are new (--new-notes).
	MarksLost bool `json:"marks_lost,omitempty"`

	broken bool            // the file on disk is no cache at all: Save keeps it aside
	seen   map[string]bool // the Unsynced, Waiting, Restored and Unproven keys the file had when it was read
}

// UnsyncedNote is a local file that no longer syncs (see Unsynced).
type UnsyncedNote struct {
	Path   string    `json:"path,omitempty"` // relative to the book folder
	Reason string    `json:"reason"`         // hidden | denied
	Since  time.Time `json:"since"`
	// Hashes of its text (BodyHash), never the text: as last synced, then the
	// last ones its file had (maxHashes).
	Hashes []string `json:"hashes,omitempty"`
}

// StuckNote is a note a catch-up could not apply, kept for retry.
type StuckNote struct {
	Path  string `json:"path"`
	Title string `json:"title,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Err   string `json:"error"`

	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// NoteEntry records what the mirror last wrote for a note.
type NoteEntry struct {
	Path string `json:"path"` // relative to the book folder
	// Seq is where in the book's changes the server last showed the note.
	Seq  int64  `json:"seq,omitempty"`
	Hash string `json:"hash"` // sha256 of the body (frontmatter excluded)
	// Plain: the file had no id in its header at the last sync, so only its
	// path says which note it is (the server made the id from the path).
	Plain bool `json:"plain,omitempty"`
	// Header: the file had an id in its header (or is a canvas). An entry
	// with neither was written by a version that did not record this.
	Header bool `json:"header,omitempty"`
	// Size and MTime (ns) of a Plain file when AdoptHeaderIDs last read it.
	Size  int64 `json:"size,omitempty"`
	MTime int64 `json:"mtime,omitempty"`
	// SameSize, SameMTime (ns), SameCTime (ns) and SameInode of the file when
	// Pending last read it and its text was the one of SameHash. The last two are 0
	// where the system has none (fileStamp).
	SameSize  int64  `json:"same_size,omitempty"`
	SameMTime int64  `json:"same_mtime,omitempty"`
	SameCTime int64  `json:"same_ctime,omitempty"`
	SameInode uint64 `json:"same_inode,omitempty"`
	SameHash  string `json:"same_hash,omitempty"`
}

// BodyHash hashes a note body, normalised the way filesystem.ReadNote
// returns it (surrounding whitespace trimmed), so a hash taken from
// server text matches the same body read back from disk.
func BodyHash(body string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(body)))
	return hex.EncodeToString(h[:])
}

// CacheDir returns `<UserCacheDir>/lumi/books`.
func CacheDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "lumi", "books"), nil
}

// LoadCache reads a book's cache. A missing or unreadable file yields a
// fresh cache (cursor 0 = full reconcile), never an error: the cache is
// derived data, but for the marks of the notes this account no longer sees. So
// a damaged one gives what can still be read of it (MarksLost).
func LoadCache(dir, bookID, vaultID, serverURL string) *BookCache {
	c := &BookCache{VaultID: vaultID, ServerURL: serverURL, Notes: map[string]NoteEntry{}}
	if dir == "" {
		return c
	}
	data, err := os.ReadFile(filepath.Join(dir, bookID+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return c
	}
	var disk *BookCache
	if err == nil {
		disk = decodeCache(data)
	}
	if disk == nil {
		c.MarksLost, c.broken = true, true
		return c
	}
	seen := disk.marks()
	if disk.VaultID != vaultID || disk.ServerURL != serverURL {
		// Rebound or switched server: seq is per server, start over, but
		// keep note hashes (the files on disk did not change).
		c.Notes = disk.Notes
		for id, e := range c.Notes {
			e.Seq = 0
			c.Notes[id] = e
		}
		c.Restored, c.Unproven = disk.Restored, disk.Unproven
		c.Unsynced = disk.Unsynced
		c.Aliases = disk.Aliases
		c.AliasSince = disk.AliasSince
		c.Moved = disk.Moved
		c.Waiting, c.seen = disk.Waiting, seen
		c.Freed = disk.Freed
		c.MarksLost = disk.MarksLost
		if c.Notes == nil {
			c.Notes = map[string]NoteEntry{}
		}
		return c
	}
	if disk.Notes == nil {
		disk.Notes = map[string]NoteEntry{}
	}
	disk.seen = seen
	return disk
}

// forDisk is c as the file has it. A lumi from before Restored drops what it does
// not know, deletes the clean file of a missing note whose reason it does not know,
// and sends a file of an unknown note as a new one. So it reads "hidden" for all of
// them: it leaves the files where they are and sends them to nobody.
//
// Known limit: once an older lumi saved the cache, which of them a restored server
// lacks is lost. They stay hidden here, also for --new-notes, until the server lists
// them again. A copy of the file under another name, without the id in its header
// and with a change in its text, goes as a new note. A file of its own, which older
// ones do not touch, would keep the list.
func (c *BookCache) forDisk() *BookCache {
	d := *c
	d.MissingRestored = nil
	d.Missing = maps.Clone(c.Missing)
	for id, why := range d.Missing {
		if why == missingRestored {
			d.Missing[id] = missingHidden
			d.MissingRestored = append(d.MissingRestored, id)
		}
	}
	slices.Sort(d.MissingRestored)
	if len(c.Restored) > 0 {
		d.Unsynced = maps.Clone(c.Unsynced)
		if d.Unsynced == nil {
			d.Unsynced = map[string]UnsyncedNote{}
		}
		for id, e := range c.Restored {
			u := UnsyncedNote{Path: e.Path, Reason: UnsyncedHidden, Since: time.Now().UTC()}
			u.addHash(e.Hash)
			d.Unsynced[id] = u
		}
	}
	return &d
}

// fromDisk undoes forDisk. What an older lumi dropped stays hidden.
func (c *BookCache) fromDisk() *BookCache {
	for _, id := range c.MissingRestored {
		if c.Missing[id] == missingHidden {
			c.Missing[id] = missingRestored
		}
	}
	c.MissingRestored = nil
	for id := range c.Restored {
		delete(c.Unsynced, id)
	}
	return c
}

// decodeCache reads a cache; nil when data is not a JSON object. A field, or an
// entry of one, with a value of another type loses only itself.
func decodeCache(data []byte) *BookCache {
	c := &BookCache{}
	if json.Unmarshal(data, c) == nil && bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return c.fromDisk()
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil || raw == nil {
		return nil
	}
	c = &BookCache{}
	for key, into := range map[string]any{"vault_id": &c.VaultID, "server_url": &c.ServerURL, "cursor": &c.Cursor, "head": &c.Head,
		"last_synced_at": &c.LastSyncedAt, "mirror_format": &c.MirrorFormat, "marks_lost": &c.MarksLost, "not_checked": &c.NotChecked} {
		if v, ok := raw[key]; ok {
			_ = json.Unmarshal(v, into) // else zero: read again from the server
		}
	}
	var lost [5]bool
	sound := func(v json.RawMessage) (e NoteEntry) {
		_ = json.Unmarshal(v, &e) // the fields that are
		return e
	}
	c.Notes, lost[0] = decodeMap(raw["notes"], sound)
	c.Restored, lost[4] = decodeMap(raw["restored"], sound)
	c.Unsynced, lost[1] = decodeMap(raw["unsynced"], func(v json.RawMessage) UnsyncedNote {
		var f struct {
			Path, Reason  string
			Since, Hashes json.RawMessage
		}
		_ = json.Unmarshal(v, &f)
		u := UnsyncedNote{Path: f.Path, Reason: UnsyncedHidden}
		if f.Reason == UnsyncedDenied {
			u.Reason = UnsyncedDenied
		}
		if json.Unmarshal(f.Since, &u.Since) != nil || u.Since.IsZero() {
			u.Since = time.Now().UTC() // the files that are here are not newer (IsNewer)
		}
		_ = json.Unmarshal(f.Hashes, &u.Hashes)
		return u
	})
	c.Aliases, lost[2] = decodeMap[string](raw["aliases"], nil)
	c.Missing, lost[3] = decodeMap(raw["missing"], func(json.RawMessage) string { return missingHidden })
	c.Unproven, _ = decodeMap(raw["unproven"], func(json.RawMessage) bool { return true })
	if v, ok := raw["missing_restored"]; ok {
		_ = json.Unmarshal(v, &c.MissingRestored) // else they stay hidden
	}
	c.Waiting, _ = decodeMap(raw["waiting"], func(json.RawMessage) string { return "" })
	c.Stuck, _ = decodeMap[StuckNote](raw["stuck"], nil)
	c.AliasSince, _ = decodeMap[time.Time](raw["alias_since"], nil)
	c.Moved, _ = decodeMap[MovedFile](raw["moved_files"], nil)
	c.Freed, _ = decodeMap[time.Time](raw["freed"], nil)
	for _, l := range lost {
		c.MarksLost = c.MarksLost || l
	}
	return c.fromDisk()
}

// decodeMap reads an object entry by entry. mend is what to keep of one that does
// not decode; without it that one goes. lost: something did not decode.
func decodeMap[T any](raw json.RawMessage, mend func(json.RawMessage) T) (m map[string]T, lost bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var each map[string]json.RawMessage
	if json.Unmarshal(raw, &each) != nil {
		return nil, true
	}
	m = map[string]T{}
	for k, v := range each {
		var e T
		if json.Unmarshal(v, &e) != nil {
			lost = true
			if mend == nil {
				continue
			}
			e = mend(v)
		}
		m[k] = e
	}
	return m, lost
}

func (c *BookCache) unproven(id string) {
	if c.Unproven == nil {
		c.Unproven = map[string]bool{}
	}
	c.Unproven[id] = true
}

func (c *BookCache) marks() map[string]bool {
	out := make(map[string]bool, len(c.Unsynced)+len(c.Waiting))
	for id := range c.Unsynced {
		out["u"+id] = true
	}
	for rel := range c.Waiting {
		out["w"+rel] = true
	}
	for id := range c.Restored {
		out["r"+id] = true
	}
	for id := range c.Unproven {
		out["p"+id] = true
	}
	return out
}

// keepMarks takes the marks another lumi (the app, a command) wrote to the file
// since c was read: without one, the text of a hidden note could be sent as a new
// one. A mark that c had and removed stays removed.
func (c *BookCache) keepMarks(file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	disk := decodeCache(data)
	if disk == nil || disk.VaultID != c.VaultID || disk.ServerURL != c.ServerURL {
		return
	}
	for id, u := range disk.Unsynced {
		if _, ok := c.Unsynced[id]; ok || c.seen["u"+id] {
			continue
		}
		if c.Unsynced == nil {
			c.Unsynced = map[string]UnsyncedNote{}
		}
		c.Unsynced[id] = u
		delete(c.Notes, id)
		delete(c.Stuck, id)
	}
	for id, e := range disk.Restored {
		if _, ok := c.Restored[id]; ok || c.seen["r"+id] {
			continue
		}
		if c.Restored == nil {
			c.Restored = map[string]NoteEntry{}
		}
		c.Restored[id] = e
		delete(c.Notes, id)
	}
	for id := range disk.Unproven {
		if !c.seen["p"+id] {
			c.unproven(id)
		}
	}
	for rel, h := range disk.Waiting {
		if _, ok := c.Waiting[rel]; !ok && !c.seen["w"+rel] {
			if c.Waiting == nil {
				c.Waiting = map[string]string{}
			}
			c.Waiting[rel] = h
		}
	}
}

// Save writes the cache atomically at 0600. Of what another process saved since
// this one read it, only the marks are kept: the rest is found again.
func (c *BookCache) Save(dir, bookID string) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file := filepath.Join(dir, bookID+".json")
	c.keepMarks(file)
	data, err := json.MarshalIndent(c.forDisk(), "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".cache-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if c.broken {
		old, err := os.ReadFile(file)
		if err == nil && decodeCache(old) == nil || err != nil && !errors.Is(err, os.ErrNotExist) {
			// for who wants to see what happened to it
			aside := filepath.Join(dir, bookID+".broken-"+time.Now().Format("20060102-150405")+".json")
			if err := os.Rename(file, aside); err != nil {
				return fmt.Errorf("save cache: %w", err)
			}
		}
		c.broken = false
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return fmt.Errorf("save cache: %w", err)
	}
	c.seen = c.marks()
	return nil
}
