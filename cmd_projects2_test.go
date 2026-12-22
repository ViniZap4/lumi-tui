package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// copyTree copies a fixture into a temp dir: tests never write the
// fixture (nor the owner's real example book).
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func projects2Env(t *testing.T) string {
	seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local))
	opToday = func() string { return "2026-12-06" }
	oldNow := opNow
	opNow = func() string { return "2026-12-06T10:00:00-03:00" }
	t.Cleanup(func() { opNow = oldNow })
	root := filepath.Join(t.TempDir(), "livro")
	copyTree(t, "testdata/projetos-exemplo", root)
	return root
}

// The whole model 1 → 2 path on a copy of the example book: dry run
// writes nothing, the real run is idempotent, finish flips the model, the
// v2 verbs then work, and --revert restores the v1 files byte for byte.
func TestProjectsV2MigrateAndVerbsLocal(t *testing.T) {
	root := projects2Env(t)
	orig := t.TempDir()
	copyTree(t, root, orig)
	b := []string{"--book", root}

	// model 1: the v1 verbs are untouched, v2-only ones refuse
	if code, out, errOut := runDates(t, runProjectCmd, append([]string{"list"}, b...)...); code != 0 || !strings.Contains(out, "LUMI") {
		t.Fatalf("v1 list: %d %s %s", code, out, errOut)
	}
	if code, _, errOut := runDates(t, cycleCmd, append([]string{"create", "Sprint", "--start", "2026-12-01", "--end", "2026-12-14"}, b...)...); code != 5 || !strings.Contains(errOut, "unsupported_model") {
		t.Fatalf("cycle on model 1: %d %s", code, errOut)
	}

	// dry run: a plan, no writes
	code, out, errOut := runDates(t, runProjectCmd, append([]string{"migrate", "--dry-run"}, b...)...)
	if code != 0 || !strings.Contains(out, "simulação") {
		t.Fatalf("dry-run: %d %s %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, ".lumi")); err == nil {
		t.Fatal("the dry run wrote .lumi")
	}
	assertSameTree(t, orig, root)

	// real run, then a second run with no edits
	if code, out, errOut = runDates(t, runProjectCmd, append([]string{"migrate"}, b...)...); code != 0 || !strings.Contains(out, "18 notas editadas") {
		t.Fatalf("migrate: %d %s %s", code, out, errOut)
	}
	if code, out, errOut = runDates(t, runProjectCmd, append([]string{"migrate"}, b...)...); code != 0 || !strings.Contains(out, "0 notas editadas, 0 criadas") {
		t.Fatalf("second migrate: %d %s %s", code, out, errOut)
	}
	if s := localProjectsSettings(root); s.Cfg.Prefix != "LUMI" || s.Cfg.Model != 1 {
		t.Fatalf("settings after phase 1: %+v", s.Cfg)
	}
	if code, out, errOut = runDates(t, runProjectCmd, append([]string{"migrate", "--finish"}, b...)...); code != 0 {
		t.Fatalf("finish: %d %s %s", code, out, errOut)
	}
	if s := localProjectsSettings(root); s.Cfg.Model != 2 || s.Cfg.Seq < 16 {
		t.Fatalf("settings after finish: %+v", s.Cfg)
	}

	// model 2 verbs
	code, out, errOut = runDates(t, runIssueCmd, append([]string{"create", "!bug Crash ao abrir canvas @ana p1 #sync +\"Lumi App\" ~3 >LUMI-14"}, b...)...)
	if code != 0 || !strings.Contains(out, "LUMI-17") {
		t.Fatalf("issue create: %d %s %s", code, out, errOut)
	}
	file := pmRead(t, root, issueRel(t, root, "LUMI-17"))
	for _, want := range []string{"lumi: issue", "type: bug", "assignee: ana", "priority: p1", `- "Projetos/Lumi App.md"`, `parent: "Lumi App/epicos/Onboarding.md"`, "est: 3", "rank: "} {
		if !strings.Contains(file, want) {
			t.Fatalf("issue file lacks %q:\n%s", want, file)
		}
	}
	for _, c := range [][]string{{"set", "LUMI-17", "tipo", "feature"}, {"set", "LUMI-17", "prazo", "+3d"}, {"set", "LUMI-17", "rótulos", "+x,y"}, {"move", "LUMI-17", "doing", "--before", "LUMI-7"}} {
		if code, out, errOut = runDates(t, runIssueCmd, append(c, b...)...); code != 0 {
			t.Fatalf("%v: %d %s %s", c, code, out, errOut)
		}
	}
	file = pmRead(t, root, issueRel(t, root, "LUMI-17"))
	for _, want := range []string{"type: feature", "due: 2026-12-09", "status: doing", "  - x"} {
		if !strings.Contains(file, want) {
			t.Fatalf("after set/move lacks %q:\n%s", want, file)
		}
	}
	if code, _, errOut = runDates(t, runIssueCmd, append([]string{"set", "LUMI-17", "epic", "x"}, b...)...); code != 2 {
		t.Fatalf("a v1 field is a usage error: %d %s", code, errOut)
	}
	// a v1-only op on a model 2 book is unsupported_model (issue.set epic via the op layer)
	if _, _, cerr := runOp("issue.set", map[string]any{"issue": "LUMI-17", "field": "epic", "value": "x"}, &opTarget{root: root}); cerr == nil || cerr.Code != "unsupported_model" {
		t.Fatalf("v1 field on model 2: %v", cerr)
	}

	// reads: flat list, tree with ghosts, json, status, overview, roadmap
	code, out, _ = runDates(t, runIssueCmd, append([]string{"tree", "type:feature"}, b...)...)
	if code != 0 || !strings.Contains(out, "(Onboarding)") || !strings.Contains(out, "LUMI-17") || !strings.Contains(out, "1 de 2") && !strings.Contains(out, "2 de 2") {
		t.Fatalf("tree: %d\n%s", code, out)
	}
	code, out, _ = runDates(t, runIssueCmd, append([]string{"list", "--json", "LUMI-17"}, b...)...)
	var env struct {
		OK   bool
		Data struct {
			Rows  []issueRow2
			Total int
		}
	}
	if code != 0 || json.Unmarshal([]byte(out), &env) != nil || len(env.Data.Rows) != 1 || env.Data.Rows[0].Type != "feature" {
		t.Fatalf("list --json: %d %s", code, out)
	}
	if code, out, _ = runDates(t, runProjectCmd, append([]string{"status", "--all"}, b...)...); code != 0 || !strings.Contains(out, "Visão geral") || !strings.Contains(out, "Lumi App") {
		t.Fatalf("overview: %d\n%s", code, out)
	}
	if code, out, _ = runDates(t, runProjectCmd, append([]string{"list"}, b...)...); code != 0 || !strings.Contains(out, "Projetos/Lumi App.md") {
		t.Fatalf("project list v2: %d\n%s", code, out)
	}
	if code, out, _ = runDates(t, runRoadmapCmd, append([]string{"--width", "30"}, b...)...); code != 0 || !strings.Contains(out, "Releases") || !strings.Contains(out, "│") {
		t.Fatalf("roadmap: %d\n%s", code, out)
	}
	for _, v := range []string{"rerank", "relink"} {
		if code, out, errOut = runDates(t, runIssueCmd, append([]string{v}, b...)...); code != 0 {
			t.Fatalf("%s: %d %s %s", v, code, out, errOut)
		}
	}

	// cycles and releases
	if code, out, errOut = runDates(t, cycleCmd, append([]string{"plan", "Sprint 2 · Sync", "LUMI-17"}, b...)...); code != 0 {
		t.Fatalf("cycle plan: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(pmRead(t, root, issueRel(t, root, "LUMI-17")), "cycle:") {
		t.Fatal("cycle plan did not set the cycle")
	}
	if code, out, errOut = runDates(t, releaseCmd, append([]string{"create", "v0.9", "--due", "2026-12-31"}, b...)...); code != 0 {
		t.Fatalf("release create: %d %s %s", code, out, errOut)
	}

	// revert: model 1 and the migrated notes as they were
	if code, out, errOut = runDates(t, runProjectCmd, append([]string{"migrate", "--revert"}, b...)...); code != 5 && code != 0 {
		t.Fatalf("revert: %d %s %s", code, out, errOut)
	}
	if localProjectsSettings(root).Cfg.Model != 1 {
		t.Fatal("revert left model 2")
	}
	if got := pmRead(t, root, "Lumi App/project.md"); got != pmRead(t, orig, "Lumi App/project.md") {
		t.Fatalf("project.md after revert:\n%s", got)
	}
}

// projects.model is checked before anything is written: when book.yaml does
// not take it, neither phase of the migration nor the revert touches a note.
func TestMigrationNeedsTheModelBeforeTouchingNotes(t *testing.T) {
	root := projects2Env(t)
	b := []string{"--book", root}
	p := bookYAMLPath(root)
	step := func(name, bad string, args ...string) {
		t.Helper()
		was, _ := os.ReadFile(p)
		writeFiles(t, root, map[string]string{".lumi/book.yaml": bad})
		before := t.TempDir()
		copyTree(t, root, before)
		if code, out, errOut := runDates(t, runProjectCmd, append(append([]string{"migrate"}, args...), b...)...); code == 0 || !strings.Contains(errOut, "projects") {
			t.Errorf("%s: %d %s %s", name, code, out, errOut)
		}
		assertSameTree(t, before, root)
		if was != nil {
			writeFiles(t, root, map[string]string{".lumi/book.yaml": string(was)})
		} else if err := os.RemoveAll(filepath.Dir(p)); err != nil {
			t.Fatal(err)
		}
	}
	step("convert", "issues:\n  prefix: LUMI\nprojects: &p\n  model: 1\nz: *p\n")
	step("convert, new prefix", "projects: &p\n  model: 1\nz: *p\n")
	if code, out, errOut := runDates(t, runProjectCmd, append([]string{"migrate"}, b...)...); code != 0 {
		t.Fatalf("migrate: %d %s %s", code, out, errOut)
	}
	step("finish", "issues:\n  prefix: LUMI\nprojects: &p\n  model: 1\nz: *p\n", "--finish")
	if code, out, errOut := runDates(t, runProjectCmd, append([]string{"migrate", "--finish"}, b...)...); code != 0 {
		t.Fatalf("finish: %d %s %s", code, out, errOut)
	}
	step("revert", "issues:\n  prefix: LUMI\nprojects: &p\n  model: 2\nz: *p\n", "--revert")
}

func cycleCmd(argv []string, o, e io.Writer) int   { return runCycleCmd("cycle", argv, o, e) }
func releaseCmd(argv []string, o, e io.Writer) int { return runCycleCmd("release", argv, o, e) }

// assertSameTree fails when two folders differ in any file.
func assertSameTree(t *testing.T, a, b string) {
	t.Helper()
	list := func(root string) map[string]string {
		out := map[string]string{}
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				rel, _ := filepath.Rel(root, p)
				data, _ := os.ReadFile(p)
				out[rel] = string(data)
			}
			return nil
		})
		return out
	}
	la, lb := list(a), list(b)
	if len(la) != len(lb) {
		t.Fatalf("trees differ: %d vs %d files", len(la), len(lb))
	}
	for k, v := range la {
		if lb[k] != v {
			t.Fatalf("file %s differs", k)
		}
	}
}

