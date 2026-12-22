package main

import (
	"os"
	"path/filepath"
	"testing"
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
