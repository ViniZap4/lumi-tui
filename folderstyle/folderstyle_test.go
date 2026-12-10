package folderstyle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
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

func TestFollow(t *testing.T) {
	list := []Folder{{Path: "Projetos", Tone: "primary"}, {Path: "Projetos/Web", Icon: "folder.code"}, {Path: "ProjetosX", Tone: "muted"}, {Path: "Trabalho", Tone: "accent"}}
	out, ch := Follow(list, "Projetos", sp("Trabalho"))
	if !ch || js(out) != `[{"path":"Trabalho/Web","icon":"folder.code"},{"path":"ProjetosX","tone":"muted"},{"path":"Trabalho","tone":"accent"}]` {
		t.Fatalf("move: %v %s", ch, js(out))
	}
	out, ch = Follow(list, "Projetos", nil)
	if !ch || len(out) != 2 {
		t.Fatalf("delete: %s", js(out))
	}
	if _, ch = Follow(list, "Nada", sp("X")); ch {
		t.Fatal("untouched list changed")
	}
}

// Only explorer.folders changes in book.yaml: other keys and comments stay.
func TestWriteLocalKeepsTheRest(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".lumi"), 0o755)
	orig := "# configurações do livro\ntimezone: America/Sao_Paulo # fuso\nexplorer:\n  outra: 1\n"
	os.WriteFile(filepath.Join(root, ".lumi", "book.yaml"), []byte(orig), 0o644)
	list := []Folder{{Path: "Projetos", Tone: "primary", Icon: "folder.star"}, {Path: "true", Tone: "info", Inherit: bp(false)}}
	if err := WriteLocal(root, list); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	got := string(b)
	for _, want := range []string{"# configurações do livro", "timezone: America/Sao_Paulo # fuso", "outra: 1",
		"- {path: Projetos, tone: primary, icon: folder.star}", `- {path: "true", tone: info, inherit: false}`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if js(ReadLocal(root)) != js(list) {
		t.Fatalf("read back %s", js(ReadLocal(root)))
	}
	if err := FollowLocal(root, "Projetos", sp("Arquivo")); err != nil {
		t.Fatal(err)
	}
	if r := ReadLocal(root); len(r) != 2 || r[0].Path != "Arquivo" {
		t.Fatalf("after follow %s", js(r))
	}
	if err := WriteLocal(root, nil); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	if strings.Contains(string(b), "folders") || !strings.Contains(string(b), "outra: 1") {
		t.Fatalf("cleared:\n%s", b)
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

type fakeClient struct {
	stored []account.FolderStyleEntry
}

func (f *fakeClient) GetFolderStyles(context.Context, string) ([]account.FolderStyleEntry, error) {
	return f.stored, nil
}

func (f *fakeClient) SetFolderStyles(_ context.Context, _ string, l []account.FolderStyleEntry) ([]account.FolderStyleEntry, error) {
	f.stored = l
	return l, nil
}

func TestBoundPutAndCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	c := &fakeClient{}
	list := []Folder{{Path: "Projetos", Tone: "primary"}}
	if _, err := Put(context.Background(), c, "b1", "v1", list); err != nil {
		t.Fatal(err)
	}
	if got, ok := Cached("b1"); !ok || js(got) != js(list) {
		t.Fatalf("cache %s %v", js(got), ok)
	}
	c.stored = append(c.stored, account.FolderStyleEntry{Path: "X", Tone: "nope"})
	got, err := Refresh(context.Background(), c, "b1", "v1")
	if err != nil || js(got) != js(list) {
		t.Fatalf("refresh %s %v", js(got), err)
	}
}
