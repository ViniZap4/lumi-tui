package linkmove

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinizap/lumi/tui-client/filesystem"
)

func TestPlanAndApply(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	write("a/nota.md", "---\ntitle: Nota\n---\n[img](img/x.png)\n")
	write("a/img/x.png", "png")
	write("b/nota.md", "b\n")
	write("a/irma.md", "[[nota]] e [n](nota.md)\n")
	write(".lumi/x.md", "[[nota]]\n")
	p, err := PlanMove(root, "a/nota.md", "c/")
	if err != nil {
		t.Fatal(err)
	}
	if p.To != "c/nota.md" || p.Links != 3 || p.Notes != 2 {
		t.Fatalf("plan %+v", p)
	}
	if err := p.Apply(true); err != nil {
		t.Fatal(err)
	}
	got := func(rel string) string { b, _ := os.ReadFile(filepath.Join(root, rel)); return string(b) }
	if got("c/nota.md") != "---\ntitle: Nota\n---\n[img](../a/img/x.png)\n" {
		t.Fatalf("moved %q", got("c/nota.md"))
	}
	if got("a/irma.md") != "[[c/nota]] e [n](../c/nota.md)\n" {
		t.Fatalf("irma %q", got("a/irma.md"))
	}
	if got(".lumi/x.md") != "[[nota]]\n" {
		t.Fatal("dot folder touched")
	}
	if _, err := PlanMove(root, "c/nota.md", "b/nota.md"); err == nil {
		t.Fatal("conflict not refused")
	}
}

func TestWriteAtomicKeepsASymlink(t *testing.T) {
	root := t.TempDir()
	real, link := filepath.Join(root, "real.md"), filepath.Join(root, "a.md")
	if err := os.WriteFile(real, []byte("um"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	if err := writeAtomic(root, link, "um", "dois"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(link)
	if got, _ := os.ReadFile(real); string(got) != "dois" || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("real %q, mode %v", got, info.Mode())
	}
}

// Nothing is written, or moved, through a link out of the book.
func TestApplyRefusesALinkOutOfTheBook(t *testing.T) {
	root, away := t.TempDir(), t.TempDir()
	const text = "[a](a.md)\n"
	for p, s := range map[string]string{filepath.Join(away, "fora.md"): text, filepath.Join(root, "a.md"): "a\n", filepath.Join(root, "b.md"): text} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"z.md": filepath.Join(away, "fora.md"), "fora": away} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	p, err := PlanMove(root, "a.md", "fora/c.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(true); !errors.Is(err, filesystem.ErrOutside) {
		t.Fatalf("err = %v", err)
	}
	if err := writeAtomic(root, filepath.Join(root, "z.md"), text, "x"); !errors.Is(err, filesystem.ErrOutside) {
		t.Fatalf("err = %v", err)
	}
	for _, f := range []string{filepath.Join(away, "fora.md"), filepath.Join(root, "b.md")} {
		if b, _ := os.ReadFile(f); string(b) != text {
			t.Fatalf("%s: %q", f, b)
		}
	}
	if got, _ := os.ReadDir(away); len(got) != 1 {
		t.Fatalf("moved outside: %v", got)
	}
}
