package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// keyMsg builds the KeyMsg Bubbletea would deliver for a key name.
func keyMsg(k string) tea.KeyMsg {
	special := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "esc": tea.KeyEsc, "backspace": tea.KeyBackspace,
		"ctrl+h": tea.KeyCtrlH, "ctrl+l": tea.KeyCtrlL, "ctrl+j": tea.KeyCtrlJ, "ctrl+k": tea.KeyCtrlK,
		"ctrl+d": tea.KeyCtrlD, "ctrl+u": tea.KeyCtrlU, "ctrl+c": tea.KeyCtrlC, "up": tea.KeyUp, "down": tea.KeyDown,
		"tab": tea.KeyTab, " ": tea.KeySpace, "shift+tab": tea.KeyShiftTab, "ctrl+w": tea.KeyCtrlW,
		"ctrl+v": tea.KeyCtrlV, "ctrl+s": tea.KeyCtrlS, "ctrl+r": tea.KeyCtrlR, "ctrl+a": tea.KeyCtrlA,
		"ctrl+x": tea.KeyCtrlX, "ctrl+f": tea.KeyCtrlF, "ctrl+b": tea.KeyCtrlB, "left": tea.KeyLeft, "right": tea.KeyRight,
		"delete": tea.KeyDelete, "ctrl+o": tea.KeyCtrlO, "ctrl+e": tea.KeyCtrlE, "ctrl+y": tea.KeyCtrlY, "ctrl+t": tea.KeyCtrlT,
	}
	if t, ok := special[k]; ok {
		return tea.KeyMsg{Type: t}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

// keys presses each key and settles the resulting commands, skipping
// timers (toasts) and terminal control messages so tests stay fast.
func keys(t testing.TB, m Model, ks ...string) Model {
	t.Helper()
	for _, k := range ks {
		next, cmd := m.Update(keyMsg(k))
		m = settle(next.(Model), cmd)
	}
	return m
}

func settle(m Model, cmd tea.Cmd) Model {
	for _, msg := range drainFast(cmd) {
		next, more := m.Update(msg)
		m = settle(next.(Model), more)
	}
	return m
}

// drainFast runs cmds that complete immediately (loadItems and friends);
// tea.Tick-based ones (toasts, anim) would block, so they run with a
// short deadline and are dropped when they do not answer.
func drainFast(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(30 * time.Millisecond):
		return nil
	}
	switch v := msg.(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		var out []tea.Msg
		for _, sub := range v {
			out = append(out, drainFast(sub)...)
		}
		return out
	}
	if ignored(msg) {
		return nil
	}
	return []tea.Msg{msg}
}

// ignored are the messages tests do not feed back to the model.
func ignored(msg tea.Msg) bool {
	switch msg.(type) {
	case nil, toastDismissMsg, frameMsg, tea.QuitMsg:
		return true
	}
	return strings.HasPrefix(typeName(msg), "tea.") // enable/disable mouse, exec, …
}

// keyAwait presses k, whose command talks to a local server, and feeds
// the messages it leads to until a T was handled, however slow the machine
// is. After that it goes on like keys: what does not answer at once is
// dropped.
func keyAwait[T tea.Msg](t testing.TB, m Model, k string) Model {
	t.Helper()
	ch := make(chan tea.Msg)
	quit := make(chan struct{})
	defer close(quit)
	run := func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		go func() {
			select {
			case ch <- cmd():
			case <-quit:
			}
		}()
	}
	next, cmd := m.Update(keyMsg(k))
	m = next.(Model)
	run(cmd)
	limit := time.After(20 * time.Second)
	var idle <-chan time.Time // set once T was handled
	for {
		select {
		case msg := <-ch:
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, sub := range batch {
					run(sub)
				}
			} else if !ignored(msg) {
				next, more := m.Update(msg)
				m = next.(Model)
				run(more)
			}
			if _, ok := msg.(T); ok || idle != nil {
				idle = time.After(30 * time.Millisecond)
			}
		case <-idle:
			return m
		case <-limit:
			if idle == nil {
				t.Fatalf("%q: no %T", k, *new(T))
			}
			return m
		}
	}
}

