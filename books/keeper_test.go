package books

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/i18n"
)

const deskVault = "0192f1aa-0000-7000-8000-00000000000d"

const withKeeper = Header + `
version: 1
active: null
books:
  - id: 0192f1aa-0000-7000-8000-000000000001
    name: "Meu"
    kind: local
    server_url: null
    account: null
    vault_id: null
    path: "/n/meu"
    sort: 10
    added_at: 2026-12-01T10:00:00Z
    last_opened_at: null
  - id: 0192f1aa-0000-7000-8000-000000000002
    name: "Do desktop"
    kind: bound
    server_url: "https://s.example"
    account: "ana"
    vault_id: 0192f1aa-0000-7000-8000-00000000000d
    path: "/n/desktop"
    sort: 20
    added_at: 2026-12-01T10:00:00Z
    last_opened_at: null
    cor: azul
    keeper: "desktop"
  - id: 0192f1aa-0000-7000-8000-000000000003
    name: "De outro"
    kind: bound
    server_url: "https://s.example"
    account: "ana"
    vault_id: 0192f1aa-0000-7000-8000-00000000000e
    path: "/n/outro"
    sort: 30
    added_at: 2026-12-01T10:00:00Z
    last_opened_at: null
    keeper: "um que ainda não existe"
`

// The rows of another keeper, known or not, are not this program's: nothing shows
// them, and every write leaves them as they are.
func TestTheRowsOfAnotherKeeperStay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "books.yaml")
	if err := os.WriteFile(path, []byte(withKeeper), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadOrMigrate(path, "")
	if err != nil || st.Registry.ReadOnly {
		t.Fatalf("%v %+v", err, st)
	}
	r := st.Registry
	if len(r.Books) != 1 || len(r.Others) != 2 || r.ByVaultID(deskVault) != nil || r.ByPath("/n/desktop") != nil || r.Find("Do desktop") != nil || r.Remove("0192f1aa-0000-7000-8000-000000000002") {
		t.Fatalf("%+v", r)
	}
	if got := string(r.Marshal()); got != withKeeper {
		t.Fatalf("written back as\n%s", got)
	}
	r.Books[0].Name = "Novo"
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if want := strings.Replace(withKeeper, `"Meu"`, `"Novo"`, 1); string(data) != want {
		t.Fatalf("saved\n%s", data)
	}
	if len(st.Registry.Others) != 2 {
		t.Fatalf("%+v", st.Registry)
	}
}

// One book per vault_id counts the rows of the others: the server's list adds no
// second one, and neither does a person.
func TestARowOfAnotherKeeperCountsForItsBook(t *testing.T) {
	r, err := Parse([]byte(withKeeper))
	if err != nil {
		t.Fatal(err)
	}
	res := Reconcile(r, []Listing{{ServerURL: "https://s.example", Account: "ana", Vaults: []RemoteVault{{VaultID: deskVault, Name: "x"}}}}, time.Now(), nil)
	if len(res.Added) != 0 || len(r.Books) != 1 {
		t.Fatalf("%+v", res)
	}
	var kept *KeptError
	if _, err := r.Add(Book{ID: "novo", Kind: KindBound, VaultID: deskVault}); !errors.As(err, &kept) || kept.Keeper != "desktop" {
		t.Fatalf("%v", err)
	}
	if _, err := r.Add(Book{ID: "0192f1aa-0000-7000-8000-000000000003", Kind: KindLocal}); err == nil {
		t.Fatal("two rows with one id")
	}
}

// Another program took the row while this one was open: its row wins.
func TestARowThatAnotherKeeperTookMeanwhile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "books.yaml")
	mine := strings.Replace(withKeeper, "    cor: azul\n    keeper: \"desktop\"\n", "", 1)
	if err := os.WriteFile(path, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadOrMigrate(path, "")
	if err != nil || len(st.Registry.Books) != 2 {
		t.Fatalf("%v %+v", err, st)
	}
	if err := os.WriteFile(path, []byte(withKeeper), 0o600); err != nil {
		t.Fatal(err)
	}
	st.Registry.ByVaultID(deskVault).Name = "Meu nome"
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != withKeeper {
		t.Fatalf("saved\n%s", data)
	}
}

func mark(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".lumi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".lumi", "mirror.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestKeptByLooksInTheFolderInsideAndAround(t *testing.T) {
	const desktop = `{"v":1,"keeper":"desktop","device":"d","link":"l","vault":"v","since":"2026-12-22T22:40:00Z"}`
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := func(rel string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mark(t, at("a/livro"), desktop)
	mark(t, at("novo"), `{"v":2,"keeper":"desktop"}`)
	mark(t, at("ruim"), `{"v":1,"kee`)
	mark(t, at("copia"), `{"v":1,"keeper":"tui"}`)
	mark(t, at("com/.escondida/x"), desktop)
	at("a/livro/sub")
	at("livre/sub")
	at("desk/dentro")
	if err := os.WriteFile(filepath.Join(at("arquivo"), ".lumi"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	links := os.Symlink(filepath.Join(root, "a", "livro"), filepath.Join(root, "atalho")) == nil
	r := &Registry{Others: []Book{{ID: "x", Kind: KindBound, Path: filepath.Join(root, "desk"), Keeper: "desktop"}}}
	for rel, want := range map[string]struct{ at, keeper string }{
		"a/livro":        {"a/livro", "desktop"},
		"a/livro/sub":    {"a/livro", "desktop"},
		"a/livro/nao/ha": {"a/livro", "desktop"},
		"a":              {"a/livro", "desktop"},
		"atalho/sub":     {"a/livro", "desktop"},
		"novo":           {"novo", ""},
		"ruim":           {"ruim", ""},
		"copia":          {"copia", "tui"},
		"desk":           {"desk", "desktop"},
		"desk/dentro":    {"desk", "desktop"},
		"livre":          {},
		"livre/nova":     {},
		"com":            {},
		"arquivo":        {},
	} {
		if rel == "atalho/sub" && !links {
			continue
		}
		err := r.KeptBy(filepath.Join(root, filepath.FromSlash(rel)))
		if want.at == "" {
			if err != nil {
				t.Errorf("%s: %v", rel, err)
			}
			continue
		}
		var kept *KeptError
		if !errors.As(err, &kept) || kept.Path != filepath.Join(root, filepath.FromSlash(want.at)) || kept.Keeper != want.keeper || err.Error() == "" {
			t.Errorf("%s: %v", rel, err)
		}
	}
}

// The message says what to do, with the condition that keeps the other's files safe.
func TestKeptErrorSaysWhatToDo(t *testing.T) {
	defer i18n.Set(i18n.Current())
	for lang, want := range map[i18n.Lang][]string{i18n.PtBR: {"Desfaça o vínculo no outro programa", "só se nenhum outro programa"}, i18n.En: {"Unlink it in the other program", "only if no other program"}} {
		i18n.Set(lang)
		for _, e := range []*KeptError{{Path: "/l", Keeper: "apple"}, {Path: "/l", Since: time.Now()}} {
			for _, w := range append(want, ".lumi/mirror.json") {
				if !strings.Contains(e.Error(), w) {
					t.Errorf("%s: %q lacks %q", lang, e, w)
				}
			}
		}
	}
}
