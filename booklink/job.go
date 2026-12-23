package booklink

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/vinizap/lumi/tui-client/attachments"
)

// JobVersion is the job file format.
const JobVersion = 1

// Mode of a link job.
const (
	ModeCreate = "create"
	ModeMerge  = "merge"
)

// Job is the resumable upload state (§2.3). It holds paths, hashes and
// keys, never content or secrets.
type Job struct {
	V       int     `json:"v"`
	Job     string  `json:"job"`
	Server  string  `json:"server"`
	Account string  `json:"account,omitempty"`
	Vault   *string `json:"vault"`
	Mode    string  `json:"mode"`
	Name    string  `json:"name,omitempty"`
	BookID  string  `json:"book_id,omitempty"`
	Root    string  `json:"root,omitempty"`
	// Accepted: the disclosure was accepted for this job (resume does not
	// ask again).
	Accepted bool `json:"accepted,omitempty"`
	// DryRunDone: merge conflicts were already collected and resolved.
	DryRunDone bool    `json:"dry_run_done,omitempty"`
	Files      []Entry `json:"files"`

	StartedAt time.Time `json:"started_at"`
	// ElapsedMS and BytesSent accumulate over every run of the job.
	ElapsedMS int64 `json:"elapsed_ms,omitempty"`
	BytesSent int64 `json:"bytes_sent,omitempty"`
	Batches   int   `json:"batches,omitempty"`
	Resumed   int   `json:"resumed,omitempty"`

	path string
}

// VaultID is the target vault ("" until created).
func (j *Job) VaultID() string {
	if j.Vault == nil {
		return ""
	}
	return *j.Vault
}

// SetVault records the target vault.
func (j *Job) SetVault(id string) { j.Vault = &id }

// Path is where the job is stored.
func (j *Job) Path() string { return j.path }

// NewJob builds a job over a manifest, stored at path.
func NewJob(path, server, account, mode, name string, m *Manifest) *Job {
	return &Job{V: JobVersion, Job: NewULID(), Server: server, Account: account, Mode: mode,
		Name: name, Files: m.Entries, StartedAt: time.Now().UTC().Truncate(time.Second), path: path}
}

// CachePath is the default job location, <UserCacheDir>/lumi/books/<id>.link.json.
func CachePath(cacheDir, bookID string) string {
	return filepath.Join(cacheDir, bookID+".link.json")
}

// InBookPath is the per-book option: <book>/.lumi/link.json (owner decision 2).
func InBookPath(root string) string { return filepath.Join(root, ".lumi", "link.json") }

// ErrNoJob: no job file at the location.
var ErrNoJob = errors.New("no link job")

// LoadJob reads a job file.
func LoadJob(path string) (*Job, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, ErrNoJob
	}
	if err != nil {
		return nil, err
	}
	var j Job
	if err := json.Unmarshal(data, &j); err != nil {
		return nil, fmt.Errorf("link job %s: %w", path, err)
	}
	if j.V > JobVersion {
		return nil, fmt.Errorf("link job %s: format v%d is newer than v%d", path, j.V, JobVersion)
	}
	j.path = path
	return &j, nil
}

// Save writes the job atomically (temp file in the same folder, fsync,
// rename) at 0600.
func (j *Job) Save() error {
	if j.path == "" {
		return errors.New("link job has no path")
	}
	data, err := marshalIndent(j)
	if err != nil {
		return err
	}
	dir := filepath.Dir(j.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".link-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, j.path)
}

// Remaining counts entries still to send.
func (j *Job) Remaining() int {
	n := 0
	for _, e := range j.Files {
		if e.State == StatePending {
			n++
		}
	}
	return n
}

// Unfinished: something is still pending, or a failure/conflict needs
// attention ("Subida incompleta", §2.6).
func (j *Job) Unfinished() bool {
	for _, e := range j.Files {
		if e.State == StatePending || e.State == StateFailed {
			return true
		}
	}
	return false
}

// CopiesSent counts the conflict copies in root that this job sent: an older
// lumi listed them like any note.
func (j *Job) CopiesSent(root string) (n int) {
	for _, e := range j.Files {
		if (e.State != StateSent && e.State != StateExists) || !attachments.IsConflictCopy(e.Path) {
			continue
		}
		if fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(e.Path))); err == nil && fi.Mode().IsRegular() {
			n++
		}
	}
	return n
}

// Refresh merges a fresh scan into a job being resumed (§2.3): a sent
// entry whose size or sha256 changed goes back to pending (it will be an
// edit under the merge rules); a file that vanished is failed; a new file
// is appended as pending. Returns how many entries changed.
func (j *Job) Refresh(m *Manifest) int {
	cur := map[string]Entry{}
	for _, e := range m.Entries {
		cur[e.Path] = e
	}
	changed := 0
	seen := map[string]bool{}
	for i := range j.Files {
		e := &j.Files[i]
		seen[e.Path] = true
		now, ok := cur[e.Path]
		if !ok && attachments.IsConflictCopy(e.Path) {
			continue // a job of an older lumi listed it; see below
		}
		if !ok {
			if e.State != StateFailed || e.Err != ReasonVanished {
				changed++
			}
			e.State, e.Err = StateFailed, ReasonVanished
			continue
		}
		if now.SHA256 != e.SHA256 || now.Size != e.Size {
			changed++
			e.SHA256, e.Size, e.MTime, e.NoteID = now.SHA256, now.Size, now.MTime, now.NoteID
			e.Sensitive = now.Sensitive
			if now.State == StateSkipped {
				e.State, e.Err = StateSkipped, now.Err
			} else {
				e.State, e.Err, e.Status = StatePending, "", ""
			}
		} else if e.State == StateFailed && e.Err == ReasonVanished {
			e.State, e.Err = StatePending, ""
			changed++
		}
		e.Sensitive = now.Sensitive
	}
	// a conflict copy not sent yet stays here; one already sent is history
	j.Files = slices.DeleteFunc(j.Files, func(e Entry) bool {
		_, listed := cur[e.Path]
		return !listed && attachments.IsConflictCopy(e.Path) && e.State != StateSent && e.State != StateExists
	})
	for _, e := range m.Entries {
		if !seen[e.Path] {
			j.Files = append(j.Files, e)
			changed++
		}
	}
	return changed
}