func typeName(v any) string { return strings.TrimPrefix(fmt.Sprintf("%T", v), "*") }

func explorer(t *testing.T) (Model, string) {
	t.Helper()
	root := newYaziVault(t)
	m := newTreeModel(t, root)
	return m, root
}

func names(m Model) []string {
	var out []string
	for _, it := range m.items {
		out = append(out, it.Name)
	}
	return out
}

func TestCreateNoteFolderAndNestedPath(t *testing.T) {
	m, root := explorer(t)
	m = keys(t, m, "a", "M", "i", "n", "h", "a", " ", "n", "o", "t", "a", "enter")
	if _, err := os.Stat(filepath.Join(root, "minha-nota.md")); err != nil {
		t.Fatalf("note not created: %v (items %v)", err, names(m))
	}
	if it, _ := m.currentItem(); it.Name != "Minha nota" {
		t.Fatalf("cursor on %q, want the new note", it.Name)
	}

	m = keys(t, m, "a")
	for _, r := range "deep/er/Ação" {
		m = keys(t, m, string(r))
	}
	m = keys(t, m, "enter")
	if m.currentDir != filepath.Join(root, "deep", "er") {
		t.Fatalf("currentDir = %s, want the new folder", m.currentDir)
	}
	if it, _ := m.currentItem(); it.Note == nil || it.Note.Title != "Ação" {
		t.Fatalf("selected %+v, want the note with an accented title", it)
	}

	m = keys(t, m, "~", "a", "b", "o", "x", "/", "enter")
	if fi, err := os.Stat(filepath.Join(root, "box")); err != nil || !fi.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}
}

func TestCreateRejectsDotAndEscapes(t *testing.T) {
	m, root := explorer(t)
	m = keys(t, m, "a", ".", "l", "u", "m", "i", "/", "x", "enter")
	if _, err := os.Stat(filepath.Join(root, ".lumi", "x.md")); err == nil {
		t.Fatal("created a note under .lumi")
	}
	// `..` is clamped at the root: never outside the book.
	m = keys(t, m, "a", ".", ".", "/", ".", ".", "/", "o", "u", "t", "enter")
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "out.md")); err == nil {
		t.Fatal("created a note outside the book")
	}
	if _, err := os.Stat(filepath.Join(root, "out.md")); err != nil {
		t.Fatalf("clamped create missing: %v", err)
	}
}

func TestRenameRetitleAndMove(t *testing.T) {
	m, root := explorer(t)
	m = moveTo(t, m, "One")
	m = keys(t, m, "r", "ctrl+u")
	for _, r := range "beta/Uno" {
		m = keys(t, m, string(r))
	}
	m = keys(t, m, "enter")
	// A plain-markdown note's title is its file name, so the retitle
	// renames the file too (frontmatter notes keep it).
	n, err := filesystem.ReadNote(filepath.Join(root, "beta", "uno.md"))
	if err != nil || n.Title != "Uno" {
		t.Fatalf("moved note = %+v, err %v", n, err)
	}
	if m.currentDir != filepath.Join(root, "beta") {
		t.Fatalf("explorer did not follow the move: %s", m.currentDir)
	}
}

func TestRenameFolder(t *testing.T) {
	m, root := explorer(t)
	m = moveTo(t, m, "beta")
	m = keys(t, m, "r", "ctrl+u", "g", "a", "m", "m", "a", "enter")
	if _, err := os.Stat(filepath.Join(root, "gamma", "b1.md")); err != nil {
		t.Fatalf("folder not renamed: %v", err)
	}
}

