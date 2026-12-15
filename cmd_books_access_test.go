package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
)

// `lumi vaults` shows the enterprise access of each bound book
// with --access (SPEC-ENTERPRISE §5.5, §6.6) and "sem acesso" for a book
// the account no longer lists; the plain list asks nobody.
func TestVaultsListShowsEnterpriseAccess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("X-Lumi-Token") != "tok" {
			w.WriteHeader(401)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"vaults": []map[string]any{
			{"id": "11111111-1111-4111-8111-111111111111", "slug": "eng", "name": "Engenharia", "role": "Viewer", "can_edit": false,
				"kind": "group", "group": map[string]string{"id": "g1", "slug": "engenharia", "name": "Engenharia\x1b[2J"},
				"access": map[string]any{"level": "read", "read_only": true, "via": []string{"group:engenharia"}, "ceilings": []string{}}},
		}})
	}))
	defer srv.Close()
	f := &account.File{}
	f.Upsert(account.Account{Server: srv.URL, Username: "ana", Token: "tok"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	st, err := books.Open()
	if err != nil {
		t.Fatal(err)
	}
	st.Registry.Add(books.Book{ID: "a", Name: "Engenharia", Kind: books.KindBound, ServerURL: srv.URL, Account: "ana", VaultID: "11111111-1111-4111-8111-111111111111"})
	st.Registry.Add(books.Book{ID: "b", Name: "Antigo", Kind: books.KindBound, ServerURL: srv.URL, Account: "ana", VaultID: "22222222-2222-4222-8222-222222222222"})
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runBooksCmd([]string{"list"}, &out, &errb); code != 0 || calls != 0 || strings.Contains(out.String(), "Acesso") || strings.Contains(out.String(), "sem acesso") {
		t.Fatalf("plain list must stay offline: %d calls %d\n%s", code, calls, out.String())
	}
	out.Reset()
	if code := runBooksCmd([]string{"list", "--access"}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	got := out.String()
	for _, want := range []string{"Acesso: leitura", "Somente leitura", "grupo Engenharia[2J", "via grupo engenharia", "sem acesso"} {
		if !strings.Contains(got, want) {
			t.Fatalf("lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Fatal("control characters from the server reached the terminal")
	}
}
