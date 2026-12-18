package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// lumi issue link add|remove (docs/SPEC-PROJECTS.md §3.4) on a local
// model 2 book: the real planners, refusals exit 2 with their reason and
// never touch the file.
func TestIssueLinkCLILocal(t *testing.T) {
	root := projects2Env(t)
	b := []string{"--book", root}
	for _, a := range [][]string{{"migrate"}, {"migrate", "--finish"}} {
		if code, out, errOut := runDates(t, runProjectCmd, append(a, b...)...); code != 0 {
			t.Fatalf("%v: %d %s %s", a, code, out, errOut)
		}
	}
	code, out, errOut := runDates(t, runIssueCmd, append([]string{"create", "Com links +\"Lumi App\""}, b...)...)
	if code != 0 {
		t.Fatalf("create: %d %s %s", code, out, errOut)
	}
	key := regexp.MustCompile(`[A-Z]+-\d+`).FindString(out)
	rel := issueRel(t, root, key)

	// refusals: exit 2, the reason in details, nothing written
	for url, reason := range map[string]string{
		"http://forge.example/acme/app/pull/12":       "url_scheme",
		"https://user:pw@forge.example/acme/app":      "url_credentials",
		"https://forge.example/x?access_token=abcdef": "url_credentials",
		"javascript:alert(1)":                         "url_scheme",
		"forge.example/acme":                          "url_malformed",
	} {
		code, out, _ = runDates(t, runIssueCmd, append([]string{"link", "add", key, url, "--json"}, b...)...)
		var env struct {
			Error struct {
				Code    string         `json:"code"`
				Details map[string]any `json:"details"`
			} `json:"error"`
		}
		_ = json.Unmarshal([]byte(out), &env)
		if code != 2 || env.Error.Code != "invalid_args" || env.Error.Details["reason"] != reason {
			t.Errorf("%s: %d %s", url, code, out)
		}
	}
	if strings.Contains(pmRead(t, root, rel), "links:") {
		t.Fatalf("a refused link was written:\n%s", pmRead(t, root, rel))
	}

	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"link", "add", key, "https://Forge.Example/acme/app/pull/12"}, b...)...); code != 0 || !strings.Contains(out, "link adicionado") {
		t.Fatalf("add: %d %s %s", code, out, errOut)
	}
	if code, out, errOut = runDates(t, runIssueCmd, append([]string{"link", "add", key, "https://ci.example/runs/981", "--title", "Build log", "--json"}, b...)...); code != 0 || !strings.Contains(out, `"outcome":"added"`) {
		t.Fatalf("add title: %d %s %s", code, out, errOut)
	}
	body := pmRead(t, root, rel)
	if !strings.Contains(body, "https://forge.example/acme/app/pull/12") || !strings.Contains(body, "[Build log](https://ci.example/runs/981)") {
		t.Fatalf("links:\n%s", body)
	}
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"link", "add", key, "https://forge.example/acme/app/pull/12"}, b...)...); code != 0 || !strings.Contains(out, "já estava") {
		t.Fatalf("idempotent: %d %s", code, out)
	}
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"link", "remove", key, "https://ci.example/runs/981"}, b...)...); code != 0 || !strings.Contains(out, "1 restantes") {
		t.Fatalf("remove: %d %s", code, out)
	}
	if code, out, _ = runDates(t, runIssueCmd, append([]string{"link", "remove", key, "https://nada.example/"}, b...)...); code != 0 || !strings.Contains(out, "nenhum link") {
		t.Fatalf("remove missing: %d %s", code, out)
	}
	if code, _, _ = runDates(t, runIssueCmd, append([]string{"link", "add", key}, b...)...); code != 2 {
		t.Fatalf("usage: %d", code)
	}
	if code, _, _ = runDates(t, runIssueCmd, append([]string{"link", "add", "NOPE-999", "https://x.example/"}, b...)...); code != 4 {
		t.Fatalf("unknown key: %d", code)
	}
}

// A bound book: the key is resolved with issue.list and the link goes to
// the executor as issue.link.add on the issue's note.
func TestIssueLinkCLIBound(t *testing.T) {
	fx := newFakeExec()
	fx.settings = map[string]any{"projects": map[string]any{"model": 2}}
	// the model is cached per book: later tests read "Work" as model 1
	t.Cleanup(func() { modelCache.Range(func(k, _ any) bool { modelCache.Delete(k); return true }) })
	var got []map[string]any
	fx.override = func(req map[string]any) (int, http.Header, any) {
		op := req["ops"].([]any)[0].(map[string]any)
		got = append(got, op)
		switch op["op"] {
		case "issue.list":
			return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": "issue.list", "result": map[string]any{
				"total": 1, "rows": []any{map[string]any{"key": "LUMI-1", "path": "Issues/LUMI-1 Um.md", "title": "Um"}}}}}}
		}
		return 200, nil, map[string]any{"results": []any{map[string]any{"ok": true, "op": op["op"], "result": map[string]any{
			"link": map[string]any{"url": "https://forge.example/acme/app/pull/12", "kind": "pr", "label": "acme/app#12"}, "outcome": "added", "count": 1}}}}
	}
	srv := httptest.NewServer(fx)
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, errOut := runDates(t, runIssueCmd, "link", "add", "Work/LUMI-1", "https://forge.example/acme/app/pull/12", "--title", "PR")
	if code != 0 {
		t.Fatalf("add: %d %s %s", code, out, errOut)
	}
	last := got[len(got)-1]
	a := last["args"].(map[string]any)
	if last["op"] != "issue.link.add" || a["url"] != "https://forge.example/acme/app/pull/12" || a["title"] != "PR" || !strings.Contains(str(last["note"]), "LUMI-1 Um") {
		t.Fatalf("op: %v", last)
	}
	// a refused URL never reaches the server
	n := len(got)
	if code, _, _ = runDates(t, runIssueCmd, "link", "add", "Work/LUMI-1", "https://forge.example/x?token=abc"); code != 2 || len(got) != n {
		t.Fatalf("refused: %d, %d requests", code, len(got)-n)
	}
}
