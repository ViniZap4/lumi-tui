package ui

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// p2Fake wires Services to the real go/ops planners over a local folder,
// as main does for a local book (without the lock, the changeset store or
// the ledger): the v2 screen is tested against the same ops the
// `lumi issue` verbs run. Undo restores the files a changeset touched.
type p2Fake struct {
	t     *testing.T
	root  string
	mu    sync.Mutex
	n     int
	sets  map[string][]p2Snap
	calls []string
	// the book's flow (SPEC-QUADRO-VIVO): registry with step/to, policy
	statuses []ops.IssueStatus
	policy   string
	now      string
}

type p2Snap struct {
	rel         string
	before, aft *string
}

func p2NewFake(t *testing.T, root string) *p2Fake {
	f := &p2Fake{t: t, root: root, sets: map[string][]p2Snap{}}
	old := Services
	t.Cleanup(func() { Services = old })
	Services.ProjectsInfo = func(bookID, r string) (int, []ops.IssueStatus, []ops.IssueType) { return 2, f.statuses, nil }
	Services.FlowPolicy = func(bookID, r string) string { return f.policy }
	Services.CommentAuthor = func() string { return "ana" }
	Services.ProjectOp = f.op
	Services.Undo = f.undo
	return f
}

func (f *p2Fake) load() ops.MultiIn {
	in := ops.MultiIn{Notes: map[string]ops.NoteIn{}}
	_ = filepath.WalkDir(f.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		rel, _ := filepath.Rel(f.root, p)
		b, _ := os.ReadFile(p)
		in.Notes[filepath.ToSlash(rel)] = ops.NoteIn{Text: string(b), Kind: "markdown"}
		return nil
	})
	return in
}

func (f *p2Fake) op(bookID, root, name string, args map[string]any) (any, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	f.calls = append(f.calls, name+" "+compactJSONString(args))
	raw, _ := json.Marshal(args)
	cfg := ops.ProjectsConfig{Model: 2, Prefix: "WEB"}
	now := f.now
	if now == "" {
		now = "2026-12-06T10:00:00"
	}
	ctx := ops.Ctx{Frontmatter: ops.FrontmatterInline, Today: "2026-12-06", Now: now, Seed: fmt.Sprintf("fake#%d", f.n),
		Projects: &cfg, Me: "ana", LinkStyle: "", IssueStatuses: f.statuses, FlowPolicy: f.policy, Author: "ana", TZ: "America/Sao_Paulo"}
	in := f.load()
	if note, ok := args[NoteArg].(string); ok {
		return f.noteOp(name, note, args, ctx, in)
	}
	out, oerr := ops.RunMulti(name, in, raw, ctx)
	if oerr != nil {
		return nil, "", fmt.Errorf("%s", oerr.Message)
	}
	cs := ""
	var snaps []p2Snap
	for _, s := range out.Steps {
		abs := filepath.Join(f.root, filepath.FromSlash(s.Note))
		cur := ""
		var before *string
		if !s.Create {
			cur = in.Notes[s.Note].Text
			before = &cur
		}
		next, err := ops.ApplyWire(cur, s.Edits)
		if err != nil {
			return nil, "", err
		}
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(next), 0o644); err != nil {
			return nil, "", err
		}
		snaps = append(snaps, p2Snap{rel: s.Note, before: before, aft: &next})
	}
	if len(snaps) > 0 {
		cs = fmt.Sprintf("lcs_%d", f.n)
		f.sets[cs] = snaps
	}
	var plain any
	b, _ := json.Marshal(out.Result)
	_ = json.Unmarshal(b, &plain)
	return plain, cs, nil
}

// noteOp runs a note-scope op (comment.*, task.setStatus) on one note.
func (f *p2Fake) noteOp(name, note string, args map[string]any, ctx ops.Ctx, in ops.MultiIn) (any, string, error) {
	a := map[string]any{}
	for k, v := range args {
		if k != NoteArg {
			a[k] = v
		}
	}
	raw, _ := json.Marshal(a)
	text := in.Notes[note].Text
	ctx.Kind, ctx.Path = "markdown", note
	out, oerr := ops.Run(name, text, raw, ctx)
	if oerr != nil {
		return nil, "", fmt.Errorf("%s", oerr.Message)
	}
	cs := ""
	if len(out.Edits) > 0 {
		next, err := ops.ApplyWire(text, out.Edits)
		if err != nil {
			return nil, "", err
		}
		if err := os.WriteFile(filepath.Join(f.root, filepath.FromSlash(note)), []byte(next), 0o644); err != nil {
			return nil, "", err
		}
		cs = fmt.Sprintf("lcs_%d", f.n)
		f.sets[cs] = []p2Snap{{rel: note, before: &text, aft: &next}}
	}
	var plain any
	b, _ := json.Marshal(out.Result)
	_ = json.Unmarshal(b, &plain)
	return plain, cs, nil
}

func (f *p2Fake) undo(bookID, root, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	snaps, ok := f.sets[id]
	if !ok {
		return "", fmt.Errorf("unknown changeset %s", id)
	}
	f.n++
	redo := fmt.Sprintf("lcs_%d", f.n)
	var back []p2Snap
	for _, s := range snaps {
		abs := filepath.Join(f.root, filepath.FromSlash(s.rel))
		if s.before == nil {
			_ = os.Remove(abs)
		} else {
			_ = os.WriteFile(abs, []byte(*s.before), 0o644)
		}
		back = append(back, p2Snap{rel: s.rel, before: s.aft, aft: s.before})
	}
	f.sets[redo] = back
	return redo, nil
}

func compactJSONString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
