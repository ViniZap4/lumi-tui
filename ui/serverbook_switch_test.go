package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
	"github.com/vinizap/lumi/tui-client/internal/perfcorpus"
)

const switchVault = "5b0c6a1e-7d2f-4e8a-9c3b-1a2b3c4d5e6f"

// loopTimes records how long the event loop spent in each Update (by
// message type) and View, the time a key waits before its frame.
type loopTimes struct {
	mu   sync.Mutex
	last string
	slow []string
	upd  map[string][]time.Duration
	vw   []time.Duration
}

func (r *loopTimes) add(kind string, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d > 10*time.Millisecond {
		r.slow = append(r.slow, fmt.Sprintf("%s after %s: %v", kind, r.last, d.Round(time.Millisecond)))
	}
	if kind != "View" {
		r.last = kind
	}
	if kind == "View" {
		r.vw = append(r.vw, d)
		return
	}
	if r.upd == nil {
		r.upd = map[string][]time.Duration{}
	}
	r.upd[kind] = append(r.upd[kind], d)
}

func (r *loopTimes) worst() (string, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kind, w := "", time.Duration(0)
	for k, ds := range r.upd {
		for _, d := range ds {
			if d > w {
				kind, w = k, d
			}
		}
	}
	for _, d := range r.vw {
		if d > w {
			kind, w = "View", d
		}
	}
	return kind, w
}

func (r *loopTimes) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var rows []string
	row := func(k string, ds []time.Duration) {
		var mx, sum time.Duration
		for _, d := range ds {
			sum += d
			mx = max(mx, d)
		}
		rows = append(rows, fmt.Sprintf("  %-28s n=%-4d max=%-10v avg=%v", k, len(ds), mx.Round(time.Microsecond), (sum/time.Duration(max(1, len(ds)))).Round(time.Microsecond)))
	}
	for k, ds := range r.upd {
		row(k, ds)
	}
	sort.Strings(rows)
	row("View", r.vw)
	return strings.Join(append(rows, r.slow...), "\n")
}

// timedModel wraps Model in a real tea.Program and times the loop.
type timedModel struct {
	m   Model
	rec *loopTimes
	out chan<- Model
}

func (t timedModel) Init() tea.Cmd { return t.m.Init() }

func (t timedModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(probeMsg); ok {
		t.out <- t.m
		return t, nil
	}
	start := time.Now()
	nm, cmd := t.m.Update(msg)
	kind := typeName(msg)
	if k, ok := msg.(tea.KeyMsg); ok {
		kind = "key " + k.String()
	}
	t.rec.add(kind, time.Since(start))
	t.m = nm.(Model)
	return t, cmd
}

func (t timedModel) View() string {
	start := time.Now()
	v := t.m.View()
	t.rec.add("View", time.Since(start))
	return v
}

// probeMsg asks the running program for a copy of its model.
type probeMsg struct{}

