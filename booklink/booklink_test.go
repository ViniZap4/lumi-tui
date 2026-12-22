package booklink

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/internal/fakeimport"
)

func vectorDir(t *testing.T) string {
	t.Helper()
	d := filepath.Join("..", "..", "spec", "vectors", "books-servers")
	if _, err := os.Stat(d); err != nil {
		t.Skip("spec/ not checked out")
	}
	return d
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestManifestVectors(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(vectorDir(t), "manifest.scan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			Name         string            `json:"name"`
			MaxFileBytes int64             `json:"max_file_bytes"`
			Files        map[string]string `json:"files"`
			FilesB64     map[string]string `json:"files_b64"`
			Ignored      int               `json:"ignored"`
			Expect       []struct {
				Path   string `json:"path"`
				Kind   string `json:"kind"`
				NoteID string `json:"note_id"`
				State  string `json:"state"`
				Err    string `json:"err"`
			} `json:"expect"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			root := t.TempDir()
			for p, body := range c.Files {
				write(t, root, p, body)
			}
			for p, b := range c.FilesB64 {
				raw, _ := base64.StdEncoding.DecodeString(b)
				write(t, root, p, string(raw))
			}
			m, err := Scan(root, ScanOpts{MaxFileBytes: c.MaxFileBytes})
			if err != nil {
				t.Fatal(err)
			}
			type row struct{ Path, Kind, NoteID, State, Err string }
			var got, want []row
			for _, e := range m.Entries {
				got = append(got, row{e.Path, string(e.Kind), e.NoteID, string(e.State), e.Err})
			}
			for _, e := range c.Expect {
				want = append(want, row{e.Path, e.Kind, e.NoteID, e.State, e.Err})
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("manifest\n got %+v\nwant %+v", got, want)
			}
			if m.Ignored != c.Ignored {
				t.Fatalf("ignored %d, want %d", m.Ignored, c.Ignored)
			}
		})
	}
}

// crashAPI wraps the fake server so a test can lose an answer.
type crashAPI struct {
	*account.Client
	lose     int
	batchNum int
	mu       sync.Mutex
}

func (a *crashAPI) Import(ctx context.Context, v string, req account.ImportRequest) (*account.ImportResponse, error) {
	resp, err := a.Client.Import(ctx, v, req)
	if !req.DryRun {
		a.mu.Lock()
		a.batchNum++
		lost := a.lose == a.batchNum
		a.mu.Unlock()
		if lost {
			return nil, errors.New("network: connection reset")
		}
	}
	return resp, err
}

// The crash points are exact for a serial sender; with batches in flight
// the same vectors must still end with everything on the server once.
func TestLinkJobVectors(t *testing.T) {
	for _, conc := range []int{1, 4} {
		t.Run(fmt.Sprintf("concurrency %d", conc), func(t *testing.T) {
			old := Concurrency
			Concurrency = conc
			defer func() { Concurrency = old }()
			runLinkJobVectors(t, conc == 1)
		})
	}
}

func runLinkJobVectors(t *testing.T, strict bool) {
	data, err := os.ReadFile(filepath.Join(vectorDir(t), "link-job.crash.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			Name        string   `json:"name"`
			Notes       []string `json:"notes"`
			BatchNotes  int      `json:"batch_notes"`
			CrashAfter  int      `json:"crash_after_batch"`
			LoseAnswer  int      `json:"lose_answer_of_batch"`
			AfterCrash  *counts  `json:"after_crash"`
			AfterResume counts   `json:"after_resume"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	old := batchNotes
	defer func() { batchNotes = old }()
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			batchNotes = c.BatchNotes
			root := t.TempDir()
			for _, n := range c.Notes {
				write(t, root, n, fmt.Sprintf("---\nid: %s\n---\n\nbody\n", strings.TrimSuffix(n, ".md")))
			}
			srv := fakeimport.New()
			defer srv.Close()
			client, _ := account.NewClient(srv.URL)
			client.SetToken("tok")
			m, err := Scan(root, ScanOpts{})
			if err != nil {
				t.Fatal(err)
			}
			jp := filepath.Join(t.TempDir(), "job.json")
			job := NewJob(jp, srv.URL, "alice", ModeCreate, "Book", m)
			api := &crashAPI{Client: client, lose: c.LoseAnswer}
			hooks := Hooks{Root: root, Sleep: func(context.Context, time.Duration) error { return nil }}
			if c.CrashAfter > 0 {
				hooks.AfterBatch = func(n int) error {
					if n == c.CrashAfter {
						return errors.New("killed")
					}
					return nil
				}
			}
			if c.LoseAnswer > 0 {
				// The answer is lost on every attempt of that batch's first
				// request only: the job dies there (no retry budget left).
				hooks.Sleep = func(context.Context, time.Duration) error { return context.Canceled }
			}
			err = Run(context.Background(), api, job, hooks)
			if c.CrashAfter == 0 && c.LoseAnswer == 0 && err != nil {
				t.Fatal(err)
			}
			if c.AfterCrash != nil && strict {
				reloaded, err := LoadJob(jp)
				if err != nil {
					t.Fatal(err)
				}
				checkCounts(t, "after crash", reloaded, srv, *c.AfterCrash, false)
			}
			// Resume from the file, as a new process would.
			reloaded, err := LoadJob(jp)
			if err != nil {
				t.Fatal(err)
			}
			api.lose = 0
			hooks.AfterBatch = nil
			hooks.Sleep = func(context.Context, time.Duration) error { return nil }
			if err := Run(context.Background(), api, reloaded, hooks); err != nil {
				t.Fatal(err)
			}
			if strict {
				checkCounts(t, "after resume", reloaded, srv, c.AfterResume, true)
				return
			}
			if got := len(srv.Paths()); got != c.AfterResume.ServerNotes {
				t.Fatalf("server notes %d, want %d", got, c.AfterResume.ServerNotes)
			}
			for _, e := range reloaded.Files {
				if e.State != StateSent && e.State != StateExists {
					t.Fatalf("unfinished entry %+v", e)
				}
			}
		})
	}
}

