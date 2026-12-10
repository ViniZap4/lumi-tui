package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// A local model 2 book with a branching flow (SPEC-QUADRO-VIVO §2.1).
func quadroEnv(t *testing.T) string {
	t.Helper()
	seedOpEnv(t, "")
	pinDatesNow(t, time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local))
	opToday = func() string { return "2026-12-08" }
	oldNow := opNow
	opNow = func() string { return "2026-12-08T10:00:00-03:00" }
	t.Cleanup(func() { opNow = oldNow })
	root := filepath.Join(t.TempDir(), "livro")
	writeFiles(t, root, map[string]string{
		".lumi/book.yaml": `projects:
  model: 2
issues:
  prefix: LUMI
  seq: 2
  flow_policy: free
issue_statuses:
  - {id: backlog, name: Backlog, category: backlog, default: true, step: 0}
  - {id: todo, name: A fazer, category: todo, step: 1}
  - {id: doing, name: Fazendo, category: active, step: 2, to: [review]}
  - {id: review, name: Revisão, category: active, step: 3, to: [done, rejected]}
  - {id: rejected, name: Reprovado, category: active, step: 3, to: [doing]}
  - {id: done, name: Feito, category: done, step: 4}
  - {id: canceled, name: Cancelado, category: canceled}
`,
		"Projetos/App.md":        "---\nlumi: project\ntitle: App\n---\n# App\n",
		"Issues/LUMI-1 Login.md": "---\nlumi: issue\nkey: LUMI-1\ntitle: Login\nstatus: todo\ntype: task\nprojects:\n  - \"[[App]]\"\nparent: \"[[LUMI-2 Auth]]\"\nrank: \"m\"\n---\n# Login\n\n- [ ] tela\n- [ ] api\n",
		"Issues/LUMI-2 Auth.md":  "---\nlumi: issue\nkey: LUMI-2\ntitle: Auth\nstatus: backlog\ntype: epic\nprojects:\n  - \"[[App]]\"\nrank: \"n\"\n---\n# Auth\n",
	})
	return root
}

func TestIssueFlowCLI(t *testing.T) {
	root := quadroEnv(t)
	code, out, errOut := runDates(t, runIssueCmd, "flow", root)
	if code != 0 {
		t.Fatalf("flow: %d %s %s", code, out, errOut)
	}
	for _, want := range []string{"passo 3", "Revisão / Reprovado", "Fazendo → Revisão", "Revisão ↓ Reprovado", "↺ volta · Reprovado → Fazendo", "cancelados (nunca coluna): Cancelado", "política fora do fluxo: free"} {
		if !strings.Contains(out, want) {
			t.Errorf("flow lacks %q:\n%s", want, out)
		}
	}
	code, out, _ = runDates(t, runIssueCmd, "flow", root, "--json")
	if code != 0 || !strings.Contains(out, `"explicit":true`) || !strings.Contains(out, `"kind":"return"`) {
		t.Fatalf("flow json: %d %s", code, out)
	}
}

func TestCommentCLILocal(t *testing.T) {
	root := quadroEnv(t)
	note := "Issues/LUMI-1 Login"
	writeFiles(t, os.Getenv("HOME"), map[string]string{".config/lumi/config.yaml": "comments.author: ana\n"})
	if code, out, e := runCLI(t, "comment", "add", "--book", root, note, "Movi", "para", "Revisão"); code != 0 {
		t.Fatalf("add: %d %s %s", code, out, e)
	}
	if code, out, e := runCLI(t, "comment", "reply", "--book", root, note, "c1", "Corrigido"); code != 0 {
		t.Fatalf("reply: %d %s %s", code, out, e)
	}
	file := readFile(t, root, "Issues/LUMI-1 Login.md")
	for _, want := range []string{"## Comentários", "> [!comment] @ana · ", " ^c1\n> Movi para Revisão", " · re ^c1 ^c2\n> Corrigido"} {
		if !strings.Contains(file, want) {
			t.Fatalf("file lacks %q:\n%s", want, file)
		}
	}
	if code, out, e := runCLI(t, "comment", "resolve", "--book", root, note, "^c2"); code != 0 {
		t.Fatalf("resolve: %d %s %s", code, out, e)
	}
	if strings.Count(readFile(t, root, "Issues/LUMI-1 Login.md"), "[!comment]-") != 2 {
		t.Fatalf("resolve folds the thread:\n%s", readFile(t, root, "Issues/LUMI-1 Login.md"))
	}
	code, out, _ := runCLI(t, "comment", "list", "--book", root, note)
	if code != 0 || !strings.Contains(out, "^c1 @ana") || !strings.Contains(out, "[resolvida]") || !strings.Contains(out, "↳ ^c2") || !strings.Contains(out, "0 conversas abertas") {
		t.Fatalf("list: %d %s", code, out)
	}
}

