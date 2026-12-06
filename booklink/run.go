package booklink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
)

// API is what a link job needs from the server.
type API interface {
	ImportAPI
	CreateVault(ctx context.Context, name string) (*account.RemoteVault, error)
	ListFiles(ctx context.Context, vaultID, prefix string) ([]account.RemoteFile, error)
	UploadFile(ctx context.Context, vaultID, rel string, body io.Reader, size int64, createOnly bool) (*account.RemoteFile, error)
}

// Progress is reported after every batch / file.
type Progress struct {
	NotesDone, NotesTotal int
	FilesDone, FilesTotal int
	BytesSent             int64
}

// Hooks lets the command layer steer a run; every field is optional.
type Hooks struct {
	Sleep Sleeper
	// Resolve is handed the merge conflicts of a dry-run and sets each
	// entry's Resolution. Nil (or an entry left empty) means keep_both.
	Resolve func(conflicts []*Entry) error
	// OnVault runs once the target vault exists (bind it in books.yaml).
	OnVault func(v *account.RemoteVault) error
	// Progress is called after each batch and file.
	Progress func(Progress)
	// AfterBatch runs after a batch is saved to the job file; an error
	// aborts the run there (the crash points of the tests).
	AfterBatch func(n int) error
	// Root is the book folder (attachments are read from it).
	Root string
}

// Run executes (or resumes) a job: create the vault when asked, collect
// and resolve conflicts of a merge, upload notes in batches, then
// attachments. The job file is written after every batch, so a kill leaves
// at most one batch pending.
func Run(ctx context.Context, api API, j *Job, h Hooks) (err error) {
	start := time.Now()
	defer func() {
		j.ElapsedMS += time.Since(start).Milliseconds()
		_ = j.Save()
	}()
	if h.Sleep == nil {
		h.Sleep = RealSleep
	}
	if j.VaultID() == "" {
		if j.Mode != ModeCreate {
			return errors.New("link job has no target vault")
		}
		v, cerr := api.CreateVault(ctx, j.Name)
		if cerr != nil {
			return cerr
		}
		j.SetVault(v.ID)
		if err := j.Save(); err != nil {
			return err
		}
		if h.OnVault != nil {
			if err := h.OnVault(v); err != nil {
				return err
			}
		}
	}
	if j.Mode == ModeMerge && !j.DryRunDone {
		if err := CollectConflicts(ctx, api, j, h); err != nil {
			return err
		}
		if err := resolveConflicts(j, h); err != nil {
			return err
		}
		j.DryRunDone = true
		if err := j.Save(); err != nil {
			return err
		}
	}
	if err := uploadNotes(ctx, api, j, h); err != nil {
		return err
	}
	return uploadFiles(ctx, api, j, h)
}

func (j *Job) pendingNotes() []*Entry {
	var out []*Entry
	for i := range j.Files {
		if e := &j.Files[i]; e.State == StatePending && e.IsNote() {
			out = append(out, e)
		}
	}
	return out
}

func readItems(root string, es []*Entry, j *Job) ([]Item, []*Entry) {
	var items []Item
	var kept []*Entry
	for _, e := range es {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.Path)))
		if err != nil {
			e.State, e.Err = StateFailed, ReasonVanished
			continue
		}
		if sum(data) != e.SHA256 { // edited since the scan: send what is on disk now
			e.SHA256, e.Size = sum(data), int64(len(data))
		}
		items = append(items, Item{Key: e.Key, Path: e.Path, Content: string(data), MTime: e.MTime})
		kept = append(kept, e)
	}
	return items, kept
}

func byKey(j *Job) map[string]*Entry {
	m := make(map[string]*Entry, len(j.Files))
	for i := range j.Files {
		m[j.Files[i].Key] = &j.Files[i]
	}
	return m
}

// CollectConflicts runs the dry-run of a merge (on_conflict=skip, nothing
// written, no key consumed) and marks conflicting entries; identical ones
// become `exists` so they are not sent.
func CollectConflicts(ctx context.Context, api API, j *Job, h Hooks) error {
	items, _ := readItems(h.Root, j.pendingNotes(), j)
	keys := byKey(j)
	return SendBatches(ctx, api, j.VaultID(), j.Job, "skip", true, items, h.Sleep,
		func(_ []Item, resp *account.ImportResponse) error {
			for _, r := range resp.Results {
				e := keys[r.Key]
				if e == nil {
					continue
				}
				switch r.Status {
				case "conflict":
					e.State, e.Status = StateConflict, "conflict"
					if r.Conflict != nil {
						e.Conflict = &Conflict{Kind: r.Conflict.Kind, OtherNoteID: r.Conflict.OtherNoteID, OtherPath: r.Conflict.OtherPath}
					}
				case "exists":
					e.State, e.Status, e.ServerID, e.ServerPath = StateExists, "exists", r.NoteID, r.Path
					setEpoch(e, r)
				case "invalid":
					e.State, e.Status, e.Err = StateFailed, "invalid", r.Error
				}
			}
			return nil
		})
}

