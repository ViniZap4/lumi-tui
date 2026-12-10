package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// A model 2 book hides Issues/Ciclos/Releases at its root unless
// books.explorer.show-project-folders; the parent column follows.
func TestExplorerHidesProjectFolders(t *testing.T) {
	m, root := explorer(t)
	for _, d := range []string{"Issues", "Ciclos", "Releases"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := Services
	t.Cleanup(func() { Services = old })
	Services.ProjectFolders = func(_, r string) []string {
		if !sameRoot(r, root) {
			t.Fatalf("root %q", r)
		}
		return []string{"Issues", "Ciclos", "Releases"}
	}
	load := func(m Model) Model {
		next, _ := m.Update(m.loadItems())
		return next.(Model)
	}
	m = load(m)
	for _, n := range names(m) {
		if n == "Issues" || n == "Ciclos" || n == "Releases" {
			t.Fatalf("project folder %q listed: %v", n, names(m))
		}
	}
	m.currentDir = filepath.Join(root, "alpha")
	for _, it := range m.parentItems() {
		if it.Name == "Issues" {
			t.Fatal("parent column lists Issues")
		}
	}
	m.currentDir = root
	m.showProjectFolders = true
	m = load(m)
	seen := 0
	for _, n := range names(m) {
		if n == "Issues" || n == "Ciclos" || n == "Releases" {
			seen++
		}
	}
	if seen != 3 {
		t.Fatalf("show-project-folders: %v", names(m))
	}
}
