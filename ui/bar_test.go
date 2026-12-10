package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// The smart command bar (docs/SPEC-COMMAND-BAR.md): grammar (§2), chips,
// scopes (§3, LUMI-209/212), paths (§2.1, LUMI-210), full-text (§7,
// LUMI-211) and the split preview (§5, LUMI-213).

func barVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	barWrite(t, filepath.Join(dir, "Projetos", "lumi.md"), "---\ntitle: Lumi\nlumi: project\n---\n\n# Lumi\n\nA barra de comandos inteligente.\nO índice de busca fica em memória.\n")
	barWrite(t, filepath.Join(dir, "Projetos", "outro.md"), "---\ntitle: Outro projeto\n---\n\nnada aqui\n")
	barWrite(t, filepath.Join(dir, "Projetos", "Issues", "LUMI-1.md"), "---\ntitle: Corrigir a busca\nlumi: issue\n---\n\nA busca no texto precisa de trecho e linha.\n")
	barWrite(t, filepath.Join(dir, "Diario", "dia.md"), "---\ntitle: Diário\n---\n\nhoje falei da Busca com a equipe\nbusca, busca e busca\nmais uma busca\nbusca final\n"+strings.Repeat("linha de enchimento\n", 30))
	barWrite(t, filepath.Join(dir, "ideias.md"), "# Ideias\n\numa ideia sobre a barra\n")
	return dir
}

func barWrite(t testing.TB, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, p, body)
}

func barModel(t testing.TB, w, h int) Model {
	t.Helper()
	m := newTreeModel(t, barVault(t))
	m.width, m.height = w, h
	m.cfg.ReduceMotion = true
	m.closeOverlay()
	m.openPalette("")
	return m
}

func TestParseBar(t *testing.T) {
	cases := []struct {
		chip, in string
		mode     barMode
		scope    string
		term     string
		unknown  bool
	}{
		{"", "", bmAll, "", "", false},
		{"", "abc", bmAll, "", "abc", false},
		{"", ":", bmScopes, "", "", false},
		{"", ": ", bmScopes, "", "", false},
		{"", ":proj", bmScopes, "", "proj", false},
		{"", ":projeto ", bmScope, "projeto", "", false},
		{"", ":projeto sprint", bmScope, "projeto", "sprint", false},
		{"", ":PROJ x", bmScope, "projeto", "x", false},
		{"", ":painéis ", bmScope, "paineis", "", false},
		{"", ":xyz", bmScopes, "", "xyz", true},
		{"", "/", bmPath, "", "", false},
		{"", "/a/b/c", bmPath, "", "a/b/c", false},
		{"", "/lu", bmPath, "", "lu", false},
		{"", `"x`, bmText, "", "x", false},
		{"", `"abc`, bmText, "", "abc", false},
		{"", `"a:b`, bmText, "", "a:b", false},
		{"", " /etc", bmAll, "", "/etc", false},
		{"", ";", bmCmdline, "", "", false},
		{"", ";zen", bmCmdline, "", "zen", false},
		{"", "a/b", bmAll, "", "a/b", false},
		{"", "#t", bmAll, "", "#t", false}, // C2: not wired in the TUI yet
		{":", "", bmScopes, "", "", false},
		{"scope:issue", "nova", bmScope, "issue", "nova", false},
		{"/", "Projetos/", bmPath, "", "Projetos/", false},
		{`"`, "busca", bmText, "", "busca", false},
	}
	for _, c := range cases {
		p := parseBar(c.chip, c.in, true)
		if p.mode != c.mode || p.scope != c.scope || p.term != c.term || p.unknown != c.unknown {
			t.Errorf("parseBar(%q, %q) = %+v, want mode %v scope %q term %q unknown %v", c.chip, c.in, p, c.mode, c.scope, c.term, c.unknown)
		}
	}
	// no book: `/` and `"` are text, book scopes are hidden
	if p := parseBar("", "/x", false); p.mode != bmAll {
		t.Errorf("no book: / → %v", p.mode)
	}
	if p := parseBar("", ":projeto ", false); p.mode != bmScopes {
		t.Errorf("no book: :projeto enters %v", p.mode)
	}
}

