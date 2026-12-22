package linkmove

import (
	"os"
	"path/filepath"
	"testing"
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
	real, link := filepath.Join(t.TempDir(), "real.md"), filepath.Join(t.TempDir(), "a.md")
	if err := os.WriteFile(real, []byte("um"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	if err := writeAtomic(link, "um", "dois"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(link)
	if got, _ := os.ReadFile(real); string(got) != "dois" || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("real %q, mode %v", got, info.Mode())
	}
}