// serverBook seeds a bound book from a fake server (no latency), then
// slows the server down and returns a manager whose feed keeps moving
// (a collaborator edits a note every 150 ms and the SSE feed announces
// the new head), like the owner's real book.
func serverBook(t *testing.T, latency time.Duration) (srv *fakeserver.Server, root string, mgr *feed.Manager) {
	t.Helper()
	srv = fakeserver.New(switchVault, "trabalho")
	t.Cleanup(srv.Close)
	for i := range 40 {
		body := fmt.Sprintf("# Nota %02d\n\nUm parágrafo curto da nota %d.\n", i, i)
		switch i % 10 {
		case 0:
			body = perfcorpus.Prose(64 * perfcorpus.KB)
		case 5:
			body += fmt.Sprintf("\n![[foto-%d-a.png]]\n\nEntre as fotos.\n\n![[foto-%d-b.png]]\n\n![[foto-%d-c.png|200]]\n", i, i, i)
		}
		srv.AddNote(fmt.Sprintf("n%02d", i), fmt.Sprintf("nota-%02d.md", i), body)
	}
	// the feed may still be writing when the test ends: remove the
	// folders after its context is cancelled (cleanups run last first)
	root, cacheDir := mkTemp(t), mkTemp(t)
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "srv", Name: "Trabalho", Kind: books.KindBound, ServerURL: srv.URL, Account: "ana", VaultID: switchVault, Path: root})
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	acct := []account.Account{{Server: srv.URL, Username: "ana", Token: "tok"}}

	heads := make(chan int64, 64)
	srv.Events = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fmt.Fprintf(w, "event: hello\ndata: {\"protocol\":1,\"vaults\":[{\"vault_id\":%q,\"seq\":%d,\"role\":\"Editor\",\"can_edit\":true}]}\n\n", switchVault, srv.Head())
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case h := <-heads:
				fmt.Fprintf(w, "event: vault.head\ndata: {\"vault_id\":%q,\"seq\":%d}\n\n", switchVault, h)
				w.(http.Flusher).Flush()
			}
		}
	}
	seed := feed.NewManager(st, acct)
	seed.SetCacheDir(cacheDir)
	seed.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	sctx, scancel := context.WithCancel(context.Background())
	seed.Start(sctx)
	deadline := time.Now().Add(20 * time.Second)
	for {
		v, _ := seed.View("srv")
		if v.Status.State == books.StateUpToDate && v.Cursor == srv.Head() {
			break
		}
		if time.Now().After(deadline) {
			scancel()
			t.Fatalf("seed: book never synced (%v)", v.Status.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
	scancel()
	// the attachments `lumi vault sync` brings down
	for i := 5; i < 40; i += 10 {
		for _, x := range []string{"a", "b", "c"} {
			mustWrite(t, filepath.Join(root, fmt.Sprintf("foto-%d-%s.png", i, x)), "png")
		}
	}

	srv.SetLatency(latency)
	mgr = feed.NewManager(st, acct)
	mgr.SetCacheDir(cacheDir)
	mgr.ListAll = func(context.Context, []account.Account) ([]books.Listing, []error) { return nil, nil }
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		time.Sleep(100 * time.Millisecond) // an in-flight catch-up winds down
	})
	mgr.Start(ctx)
	go func() {
		for i := 0; ; i++ {
			select {
			case <-ctx.Done():
				return
			case <-time.After(150 * time.Millisecond):
			}
			if i%2 == 0 {
				// a collaborator types into a big note
				big := fmt.Sprintf("n%02d", 10*((i/2)%4))
				srv.RemoteEdit(big, srv.Text(big)+fmt.Sprintf("\nMais uma linha %d do colaborador.\n", i))
			} else {
				id := fmt.Sprintf("n%02d", 1+i%9)
				srv.RemoteEdit(id, fmt.Sprintf("# Nota editada %d\n\nTexto do colaborador %d.\n", i, i))
			}
			select {
			case heads <- srv.Head():
			default:
			}
		}
	}()
	return srv, root, mgr
}

// runTimed runs m in a real tea.Program (no terminal) and returns a
// function that sends keys one at a time and the loop's timings.
func runTimed(t *testing.T, m Model) (send func(...string), probe func() Model, rec *loopTimes) {
	t.Helper()
	rec = &loopTimes{}
	out := make(chan Model, 1)
	p := tea.NewProgram(timedModel{m: m, rec: rec, out: out},
		tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutSignalHandler(), tea.WithoutCatchPanics())
	SetProgramSend(p.Send)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := p.Run(); err != nil {
			t.Errorf("program: %v", err)
		}
	}()
	t.Cleanup(func() {
		SetProgramSend(nil)
		p.Quit()
		<-done
	})
	p.Send(tea.WindowSizeMsg{Width: 120, Height: 40})
	send = func(ks ...string) {
		for _, k := range ks {
			p.Send(keyMsg(k))
			time.Sleep(15 * time.Millisecond) // a fast typist
		}
	}
	probe = func() Model {
		p.Send(probeMsg{})
		select {
		case m := <-out:
			return m
		case <-time.After(5 * time.Second):
			t.Fatal("program did not answer the probe")
			return Model{}
		}
	}
	return send, probe, rec
}