func setEpoch(e *Entry, r account.ImportResult) {
	if r.Epoch != nil {
		e.Epoch = *r.Epoch
	}
}

func resolveConflicts(j *Job, h Hooks) error {
	var cs []*Entry
	for i := range j.Files {
		if e := &j.Files[i]; e.State == StateConflict && e.IsNote() {
			cs = append(cs, e)
		}
	}
	if len(cs) == 0 {
		return nil
	}
	if h.Resolve != nil {
		if err := h.Resolve(cs); err != nil {
			return err
		}
	}
	for _, e := range cs {
		switch e.Resolution {
		case KeepLocal:
			e.State = StatePending
		case KeepServer:
			e.State, e.Err = StateSkipped, ReasonKeepServer
		case Skip:
			e.State, e.Err = StateSkipped, Skip
		default:
			e.Resolution = KeepBoth
			e.State = StatePending
		}
	}
	return nil
}

func uploadNotes(ctx context.Context, api API, j *Job, h Hooks) error {
	pend := j.pendingNotes()
	total := len(pend)
	if total == 0 {
		return nil
	}
	groups := map[string][]*Entry{}
	for _, e := range pend {
		p := "keep_both"
		if e.Resolution == KeepLocal {
			p = "overwrite"
		}
		groups[p] = append(groups[p], e)
	}
	keys := byKey(j)
	done := 0
	for _, policy := range []string{"keep_both", "overwrite"} {
		es := groups[policy]
		sort.SliceStable(es, func(a, b int) bool { return es[a].Path < es[b].Path })
		items, _ := readItems(h.Root, es, j)
		sentBytes := map[string]int{}
		for _, it := range items {
			sentBytes[it.Key] = len(it.Content)
		}
		err := SendBatches(ctx, api, j.VaultID(), j.Job, policy, false, items, h.Sleep,
			func(batch []Item, resp *account.ImportResponse) error {
				for _, r := range resp.Results {
					if e := keys[r.Key]; e != nil {
						applyResult(e, r)
						if e.State != StatePending {
							done++
						}
						j.BytesSent += int64(sentBytes[r.Key])
					}
				}
				j.Batches++
				if err := j.Save(); err != nil {
					return err
				}
				if h.Progress != nil {
					h.Progress(Progress{NotesDone: done, NotesTotal: total, BytesSent: j.BytesSent})
				}
				if h.AfterBatch != nil {
					return h.AfterBatch(j.Batches)
				}
				return nil
			})
		if err != nil {
			return err
		}
	}
	return nil
}

func applyResult(e *Entry, r account.ImportResult) {
	e.Status, e.ServerID, e.ServerPath, e.Err = r.Status, r.NoteID, r.Path, r.Error
	e.Resolved = r.Resolution
	setEpoch(e, r)
	switch r.Status {
	case "created", "updated":
		e.State, e.Err = StateSent, ""
	case "exists":
		e.State, e.Err = StateExists, ""
	case "conflict":
		e.State = StateConflict
	case "skipped":
		e.State = StateSkipped
		if e.Err == "" {
			e.Err = "skipped"
		}
	default: // invalid, anything unknown
		e.State = StateFailed
		if e.Err == "" {
			e.Err = r.Status
		}
	}
}

func uploadFiles(ctx context.Context, api API, j *Job, h Hooks) error {
	var pend []*Entry
	for i := range j.Files {
		if e := &j.Files[i]; e.State == StatePending && e.Kind == KindFile {
			pend = append(pend, e)
		}
	}
	if len(pend) == 0 {
		return nil
	}
	remote := map[string]string{}
	remoteList, err := withRetry(ctx, h.Sleep, func() ([]account.RemoteFile, error) {
		return api.ListFiles(ctx, j.VaultID(), "")
	})
	if errors.Is(err, account.ErrFilesUnsupported) {
		for _, e := range pend {
			e.State, e.Err = StateSkipped, ReasonUnsupported
		}
		return j.Save()
	}
	if err != nil {
		return err
	}
	for _, f := range remoteList {
		remote[f.Path] = f.SHA256
	}
	for n, e := range pend {
		if sha, ok := remote[e.Path]; ok {
			if sha == e.SHA256 {
				e.State, e.Status = StateExists, "exists"
			} else {
				e.State, e.Err = StateConflict, ReasonFileExists
			}
			continue
		}
		err := sendFile(ctx, api, j, e, h)
		switch {
		case err == nil:
			e.State, e.Status = StateSent, "created"
			j.BytesSent += e.Size
		case errors.Is(err, account.ErrFileExists):
			e.State, e.Err = StateConflict, ReasonFileExists
		case errors.Is(err, account.ErrFilesUnsupported):
			e.State, e.Err = StateSkipped, ReasonUnsupported
		case IsAuth(err):
			return err
		default:
			var api *account.APIError
			if errors.As(err, &api) && (api.Status == http.StatusRequestEntityTooLarge || api.Status == http.StatusUnsupportedMediaType) {
				e.State = StateSkipped
				e.Err = ReasonTooLarge
				if api.Status == http.StatusUnsupportedMediaType {
					e.Err = ReasonUnsupported
				}
			} else if errors.Is(err, context.Canceled) {
				return err
			} else if _, again := retryable(err); again {
				return err // transient and out of attempts: resume later
			} else {
				e.State, e.Err = StateFailed, err.Error()
			}
		}
		if serr := j.Save(); serr != nil {
			return serr
		}
		if h.Progress != nil {
			h.Progress(Progress{FilesDone: n + 1, FilesTotal: len(pend), BytesSent: j.BytesSent})
		}
	}
	return nil
}