// The capture line goes through the shared parser: the spec's vectors pin
// it, so the CLI and the apps read `!bug @ana p1 +Web` the same way.
func TestCaptureVectors(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "spec", "vectors", "projects2", "capture.json"))
	if err != nil {
		t.Skip("spec checkout not next to tui-client")
	}
	var d struct {
		Cases []struct {
			Name   string
			Line   string
			Types  []ops.IssueType
			Labels []ops.IssueLabel `json:"labels_registry"`
			Expect ops.Capture
		}
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	for _, c := range d.Cases {
		got, _ := json.Marshal(ops.ParseCaptureLabels(c.Line, c.Types, c.Labels))
		want, _ := json.Marshal(c.Expect)
		if string(got) != string(want) {
			t.Errorf("%s: %s, want %s", c.Name, got, want)
		}
	}
}

// issues.seq, issues.prefix and projects.model: a book.yaml they cannot
// edit stays as it is, and the person is told.
func TestLocalSettingsWritersNeverEraseASection(t *testing.T) {
	old := localWarn
	t.Cleanup(func() { localWarn = old })
	for _, in := range []string{
		"issues: &i {prefix: ZZ, seq: 2}\nprojects: &p {model: 1, overview: true}\nx: [*i, *p]\n",
		"base: &b\n  model: 1\nissues: *b\nprojects: *b\n",
		"issues: [\n",
	} {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{".lumi/book.yaml": in})
		told := ""
		localWarn = func(s string) { told += s }
		if err := afterLocalProjectsOp("issue.create", root, map[string]any{"seq": 9}); err != nil || !strings.Contains(told, "issues.seq") {
			t.Errorf("seq: %v, told %q", err, told)
		}
		if err := afterLocalProjectsOp("project.migrate", root, map[string]any{"model": 2}); err == nil {
			t.Error("a model that was not stored is not reported")
		}
		if cerr := ensureLocalPrefix(&opTarget{root: root}, "NEW"); cerr == nil {
			t.Error("a prefix that was not stored is not reported")
		}
		if b, _ := os.ReadFile(bookYAMLPath(root)); string(b) != in {
			t.Errorf("%q became %q", in, b)
		}
	}
	root := t.TempDir()
	in := "# livro\r\nissues:\r\n  prefix: ZZ # chave\r\n  nova: {a: 1}\r\n\r\nprojects:\r\n  model: 1\r\n"
	writeFiles(t, root, map[string]string{".lumi/book.yaml": in})
	if err := afterLocalProjectsOp("issue.create", root, map[string]any{"seq": 9}); err != nil {
		t.Fatal(err)
	}
	if err := afterLocalProjectsOp("project.migrate", root, map[string]any{"model": 2}); err != nil {
		t.Fatal(err)
	}
	if cerr := ensureLocalPrefix(&opTarget{root: root}, "NEW"); cerr != nil {
		t.Fatal(cerr)
	}
	oneLine := t.TempDir()
	writeFiles(t, oneLine, map[string]string{".lumi/book.yaml": "issues: {prefix: ZZ}\nprojects: {}\n"})
	if err := errors.Join(raiseLocalIssuesSeq(oneLine, 9), setLocalProjectsModel(oneLine, 2)); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bookYAMLPath(oneLine)); string(b) != "issues: {seq: 9, prefix: ZZ}\nprojects: {model: 2}\n" {
		t.Errorf("one line: %q", b)
	}
	want := strings.NewReplacer("prefix: ZZ", "prefix: NEW", "issues:\r\n", "issues:\r\n  seq: 9\r\n", "model: 1", "model: 2").Replace(in)
	if b, _ := os.ReadFile(bookYAMLPath(root)); string(b) != want {
		t.Errorf("%q\nwant\n%q", b, want)
	}
}

