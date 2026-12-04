package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/internal/perfcorpus"
)

// benchBoardCanvas is a book with a 6-lane, 120-card board and a
// 150-node canvas (perfcorpus seeds 0x303 / 0x404).
func benchBoardCanvas(b *testing.B, w, h int) (Model, Model) {
	b.Helper()
	dir := b.TempDir()
	r := perfcorpus.NewRand(0x303)
	var bd strings.Builder
	bd.WriteString("---\ntitle: Grande\nkanban-plugin: board\n---\n\n")
	for l := 0; l < 6; l++ {
		fmt.Fprintf(&bd, "## Lane %d\n\n", l)
		for c := 0; c < 20; c++ {
			fmt.Fprintf(&bd, "- [ ] %s @{2026-12-%02d} #t%d\n", perfcorpus.Words(r, 4+r.Intn(10)), 1+r.Intn(28), r.Intn(5))
		}
		bd.WriteString("\n")
	}
	r = perfcorpus.NewRand(0x404)
	var nodes, edges []string
	for i := 0; i < 150; i++ {
		nodes = append(nodes, fmt.Sprintf(`{"id":"n%d","type":"text","x":%d,"y":%d,"width":260,"height":140,"text":"# %s\n%s"}`,
			i, (i%15)*320, (i/15)*200, perfcorpus.Words(r, 2), perfcorpus.Words(r, 20)))
		if i > 0 {
			edges = append(edges, fmt.Sprintf(`{"id":"e%d","fromNode":"n%d","toNode":"n%d","label":"x"}`, i, r.Intn(i), i))
		}
	}
	files := map[string]string{
		"grande.md":     bd.String(),
		"grande.canvas": `{"nodes":[` + strings.Join(nodes, ",") + `],"edges":[` + strings.Join(edges, ",") + `]}`,
	}
	for n, s := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	open := func(name string) Model {
		m := newTreeModel(b, dir)
		m.width, m.height = w, h
		m.cfg.ReduceMotion = true
		return openNamed(b, m, name)
	}
	return open("Grande"), open("grande")
}

// BenchmarkBoardKey: `j`/`k` on a 120-card board, Update + View.
func BenchmarkBoardKey(b *testing.B) {
	for _, sc := range benchScreens {
		b.Run(fmt.Sprintf("%dx%d", sc[0], sc[1]), func(b *testing.B) {
			m, _ := benchBoardCanvas(b, sc[0], sc[1])
			benchKeys(b, m, "j", "k", 10)
		})
	}
}

// BenchmarkCanvasKey: Tab / Shift-Tab on a 150-node canvas (a new
// frame each time), Update + View.
func BenchmarkCanvasKey(b *testing.B) {
	for _, sc := range benchScreens {
		b.Run(fmt.Sprintf("%dx%d", sc[0], sc[1]), func(b *testing.B) {
			_, m := benchBoardCanvas(b, sc[0], sc[1])
			benchKeys(b, m, "tab", "shift+tab", 10)
		})
	}
}
