package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vinizap/lumi/tui-client/folderstyle"
)

// runFolder runs `lumi book folder-style …` (args[0] == "style" is
// replaced by the primary verb); runFolderAlias the `lumi folder` alias.
func runFolder(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := runBookCmd(append([]string{"folder-style"}, args[1:]...), &out, &errb)
	return code, out.String(), errb.String()
}

func runFolderAlias(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := runFolderCmd(args, &out, &errb)
	return code, out.String(), errb.String()
}

// A local book: the style lands in .lumi/book.yaml (only explorer.folders).
func TestFolderStyleLocal(t *testing.T) {
	local := seedOpEnv(t, "")
	os.MkdirAll(filepath.Join(local, "Projetos"), 0o755)
	os.MkdirAll(filepath.Join(local, ".lumi"), 0o755)
	os.WriteFile(filepath.Join(local, ".lumi", "book.yaml"), []byte("timezone: America/Sao_Paulo\n"), 0o644)
	code, out, errOut := runFolder(t, "style", "Notas/Projetos", "--tone", "primary", "--icon", "folder.star")
	if code != 0 || out != "Projetos: tone primary · icon folder.star\n" {
		t.Fatalf("exit %d: %q %q", code, out, errOut)
	}
	code, out, _ = runFolderAlias(t, "style", "Notas/Projetos", "--inherit=false", "--json")
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Style map[string]any `json:"style"`
		} `json:"data"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &env) != nil || env.Data.Style["inherit"] != false || env.Data.Style["tone"] != "primary" {
		t.Fatalf("json %d %s", code, out)
	}
	b, _ := os.ReadFile(filepath.Join(local, ".lumi", "book.yaml"))
	if !strings.HasPrefix(string(b), "timezone: America/Sao_Paulo\n") || !strings.Contains(string(b), "- {path: Projetos, tone: primary, icon: folder.star, inherit: false}") {
		t.Fatalf("book.yaml:\n%s", b)
	}
	for _, bad := range [][]string{
		{"style", "Notas/Projetos", "--tone", "#ff0000"},
		{"style", "Notas/Projetos", "--icon", "star"},
		{"style", "Notas/Projetos"},
		{"style", "Notas/Nada", "--tone", "info"},
		{"style", "Notas/Projetos", "--inherit=talvez"},
	} {
		if code, _, _ := runFolder(t, bad...); code == 0 {
			t.Errorf("%v accepted", bad)
		}
	}
	if code, out, _ = runFolder(t, "style", "Notas/Projetos", "--clear"); code != 0 || out != "Projetos: sem estilo\n" {
		t.Fatalf("clear %d %q", code, out)
	}
	if l := folderstyle.ReadLocal(local); len(l) != 0 {
		t.Fatalf("after clear %+v", l)
	}
}

// A bound book writes the whole list through the server; a 403 says who
// may change it.
func TestFolderStyleBound(t *testing.T) {
	var mu sync.Mutex
	stored := `{"explorer":{"folders":[{"path":"Arquivo","icon":"folder.archive"}]}}`
	forbid := false
	var patched string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/api/vaults/"+opVault+"/settings" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPatch {
			if forbid {
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"error":"forbidden"}`))
				return
			}
			b, _ := io.ReadAll(r.Body)
			patched, stored = string(b), string(b)
		}
		w.Write([]byte(stored))
	}))
	defer srv.Close()
	seedOpEnv(t, srv.URL)
	code, out, errOut := runFolder(t, "style", "Work/Projetos", "--tone", "info")
	if code != 0 || out != "Projetos: tone info\n" {
		t.Fatalf("exit %d: %q %q", code, out, errOut)
	}
	if patched != `{"explorer":{"folders":[{"icon":"folder.archive","path":"Arquivo"},{"path":"Projetos","tone":"info"}]}}` {
		t.Fatalf("patch body %s", patched)
	}
	if l, ok := folderstyle.Cached("22222222-2222-4222-8222-222222222222"); !ok || len(l) != 2 {
		t.Fatalf("cache %+v %v", l, ok)
	}
	// what this version does not know goes back as the server gave it
	mu.Lock()
	stored = `{"explorer":{"folders":[{"path":"Arquivo","rank":7,"tone":"aurora"}]}}`
	mu.Unlock()
	if code, _, errOut = runFolder(t, "style", "Work/Projetos", "--tone", "info"); code != 0 || patched != `{"explorer":{"folders":[{"path":"Arquivo","rank":7,"tone":"aurora"},{"path":"Projetos","tone":"info"}]}}` {
		t.Fatalf("%d %q patch body %s", code, errOut, patched)
	}
	forbid = true
	code, _, errOut = runFolder(t, "style", "Work/Projetos", "--clear")
	if code != 8 || !strings.Contains(errOut, "Só quem administra o livro") {
		t.Fatalf("403: %d %q", code, errOut)
	}
}