func TestLocalProjectsSettings(t *testing.T) {
	root := t.TempDir()
	if s := localProjectsSettings(root); s.Cfg.Model != 0 {
		t.Fatalf("no file: %+v", s)
	}
	writeFiles(t, root, map[string]string{".lumi/book.yaml": "timezone: UTC\nprojects:\n  model: 2\n  folders: {issues: Tarefas}\nissues:\n  prefix: ZZ\n  seq: 7\nissue_statuses:\n  - {id: novo, name: Novo, category: backlog, default: true}\n  - {id: fazer, name: Fazer, category: todo}\n  - {id: ok, name: Ok, category: done}\n"})
	s := localProjectsSettings(root)
	if s.Cfg.Model != 2 || s.Cfg.Prefix != "ZZ" || s.Cfg.Seq != 7 || s.Cfg.Folders.Issues != "Tarefas" || len(s.Statuses) != 3 {
		t.Fatalf("parsed: %+v", s)
	}
	// writes keep every other key, and seq only goes up
	raiseLocalIssuesSeq(root, 3)
	raiseLocalIssuesSeq(root, 9)
	if got := localProjectsSettings(root); got.Cfg.Seq != 9 || got.Cfg.Prefix != "ZZ" || len(got.Statuses) != 3 {
		t.Fatalf("after seq: %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml")); !strings.Contains(string(b), "timezone: UTC") {
		t.Fatalf("lost a key:\n%s", b)
	}
	// an invalid registry reads as the defaults
	writeFiles(t, root, map[string]string{".lumi/book.yaml": "projects: {model: 2}\nissue_statuses:\n  - {id: a, name: A, category: nope}\n"})
	if s := localProjectsSettings(root); s.Cfg.Model != 2 || s.Statuses != nil {
		t.Fatalf("invalid registry: %+v", s)
	}
}

