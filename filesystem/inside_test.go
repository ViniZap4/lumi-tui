package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInsideFollowsEveryLink(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	for _, d := range []string{"sub", ".casa"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(root, "a.md"), filepath.Join(out, "f.md")} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{
		"file.md": filepath.Join(out, "f.md"), "dir": out, "dead.md": filepath.Join(out, "none.md"), "deadin.md": "none.md",
		"loop.md": "loop.md", "in.md": "a.md", "indir": "sub", "chain.md": "file.md",
	} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	for p, want := range map[string]bool{
		"": true, "a.md": true, "new.md": true, "new/deep/x.md": true, "in.md": true, "indir/x.md": true, "indir/new/x.md": true, "..x.md": true,
		"file.md": false, "dir": false, "dir/f.md": false, "dir/new.md": false, "dir/new/deep/x.md": false, "dead.md": false,
		"deadin.md": false, "loop.md": false, "chain.md": false, "../x.md": false, "sub/../../x.md": false,
	} {
		if got := Inside(root, filepath.Join(root, p)); got != want {
			t.Errorf("Inside(%q) = %v", p, got)
		}
	}
	linked := filepath.Join(out, "book") // the book itself reached by a link
	if err := os.Symlink(root, linked); err != nil {
		t.Fatal(err)
	}
	if !Inside(linked, filepath.Join(linked, "new.md")) || Inside(linked, filepath.Join(linked, "file.md")) || Inside("", root) {
		t.Error("linked root")
	}
}