type counts struct {
	Sent          int   `json:"sent"`
	Exists        int   `json:"exists"`
	Pending       int   `json:"pending"`
	ServerNotes   int   `json:"server_notes"`
	ServerBatches []int `json:"server_batches"`
}

func checkCounts(t *testing.T, label string, j *Job, srv *fakeimport.Server, want counts, batches bool) {
	t.Helper()
	var got counts
	for _, e := range j.Files {
		switch e.State {
		case StateSent:
			got.Sent++
		case StateExists:
			got.Exists++
		case StatePending:
			got.Pending++
		}
	}
	got.ServerNotes = len(srv.Paths())
	if batches {
		for _, b := range srv.Batches {
			if len(b) > 0 {
				got.ServerBatches = append(got.ServerBatches, len(b))
			}
		}
	} else {
		want.ServerBatches = nil
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v want %+v", label, got, want)
	}
}

func TestJobSaveIsAtomicAndPrivate(t *testing.T) {
	dir := t.TempDir()
	jp := filepath.Join(dir, "sub", "b.link.json")
	m := &Manifest{Entries: []Entry{{Path: "a.md", Kind: KindNote, Key: "K", State: StatePending}}}
	j := NewJob(jp, "https://x", "alice", ModeCreate, "B", m)
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(jp)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("perm %o", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(jp))
	if len(entries) != 1 {
		t.Fatalf("temp files left behind: %v", entries)
	}
	raw, _ := os.ReadFile(jp)
	for _, bad := range []string{"token", "content", "password"} {
		if strings.Contains(strings.ToLower(string(raw)), bad) {
			t.Fatalf("job file mentions %q:\n%s", bad, raw)
		}
	}
	// A torn temp file never replaces a good job.
	os.WriteFile(filepath.Join(filepath.Dir(jp), ".link-torn.json"), []byte("{"), 0o600)
	if _, err := LoadJob(jp); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadJob(filepath.Join(dir, "missing.json")); !errors.Is(err, ErrNoJob) {
		t.Fatalf("missing job: %v", err)
	}
}

func TestRefreshReturnsEditedFilesToPending(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.md", "one\n")
	write(t, root, "b.md", "two\n")
	m, _ := Scan(root, ScanOpts{})
	j := NewJob("", "s", "u", ModeCreate, "B", m)
	for i := range j.Files {
		j.Files[i].State = StateSent
	}
	write(t, root, "a.md", "one edited\n")
	os.Remove(filepath.Join(root, "b.md"))
	write(t, root, "c.md", "new\n")
	m2, _ := Scan(root, ScanOpts{})
	if n := j.Refresh(m2); n != 3 {
		t.Fatalf("changed %d", n)
	}
	st := map[string]State{}
	for _, e := range j.Files {
		st[e.Path] = e.State
	}
	if st["a.md"] != StatePending || st["b.md"] != StateFailed || st["c.md"] != StatePending {
		t.Fatalf("states %v", st)
	}
}

