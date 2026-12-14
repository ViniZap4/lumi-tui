package ui

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Goldens of the quiet note (SPEC-QUADRO-VIVO §10.5, §11.1): the issue
// panel at 80 and 120 columns with the conversations sheet closed and
// open (pt-BR, one English), and a note reader with its lines.
func TestNotaPanelGoldens(t *testing.T) {
	for _, w := range []int{80, 120} {
		m, _, _ := flowBook(t, w, 34)
		v := m.ws.focus.p2
		flowFocus(t, v, "WEB-3")
		m = flowKeys(t, m, "tab")
		size := itoa(w) + "x34"
		golden(t, "nota-panel-"+size, m.View())
		m = flowKeys(t, m, " ", "v", "c")
		if !v.sheetOn() {
			t.Fatalf("%d: Space v c did not open the sheet", w)
		}
		golden(t, "nota-panel-sheet-"+size, m.View())
		if w == 120 {
			withLang(t, i18n.En)
			golden(t, "nota-panel-sheet-en-"+size, m.View())
			withLang(t, i18n.PtBR)
		}
		m = flowKeys(t, m, "enter")
		golden(t, "nota-panel-thread-"+size, m.View())
	}
}

func TestNotaReaderGoldens(t *testing.T) {
	// Pin the clock: the conversation line shows relative times ("há 4 dias").
	oldNow := p2Now
	p2Now = func() time.Time { return time.Date(2026, 12, 11, 22, 0, 0, 0, time.Local) }
	t.Cleanup(func() { p2Now = oldNow })
	// the local author is read once per process (localMe): an earlier
	// test with a fake author must not sign this composer
	oldAuthor := Services.CommentAuthor
	Services.CommentAuthor = nil
	meOnce, meName = sync.Once{}, ""
	t.Cleanup(func() { Services.CommentAuthor, meOnce, meName = oldAuthor, sync.Once{}, "" })
	dir := notesVault(t)
	mustWrite(t, filepath.Join(dir, "conversa.md"), "---\ntitle: Conversa\ntags:\n  - sync\nstatus: doing\ndue: 2020-01-01\n---\n\n# Conversa\n\n- [x] feito\n- [ ] falta\n\n"+
		"## Comentários\n\n> [!comment] @ana · 2026-12-07 21:02 ^c1\n> Olhem o @bia.\n\n> [!comment] @bia · 2026-12-07 21:20 · re ^c1 ^c2\n> Vi, obrigado.\n")
	m := newTreeModel(t, dir)
	m.width, m.height = 80, 24
	m.cfg.ReduceMotion = true
	m = openNamed(t, m, "Conversa")
	out := stripAnsi(m.View())
	if strings.Contains(out, "Olhem o") {
		t.Fatalf("the comments section is in the prose:\n%s", out)
	}
	golden(t, "nota-reader-80x24", m.View())
	m = keys(t, m, " ", "v", "c")
	golden(t, "nota-reader-sheet-80x24", m.View())
	m = keys(t, m, "esc", "C", "o", "k")
	golden(t, "nota-reader-composer-80x24", m.View())
}