func TestBarLoneColonListsScopes(t *testing.T) { // LUMI-212
	m := barModel(t, 100, 30)
	m = keys(t, m, ":")
	if m.bar.chip != ":" || m.paletteQuery != "" {
		t.Fatalf("chip %q query %q", m.bar.chip, m.paletteQuery)
	}
	res := m.paletteResults()
	if len(res) != len(barScopes) {
		t.Fatalf(": lists %d rows, want every scope (%d)", len(res), len(barScopes))
	}
	for _, e := range res {
		if e.kind != palScope {
			t.Fatalf("non-scope row %+v", e)
		}
	}
	m = typeText(t, m, "xyz")
	if n := m.barNotice(m.barParse(), 0); !strings.Contains(n, "xyz") {
		t.Fatalf("unknown scope notice %q", n)
	}
	if len(m.paletteResults()) != len(barScopes) {
		t.Fatal("an unknown scope must still list every scope")
	}
}

func TestBarScopes(t *testing.T) { // LUMI-209
	m := barModel(t, 100, 30)
	m = typeText(t, m, ":pro")
	res := m.paletteResults()
	if len(res) == 0 || res[0].id != "projeto" {
		t.Fatalf(":pro → %+v", res)
	}
	m = keys(t, m, "tab")
	if m.bar.chip != "scope:projeto" || m.paletteQuery != "" {
		t.Fatalf("Tab did not enter: chip %q", m.bar.chip)
	}
	res = m.paletteResults()
	want := map[string]bool{}
	for _, id := range barScopeByID("projeto").cmds {
		want[id] = true
	}
	sawProject := false
	for _, e := range res {
		if e.kind == palCommand && !want[e.id] {
			t.Fatalf("scope lists a foreign command %q", e.id)
		}
		if e.kind == palNote && strings.HasSuffix(e.id, "lumi.md") {
			sawProject = true
		}
		if e.kind == palNote && strings.HasSuffix(e.id, "outro.md") {
			t.Fatal("a plain note listed as a project")
		}
	}
	if !sawProject || res[0].kind != palCommand {
		t.Fatalf("projects / command order: %+v", res)
	}
	// Backspace on the empty input: back to the scope list, then all
	m = keys(t, m, "backspace")
	if m.bar.chip != ":" || m.barParse().mode != bmScopes {
		t.Fatalf("⌫ → chip %q", m.bar.chip)
	}
	m = keys(t, m, "backspace")
	if m.bar.chip != "" || m.barParse().mode != bmAll {
		t.Fatalf("⌫⌫ → chip %q", m.bar.chip)
	}
	// typed `:issue␣` enters at once and keeps the term
	m = typeText(t, m, ":issue nova")
	if m.bar.chip != "scope:issue" || m.paletteQuery != "nova" {
		t.Fatalf(":issue␣nova → chip %q query %q", m.bar.chip, m.paletteQuery)
	}
	if res := m.paletteResults(); len(res) == 0 || res[0].id != "new:issue" {
		t.Fatalf("Nova issue not on top: %+v", res)
	}
	// typing then ⌫ deletes text, not the chip
	m = keys(t, m, "backspace")
	if m.bar.chip != "scope:issue" || m.paletteQuery != "nov" {
		t.Fatal("⌫ with text must edit the text")
	}
	// Enter on a scope row enters it; Esc closes everything
	m = keys(t, m, "backspace", "backspace", "backspace", "backspace")
	if m.bar.chip != ":" {
		t.Fatalf("chip %q", m.bar.chip)
	}
	m = keys(t, m, "down", "enter")
	if !strings.HasPrefix(m.bar.chip, "scope:") || !m.showPalette {
		t.Fatalf("Enter on a scope: chip %q open %v", m.bar.chip, m.showPalette)
	}
	if m.bar.recents[0] != strings.TrimPrefix(m.bar.chip, "scope:") {
		t.Fatalf("recents %v", m.bar.recents)
	}
	m = keys(t, m, "esc")
	if m.showPalette {
		t.Fatal("Esc must close the bar")
	}
}

