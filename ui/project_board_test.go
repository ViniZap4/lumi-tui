package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func projectVault(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "project.md"), "---\nlumi: project\nkey: APP\ntitle: App\n---\n# App\n")
	mustWrite(t, filepath.Join(dir, "backlog.md"), "---\ntitle: Backlog\nkanban-plugin: board\n---\n\n## Ideias\n\n- [ ] [APP-1 Login](<notas/APP-1 Login.md>) ^l1\n\n## Pronto\n\n")
	os.MkdirAll(filepath.Join(dir, "notas"), 0o755)
	mustWrite(t, filepath.Join(dir, "notas", "APP-1 Login.md"), "---\nlumi: issue\ntitle: Login\nstatus: Ideias\n---\n# Login\n")
	mustWrite(t, filepath.Join(dir, "outro.md"), "---\ntitle: Outro\nkanban-plugin: board\n---\n\n## A\n\n- [ ] solto\n")
	return dir
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// On a project board (projects v2) a new card is an issue note
// (issue.create), a move sets the issue's status (issue.move), Enter
// opens the issue note and g p the project note.
func TestProjectBoardIssues(t *testing.T) {
	dir := projectVault(t)
	m := newTreeModel(t, dir)
	m = openNamed(t, m, "Backlog")
	if _, _, ok := m.projectOfBuffer(m.ws.focus.buf); !ok {
		t.Fatal("backlog.md next to project.md is a project board")
	}
	m = keys(t, m, "i", "a")
	m = typeText(t, m, "Cadastro")
	m = keys(t, m, "enter")
	created := filepath.Join(dir, "notas", "APP-2 Cadastro.md")
	if got := readFile(t, created); !strings.Contains(got, "lumi: issue") || !strings.Contains(got, "status: Ideias") {
		t.Fatalf("issue note:\n%s", got)
	}
	if got := readFile(t, filepath.Join(dir, "backlog.md")); !strings.Contains(got, "^l1\n- [ ] [APP-2 Cadastro](<notas/APP-2 Cadastro.md>) ^") {
		t.Fatalf("backlog after a:\n%s", got)
	}
	if !strings.Contains(m.ws.focus.buf.eng.Text(), "APP-2 Cadastro") {
		t.Fatal("the board buffer was not reloaded")
	}

	// L on APP-1: the card goes to Pronto and the issue's status follows
	m.ws.focus.bcol, m.ws.focus.bcard = 0, 0
	m = keys(t, m, "L")
	if got := readFile(t, filepath.Join(dir, "notas", "APP-1 Login.md")); !strings.Contains(got, "status: Pronto") {
		t.Fatalf("status after L:\n%s", got)
	}
	if got := readFile(t, filepath.Join(dir, "backlog.md")); !strings.Contains(got, "## Pronto\n\n- [ ] [APP-1 Login](<notas/APP-1 Login.md>) ^l1") {
		t.Fatalf("backlog after L:\n%s", got)
	}
	if p := m.ws.focus; p.bcol != 1 || p.bcard != 0 {
		t.Fatalf("cursor after L: %d/%d", p.bcol, p.bcard)
	}
	// Enter (Edit) opens the issue note
	m = keys(t, m, "enter")
	if !strings.HasSuffix(m.ws.focus.buf.path, "APP-1 Login.md") {
		t.Fatalf("Enter opened %s", m.ws.focus.buf.path)
	}
}

func TestProjectBoardGpAndO(t *testing.T) {
	dir := projectVault(t)
	m := newTreeModel(t, dir)
	m = openNamed(t, m, "Backlog")
	m = keys(t, m, "g", "p")
	if !strings.HasSuffix(m.ws.focus.buf.path, "project.md") {
		t.Fatalf("g p opened %s", m.ws.focus.buf.path)
	}
	// o (Reading) opens the card's link in a vsplit
	m = newTreeModel(t, dir)
	m = openNamed(t, m, "Backlog")
	m = keys(t, m, "o")
	if !strings.HasSuffix(m.ws.focus.buf.path, "APP-1 Login.md") || m.ws.root.pane != nil {
		t.Fatalf("o: focus %s, split %v (%s)", m.ws.focus.buf.path, m.ws.root.pane == nil, m.statusMsg)
	}
	// a board outside a project keeps the plain behaviour
	m = newTreeModel(t, dir)
	m = openNamed(t, m, "Outro")
	if _, _, ok := m.projectOfBuffer(m.ws.focus.buf); ok {
		t.Fatal("outro.md is not a project board")
	}
	m = keys(t, m, "i", "a")
	m = typeText(t, m, "novo")
	m = keys(t, m, "enter")
	if got := readFile(t, filepath.Join(dir, "outro.md")); !strings.Contains(got, "- [ ] novo") {
		t.Fatalf("plain add:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "notas", "APP-2 novo.md")); err == nil {
		t.Fatal("a plain board created an issue")
	}
}
