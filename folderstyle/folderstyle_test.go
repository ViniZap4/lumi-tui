package folderstyle

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/bookyaml"
)

func sp(s string) *string { return &s }
func bp(b bool) *bool     { return &b }

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestApply(t *testing.T) {
	var list []Folder
	list, err := Apply(list, "Projetos/", Change{Tone: sp("primary"), Icon: sp("folder.star")})
	if err != nil {
		t.Fatal(err)
	}
	list, _ = Apply(list, "Diário", Change{Tone: sp("info"), Inherit: bp(false)})
	if got := js(list); got != `[{"path":"Projetos","tone":"primary","icon":"folder.star"},{"path":"Diário","tone":"info","inherit":false}]` {
		t.Fatalf("got %s", got)
	}
	// inherit true is the default (not stored); icon "folder" clears
	list, _ = Apply(list, "Diário", Change{Inherit: bp(true)})
	list, _ = Apply(list, "Projetos", Change{Icon: sp("folder")})
	if got := js(list); got != `[{"path":"Projetos","tone":"primary"},{"path":"Diário","tone":"info"}]` {
		t.Fatalf("got %s", got)
	}
	// left without tone and icon: removed; clear removes
	list, _ = Apply(list, "Projetos", Change{Tone: sp("")})
	list, _ = Apply(list, "Diário", Change{Clear: true})
	if len(list) != 0 {
		t.Fatalf("got %s", js(list))
	}
	for _, bad := range []Change{{Tone: sp("#ff0000")}, {Icon: sp("star")}} {
		if _, err := Apply(nil, "A", bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if _, err := Apply(nil, ".lumi", Change{Tone: sp("info")}); err == nil {
		t.Error("accepted .lumi")
	}
}

func putBook(t *testing.T, text string) (root string) {
	t.Helper()
	root = t.TempDir()
	os.MkdirAll(filepath.Join(root, ".lumi"), 0o755)
	os.WriteFile(filepath.Join(root, ".lumi", "book.yaml"), []byte(text), 0o644)
	return root
}

func bookText(root string) string {
	b, _ := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	return string(b)
}

func TestFollow(t *testing.T) {
	in := "explorer:\n  folders:\n    - {path: Projetos, tone: primary}\n    - {path: Projetos/Web, icon: folder.code}\n    - {path: ProjetosX, tone: muted}\n    - {path: Trabalho, tone: accent}\n"
	root := putBook(t, in)
	if err := FollowLocal(root, "Nada", bookyaml.WaitUI, sp("X")); err != nil || bookText(root) != in {
		t.Fatalf("untouched list changed: %v", err)
	}
	if err := FollowLocal(root, "Projetos", bookyaml.WaitUI, sp("Trabalho")); err != nil || js(ReadLocal(root)) != `[{"path":"Trabalho/Web","icon":"folder.code"},{"path":"ProjetosX","tone":"muted"},{"path":"Trabalho","tone":"accent"}]` {
		t.Fatalf("move: %v %s", err, js(ReadLocal(root)))
	}
	if err := FollowLocal(root, "Trabalho", bookyaml.WaitUI, nil); err != nil || js(ReadLocal(root)) != `[{"path":"ProjetosX","tone":"muted"}]` {
		t.Fatalf("delete: %v %s", err, js(ReadLocal(root)))
	}
}

// What a newer lumi or a person wrote and this version does not know:
// not shown, and never lost by a change of another entry or a rename.
const newer = `# configurações do livro
timezone: America/Sao_Paulo # fuso
explorer:
  outra: 1
  folders:
    - {path: Projetos, tone: aurora, icon: folder.star} # tom novo
    - {path: Projetos/Web, tone: info, badge: "3"}
    - path: Diário
      icon: folder.rocket
      since: 2026-01-02
    - {path: Arquivo, tone: muted}
`

func TestUnknownEntriesSurviveChangesAndMoves(t *testing.T) {
	root := putBook(t, newer)
	if js(ReadLocal(root)) != `[{"path":"Arquivo","tone":"muted"}]` {
		t.Fatalf("shown: %s", js(ReadLocal(root)))
	}
	if _, err := ChangeLocal(root, "Arquivo", bookyaml.WaitUI, Change{Tone: sp("success")}); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeLocal(root, "Notas", bookyaml.WaitUI, Change{Tone: sp("info"), Inherit: bp(false)}); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(newer, "tone: muted}\n", "tone: success}\n    - {path: Notas, tone: info, inherit: false}\n", 1)
	if bookText(root) != want {
		t.Fatalf("after two changes:\n%s", bookText(root))
	}
	if err := FollowLocal(root, "Projetos", bookyaml.WaitUI, sp("Trabalho")); err != nil {
		t.Fatal(err)
	}
	if err := FollowLocal(root, "Diário", bookyaml.WaitUI, sp("Diário velho")); err != nil {
		t.Fatal(err)
	}
	want = strings.NewReplacer("path: Projetos", "path: Trabalho", "path: Diário\n", "path: Diário velho\n").Replace(want)
	if bookText(root) != want {
		t.Fatalf("after two renames:\n%s", bookText(root))
	}
	// a change of the entry itself: only the key it names
	if _, err := ChangeLocal(root, "Trabalho", bookyaml.WaitUI, Change{Icon: sp("folder")}); err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(want, "tone: aurora, icon: folder.star}", "tone: aurora}", 1)
	if bookText(root) != want {
		t.Fatalf("after the icon:\n%s", bookText(root))
	}
	if _, err := ChangeLocal(root, "Trabalho", bookyaml.WaitUI, Change{Clear: true}); err != nil || strings.Contains(bookText(root), "aurora") {
		t.Fatalf("clear: %v\n%s", err, bookText(root))
	}
}

// macOS can hand over a name decomposed: the entry is found, and what is
// written is NFC.
func TestPathsAreNormalised(t *testing.T) {
	nfc, nfd := "Diário", "Dia\u0301rio"
	if nfc == nfd {
		t.Fatal("the test itself")
	}
	list := "explorer:\n  folders:\n    - {path: Diário, tone: info}\n"
	root := putBook(t, list)
	if _, err := ChangeLocal(root, nfd, bookyaml.WaitUI, Change{Tone: sp("danger")}); err != nil || bookText(root) != strings.Replace(list, "info", "danger", 1) {
		t.Errorf("change: %v\n%s", err, bookText(root))
	}
	if err := FollowLocal(root, nfd, bookyaml.WaitUI, sp("Notas/"+nfd)); err != nil || js(ReadLocal(root)) != `[{"path":"Notas/Diário","tone":"danger"}]` {
		t.Errorf("follow: %v %s", err, js(ReadLocal(root)))
	}
	root = putBook(t, "timezone: UTC\n")
	if raw, err := ChangeLocal(root, nfd, bookyaml.WaitUI, Change{Tone: sp("info")}); err != nil || js(raw) != `[{"path":"Diário","tone":"info"}]` {
		t.Errorf("add: %v %s", err, js(raw))
	}
	root = putBook(t, strings.Replace(list, nfc, nfd, 1)) // written by another tool
	if err := FollowLocal(root, nfc, bookyaml.WaitUI, sp("Novo")); err != nil || js(ReadLocal(root)) != `[{"path":"Novo","tone":"info"}]` {
		t.Errorf("follow from the file: %v %s", err, js(ReadLocal(root)))
	}
}

func TestChangeLocalChecksWhatItBrings(t *testing.T) {
	root := putBook(t, newer)
	for _, bad := range []Change{{Tone: sp("#ff0000")}, {Icon: sp("star")}} {
		if _, err := ChangeLocal(root, "Projetos", bookyaml.WaitUI, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v: %v", js(bad), err)
		}
	}
	if _, err := ChangeLocal(root, "../fora", bookyaml.WaitUI, Change{Tone: sp("info")}); !errors.Is(err, ErrInvalid) {
		t.Error(err)
	}
	if _, err := ChangeLocal(root, "Notas", bookyaml.WaitUI, Change{Inherit: bp(false)}); err != nil { // nothing to store
		t.Error(err)
	}
	if bookText(root) != newer {
		t.Errorf("changed:\n%s", bookText(root))
	}
}

// The read rule drops invalid entries one by one.
func TestReadLocalDropsInvalid(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".lumi"), 0o755)
	os.WriteFile(filepath.Join(root, ".lumi", "book.yaml"), []byte(`explorer:
  folders:
    - {path: A, tone: "#ff0000"}
    - {path: B, tone: info}
    - {path: /C, tone: info}
    - {path: B, icon: folder.star}
    - {path: D, icon: folder.inbox, inherit: true}
`), 0o644)
	if got := js(ReadLocal(root)); got != `[{"path":"B","tone":"info"},{"path":"D","icon":"folder.inbox"}]` {
		t.Fatalf("got %s", got)
	}
}