// A bound book asks the server for projects.model, sends the v2 ops to the
// executor, and shows its unsupported_model refusal.
func TestProjectsV2Bound(t *testing.T) {
	fx := newFakeExec()
	fx.settings = map[string]any{"projects": map[string]any{"model": 2}}
	var got []map[string]any
	fx.override = func(req map[string]any) (int, http.Header, any) {
		op := req["ops"].([]any)[0].(map[string]any)
		got = append(got, op)
		switch op["op"] {
		case "issue.list":
			return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": "issue.list", "result": map[string]any{
				"total": 1, "rows": []any{map[string]any{"key": "LUMI-1", "title": "Um", "type": "task", "status": "todo", "projects": []any{"Projetos/Web.md"}}}}}}}
		case "issue.set":
			return 409, nil, map[string]any{"error": map[string]any{"code": "unsupported_model", "message": "old"}}
		}
		return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": op["op"], "result": map[string]any{"key": "LUMI-2", "path": "Issues/LUMI-2 x.md"}}}}
	}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, errOut := runDates(t, runIssueCmd, "list", "Work", "tipo:task")
	if code != 0 || !strings.Contains(out, "LUMI-1") || !strings.Contains(out, "+Web") {
		t.Fatalf("list: %d %s %s", code, out, errOut)
	}
	if a := got[0]["args"].(map[string]any); a["query"] != "tipo:task" {
		t.Fatalf("list args: %v", a)
	}
	if code, out, errOut = runDates(t, runIssueCmd, "create", "Work/Web", "!bug Falha p1"); code != 0 {
		t.Fatalf("create: %d %s %s", code, out, errOut)
	}
	a := got[len(got)-1]["args"].(map[string]any)
	if a["title"] != "Falha" || a["type"] != "bug" || a["priority"] != "p1" || a["projects"].([]any)[0] != "Web" {
		t.Fatalf("create args: %v", a)
	}
	// the key goes to the executor as typed, not as a ".md" path
	if code, _, errOut = runDates(t, runIssueCmd, "set", "Work/LUMI-1", "status", "doing"); code != 5 || !strings.Contains(errOut, "unsupported_model") {
		t.Fatalf("set: %d %s", code, errOut)
	}
	if a = got[len(got)-1]["args"].(map[string]any); a["issue"] != "LUMI-1" {
		t.Fatalf("set args: %v", a)
	}
	// a book the server reads as model 1 keeps the v1 verbs
	fx.settings = map[string]any{}
	modelCache.Range(func(k, _ any) bool { modelCache.Delete(k); return true })
	if bookProjectsModel(&opTarget{book: mustBook(t, "Work")}) != 1 {
		t.Fatal("settings without projects.model are model 1")
	}
}