func TestBarScopeRunsCommand(t *testing.T) {
	m := barModel(t, 100, 30)
	m = typeText(t, m, ":ajuda ")
	m = typeText(t, m, "teclas")
	m = keys(t, m, "enter")
	if !m.showHelp || m.showPalette {
		t.Fatalf("help %v palette %v", m.showHelp, m.showPalette)
	}
}

func TestBarCmdline(t *testing.T) {
	m := barModel(t, 100, 30)
	m = typeText(t, m, ";")
	if m.bar.chip != "" || m.barParse().mode != bmCmdline {
		t.Fatal("; must be the command line")
	}
	for _, e := range m.paletteResults() {
		if e.kind != palCommand {
			t.Fatalf("cmdline lists %+v", e)
		}
	}
}

func TestBarPaths(t *testing.T) { // LUMI-210
	m := barModel(t, 120, 30)
	root := m.rootDir
	m = keys(t, m, "/")
	if m.bar.chip != "/" {
		t.Fatalf("chip %q", m.bar.chip)
	}
	rels := func() []string {
		var out []string
		for _, e := range m.paletteResults() {
			out = append(out, e.rel)
		}
		return out
	}
	if got := strings.Join(rels(), " "); got != "Diario/ Projetos/ ideias.md" {
		t.Fatalf("/ → %s", got)
	}
	m = typeText(t, m, "Pro")
	if r := rels(); len(r) == 0 || r[0] != "Projetos/" {
		t.Fatalf("/Pro → %v", r)
	}
	m = keys(t, m, "tab")
	if m.paletteQuery != "Projetos/" {
		t.Fatalf("Tab completed to %q", m.paletteQuery)
	}
	if got := strings.Join(rels(), " "); got != "Projetos/Issues/ Projetos/lumi.md Projetos/outro.md" {
		t.Fatalf("/Projetos/ → %s", got)
	}
	m = keys(t, m, "shift+tab")
	if m.paletteQuery != "" {
		t.Fatalf("⇧Tab → %q", m.paletteQuery)
	}
	// flat: /lu finds Projetos/lumi.md
	m = typeText(t, m, "lu")
	if r := rels(); len(r) == 0 || r[0] != "Projetos/lumi.md" {
		t.Fatalf("/lu → %v", r)
	}
	m = keys(t, m, "tab")
	if m.paletteQuery != "Projetos/lumi.md" {
		t.Fatalf("Tab on a note → %q", m.paletteQuery)
	}
	// ⌫ at a segment start goes up one segment
	m.paletteQuery = ""
	m = typeText(t, m, "Projetos/Issues/")
	m = keys(t, m, "backspace")
	if m.paletteQuery != "Projetos/" {
		t.Fatalf("⌫ at a segment start → %q", m.paletteQuery)
	}
	// Enter on a note opens it; on a folder the explorer opens there
	m = typeText(t, m, "lumi")
	m = keys(t, m, "enter")
	if m.showPalette || m.ws == nil || m.ws.focus == nil || m.ws.focus.buf.path != filepath.Join(root, "Projetos", "lumi.md") {
		t.Fatal("Enter on a note did not open it")
	}
	m.openPalette("")
	m = typeText(t, m, "/Projetos/Iss")
	m = keys(t, m, "enter")
	if !m.floatExp || m.currentDir != filepath.Join(root, "Projetos", "Issues") {
		t.Fatalf("Enter on a folder: float %v dir %s", m.floatExp, m.currentDir)
	}
}

