package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

// E5: renaming a folder of a bound book goes through the server's
// folders/rename first; folder_declassify moves nothing; a server
// without the route keeps the local rename.
func TestFolderRenameThroughServer(t *testing.T) {
	srv := fakeserver.New("v", "v")
	defer srv.Close()
	old := folderRenameServer
	folderRenameServer = func(b books.Book, from, to string) error {
		c, _ := account.NewClient(srv.URL)
		c.SetToken("tok")
		return c.RenameFolder(t.Context(), "v", from, to)
	}
	t.Cleanup(func() { folderRenameServer = old })
	m, root := restrictedBook(t)
	rename := func(m Model, from, to string) Model {
		m = cursorTo(t, m, from)
		tm, cmd := m.submitInput("rename_folder", to)
		return settle(tm.(Model), cmd)
	}

	// an older server: the local rename, as before
	m = rename(m, "Aberta", "Livre")
	if _, err := os.Stat(filepath.Join(root, "Livre")); err != nil {
		t.Fatalf("no local rename on an older server: %v", err)
	}
	srv.FolderRename = func(from, to string) (int, string) {
		switch {
		case from == "RH" && to == "Publico":
			return 403, "folder_declassify"
		case to == "Anexos":
			return 409, "folder_has_files"
		case to == "Sumiu":
			return 404, "not_found" // nothing moved: an answer, not an older server
		}
		return 200, ""
	}
	for to, want := range map[string]string{"Anexos": "anexos", "Sumiu": "nada para mover"} {
		m = rename(m, "RH", to)
		if _, err := os.Stat(filepath.Join(root, "RH")); err != nil || !strings.Contains(m.toastMsg, want) {
			t.Fatalf("%s: moved=%v toast %q", to, err != nil, m.toastMsg)
		}
	}
	m = rename(m, "RH", "Publico")
	if _, err := os.Stat(filepath.Join(root, "RH")); err != nil {
		t.Fatal("a refused move moved the folder")
	}
	if !strings.Contains(m.toastMsg, "folder.manage") {
		t.Fatalf("toast %q", m.toastMsg)
	}
	m = rename(m, "RH", "Pessoas")
	if _, err := os.Stat(filepath.Join(root, "Pessoas", "folha.md")); err != nil {
		t.Fatalf("the accepted rename did not follow locally: %v", err)
	}
	if got := srv.Renames(); len(got) != 4 || got[3] != [2]string{"RH", "Pessoas"} {
		t.Fatalf("server renames %v", got)
	}
}
