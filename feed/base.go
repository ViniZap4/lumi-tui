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

	"github.com/vinizap/lumi/tui-client/account"
)

// Base is the version of a note the local file was last in sync with: the
// GET /snapshot taken when the mirror, clone or sync last wrote the file,
// or right after a successful push (CRDT-CLIENT-PROTOCOL §7.1 step 1).
// State is the base64 full Yjs document; it is what POST /diff needs as
// `base_state` to merge the local edit 3-way instead of overwriting.
//
// CRDTEpoch is the lineage the state belongs to (CRDT-CLIENT-PROTOCOL
// §12.5): a push never merges a base into a different history. Empty
// for bases saved before the server had epochs (fallback check).
type Base struct {
	NoteID      string    `json:"note_id"`
	CRDTEpoch   string    `json:"crdt_epoch,omitempty"`
	Text        string    `json:"text"`
	VectorClock string    `json:"vector_clock"`
	State       string    `json:"state"`
	SavedAt     time.Time `json:"saved_at"`
}

// EditBase converts the stored base to the push seam's shape.
func (b *Base) EditBase() account.EditBase {
	return account.EditBase{Text: b.Text, VectorClock: b.VectorClock, State: b.State}
}

// BaseStore keeps one base file per note under the book's cache:
// `<UserCacheDir>/lumi/books/<bookID>.bases/<sha256(noteID)>.json`, 0600.
// Never in the notes folder (it would travel with the notes through
// iCloud / Syncthing / Git) and never in books.yaml. A zero BaseStore
// (Dir "") stores nothing.
type BaseStore struct {
	Dir string
}

// BasesFor returns the base store of one book.
func BasesFor(cacheDir, bookID string) BaseStore {
	if cacheDir == "" || bookID == "" {
		return BaseStore{}
	}
	return BaseStore{Dir: filepath.Join(cacheDir, bookID+".bases")}
}

func (s BaseStore) file(noteID string) string {
	h := sha256.Sum256([]byte(noteID))
	return filepath.Join(s.Dir, hex.EncodeToString(h[:20])+".json")
}

// Load returns the stored base for noteID. A missing, unreadable or
// foreign file is "no base" — the cache is derived data.
func (s BaseStore) Load(noteID string) (*Base, bool) {
	if s.Dir == "" {
		return nil, false
	}
	data, err := os.ReadFile(s.file(noteID))
	if err != nil {
		return nil, false
	}
	var b Base
	if json.Unmarshal(data, &b) != nil || b.NoteID != noteID || b.State == "" {
		return nil, false
	}
	return &b, true
}

// Save writes the base atomically at 0600.
func (s BaseStore) Save(b Base) error {
	if s.Dir == "" {
		return nil
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	return s.write(s.file(b.NoteID), b, false)
}

// Sent is a push without an answer yet: what went to the server, kept beside the
// base from before the request until its result is recorded. The server may have
// it or not, and the same edit sent again from the same base would be there twice.
type Sent struct {
	Base Base   `json:"base"`
	Text string `json:"text"`
	// Body is the text the file had then. Text also has what others wrote when
	// the push before had no answer either.
	Body string `json:"body"`
	// Stored is the hash of the base file as it was then. Another lumi, an older
	// one too, saves a new base after it recorded an answer: from then on the
	// mark says nothing.
	Stored string `json:"stored"`

	broken bool // the file is there and cannot be read: something was sent
}

func (s BaseStore) sentFile(noteID string) string {
	return strings.TrimSuffix(s.file(noteID), ".json") + ".sent"
}

// stored is the hash of the base file of noteID, "" without one.
func (s BaseStore) stored(noteID string) string {
	data, err := os.ReadFile(s.file(noteID))
	if err != nil {
		return ""
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// LoadSent returns the push of noteID that got no answer. A mark that cannot be
// read still says that there was one (broken). One made before the base that is
// stored now is over, and goes.
func (s BaseStore) LoadSent(noteID string) (*Sent, bool) {
	m, over := s.readSent(noteID)
	if over {
		_ = s.DropSent(noteID)
	}
	return m, m != nil
}

// marked is the names of the marks there are: one look at the folder, not one for
// every note.
func (s BaseStore) marked() map[string]bool {
	if s.Dir == "" {
		return nil
	}
	d, err := os.Open(s.Dir)
	if err != nil {
		return nil
	}
	defer d.Close()
	names, _ := d.Readdirnames(-1)
	var out map[string]bool
	for _, n := range names {
		if strings.HasSuffix(n, ".sent") {
			if out == nil {
				out = map[string]bool{}
			}
			out[n] = true
		}
	}
	return out
}

// readSent changes nothing. over: there is a mark, and it is over.
func (s BaseStore) readSent(noteID string) (m *Sent, over bool) {
	if s.Dir == "" {
		return nil, false
	}
	data, err := os.ReadFile(s.sentFile(noteID))
	if os.IsNotExist(err) {
		return nil, false
	}
	m = &Sent{}
	if err != nil || json.Unmarshal(data, m) != nil || m.Base.NoteID != noteID || m.Base.State == "" {
		return &Sent{broken: true}, false
	}
	if m.Stored != s.stored(noteID) {
		return nil, true
	}
	return m, false
}

// SaveSent writes the mark atomically at 0600, for the base file as it is now.
func (s BaseStore) SaveSent(m Sent) error {
	if s.Dir == "" {
		return nil
	}
	m.Stored = s.stored(m.Base.NoteID)
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	return s.write(s.sentFile(m.Base.NoteID), m, true)
}

// moveSent gives the mark to the note's new id, whose base is stored by now.
func (s BaseStore) moveSent(oldID, newID string) error {
	m, ok := s.LoadSent(oldID)
	if !ok {
		return nil
	}
	if m.broken {
		return os.Rename(s.sentFile(oldID), s.sentFile(newID))
	}
	m.Base.NoteID = newID
	return s.SaveSent(*m)
}

// DropSent removes the mark (missing is fine).
func (s BaseStore) DropSent(noteID string) error {
	if s.Dir == "" {
		return nil
	}
	if err := os.Remove(s.sentFile(noteID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// write: with sync the data is on the disk before the file has its name. A base lost
// with the power is made again, so it does not wait for that; a mark is not.
func (s BaseStore) write(file string, v any, sync bool) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, ".base-*.json")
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
	if sync {
		if err := tmp.Sync(); err != nil {
			tmp.Close()
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return fmt.Errorf("save base: %w", err)
	}
	return nil
}

// Delete removes a note's base and its mark (missing is fine).
func (s BaseStore) Delete(noteID string) error {
	if s.Dir == "" {
		return nil
	}
	if err := os.Remove(s.file(noteID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return s.DropSent(noteID)
}