func mustBook(t *testing.T, name string) *books.Book {
	t.Helper()
	st, err := books.Open()
	if err != nil {
		t.Fatal(err)
	}
	b := st.Registry.Find(name)
	if b == nil {
		t.Fatalf("no book %s", name)
	}
	return b
}

// The text views in English: same data, the copy follows the language.
func TestProjectsV2TextEnglish(t *testing.T) {
	root := projects2Env(t)
	b := []string{"--book", root}
	for _, c := range [][]string{{"migrate"}, {"migrate", "--finish"}} {
		if code, out, errOut := runDates(t, runProjectCmd, append(c, b...)...); code != 0 {
			t.Fatalf("%v: %d %s %s", c, code, out, errOut)
		}
	}
	withLang(t, i18n.En)
	code, out, _ := runDates(t, runIssueCmd, append([]string{"list", "--limit", "3"}, b...)...)
	if code != 0 || !strings.Contains(out, "3 of 11 issues") {
		t.Fatalf("en list: %d\n%s", code, out)
	}
	code, out, _ = runDates(t, runProjectCmd, append([]string{"status", "--all"}, b...)...)
	if code != 0 || !strings.Contains(out, "Overview") || !strings.Contains(out, "16 total, 11 open") {
		t.Fatalf("en status: %d\n%s", code, out)
	}
	code, out, _ = runDates(t, runRoadmapCmd, append([]string{"--width", "24"}, b...)...)
	if code != 0 || !strings.Contains(out, "Roadmap of") || !strings.Contains(out, "Dated issues") {
		t.Fatalf("en roadmap: %d\n%s", code, out)
	}
}