func TestDeleteInlineConfirm(t *testing.T) {
	m, root := explorer(t)
	m = moveTo(t, m, "Two")
	m = keys(t, m, "d")
	if !m.showConfirm || m.legendContext() != CtxConfirm {
		t.Fatal("d did not ask")
	}
	if row := stripAnsi(m.renderLegendRow()); !strings.Contains(row, "apagar “Two”?") {
		t.Fatalf("legend row = %q", row)
	}
	m = keys(t, m, "n")
	if _, err := os.Stat(filepath.Join(root, "two.md")); err != nil {
		t.Fatal("n deleted the note")
	}
	m = keys(t, m, "d", "y")
	if _, err := os.Stat(filepath.Join(root, "two.md")); err == nil {
		t.Fatal("y did not delete")
	}
}

func TestYankPasteMakesCopyWithNewID(t *testing.T) {
	m, root := explorer(t)
	m = moveTo(t, m, "One")
	m = keys(t, m, "y", "g", "g")
	m = moveTo(t, m, "beta")
	m = keys(t, m, "l", "p")
	cp, err := filesystem.ReadNote(filepath.Join(root, "beta", "one-copy.md"))
	if err != nil || cp.Title != "One copy" || cp.ID == "one" || !strings.Contains(cp.Content, "body.") {
		t.Fatalf("copy = %+v, err %v", cp, err)
	}
	m = keys(t, m, "p")
	if _, err := os.Stat(filepath.Join(root, "beta", "one-copy-2.md")); err != nil {
		t.Fatalf("second paste: %v (items %v)", err, names(m))
	}
}

// A copy is a new note (id, title, dates) with every other property of the
// source, line by line.
func TestPasteKeepsTheOtherProperties(t *testing.T) {
	src := "---\n# meu\nkey: LUMI-7\ndue: 2026-03-01 # prazo\ncreated_at: 2020-02-16 # c\nid: a\ntitle: \"A\" # t\nlongform:\n  id: dentro\n  n: 007\ntags: [x,  y]\n---\n\ncorpo\n"
	twice := "---\nid: a\ntitle: A\ntitle: B\ndue: 2026-03-01\n---\n\ncorpo\n"
	paste := func(text string) (string, *domain.Note) {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, "a.md")
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		n, _ := filesystem.ReadNote(p)
		cp, err := pasteNote(n, dir)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(cp.Path)
		if orig, _ := os.ReadFile(p); string(orig) != text {
			t.Fatalf("source changed:\n%s", orig)
		}
		return string(raw), cp
	}
	got, cp := paste(src)
	want := strings.Replace(src, "id: a\n", "id: "+cp.ID+"\n", 1)
	want = strings.Replace(want, `"A"`, `"A copy"`, 1)
	want = strings.Replace(want, "2020-02-16", cp.CreatedAt.Format(time.RFC3339), 1)
	if got != want || cp.ID == "a" || cp.ID == "" {
		t.Errorf("copy:\n%s\nwant:\n%s", got, want)
	}
	if got, _ := paste(twice); got != strings.Replace(twice, "id: a\n", "", 1) {
		t.Errorf("copy of a broken header:\n%s", got)
	}
}

// A header lumi cannot edit: the rename says so and nothing moves.
func TestRenameOfABrokenHeaderChangesNothing(t *testing.T) {
	m, root := explorer(t)
	p := filepath.Join(root, "quebrada.md")
	text := "---\nid: q\ntitle: A\ntitle: B\n---\n\ncorpo\n"
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	m = keys(t, m, "R")
	m = moveTo(t, m, "Quebrada")
	mm, _ := m.submitInput("rename", "beta/Novo nome")
	m = mm.(Model)
	if raw, _ := os.ReadFile(p); string(raw) != text {
		t.Fatalf("file:\n%s", raw)
	}
	if m.toastMsg != i18n.T(i18n.CoreErrHeader) {
		t.Fatalf("message %q", m.toastMsg)
	}
}