func TestNeedsDisclosureGrowthRule(t *testing.T) {
	base := Totals{Notes: 10, Bytes: 1000, TopFolders: []string{"a"}}
	if NeedsDisclosure(true, true, 10, 1000, base, []string{"a"}) {
		t.Fatal("unchanged book re-prompted")
	}
	if !NeedsDisclosure(false, true, 0, 0, base, nil) || !NeedsDisclosure(true, false, 10, 1000, base, nil) {
		t.Fatal("first upload / other server must prompt")
	}
	grown := Totals{Notes: 13, Bytes: 1000, TopFolders: []string{"a"}}
	if !NeedsDisclosure(true, true, 10, 1000, grown, nil) {
		t.Fatal("30 percent more files must prompt")
	}
	edge := Totals{Notes: 12, Bytes: 1200, TopFolders: []string{"a"}}
	if NeedsDisclosure(true, true, 10, 1000, edge, nil) {
		t.Fatal("exactly 20 percent must not prompt")
	}
	if !NeedsDisclosure(true, true, 10, 1000, Totals{Notes: 10, Bytes: 1000, TopFolders: []string{"a", "b"}}, []string{"a"}) {
		t.Fatal("a new top-level folder must prompt")
	}
}

func TestSendBatchesSplitsOn413(t *testing.T) {
	var sizes []int
	api := splitAPI{fn: func(req account.ImportRequest) (*account.ImportResponse, error) {
		if len(req.Notes) > 2 {
			return nil, &account.APIError{Status: 413, Code: "batch_too_large"}
		}
		sizes = append(sizes, len(req.Notes))
		var rs []account.ImportResult
		for _, n := range req.Notes {
			rs = append(rs, account.ImportResult{Key: n.Key, Status: "created"})
		}
		return &account.ImportResponse{Results: rs}, nil
	}}
	var items []Item
	for i := 0; i < 5; i++ {
		items = append(items, Item{Key: fmt.Sprint(i), Path: fmt.Sprintf("%d.md", i), Content: "x"})
	}
	got := 0
	err := SendBatches(context.Background(), api, "v", "j", "keep_both", false, items, nil,
		func(_ []Item, r *account.ImportResponse) error { got += len(r.Results); return nil })
	if err != nil || got != 5 {
		t.Fatalf("err %v got %d", err, got)
	}
	if !reflect.DeepEqual(sizes, []int{2, 1, 2}) && !reflect.DeepEqual(sizes, []int{1, 2, 2}) && len(sizes) < 3 {
		t.Fatalf("sizes %v", sizes)
	}
}

type splitAPI struct {
	fn func(account.ImportRequest) (*account.ImportResponse, error)
}

func (a splitAPI) Import(_ context.Context, _ string, req account.ImportRequest) (*account.ImportResponse, error) {
	return a.fn(req)
}

func TestBatchesRespectTheByteBudget(t *testing.T) {
	big := strings.Repeat("x", 3<<20)
	items := []Item{{Key: "1", Content: big}, {Key: "2", Content: big}, {Key: "3", Content: big}}
	b := split(items)
	if len(b) != 2 || len(b[0]) != 2 {
		t.Fatalf("batches %d: %v", len(b), b)
	}
}

func TestWithID(t *testing.T) {
	if got := WithID("hello\n", "x"); got != "---\nid: x\n---\n\nhello\n" {
		t.Fatalf("%q", got)
	}
	if got := WithID("---\ntitle: T\n---\n\nbody\n", "x"); got != "---\nid: x\ntitle: T\n---\n\nbody\n" {
		t.Fatalf("%q", got)
	}
	if got := WithID("a\r\nb\r\n", "x"); !strings.HasPrefix(got, "---\r\nid: x\r\n---\r\n") {
		t.Fatalf("%q", got)
	}
	if !HasFrontmatterID("---\nid: a\n---\nx") || HasFrontmatterID("---\ntitle: a\n---\nx") || HasFrontmatterID("x") {
		t.Fatal("HasFrontmatterID")
	}
}

func TestULIDShape(t *testing.T) {
	a, b := NewULID(), NewULID()
	if len(a) != 26 || a == b {
		t.Fatalf("%s %s", a, b)
	}
	for _, r := range a {
		if !strings.ContainsRune(crockford, r) {
			t.Fatalf("bad char in %s", a)
		}
	}
}

// concurrencyAPI counts requests in flight.
type concurrencyAPI struct {
	ImportAPI
	mu        sync.Mutex
	cur, peak int
}

func (a *concurrencyAPI) Import(ctx context.Context, v string, req account.ImportRequest) (*account.ImportResponse, error) {
	a.mu.Lock()
	a.cur++
	if a.cur > a.peak {
		a.peak = a.cur
	}
	a.mu.Unlock()
	time.Sleep(15 * time.Millisecond)
	defer func() { a.mu.Lock(); a.cur--; a.mu.Unlock() }()
	return a.ImportAPI.Import(ctx, v, req)
}

