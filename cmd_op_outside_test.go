package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

func TestWriteNoteAtomicRefusesALinkOutOfTheBook(t *testing.T) {
	root, away := t.TempDir(), t.TempDir()
	writeFile(t, away, "fora.md", "um")
	writeFile(t, root, "real.md", "um")
	for link, to := range map[string]string{"a.md": filepath.Join(away, "fora.md"), "dir": away, "b.md": "real.md"} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	if err := writeNoteAtomic(root, filepath.Join(root, "a.md"), "um", "dois", false); err == nil || err.Code != "invalid_args" {
		t.Fatalf("a.md: %v", err)
	}
	if err := writeNoteAtomic(root, filepath.Join(root, "dir", "sub", "n.md"), "", "dois", true); err == nil {
		t.Fatal("dir/sub/n.md created")
	}
	if err := moveNoteLocal(root, "real.md", "dir/real.md", "um", "um"); err == nil {
		t.Fatal("moved out")
	}
	if b, _ := os.ReadFile(filepath.Join(away, "fora.md")); string(b) != "um" {
		t.Fatalf("written outside: %q", b)
	}
	if got, _ := os.ReadDir(away); len(got) != 1 {
		t.Fatalf("created outside: %v", got)
	}
	if err := writeNoteAtomic(root, filepath.Join(root, "b.md"), "um", "dois", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "real.md")); string(b) != "dois" {
		t.Fatalf("real.md: %q", b)
	}
}

func TestLocalOpsDoNotReadALinkOutOfTheBook(t *testing.T) {
	root, away := t.TempDir(), t.TempDir()
	writeFile(t, away, "segredo.md", "PRIVATE")
	writeFile(t, root, "a.md", "um")
	for _, link := range []string{"x.md", "Modelos/x.md"} {
		at := filepath.Join(root, filepath.FromSlash(link))
		_ = os.MkdirAll(filepath.Dir(at), 0o755)
		if err := os.Symlink(filepath.Join(away, "segredo.md"), at); err != nil {
			t.Skip(err)
		}
	}
	in, err := loadBookNotes(root)
	if _, read := in.Notes["x.md"]; err != nil || read || in.Notes["a.md"].Text != "um" {
		t.Fatalf("%+v, %v", in, err)
	}
	if tpl := localTemplate(root, map[string]any{"template": "Modelos/x.md"}, ops.Ctx{}); tpl != nil {
		t.Fatalf("template read: %+v", tpl)
	}
}