// task gestures on a local issue carry the follow step (§8.3) and the
// status write carries the trail (§5).
func TestFollowAndTrailLocal(t *testing.T) {
	root := quadroEnv(t)
	code, out, e := runCLI(t, "op", "task.setStatus", "--book", root, "--note", "Issues/LUMI-1 Login", "--args", `{"task":{"h":"`+ops.Hash("- [ ] tela")+`","n":0},"symbol":"/"}`, "--json")
	if code != 0 {
		t.Fatalf("setStatus: %d %s %s", code, out, e)
	}
	file := readFile(t, root, "Issues/LUMI-1 Login.md")
	if !strings.Contains(file, "status: doing") || !strings.Contains(file, "trail:") || !strings.Contains(file, "path: todo doing") {
		t.Fatalf("follow / trail missing:\n%s\n%s", file, out)
	}
}

func TestLinksConvertFrontmatterLocal(t *testing.T) {
	root := quadroEnv(t)
	before := readFile(t, root, "Issues/LUMI-1 Login.md")
	code, out, e := runCLI(t, "links", "convert", "--book", root, "--frontmatter", "--dry-run")
	if code != 0 || !strings.Contains(out, `projects: [[App]] → Projetos/App.md`) || !strings.Contains(out, "simulação") {
		t.Fatalf("dry run: %d %s %s", code, out, e)
	}
	if readFile(t, root, "Issues/LUMI-1 Login.md") != before {
		t.Fatal("dry run wrote")
	}
	if code, out, e := runCLI(t, "links", "convert", "--book", root, "--frontmatter"); code != 0 {
		t.Fatalf("convert: %d %s %s", code, out, e)
	}
	file := readFile(t, root, "Issues/LUMI-1 Login.md")
	if !strings.Contains(file, `- "Projetos/App.md"`) || !strings.Contains(file, `parent: "Issues/LUMI-2 Auth.md"`) {
		t.Fatalf("refs not paths:\n%s", file)
	}
	if code, _, e := runCLI(t, "board", "read", "--book", root, "x", "--frontmatter"); code == 0 || !strings.Contains(e+out, "frontmatter") {
		t.Fatalf("--frontmatter elsewhere: %d %s", code, e)
	}
	_ = os.Remove
}

// On a bound book the comment verbs and the frontmatter conversion go to
// the executor; the author is never an arg (the server takes it from the
// session).
func TestQuadroRemoteRequests(t *testing.T) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		got = append(got, req)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"changeset_id":"cs_x","results":[{"ok":true,"op":"x","result":{"converted":1,"skipped":[],"notes_changed":1,"changes":[{"note":"a.md","key":"projects","from":"[[A]]","to":"A.md"}]}}]}`))
	}))
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	if code, out, e := runCLI(t, "comment", "add", "Work/Comece aqui", "olá", "--json"); code != 0 {
		t.Fatalf("%d %s %s", code, out, e)
	}
	if code, out, e := runCLI(t, "comment", "reply", "Work/Comece aqui", "c3", "certo", "--json"); code != 0 {
		t.Fatalf("%d %s %s", code, out, e)
	}
	code, out, e := runCLI(t, "links", "convert", "Work", "--frontmatter", "--dry-run")
	if code != 0 || !strings.Contains(out, "a.md · projects: [[A]] → A.md") {
		t.Fatalf("%d %s %s", code, out, e)
	}
	if len(got) != 3 {
		t.Fatalf("requests %d", len(got))
	}
	op := func(i int) map[string]any { return got[i]["ops"].([]any)[0].(map[string]any) }
	if op(0)["op"] != "comment.add" || op(0)["args"].(map[string]any)["body"] != "olá" || op(0)["args"].(map[string]any)["author"] != nil {
		t.Fatalf("add request %v", got[0])
	}
	if a := op(1)["args"].(map[string]any); a["re"] != "c3" || a["body"] != "certo" {
		t.Fatalf("reply request %v", got[1])
	}
	if a := op(2)["args"].(map[string]any); a["part"] != "frontmatter" || a["scope"] != "book" || a["dry_run"] != true {
		t.Fatalf("convert request %v", got[2])
	}
}
