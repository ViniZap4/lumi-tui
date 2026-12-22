package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// `a` in a folder with a rule (local book, .lumi/book.yaml) names, fills
// and shapes the note through the shared note.create planner; a folder
// without a rule keeps the explorer's own create.
func TestExplorerCreateFollowsFolderRules(t *testing.T) {
	dir := notesVault(t)
	old := rulesNow
	rulesNow = func() time.Time { return time.Date(2026, 12, 3, 14, 5, 0, 0, time.Local) }
	t.Cleanup(func() { rulesNow = old })
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".lumi/book.yaml", "rules:\n  - folder: Atas\n    template: Modelos/Ata.md\n    name: \"{{date:YYYY-MM-DD}} {{title}}\"\n  - folder: Quadros\n    kind: board\n")
	write("Modelos/Ata.md", "# Ata — {{title}}\n\n{{date:dddd}} {{time}}\n")
	m := newTreeModel(t, dir)

	got, sel, err := m.applyCreate(planCreate("Atas", "Reunião"))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "Atas", "2026-12-03 Reunião.md")
	if sel != want || got != filepath.Dir(want) {
		t.Fatalf("select %q in %q", sel, got)
	}
	if b, _ := os.ReadFile(want); string(b) != "# Ata — Reunião\n\nquinta-feira 14:05\n" {
		t.Fatalf("body %q", b)
	}
	if _, _, err := m.applyCreate(planCreate("Atas", "Reunião")); err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Fatalf("second create must refuse: %v", err)
	}

	_, sel, err = m.applyCreate(planCreate("Quadros", "Sprint"))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(sel); !strings.HasPrefix(string(b), "---\n\nkanban-plugin: board\n") {
		t.Fatalf("board %q", b)
	}

	// No rule: the explorer's usual note (frontmatter, slug file name).
	_, sel, err = m.applyCreate(planCreate("Livre", "Ideia"))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(sel); !strings.Contains(string(b), "title: Ideia") {
		t.Fatalf("plain create %q", b)
	}

	// A rule whose template is missing refuses with the reason.
	write(".lumi/book.yaml", "rules:\n  - folder: Atas\n    template: Modelos/Nada.md\n")
	if _, _, err := m.applyCreate(planCreate("Atas", "Outra")); err == nil || !strings.Contains(err.Error(), "Modelos/Nada.md") {
		t.Fatalf("missing template: %v", err)
	}
}

// A folder rule neither reads its template nor creates its note through a
// link out of the book.
func TestCreateByRuleStaysInTheBook(t *testing.T) {
	dir, away := t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(away, "segredo.md"), "PRIVATE\n")
	for _, d := range []string{".lumi", "Modelos", "Atas"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, filepath.Join(dir, ".lumi", "book.yaml"), "rules:\n  - folder: Atas\n    template: Modelos/Ata.md\n  - folder: Fora\n    name: \"x {{title}}\"\n")
	for at, to := range map[string]string{"Modelos/Ata.md": filepath.Join(away, "segredo.md"), "Fora": away} {
		if err := os.Symlink(to, filepath.Join(dir, filepath.FromSlash(at))); err != nil {
			t.Skip(err)
		}
	}
	m := newTreeModel(t, dir)
	if _, _, err := m.createByRule("Atas", "Reunião"); err == nil {
		t.Fatal("a template out of the book was used")
	}
	if _, _, err := m.createByRule("Fora", "Reunião"); err == nil {
		t.Fatal("created out of the book")
	}
	if got, _ := os.ReadDir(away); len(got) != 1 {
		t.Fatalf("outside: %v", got)
	}
	in, err := m.projectNotes(".")
	if _, read := in.Notes["Modelos/Ata.md"]; err != nil || read {
		t.Fatalf("read %v, %v", read, err)
	}
}