func sendFile(ctx context.Context, api API, j *Job, e *Entry, h Hooks) error {
	_, err := withRetry(ctx, h.Sleep, func() (struct{}, error) {
		f, err := os.Open(filepath.Join(h.Root, filepath.FromSlash(e.Path)))
		if err != nil {
			return struct{}{}, fmt.Errorf("%s: %w", ReasonVanished, err)
		}
		defer f.Close()
		_, err = api.UploadFile(ctx, j.VaultID(), e.Path, f, e.Size, true)
		return struct{}{}, err
	})
	return err
}

func withRetry[T any](ctx context.Context, sleep Sleeper, fn func() (T, error)) (T, error) {
	var out T
	var err error
	for attempt := 0; ; attempt++ {
		out, err = fn()
		hint, again := retryable(err)
		if err == nil || !again || attempt+1 >= maxAttempts {
			return out, err
		}
		if serr := sleep(ctx, backoff(attempt, hint)); serr != nil {
			return out, serr
		}
	}
}

// Report is the final account of a job (screen and --json, §2.6).
type Report struct {
	Job          string         `json:"job"`
	Server       string         `json:"server"`
	Vault        string         `json:"vault_id"`
	Mode         string         `json:"mode"`
	Notes        int            `json:"notes"`
	Canvases     int            `json:"canvases"`
	Files        int            `json:"files"`
	Counts       map[string]int `json:"counts"` // per file state
	ServerCounts map[string]int `json:"server_counts"`
	Bytes        int64          `json:"bytes_sent"`
	Elapsed      int64          `json:"elapsed_ms"`
	Resumed      int            `json:"resumed"`
	Epochs       []string       `json:"epoch_range,omitempty"`
	Problems     []Problem      `json:"problems"`
	// Incomplete: the book stays bound but flagged "Subida incompleta".
	Incomplete bool `json:"incomplete"`
}

// Problem is a conflict, skipped, invalid or failed entry.
type Problem struct {
	Path       string `json:"path"`
	State      State  `json:"state"`
	Reason     string `json:"reason,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	Resolved   string `json:"resolved,omitempty"`
	CopyPath   string `json:"server_path,omitempty"`
}

// BuildReport summarises a job.
func BuildReport(j *Job) Report {
	r := Report{Job: j.Job, Server: j.Server, Vault: j.VaultID(), Mode: j.Mode, Counts: map[string]int{},
		ServerCounts: map[string]int{}, Bytes: j.BytesSent, Elapsed: j.ElapsedMS, Resumed: j.Resumed,
		Problems: []Problem{}, Incomplete: j.Unfinished()}
	var epochs []string
	for _, e := range j.Files {
		switch e.Kind {
		case KindNote:
			r.Notes++
		case KindCanvas:
			r.Canvases++
		default:
			r.Files++
		}
		r.Counts[string(e.State)]++
		if e.Status != "" {
			r.ServerCounts[e.Status]++
		}
		if e.Epoch != "" {
			epochs = append(epochs, e.Epoch)
		}
		switch e.State {
		case StateConflict, StateSkipped, StateFailed:
			r.Problems = append(r.Problems, Problem{Path: e.Path, State: e.State, Reason: e.Err, Resolution: e.Resolution})
		case StateSent, StateExists:
			if e.Resolved == KeepBoth && e.ServerPath != "" && e.ServerPath != e.Path {
				r.Problems = append(r.Problems, Problem{Path: e.Path, State: e.State, Resolution: KeepBoth, Resolved: e.Resolved, CopyPath: e.ServerPath})
			}
		}
	}
	if len(epochs) > 0 {
		sort.Strings(epochs)
		r.Epochs = []string{epochs[0], epochs[len(epochs)-1]}
	}
	return r
}