func TestHiddenToggle(t *testing.T) {
	m, root := explorer(t)
	mustMkdir(t, filepath.Join(root, ".lumi"))
	m = keys(t, m, "R")
	for _, n := range names(m) {
		if n == ".lumi" {
			t.Fatal(".lumi listed without `.`")
		}
	}
	m = keys(t, m, ".")
	if names(m)[0] != ".lumi" {
		t.Fatalf("items = %v, want .lumi first", names(m))
	}
}

func TestFilterInPlaceAndNextMatch(t *testing.T) {
	m, _ := explorer(t)
	m = keys(t, m, "/", "o")
	if !m.filterTyping || m.legendContext() != CtxFilter {
		t.Fatal("filter prompt not open")
	}
	got := strings.Join(names(m), ",")
	if got != "One,Two" { // fuzzy "o": One, twO (alpha/beta have no o)
		t.Fatalf("filtered = %s", got)
	}
	m = keys(t, m, "enter")
	if m.filterTyping || m.filter != "o" {
		t.Fatal("enter should keep the filter")
	}
	start := m.cursor
	m = keys(t, m, "n")
	if m.cursor == start {
		t.Fatal("n did not move to the next match")
	}
	m = keys(t, m, "N")
	if m.cursor != start {
		t.Fatal("N did not come back")
	}
	m = keys(t, m, "esc")
	if m.filter != "" || len(m.items) != 4 {
		t.Fatalf("esc did not clear: %v", names(m))
	}
}

func TestCountsAndHalfPage(t *testing.T) {
	m, _ := explorer(t)
	m = keys(t, m, "3", "j")
	if m.cursor != 3 {
		t.Fatalf("3j → %d", m.cursor)
	}
	m = keys(t, m, "2", "k")
	if m.cursor != 1 {
		t.Fatalf("2k → %d", m.cursor)
	}
	m = keys(t, m, "2")
	if m.legendContext() != CtxFloat || legendFor(CtxFloat, m.pendingInput())[0].Keys != "2j" {
		t.Fatalf("legend for a pending count = %+v", legendFor(CtxFloat, m.pendingInput()))
	}
	m = keys(t, m, "esc")
	m = keys(t, m, "ctrl+d")
	if m.cursor != 3 {
		t.Fatalf("ctrl+d → %d (4 items, clamps)", m.cursor)
	}
	m = keys(t, m, "g", "g")
	if m.cursor != 0 {
		t.Fatal("gg")
	}
}

func TestPaneFocusAndPreviewScroll(t *testing.T) {
	m, root := explorer(t)
	m = keys(t, m, "ctrl+l")
	if m.pane != PanePreview || m.legendContext() != CtxPreview {
		t.Fatalf("pane = %v", m.pane)
	}
	m = keys(t, m, "j", "j")
	if m.previewScroll != 2 {
		t.Fatalf("preview scroll = %d", m.previewScroll)
	}
	m = keys(t, m, "ctrl+h")
	if m.pane != PaneList {
		t.Fatalf("ctrl+h → %v", m.pane)
	}
	m = keys(t, m, "ctrl+h") // at the root: no parent pane
	if m.pane != PaneList {
		t.Fatalf("parent focus at root: %v", m.pane)
	}
	m = keys(t, m, "l") // into alpha/
	m = keys(t, m, "ctrl+h")
	if m.pane != PaneParent {
		t.Fatalf("pane = %v, want parent", m.pane)
	}
	if items := m.parentItems(); items[m.parentCursor].Path != filepath.Join(root, "alpha") {
		t.Fatal("parent cursor not on the current folder")
	}
	m = keys(t, m, "j", "l") // beta/
	if m.currentDir != filepath.Join(root, "beta") || m.pane != PaneList {
		t.Fatalf("parent l → %s pane %v", m.currentDir, m.pane)
	}
	m.paneNav = false
	m = keys(t, m, "ctrl+l")
	if m.pane != PaneList {
		t.Fatal("pane nav disabled but focus moved")
	}
}

