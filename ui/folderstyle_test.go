package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/folderstyle"
	"github.com/vinizap/lumi/tui-client/i18n"
)

func folderStyleBook(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "Diário"))
	mustMkdir(t, filepath.Join(root, "Projetos", "Web"))
	mustWrite(t, filepath.Join(root, "Projetos", "plano.md"), "# plano\n")
	mustWrite(t, filepath.Join(root, "Projetos", "Web", "site.md"), "# site\n")
	mustWrite(t, filepath.Join(root, "guia.md"), "# guia\n")
	mustMkdir(t, filepath.Join(root, ".lumi"))
	mustWrite(t, filepath.Join(root, ".lumi", "book.yaml"), "# o livro\ntimezone: America/Sao_Paulo\n")
	return root
}

// cursorTo moves the explorer cursor onto the row named name.
func cursorTo(t *testing.T, m Model, name string) Model {
	t.Helper()
	for i, it := range m.items {
		if it.Name == name {
			m.cursor = i
			return m
		}
	}
	t.Fatalf("no row %q in %v", name, m.items)
	return m
}

// `s` on a folder: the inline picker (Cor, Ícone), live preview, Enter
// writes .lumi/book.yaml; the tone flows to the subfolder (§7.3).
func TestFolderStylePicker(t *testing.T) {
	root := folderStyleBook(t)
	setIcons(config.IconsNerd)
	defer setIcons(config.IconsAuto)
	m := NewModelWithInitialNote(root, "")
	m = drive(m)
	m.width, m.height = 100, 24
	m = cursorTo(t, m, "Projetos")
	m = keys(t, m, "s", "l", "l", "l", "j", "l")
	if m.fsPick == nil || m.fsPick.toneID() != "primary" || m.fsPick.iconID() != "folder.star" {
		t.Fatalf("picker %+v", m.fsPick)
	}
	v := headerless(m.View())
	golden(t, "folder-style-picker-100x24", v)
	foot, _ := m.explorerFooter(100)
	golden(t, "folder-style-legend", foot)
	// the preview paints before anything is written
	if st := styleOfPath(filepath.Join(root, "Projetos", "Web"), true); st.Tone != "primary" {
		t.Errorf("preview subfolder tone %q", st.Tone)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml")); strings.Contains(string(b), "explorer") {
		t.Fatal("the preview wrote the book")
	}
	m = keys(t, m, "enter")
	if m.fsPick != nil {
		t.Fatal("picker still open")
	}
	b, _ := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	if !strings.Contains(string(b), "- {path: Projetos, tone: primary, icon: folder.star}") || !strings.Contains(string(b), "# o livro") {
		t.Fatalf("book.yaml:\n%s", b)
	}
	if st := styleOfPath(filepath.Join(root, "Projetos", "Web"), true); st.Tone != "primary" || st.Icon != "folder" {
		t.Errorf("subfolder style %+v (tone inherits, icon does not)", st)
	}
	// i: stop inheriting; Esc reverts an unapplied change
	m = keys(t, m, "s", "i", "enter")
	if st := styleOfPath(filepath.Join(root, "Projetos", "Web"), true); st.Tone != "muted" {
		t.Errorf("inherit off: subfolder tone %q", st.Tone)
	}
	m = keys(t, m, "s", "h", "esc")
	if l := folderstyle.ReadLocal(root); len(l) != 1 || l[0].Tone != "primary" {
		t.Fatalf("esc wrote: %+v", l)
	}
	// renaming the folder follows; x clears
	m = keys(t, m, "r")
	m.inputValue = "Trabalho"
	m = keys(t, m, "enter")
	if l := folderstyle.ReadLocal(root); len(l) != 1 || l[0].Path != "Trabalho" {
		t.Fatalf("after rename: %+v", l)
	}
	m = cursorTo(t, m, "Trabalho")
	m = keys(t, m, "s", "x")
	if l := folderstyle.ReadLocal(root); len(l) != 0 {
		t.Fatalf("after clear: %+v", l)
	}
	// s on a note: a hint, no picker
	m = cursorTo(t, m, "Guia")
	m = keys(t, m, "s")
	if m.fsPick != nil {
		t.Fatal("picker opened on a note")
	}
}