// TestServerBookSwitchNeverBlocksTheLoop: in a server-bound book whose
// server answers in 400 ms and whose feed keeps moving (a collaborator
// types into the notes being read), opening a note and switching
// quickly between notes, big ones and ones with images included, never
// holds the event loop on the network or on an image renderer.
func TestServerBookSwitchNeverBlocksTheLoop(t *testing.T) {
	if testing.Short() {
		t.Skip("drives a real program for a few seconds")
	}
	slowImages(t, 250*time.Millisecond)
	_, root, mgr := serverBook(t, 400*time.Millisecond)
	forgetLastNote(t, root)
	m := NewModelWithInitialNote(root, "").WithBooks(mgr, "srv")
	send, probe, rec := runTimed(t, m)
	time.Sleep(200 * time.Millisecond)
	// the explorer is open on the empty home: open the first note, then
	// hop between notes the way the owner did (explorer, next, open)
	send("enter")
	for range 12 {
		send("-", "j", "enter")
	}
	send("-", "G", "enter", "-", "g", "g", "enter")
	time.Sleep(1500 * time.Millisecond) // catch-ups land meanwhile
	for range 6 {
		send("-", "j", "enter")
	}
	time.Sleep(500 * time.Millisecond)
	fm := probe()
	if fm.viewMode != ViewFullNote || fm.ws == nil || fm.ws.focus == nil {
		t.Fatalf("no note open at the end (view %v)", fm.viewMode)
	}
	t.Logf("event loop:\n%s", rec)
	// a 64 KB note's first render is the slowest legitimate step; a
	// request to the server (400 ms) or an image (250 ms each) is not
	if k, w := rec.worst(); w > 200*time.Millisecond && !raceEnabled {
		t.Errorf("the loop blocked %v in %s (budget 200 ms)", w, k)
	}
}

// slowImages draws images like timg does on the owner's Mac: as text,
// each one an external process taking d.
func slowImages(t *testing.T, d time.Duration) {
	t.Helper()
	asText, render := imagesAsText, renderImageFn
	t.Cleanup(func() { imagesAsText, renderImageFn = asText, render })
	imagesAsText = func() bool { return true }
	renderImageFn = func(path string, cw, ch int, sized bool) string {
		time.Sleep(d)
		return strings.Repeat("▀", min(cw, 20)) + "\n" + strings.Repeat("▄", min(cw, 20))
	}
}

// A note's images are drawn off the event loop: the first frame shows
// the captions at once, each image is rendered once however many frames
// ask for it, and the frame after it lands draws it in place.
func TestReaderImagesDrawInBackground(t *testing.T) {
	var calls sync.Map
	slowImages(t, 300*time.Millisecond)
	render := renderImageFn
	renderImageFn = func(path string, cw, ch int, sized bool) string {
		n, _ := calls.LoadOrStore(path, new(int))
		*(n.(*int))++
		return render(path, cw, ch, sized)
	}
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "gato.png"), "png")
	note := filepath.Join(dir, "fotos.md")
	mustWrite(t, note, "# Fotos\n\nAntes.\n\n![[gato.png]]\n\nDepois.\n")
	m := drive(NewModelWithInitialNote(dir, note))
	start := time.Now()
	v := stripAnsi(m.View())
	if d := time.Since(start); d > 150*time.Millisecond && !raceEnabled {
		t.Fatalf("the first frame waited %v for the image", d)
	}
	if !strings.Contains(v, "gato.png  imagem …") || !strings.Contains(v, "Depois.") {
		t.Fatalf("first frame: caption and the text after it expected\n%s", v)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(v, "▀") {
		if time.Now().After(deadline) {
			t.Fatalf("the image never landed\n%s", v)
		}
		time.Sleep(20 * time.Millisecond)
		v = stripAnsi(m.View())
	}
	if strings.Contains(v, "gato.png  imagem …") || !strings.Contains(v, "Depois.") {
		t.Fatalf("drawn frame: the image replaces the caption\n%s", v)
	}
	n, _ := calls.Load(filepath.Join(dir, "gato.png"))
	if n == nil || *(n.(*int)) != 1 {
		t.Fatalf("the image rendered %v times, want once", n)
	}
}

// mkTemp is a temp dir removed best-effort (t.TempDir fails the test
// when a background writer races its removal).
func mkTemp(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "lumi-switch-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 5 {
			if os.RemoveAll(d) == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	return d
}