func TestHistoryRootAndParent(t *testing.T) {
	m, root := explorer(t)
	m = keys(t, m, "l", "l") // alpha/nested
	if m.currentDir != filepath.Join(root, "alpha", "nested") {
		t.Fatalf("dir = %s", m.currentDir)
	}
	m = keys(t, m, "h")
	if it, _ := m.currentItem(); it.Name != "nested" {
		t.Fatalf("h should land on the folder we left, got %q", it.Name)
	}
	m = keys(t, m, "~")
	if m.currentDir != root {
		t.Fatal("~")
	}
	m = keys(t, m, "H")
	if m.currentDir != filepath.Join(root, "alpha") {
		t.Fatalf("H → %s", m.currentDir)
	}
	m = keys(t, m, "L")
	if m.currentDir != root {
		t.Fatalf("L → %s", m.currentDir)
	}
}

func TestPaletteRunsCommandsAndOpensNotes(t *testing.T) {
	m, root := explorer(t)
	// ":" is vim only (owner 2026-12-01): unbound in the shell.
	m = keys(t, m, ":")
	if m.showPalette {
		t.Fatal(": must not open the palette")
	}
	m = keys(t, m, " ", ";")
	if !m.showPalette || m.paletteQuery != ";" {
		t.Fatal("space ; should open the command line")
	}
	for _, e := range m.paletteResults() {
		if e.kind != palCommand {
			t.Fatalf(": lists %v", e)
		}
	}
	m = keys(t, m, "h", "i", "d", "d", "e", "n", "enter")
	if !m.showHidden {
		t.Fatal("palette `hidden` did not run")
	}
	m = keys(t, m, " ", "d", "e", "e", "p")
	res := m.paletteResults()
	if len(res) == 0 || res[0].kind != palNote || res[0].label != "Deep" {
		t.Fatalf("results = %+v", res)
	}
	m = keys(t, m, "enter")
	if m.viewMode != ViewFullNote || m.fullNote.Path != filepath.Join(root, "alpha", "nested", "deep.md") {
		t.Fatalf("view %v note %+v", m.viewMode, m.fullNote)
	}
	if m.floatExp {
		t.Fatal("opening a note from the palette closes the explorer")
	}
	m = keys(t, m, "q")
	if m.viewMode != ViewHome || !m.floatExp || m.currentDir != filepath.Join(root, "alpha", "nested") {
		t.Fatalf("q on the last pane → home %v, explorer %v at %s", m.viewMode, m.floatExp, m.currentDir)
	}
}

func TestHelpAndSettingsOpenFromAnywhere(t *testing.T) {
	m, _ := explorer(t)
	m = keys(t, m, "?")
	if !m.showHelp || m.legendContext() != CtxHelp {
		t.Fatal("? help")
	}
	m = keys(t, m, "esc", ",")
	if m.viewMode != ViewConfig {
		t.Fatal(", settings")
	}
	m = keys(t, m, ",")
	if m.viewMode != ViewHome || !m.floatExp {
		t.Fatal(", again should go back to the explorer")
	}
}

func TestSettingsTogglesPersistToTempHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // own config: other tests keep the defaults
	m, _ := explorer(t)
	m = keys(t, m, ",")
	idx := -1
	for i, it := range m.configItems {
		if it.Key == "show_legend" {
			idx = i
		}
	}
	m.configCursor = idx
	m.set.secFocus = false
	m = keys(t, m, "l")
	if m.legendOn {
		t.Fatal("legend still on")
	}
	home, _ := os.UserHomeDir()
	data, err := os.ReadFile(filepath.Join(home, ".config", "lumi", "config.yaml"))
	if err != nil || !strings.Contains(string(data), "show_legend: false") {
		t.Fatalf("config not saved under the temp HOME: %v\n%s", err, data)
	}
	m = keys(t, m, "esc")
	if m.legendVisible() {
		t.Fatal("legend row still visible")
	}
	m = keys(t, m, "a")
	if !m.legendVisible() {
		t.Fatal("the prompt needs the legend row even when the legend is off")
	}
}