func TestBarSearchMatching(t *testing.T) { // LUMI-211
	root := barVault(t)
	run := func(term string) []barHit {
		var out []barHit
		barSearchBook(context.Background(), root, parseTextQuery(term), func(h []barHit, _ int) { out = append(out, h...) })
		return out
	}
	// accent folding + case-insensitive; the line counts the frontmatter
	hits := run("indice")
	if len(hits) != 1 || hits[0].rel != "Projetos/lumi.md" || hits[0].line != 9 {
		t.Fatalf("indice → %+v", hits)
	}
	if r := hits[0].ranges; len(r) != 1 || string([]rune(hits[0].text)[r[0][0]:r[0][1]]) != "índice" {
		t.Fatalf("ranges %v in %q", r, hits[0].text)
	}
	// smart case: a capital makes it case-sensitive
	if h := run("Busca"); len(h) != 1 || h[0].rel != "Diario/dia.md" || h[0].line != 5 {
		t.Fatalf("Busca → %+v", h)
	}
	// at most 3 rows per note, lines with more words first
	if h := run("busca"); countRel(h, "Diario/dia.md") != barHitsPerNote {
		t.Fatalf("per-note cap: %+v", h)
	}
	// AND words over the note; a quoted phrase is one word
	if h := run("trecho linha"); len(h) != 1 || h[0].rel != "Projetos/Issues/LUMI-1.md" {
		t.Fatalf("AND → %+v", h)
	}
	if h := run(`"linha trecho"`); len(h) != 0 {
		t.Fatalf("phrase → %+v", h)
	}
	if h := run(`"de trecho"`); len(h) != 1 {
		t.Fatalf("phrase → %+v", h)
	}
	// cancelled: no work, no hits
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	n := 0
	barSearchBook(ctx, root, parseTextQuery("busca"), func(h []barHit, _ int) { n += len(h) })
	if n != 0 {
		t.Fatalf("a cancelled search emitted %d hits", n)
	}
}

func countRel(hs []barHit, rel string) int {
	n := 0
	for _, h := range hs {
		if h.rel == rel {
			n++
		}
	}
	return n
}

// barRunSearch fires the debounce and drains the stream synchronously.
func barRunSearch(t testing.TB, m Model) Model {
	t.Helper()
	next, cmd := m.Update(barSearchTickMsg{gen: m.bar.sGen})
	m = next.(Model)
	for cmd != nil {
		msg := cmd()
		if msg == nil {
			break
		}
		next, cmd = m.Update(msg)
		m = next.(Model)
		if _, ok := msg.(barSearchMsg); !ok {
			break
		}
		cmd = firstSearchCmd(cmd)
	}
	return m
}

// firstSearchCmd picks the stream reader out of a batch.
func firstSearchCmd(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		if b, ok := msg.(tea.BatchMsg); ok {
			for _, c := range b {
				if c == nil {
					continue
				}
				if r := c(); r != nil {
					if _, ok := r.(barSearchMsg); ok {
						return r
					}
				}
			}
			return nil
		}
		return msg
	}
}

// barRunPreview fires the preview rest timer and lands its load.
func barRunPreview(t testing.TB, m Model) Model {
	t.Helper()
	next, cmd := m.Update(barPreviewTickMsg{gen: m.bar.pvGen})
	m = next.(Model)
	if cmd != nil {
		if msg := cmd(); msg != nil {
			next, _ = m.Update(msg)
			m = next.(Model)
		}
	}
	return m
}

func TestBarTextSearchOpensAtLine(t *testing.T) { // LUMI-211
	m := barModel(t, 120, 30)
	m = keys(t, m, `"`)
	if m.bar.chip != `"` {
		t.Fatalf("chip %q", m.bar.chip)
	}
	m = typeText(t, m, "i")
	if n := m.barNotice(m.barParse(), 0); n != i18n.T(i18n.BarTooShort) {
		t.Fatalf("short notice %q", n)
	}
	m = typeText(t, m, "ndice")
	m = barRunSearch(t, m)
	res := m.paletteResults()
	if len(res) != 1 || res[0].kind != palHit || res[0].line != 9 {
		t.Fatalf("hits %+v", res)
	}
	m = keys(t, m, "enter")
	p := m.focusedPane()
	if m.showPalette || p == nil || !strings.HasSuffix(p.buf.path, "lumi.md") {
		t.Fatal("Enter did not open the note")
	}
	// file line 9 is body line 4 (a 4-line head + the blank line)
	if c := p.buf.eng.Cursor(); c.Line != 3 {
		t.Fatalf("cursor on body line %d, want 3", c.Line)
	}
}

