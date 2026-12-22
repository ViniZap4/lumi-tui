package feed

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BookCache is the per-book sync state that must NOT live in books.yaml
// (SPEC-LIVROS §4.2): the cursor, last_synced_at, and the hash of every
// note body this client last wrote into the mirror folder — the basis of
// the "never overwrite a dirty note" rule.
//
// It lives in the user cache dir (`<UserCacheDir>/lumi/books/<id>.json`,
// 0600), not in the notes folder, so it never travels through iCloud /
// Syncthing / Git with the notes.
type BookCache struct {
	VaultID      string               `json:"vault_id"`
	ServerURL    string               `json:"server_url"` // cursor is per server (§2.4.5)
	Cursor       int64                `json:"cursor"`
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
	// Missing holds known notes that were not in the server's list, until the
	// server is asked about each one (a list can miss a live note). The value
	// is what to do when it says 404: missingGone or missingHidden.
	Missing map[string]string `json:"missing,omitempty"`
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
// derived data.
func LoadCache(dir, bookID, vaultID, serverURL string) *BookCache {
	c := &BookCache{VaultID: vaultID, ServerURL: serverURL, Notes: map[string]NoteEntry{}}
	if dir == "" {
		return c
	}
	data, err := os.ReadFile(filepath.Join(dir, bookID+".json"))
	if err != nil {
		return c
	}
	var disk BookCache
	if json.Unmarshal(data, &disk) != nil {
		return c
	}
	if disk.VaultID != vaultID || disk.ServerURL != serverURL {
		// Rebound or switched server: seq is per server, start over, but
		// keep note hashes (the files on disk did not change).
		c.Notes = disk.Notes
		c.Unsynced = disk.Unsynced
		c.Aliases = disk.Aliases
		if c.Notes == nil {
			c.Notes = map[string]NoteEntry{}
		}
		return c
	}
	if disk.Notes == nil {
		disk.Notes = map[string]NoteEntry{}
	}
	return &disk
}

// Save writes the cache atomically at 0600.
func (c *BookCache) Save(dir, bookID string) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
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
	if err := os.Rename(tmp.Name(), filepath.Join(dir, bookID+".json")); err != nil {
		return fmt.Errorf("save cache: %w", err)
	}
	return nil
}