func TestParallelBatchesAreBoundedAndDeterministic(t *testing.T) {
	old := batchNotes
	defer func() { batchNotes = old }()
	batchNotes = 2
	root := t.TempDir()
	for i := 0; i < 20; i++ {
		write(t, root, fmt.Sprintf("n%02d.md", i), fmt.Sprintf("---\nid: n%02d\n---\n\nbody\n", i))
	}
	srv := fakeimport.New()
	defer srv.Close()
	client, _ := account.NewClient(srv.URL)
	client.SetToken("tok")
	m, err := Scan(root, ScanOpts{})
	if err != nil {
		t.Fatal(err)
	}
	job := NewJob(filepath.Join(t.TempDir(), "job.json"), srv.URL, "alice", ModeCreate, "Book", m)
	api := &concurrencyAPI{ImportAPI: nil}
	api.ImportAPI = client
	full := &fullAPI{Client: client, conc: api}
	hooks := Hooks{Root: root, Sleep: func(context.Context, time.Duration) error { return nil }}
	if err := Run(context.Background(), full, job, hooks); err != nil {
		t.Fatal(err)
	}
	if api.peak < 2 || api.peak > 4 {
		t.Fatalf("peak in flight %d, want 2..4", api.peak)
	}
	if got := len(srv.Paths()); got != 20 {
		t.Fatalf("server notes %d", got)
	}
	reloaded, err := LoadJob(job.Path())
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range reloaded.Files {
		if e.State != StateSent || e.Path != fmt.Sprintf("n%02d.md", i) {
			t.Fatalf("entry %d: %+v", i, e)
		}
	}
}

type fullAPI struct {
	*account.Client
	conc *concurrencyAPI
}

func (a *fullAPI) Import(ctx context.Context, v string, req account.ImportRequest) (*account.ImportResponse, error) {
	return a.conc.Import(ctx, v, req)
}

// A kill while several batches are in flight: whatever landed is replayed
// as exists, nothing is duplicated, and every note ends on the server.
func TestParallelCrashMidFlightResumes(t *testing.T) {
	old := batchNotes
	defer func() { batchNotes = old }()
	batchNotes = 2
	root := t.TempDir()
	for i := 0; i < 16; i++ {
		write(t, root, fmt.Sprintf("n%02d.md", i), fmt.Sprintf("---\nid: n%02d\n---\n\nbody\n", i))
	}
	srv := fakeimport.New()
	defer srv.Close()
	client, _ := account.NewClient(srv.URL)
	client.SetToken("tok")
	m, _ := Scan(root, ScanOpts{})
	jp := filepath.Join(t.TempDir(), "job.json")
	job := NewJob(jp, srv.URL, "alice", ModeCreate, "Book", m)
	hooks := Hooks{Root: root, Sleep: func(context.Context, time.Duration) error { return nil },
		AfterBatch: func(n int) error {
			if n == 2 {
				return errors.New("killed")
			}
			return nil
		}}
	if err := Run(context.Background(), &fullAPI{Client: client, conc: &concurrencyAPI{ImportAPI: client}}, job, hooks); err == nil {
		t.Fatal("expected the kill")
	}
	reloaded, err := LoadJob(jp)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Unfinished() {
		t.Fatal("job should be resumable")
	}
	hooks.AfterBatch = nil
	if err := Run(context.Background(), &fullAPI{Client: client, conc: &concurrencyAPI{ImportAPI: client}}, reloaded, hooks); err != nil {
		t.Fatal(err)
	}
	if got := len(srv.Paths()); got != 16 {
		t.Fatalf("server notes %d", got)
	}
	for _, e := range reloaded.Files {
		if e.State != StateSent && e.State != StateExists {
			t.Fatalf("unfinished: %+v", e)
		}
	}
}

// A job of an older lumi listed the conflict copies: the ones not sent yet
// leave it without becoming failures, the ones sent stay as they were.
func TestRefreshDropsUnsentConflictCopies(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.md", "one\n")
	write(t, root, "a.conflict-20261222-010203.md", "mine\n")
	m, _ := Scan(root, ScanOpts{})
	if len(m.Entries) != 1 || m.Copies != 1 || m.Ignored != 1 {
		t.Fatalf("manifest %+v", m)
	}
	j := NewJob("", "s", "u", ModeCreate, "B", m)
	for st, p := range map[State]string{StatePending: "a.conflict-20261222-010203.md", StateSent: "b.conflict-20261222-010203.md"} {
		j.Files = append(j.Files, Entry{Path: p, Kind: KindNote, State: st})
	}
	if n := j.Refresh(m); n != 0 || len(j.Files) != 2 || j.Files[1].State != StateSent {
		t.Fatalf("changed %d, files %+v", n, j.Files)
	}
}