func TestBarSearchStaleGenerationDropped(t *testing.T) {
	m := barModel(t, 120, 30)
	m = typeText(t, m, `"busca`)
	gen := m.bar.sGen
	m = typeText(t, m, "x")
	next, _ := m.Update(barSearchMsg{gen: gen, hits: []barHit{{path: "x", rel: "x", line: 1}}})
	if len(next.(Model).bar.hits) != 0 {
		t.Fatal("a stale batch landed")
	}
}

func TestBarGoldens(t *testing.T) {
	m := barModel(t, 100, 30)
	m = keys(t, m, ":")
	golden(t, "bar-scopes-100x30", m.View())
	m = typeText(t, m, "projeto ")
	golden(t, "bar-scope-projeto-100x30", m.View())

	m = barModel(t, 120, 30)
	m = typeText(t, m, "/Projetos/")
	m = keys(t, m, "down")
	m = barRunPreview(t, m)
	golden(t, "bar-path-120x30", m.View())

	m = barModel(t, 120, 30)
	m = typeText(t, m, `"busca`)
	m = barRunSearch(t, m)
	m = barRunPreview(t, m)
	golden(t, "bar-text-120x30", m.View())
	m = keys(t, m, "ctrl+d")
	golden(t, "bar-text-scrolled-120x30", m.View())

	m = barModel(t, 80, 30)
	m = typeText(t, m, `"busca`)
	m = barRunSearch(t, m)
	m = barRunPreview(t, m)
	golden(t, "bar-text-below-80x30", m.View())

	withLang(t, i18n.En)
	m = barModel(t, 100, 30)
	m = typeText(t, m, ":xyz")
	golden(t, "bar-scopes-unknown-en-100x30", m.View())
}

// TestBarSearch5k: the scan stays fast on a 5k-note book (PERF §8: the
// `"` hit list streams, local ≤ 120 ms for 10k notes on the reference
// machine; this guard is loose for CI noise).
func TestBarSearch5k(t *testing.T) {
	if testing.Short() {
		t.Skip("corpus")
	}
	root := t.TempDir()
	for i := 0; i < 5000; i++ {
		body := fmt.Sprintf("---\ntitle: Nota %d\n---\n\n# Nota %d\n\nTexto comum de exemplo com várias palavras, linha um.\nOutra linha com conteúdo %d.\n", i, i, i)
		if i%500 == 0 {
			body += "a agulha está aqui\n"
		}
		dir := filepath.Join(root, fmt.Sprintf("d%02d", i%50))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("n%04d.md", i)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	q := parseTextQuery("agulha")
	n := 0
	barSearchBook(context.Background(), root, q, func(h []barHit, _ int) { n += len(h) }) // cold: fills the cache
	if n != 10 {
		t.Fatalf("hits %d", n)
	}
	start := time.Now()
	barSearchBook(context.Background(), root, q, func([]barHit, int) {})
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("warm 5k scan took %v", d)
	}
	t.Logf("warm 5k scan: %v", time.Since(start))
}

func TestRecencyBoost(t *testing.T) {
	now := time.Now()
	if recencyBoost(time.Time{}, now) != 0 || recencyBoost(now.Add(-15*24*time.Hour), now) != 0 {
		t.Fatal("no boost outside the window")
	}
	if a, b := recencyBoost(now.Add(-time.Minute), now), recencyBoost(now.Add(-7*24*time.Hour), now); a != 9 || b <= 0 || b >= a {
		t.Fatalf("boost %d / %d", a, b)
	}
	// a boost never lifts a non-match
	m := barModel(t, 100, 30)
	m.bar.opened = map[string]time.Time{filepath.Join(m.rootDir, "ideias.md"): now}
	for _, e := range m.rankEntries("zzzq", m.paletteNotes, false) {
		t.Fatalf("non-match listed: %+v", e)
	}
}
