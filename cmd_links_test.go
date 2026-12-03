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
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLinksConvertLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	writeFiles(t, local, map[string]string{
		"Formatação/Texto e citações.md": "---\ntitle: Texto e citações\n---\n# T\n",
		"a/nota.md":                      "a\n",
		"b/nota.md":                      "b\n",
		"Comece aqui.md":                 "Veja [[Texto e citações#Fim|o fim]], [[nota]] e [[Nada]].\n",
		"Outra.md":                       "[[Texto e citações]]\n",
	})
	// one note, dry run: nothing written, the plan shown
	code, out, _ := runCLI(t, "links", "convert", "Notas/Comece aqui", "--dry-run", "--json")
	if code != 0 || !strings.Contains(out, `"converted":1`) || readFile(t, local, "Comece aqui.md") != "Veja [[Texto e citações#Fim|o fim]], [[nota]] e [[Nada]].\n" {
		t.Fatalf("dry run %d %s", code, out)
	}
	code, out, errOut := runCLI(t, "links", "convert", "Notas/Comece aqui")
	if code != 0 || !strings.Contains(out, "1 link convertido em 1 nota") {
		t.Fatalf("convert %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "ambíguo") || !strings.Contains(out, "não encontrado") {
		t.Fatalf("skipped not listed: %s", out)
	}
	if got := readFile(t, local, "Comece aqui.md"); got != "Veja [o fim](<Formatação/Texto e citações.md#Fim>), [[nota]] e [[Nada]].\n" {
		t.Fatalf("got %q", got)
	}
	if readFile(t, local, "Outra.md") != "[[Texto e citações]]\n" {
		t.Fatal("scope note touched another note")
	}
	// the whole book, then undo
	code, out, _ = runCLI(t, "links", "convert", "Notas", "--json")
	var data opResponse
	json.Unmarshal(mustEnvelope(t, out).Data, &data)
	if code != 0 || readFile(t, local, "Outra.md") != "[Texto e citações](<Formatação/Texto e citações.md>)\n" {
		t.Fatalf("book %d %s", code, out)
	}
	if code, _, e := runCLI(t, "undo", data.ChangesetID); code != 0 {
		t.Fatalf("undo %d %s", code, e)
	}
	if readFile(t, local, "Outra.md") != "[[Texto e citações]]\n" {
		t.Fatal("undo")
	}
	// back to wiki
	if code, out, e := runCLI(t, "links", "convert", "Notas/Comece aqui", "--to", "wiki"); code != 0 {
		t.Fatalf("to wiki %d %s %s", code, out, e)
	}
	if got := readFile(t, local, "Comece aqui.md"); got != "Veja [[Texto e citações#Fim|o fim]], [[nota]] e [[Nada]].\n" {
		t.Fatalf("wiki %q", got)
	}
}

func TestNoteMoveLocalAndUndo(t *testing.T) {
	local := seedOpEnv(t, "")
	writeFiles(t, local, map[string]string{
		"Formatação/Texto e citações.md": "[img](img/g.png) [alin](<Alinhamento.md>)\n",
		"Formatação/Alinhamento.md":      "Ver [t](<Texto e citações.md#Fim>) e [[Texto e citações]]\n",
		"Formatação/img/g.png":           "png",
		"Comece aqui.md":                 "![[Formatação/Texto e citações|400]]\n",
	})
	code, out, errOut := runCLI(t, "note", "move", "Notas/Formatação/Texto e citações", "Guias/", "--json")
	var data opResponse
	json.Unmarshal(mustEnvelope(t, out).Data, &data)
	if code != 0 || data.ChangesetID == "" {
		t.Fatalf("move %d %s %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(local, "Formatação", "Texto e citações.md")); !os.IsNotExist(err) {
		t.Fatal("old file kept")
	}
	want := map[string]string{
		"Guias/Texto e citações.md": "[img](../Formatação/img/g.png) [alin](<../Formatação/Alinhamento.md>)\n",
		"Formatação/Alinhamento.md": "Ver [t](<../Guias/Texto e citações.md#Fim>) e [[Texto e citações]]\n",
		"Comece aqui.md":            "![[Guias/Texto e citações|400]]\n",
	}
	for rel, w := range want {
		if got := readFile(t, local, rel); got != w {
			t.Fatalf("%s: %q want %q", rel, got, w)
		}
	}
	if code, _, e := runCLI(t, "undo", data.ChangesetID); code != 0 {
		t.Fatalf("undo %d %s", code, e)
	}
	if got := readFile(t, local, "Formatação/Texto e citações.md"); got != "[img](img/g.png) [alin](<Alinhamento.md>)\n" {
		t.Fatalf("undo %q", got)
	}
	if got := readFile(t, local, "Comece aqui.md"); got != "![[Formatação/Texto e citações|400]]\n" {
		t.Fatalf("undo inbound %q", got)
	}
	// conflict and usage
	if code, _, _ := runCLI(t, "note", "move", "Notas/Comece aqui", "Formatação/Alinhamento.md", "--json"); code != 5 {
		t.Fatalf("conflict exit %d", code)
	}
	if code, _, _ := runCLI(t, "note", "move", "Notas/Comece aqui", "--json"); code != 2 {
		t.Fatalf("usage exit %d", code)
	}
}

// Bound books: links.convert and note.move go to the executor as multi
// ops with the resolved note path; link_style is sent only as wiki and
// only for ops that write links.
func TestLinksOpsRemoteRequests(t *testing.T) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		got = append(got, req)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"changeset_id":"cs_x","results":[{"ok":true,"op":"x","result":{"converted":0,"skipped":[],"notes_changed":0}}]}`))
	}))
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	if code, out, e := runCLI(t, "links", "convert", "Work/Comece aqui", "--json"); code != 0 {
		t.Fatalf("%d %s %s", code, out, e)
	}
	if code, out, e := runCLI(t, "note", "move", "Work/a/x", "b/", "--json"); code != 0 {
		t.Fatalf("%d %s %s", code, out, e)
	}
	os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".config", "lumi"), 0o755)
	os.WriteFile(filepath.Join(os.Getenv("HOME"), ".config", "lumi", "config.yaml"), []byte("link_format: wiki\n"), 0o644)
	if code, out, e := runCLI(t, "card", "promote", "--book", "Work", "--board", "quadro", "--card", `{"id":"abc123"}`, "--json"); code != 0 {
		t.Fatalf("%d %s %s", code, out, e)
	}
	if len(got) != 3 {
		t.Fatalf("requests %d", len(got))
	}
	op := func(i int) map[string]any { return got[i]["ops"].([]any)[0].(map[string]any) }
	if a := op(0)["args"].(map[string]any); a["scope"] != "note" || a["note"] != "Comece aqui.md" || op(0)["note"] != nil {
		t.Fatalf("convert request %v", got[0])
	}
	if a := op(1)["args"].(map[string]any); a["path"] != "a/x.md" || a["to"] != "b/" {
		t.Fatalf("move request %v", got[1])
	}
	if got[0]["link_style"] != nil || got[2]["link_style"] != "wiki" {
		t.Fatalf("link_style %v / %v", got[0]["link_style"], got[2]["link_style"])
	}
}