func TestReaderKeys(t *testing.T) {
	m, _ := explorer(t)
	m = moveTo(t, m, "One")
	m = keys(t, m, "enter")
	if m.legendContext() != CtxReader {
		t.Fatal("reader context")
	}
	m = keys(t, m, "j", "g", "g")
	if m.ws.focus.scroll != 0 {
		t.Fatal("gg in reader")
	}
	m = keys(t, m, "i")
	if m.legendContext() != CtxEditor {
		t.Fatalf("i opens the built-in editor: %v", m.legendContext())
	}
	m = keys(t, m, "V")
	if m.legendContext() != CtxVisual {
		t.Fatal("visual context")
	}
	m = keys(t, m, "esc", ":", "q", "enter")
	if m.legendContext() != CtxReader {
		t.Fatalf(":q leaves the editor for the reader: %v", m.legendContext())
	}
	m = keys(t, m, " ")
	if !m.showPalette {
		t.Fatal("space opens the palette in the reader")
	}
	m = keys(t, m, "esc", "esc")
	if m.viewMode != ViewFullNote || m.floatExp {
		t.Fatal("esc in the reader stays in the reader (no full-screen explorer to go back to)")
	}
	m = keys(t, m, "q")
	if m.viewMode != ViewHome || !m.floatExp {
		t.Fatal("q closes the last pane: the empty home with the explorer open")
	}
}

func TestBooksBracketsSwitch(t *testing.T) {
	m, _, b := newBooksModel(t)
	m, _ = pressKeys(m, "]")
	if m.SwitchTarget() != b {
		t.Fatalf("] switched to %q, want %q", m.SwitchTarget(), b)
	}
}

func TestStatusLineOmitsBookName(t *testing.T) {
	m, _, _ := newBooksModel(t)
	line := stripAnsi(m.renderStatusLine())
	if !strings.Contains(line, "EXPLORAR") || strings.Contains(line, "Alpha") {
		t.Fatalf("status = %q", line)
	}
}