// issueRel finds an issue note by its key wherever the shard put it.
func issueRel(t *testing.T, root, key string) string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(root, "Issues", "*", "*", key+" *.md"))
	if len(m) == 0 {
		m, _ = filepath.Glob(filepath.Join(root, "Issues", key+" *.md"))
	}
	if len(m) != 1 {
		t.Fatalf("issue %s: %v", key, m)
	}
	rel, _ := filepath.Rel(root, m[0])
	return filepath.ToSlash(rel)
}

// adopt, tag, release, relocate and rules on a local model 2 book.
func TestProjectsV2LayoutVerbsLocal(t *testing.T) {
	root := projects2Env(t)
	b := []string{"--book", root}
	for _, a := range [][]string{{"migrate"}, {"migrate", "--finish"}} {
		if code, out, errOut := runDates(t, runProjectCmd, append(a, b...)...); code != 0 {
			t.Fatalf("%v: %d %s %s", a, code, out, errOut)
		}
	}
	// new issues land in the month shard of the book clock
	code, out, errOut := runDates(t, runIssueCmd, append([]string{"create", "Primeira #sync +\"Lumi App\""}, b...)...)
	if code != 0 {
		t.Fatalf("create: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "Issues/2026/12/") {
		t.Fatalf("shard missing: %s", out)
	}
	// tags
	key := regexp.MustCompile(`[A-Z]+-\d+`).FindString(out)
	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"tag", key, "+a", "+b", "-sync"}, b...)...); code != 0 {
		t.Fatalf("tag: %d %s %s", code, out, errOut)
	}
	body := pmRead(t, root, issueRel(t, root, key))
	if !strings.Contains(body, "- a") || !strings.Contains(body, "- b") || strings.Contains(body, "sync") {
		t.Fatalf("tags:\n%s", body)
	}
	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"list", "#a,zzz"}, b...)...); code != 0 || !strings.Contains(out, key) {
		t.Fatalf("list #tag: %d %s %s", code, out, errOut)
	}
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"list", "-#a"}, b...)...); code != 0 || strings.Contains(out, key) {
		t.Fatalf("list -#tag: %d %s", code, out)
	}
	// rules
	if code, out, errOut = runDates(t, runProjectCmd, append([]string{"rules", "Lumi App", "--folder", "Apps/{{project}}/{{date:YYYY}}", "--default", "type=bug", "--default", "labels=x,y"}, b...)...); code != 0 {
		t.Fatalf("rules: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(pmRead(t, root, "Projetos/Lumi App.md"), "Apps/{{project}}/{{date:YYYY}}") {
		t.Fatal("rules not written")
	}
	if code, out, errOut = runDates(t, runProjectCmd, append([]string{"rules", "Lumi App", "--clear"}, b...)...); code != 0 {
		t.Fatalf("rules clear: %d %s %s", code, out, errOut)
	}
	// adopt a plain note: preview, refuse, then yes
	writeFiles(t, root, map[string]string{"Soltas/ideia.md": "---\ncreated_at: 2026-11-03T09:00:00-03:00\nstatus: draft\n---\ncorpo\n"})
	old := aiStdin
	defer func() { aiStdin = old }()
	aiStdin = strings.NewReader("n\n")
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"adopt", "Soltas/ideia", "--project", "Lumi App"}, b...)...); code == 0 || !strings.Contains(out, "status") || strings.Contains(pmRead(t, root, "Soltas/ideia.md"), "lumi: issue") {
		t.Fatalf("adopt refused: %d %s", code, out)
	}
	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"adopt", "Soltas/ideia", "--project", "Lumi App", "--relocate", "--yes"}, b...)...); code != 0 {
		t.Fatalf("adopt: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(pmRead(t, root, "Issues/2026/11/ideia.md"), "lumi: issue") {
		t.Fatalf("adopt relocate: %s", out)
	}
	// release it again
	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"release", "Issues/2026/11/ideia", "--yes"}, b...)...); code != 0 {
		t.Fatalf("release: %d %s %s", code, out, errOut)
	}
	if strings.Contains(pmRead(t, root, "Issues/2026/11/ideia.md"), "lumi: issue") {
		t.Fatal("release kept lumi: issue")
	}
	// relocate: a flat issue goes to its creation month, links follow
	writeFiles(t, root, map[string]string{
		"Issues/LUMI-90 Antiga.md": "---\nlumi: issue\nkey: LUMI-90\ntype: task\nstatus: backlog\nprojects:\n  - \"[[Lumi App]]\"\nrank: \"zz\"\ncreated_at: 2026-11-03T09:00:00-03:00\n---\n# Antiga\n",
		"Ref.md":                   "veja [[LUMI-90 Antiga]]\n",
	})
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"relocate", "--dry-run"}, b...)...); code != 0 || !strings.Contains(out, "Issues/2026/11") {
		t.Fatalf("relocate dry: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "Issues", "LUMI-90 Antiga.md")); err != nil {
		t.Fatal("dry run moved the file")
	}
	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"relocate", "--yes"}, b...)...); code != 0 {
		t.Fatalf("relocate: %d %s %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "Issues", "2026", "11", "LUMI-90 Antiga.md")); err != nil {
		t.Fatalf("not moved: %s", out)
	}
	// idempotent
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"relocate", "--yes"}, b...)...); code != 0 || !strings.Contains(out, "nenhuma") {
		t.Fatalf("relocate again: %d %s", code, out)
	}
}

