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

// Windows junctions, as Go reports them there (an irregular file os.Readlink
// can read), made of links: a book may be one or be under one, and one in the
// book may not leave it.
func TestInsideWithJunctions(t *testing.T) {
	disk, out := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(disk, "real", "book", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for at, to := range map[string]string{"docs": filepath.Join(disk, "real"), "mybook": filepath.Join(disk, "real", "book"),
		"real/book/fora": out, "real/book/dentro": filepath.Join(disk, "real", "book", "sub"), "real/book/morto": filepath.Join(out, "nada")} {
		if err := os.Symlink(to, filepath.Join(disk, filepath.FromSlash(at))); err != nil {
			t.Skip(err)
		}
	}
	if err := os.WriteFile(filepath.Join(disk, "real", "book", "nuvem.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lstat = os.Lstat })
	lstat = func(p string) (os.FileInfo, error) {
		info, err := os.Lstat(p)
		if err == nil && (info.Mode()&os.ModeSymlink != 0 || info.Name() == "nuvem.md") { // the second: irregular, no target
			info = irregular{info}
		}
		return info, err
	}
	for _, root := range []string{filepath.Join(disk, "real", "book"), filepath.Join(disk, "docs", "book"), filepath.Join(disk, "mybook")} {
		for p, want := range map[string]bool{
			"": true, "a.md": true, "sub/novo/a.md": true, "dentro/a.md": true, "nuvem.md": true,
			"fora": false, "fora/a.md": false, "fora/novo/a.md": false, "morto/a.md": false,
		} {
			if got := Inside(root, filepath.Join(root, filepath.FromSlash(p))); got != want {
				t.Errorf("%s: Inside(%q) = %v", root, p, got)
			}
		}
	}
}

type irregular struct{ os.FileInfo }

func (i irregular) Mode() os.FileMode {
	return i.FileInfo.Mode()&^(os.ModeSymlink|os.ModeDir) | os.ModeIrregular
}

func TestInsideReadsALinkTargetPartByPart(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	for _, d := range []string{filepath.Join(root, "sub"), filepath.Join(out, "a", "b")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// d/../x is not x: d is a link to another folder
	for at, to := range map[string]string{"d": filepath.Join(out, "a", "b"), "x.md": filepath.Join("d", "..", "x.md"), "y.md": "sub/../z.md", "um": "dois", "dois": "um"} {
		if err := os.Symlink(to, filepath.Join(root, at)); err != nil {
			t.Skip(err)
		}
	}
	for _, f := range []string{filepath.Join(root, "z.md"), filepath.Join(out, "a", "x.md")} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for p, want := range map[string]bool{"x.md": false, "y.md": true, "um": false} {
		if got := Inside(root, filepath.Join(root, p)); got != want {
			t.Errorf("Inside(%q) = %v", p, got)
		}
	}
}