func TestFolderStylePickerEnglish(t *testing.T) {
	withLang(t, i18n.En)
	root := folderStyleBook(t)
	m := NewModelWithInitialNote(root, "")
	m = drive(m)
	m.width, m.height = 100, 24
	m = cursorTo(t, m, "Diário")
	m = keys(t, m, "s", "l", "l", "l", "l", "l", "i")
	golden(t, "folder-style-picker-en-100x24", headerless(m.View()))
}

// The picker writes what the person changed in it, on the list the file
// has when they press Enter: another client's change made while it was open
// stays, and so does a tone this version does not know.
func TestFolderPickKeepsChangesMadeMeanwhile(t *testing.T) {
	root := folderStyleBook(t)
	p := filepath.Join(root, ".lumi", "book.yaml")
	mustWrite(t, p, "explorer:\n  folders:\n    - {path: Projetos, tone: info}\n")
	m := NewModelWithInitialNote(root, "")
	m = drive(m)
	m.width, m.height = 100, 24
	m = cursorTo(t, m, "Projetos")
	m = keys(t, m, "s", "j", "l")
	mustWrite(t, p, "explorer:\r\n  folders:\r\n    - {path: Projetos, tone: aurora}\r\n    - {path: Diário, tone: danger}\r\n")
	keys(t, m, "enter")
	b, _ := os.ReadFile(p)
	if string(b) != "explorer:\r\n  folders:\r\n    - {path: Projetos, tone: aurora, icon: folder.star}\r\n    - {path: Diário, tone: danger}\r\n" {
		t.Errorf("%q", b)
	}
}

// Styles that cannot follow a rename are told, and the file stays.
func TestFolderRenameSaysWhenStylesCannotFollow(t *testing.T) {
	root := folderStyleBook(t)
	p := filepath.Join(root, ".lumi", "book.yaml")
	in := "explorer: {folders: [{path: Projetos, tone: info}]}\n"
	mustWrite(t, p, in)
	m := NewModelWithInitialNote(root, "")
	m = drive(m)
	m.width, m.height = 100, 24
	m = cursorTo(t, m, "Projetos")
	next, cmd := m.Update(keyMsg("r"))
	m = settle(next.(Model), cmd)
	m.inputValue = "Trabalho"
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)
	if !strings.Contains(m.toastMsg, "O estilo da pasta não acompanhou") || !strings.Contains(m.toastMsg, "explorer") {
		t.Errorf("toast %q", m.toastMsg)
	}
	if _, err := os.Stat(filepath.Join(root, "Trabalho")); err != nil {
		t.Error("the rename itself did not happen")
	}
	if b, _ := os.ReadFile(p); string(b) != in {
		t.Errorf("%q", b)
	}
}

// A folder whose name the file system gives decomposed has the style of its
// NFC entry in the picker too.
func TestFolderPickFindsADecomposedName(t *testing.T) {
	root := folderStyleBook(t)
	nfd := "Memo\u0301ria"
	mustMkdir(t, filepath.Join(root, nfd))
	p := filepath.Join(root, ".lumi", "book.yaml")
	mustWrite(t, p, "explorer:\n  folders:\n    - {path: Memória, tone: info}\n")
	m := drive(NewModelWithInitialNote(root, ""))
	m.width, m.height = 100, 24
	for i, it := range m.items {
		if strings.HasPrefix(it.Name, "Mem") {
			m.cursor = i
		}
	}
	m = keys(t, m, "s")
	if m.fsPick == nil || m.fsPick.rel != "Memória" || m.fsPick.toneID() != "info" {
		t.Fatalf("picker %+v", m.fsPick)
	}
}

// What an op could not store is shown in the full-screen terminal, once.
func TestWarningOfAnOpIsShown(t *testing.T) {
	m := drive(NewModelWithInitialNote(folderStyleBook(t), ""))
	m.width, m.height = 100, 24
	Warn("A numeração das issues não foi guardada")
	next, cmd := m.Update(struct{}{}) // whatever ends the op
	m = next.(Model)
	if !strings.Contains(stripAnsi(m.View()), "A numeração das issues não foi guardada") || cmd == nil {
		t.Errorf("toast %q", m.toastMsg)
	}
	m.toastMsg = ""
	next, _ = m.Update(struct{}{})
	if next.(Model).toastMsg != "" {
		t.Error("shown twice")
	}
}