// fakeClient is the server: the list as JSON, as somebody wrote it.
type fakeClient struct{ stored string }

func (f *fakeClient) list() (out []json.RawMessage, err error) {
	return out, json.Unmarshal([]byte(f.stored), &out)
}

func (f *fakeClient) GetFolderStyles(context.Context, string) ([]json.RawMessage, error) {
	return f.list()
}

func (f *fakeClient) SetFolderStyles(_ context.Context, _ string, l []any) ([]json.RawMessage, error) {
	f.stored = js(l)
	return f.list()
}

// A bound book: the change is applied to what the server has now, not to
// the list this lumi saw before, and what it does not know goes back as it
// came.
func TestBoundChangeStartsFromTheServersList(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx := context.Background()
	c := &fakeClient{stored: `[]`}
	if _, err := ChangeBound(ctx, c, "b1", "v1", "Projetos", Change{Tone: sp("primary")}); err != nil {
		t.Fatal(err)
	}
	if got, ok := Cached("b1"); !ok || js(got) != `[{"path":"Projetos","tone":"primary"}]` {
		t.Fatalf("cache %s %v", js(got), ok)
	}
	// others wrote meanwhile
	c.stored = `[{"path":"Projetos","tone":"primary"},{"path":"X","rank":12345678901234567890,"tone":"nova"},{"path":"Y","tone":"info"}]`
	got, err := ChangeBound(ctx, c, "b1", "v1", "Projetos", Change{Icon: sp("folder.star")})
	if err != nil || c.stored != `[{"icon":"folder.star","path":"Projetos","tone":"primary"},{"path":"X","rank":12345678901234567890,"tone":"nova"},{"path":"Y","tone":"info"}]` {
		t.Fatalf("%v %s", err, c.stored)
	}
	if js(got) != `[{"path":"Projetos","tone":"primary","icon":"folder.star"},{"path":"Y","tone":"info"}]` {
		t.Fatalf("shown %s", js(got))
	}
	if list, err := Refresh(ctx, c, "b1", "v1"); err != nil || js(list) != js(got) {
		t.Fatalf("refresh %s %v", js(list), err)
	}
}