// A conflict copy carries its issue's key: a book with one still knows which
// note the key means. And a symlinked issue is written where it really is.
func TestIssueVerbsIgnoreConflictCopiesAndKeepSymlinks(t *testing.T) {
	root := projects2Env(t)
	b := []string{"--book", root}
	for _, a := range [][]string{{"migrate"}, {"migrate", "--finish"}} {
		if code, out, errOut := runDates(t, runProjectCmd, append(a, b...)...); code != 0 {
			t.Fatalf("%v: %d %s %s", a, code, out, errOut)
		}
	}
	code, out, errOut := runDates(t, runIssueCmd, append([]string{"create", "Primeira +\"Lumi App\""}, b...)...)
	if code != 0 {
		t.Fatalf("create: %d %s %s", code, out, errOut)
	}
	key := regexp.MustCompile(`[A-Z]+-\d+`).FindString(out)
	rel := issueRel(t, root, key)
	text := pmRead(t, root, rel)
	cp := strings.TrimSuffix(rel, ".md") + ".conflict-20261122-150405.md"
	writeFiles(t, root, map[string]string{cp: text})
	abs, real := filepath.Join(root, filepath.FromSlash(rel)), filepath.Join(root, ".guarda", "real.md")
	if err := os.Mkdir(filepath.Dir(real), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(abs, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, abs); err != nil {
		t.Skip(err)
	}
	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"tag", key, "+z"}, b...)...); code != 0 {
		t.Fatalf("tag: %d %s %s", code, out, errOut)
	}
	if got := pmRead(t, root, cp); got != text {
		t.Fatalf("the copy changed:\n%s", got)
	}
	got, _ := os.ReadFile(real)
	if info, _ := os.Lstat(abs); info.Mode()&os.ModeSymlink == 0 || !strings.Contains(string(got), "- z") {
		t.Fatalf("mode %v, real file:\n%s", info.Mode(), got)
	}
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"list"}, b...)...); code != 0 || strings.Count(out, key+" ") != 1 {
		t.Fatalf("list: %d %s", code, out)
	}
	// ... but never out of the book
	away := filepath.Join(t.TempDir(), "fora.md")
	if err := os.Rename(real, away); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(away, real); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut = runDates(t, runIssueCmd, append([]string{"tag", key, "+y"}, b...)...); code == 0 || !strings.Contains(errOut, "link") {
		t.Fatalf("tag: %d %s", code, errOut)
	}
	if after, _ := os.ReadFile(away); string(after) != string(got) {
		t.Fatalf("written outside:\n%s", after)
	}
}