func TestMouseClickDoubleClickWheel(t *testing.T) {
	m, root := explorer(t)
	clock := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	nowFn = func() time.Time { return clock }
	defer func() { nowFn = time.Now }()
	// the explorer lives in the overlay: coordinates are offset by it
	inner, off := m.explorerFrame()
	left, _, _, sep := treeColumnWidths(inner.width, false)
	x := off.x + left + sep + 3
	top := off.y + treeTop
	click := func(m Model, x, y int) Model {
		next, cmd := m.Update(tea.MouseMsg{X: x, Y: y + m.topRows(), Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
		return settle(next.(Model), cmd)
	}
	m = click(m, x, top+1) // beta/
	if it, _ := m.currentItem(); it.Name != "beta" {
		t.Fatalf("click selected %q", it.Name)
	}
	clock = clock.Add(100 * time.Millisecond)
	m = click(m, x, top+1)
	if m.currentDir != filepath.Join(root, "beta") {
		t.Fatalf("double-click did not open: %s", m.currentDir)
	}
	m = keys(t, m, "h")
	next, _ := m.Update(tea.MouseMsg{X: x, Y: top + m.topRows(), Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	m = next.(Model)
	if m.cursor != 2 {
		t.Fatalf("wheel → cursor %d", m.cursor)
	}
	// double-click on a note opens it and closes the overlay
	m = click(m, x, top+2) // One
	clock = clock.Add(100 * time.Millisecond)
	m = click(m, x, top+2)
	if m.viewMode != ViewFullNote || m.floatExp || m.ws.focus.buf.note.Title != "One" {
		t.Fatalf("double-click on a note: view %v explorer %v", m.viewMode, m.floatExp)
	}
	// the "≡ notas" button reopens it; a click outside closes it
	m = click(m, 1, 0)
	if !m.floatExp {
		t.Fatal("≡ notas button should open the explorer")
	}
	m = click(m, 0, m.contentHeight()-1)
	if m.floatExp {
		t.Fatal("a click outside closes the explorer")
	}
	m = click(m, 1, 0)
	m.mouseOn = false
	c := m.cursor
	next, _ = m.Update(tea.MouseMsg{X: x, Y: top + m.topRows(), Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if next.(Model).cursor != c {
		t.Fatal("mouse off but wheel moved")
	}
}

func TestEditLineIsRuneSafe(t *testing.T) {
	v, _ := editLine("", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ação")})
	v, _ = editLine(v, tea.KeyMsg{Type: tea.KeyBackspace})
	if v != "açã" {
		t.Fatalf("v = %q", v)
	}
	v, _ = editLine("a/b c", tea.KeyMsg{Type: tea.KeyCtrlW})
	if v != "a/b " {
		t.Fatalf("ctrl+w = %q", v)
	}
	if _, ok := editLine("x", tea.KeyMsg{Type: tea.KeyEnter}); ok {
		t.Fatal("enter is not an edit")
	}
}

// r / m on a linked note run note.move: "Atualizar N links em M notas?"
// (y moves and rewrites, s only moves, n cancels).
func TestRenameUpdatesLinks(t *testing.T) {
	m, root := explorer(t)
	os.WriteFile(filepath.Join(root, "ref.md"), []byte("ver [[one]] e [o](one.md)\n"), 0o644)
	m = keys(t, m, "R")
	m = moveTo(t, m, "One")
	m = keys(t, m, "r", "ctrl+u")
	for _, r := range "beta/" {
		m = keys(t, m, string(r))
	}
	m = keys(t, m, "enter")
	if !m.showConfirm || !strings.Contains(stripAnsi(m.renderLegendRow()), "Atualizar 1 link em 1 nota?") {
		t.Fatalf("no link preview: %q", stripAnsi(m.renderLegendRow()))
	}
	m = keys(t, m, "n")
	if _, err := os.Stat(filepath.Join(root, "one.md")); err != nil {
		t.Fatal("n moved the note")
	}
	m = moveTo(t, m, "One")
	m = keys(t, m, "r", "ctrl+u")
	for _, r := range "beta/" {
		m = keys(t, m, string(r))
	}
	m = keys(t, m, "enter", "y")
	if _, err := os.Stat(filepath.Join(root, "beta", "one.md")); err != nil {
		t.Fatalf("not moved: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "ref.md")); string(got) != "ver [[one]] e [o](beta/one.md)\n" {
		t.Fatalf("links %q", got)
	}
	// s: move only
	os.WriteFile(filepath.Join(root, "ref2.md"), []byte("[o](beta/one.md)\n"), 0o644)
	m = keys(t, m, "R")
	m = moveTo(t, m, "One")
	m = keys(t, m, "r", "ctrl+u")
	for _, r := range "../" {
		m = keys(t, m, string(r))
	}
	m = keys(t, m, "enter", "s")
	if _, err := os.Stat(filepath.Join(root, "one.md")); err != nil {
		t.Fatalf("s did not move: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "ref2.md")); string(got) != "[o](beta/one.md)\n" {
		t.Fatalf("s rewrote %q", got)
	}
}

// A conflict copy has the key and properties of its note: the project views
// and the note picker do not take it for a second one.
func TestProjectViewsSkipConflictCopies(t *testing.T) {
	m, root := explorer(t)
	mustWrite(t, filepath.Join(root, "one.conflict-20261122-150405.md"), "---\nkey: LUMI-7\n---\n\nx\n")
	in, err := m.projectNotes(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Notes) == 0 {
		t.Fatal("no notes read")
	}
	for p := range in.Notes {
		if strings.Contains(p, ".conflict-") {
			t.Errorf("planner note %s", p)
		}
	}
	for _, p := range bookNotePaths(root) {
		if strings.Contains(p, ".conflict-") {
			t.Errorf("picker note %s", p)
		}
	}
}
