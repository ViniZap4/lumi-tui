package account

import (
	"context"
	"errors"
	"testing"

	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

// E5: POST /folders/rename; a server without it reads as unsupported, a
// move out of a restriction is refused with folder_declassify.
func TestRenameFolderRoute(t *testing.T) {
	srv := fakeserver.New("v", "v")
	defer srv.Close()
	c, _ := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	if err := c.RenameFolder(ctx, "v", "RH", "Pessoas"); !errors.Is(err, ErrFolderRenameUnsupported) {
		t.Fatalf("older server: %v", err)
	}
	srv.FolderRename = func(from, to string) (int, string) {
		if to == "Aberta" {
			return 403, "folder_declassify"
		}
		return 200, ""
	}
	if err := c.RenameFolder(ctx, "v", "/RH/", "Pessoas"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	err := c.RenameFolder(ctx, "v", "RH", "Aberta")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 403 || ae.Code != "folder_declassify" {
		t.Fatalf("declassify: %v", err)
	}
	if got := srv.Renames(); len(got) != 2 || got[0] != [2]string{"RH", "Pessoas"} {
		t.Fatalf("renames %v", got)
	}
}

// A server that has the folders routes answers not_found when nothing
// moved: that is an answer, never the older-server fallback; the 409 /
// 422 refusals keep their codes.
func TestRenameFolderCodes(t *testing.T) {
	srv := fakeserver.New("v", "v")
	defer srv.Close()
	codes := map[string]int{"Nada": 404, "Anexos": 409, "Regra": 409, "Muda": 409, "Ruim": 422}
	names := map[string]string{"Nada": "not_found", "Anexos": "folder_has_files", "Regra": "rule_exists", "Muda": "conflict", "Ruim": "invalid_folder"}
	srv.FolderRename = func(from, to string) (int, string) { return codes[from], names[from] }
	c, _ := NewClient(srv.URL)
	c.SetToken("tok")
	for from, code := range names {
		err := c.RenameFolder(context.Background(), "v", from, "X")
		var ae *APIError
		if errors.Is(err, ErrFolderRenameUnsupported) || !errors.As(err, &ae) || ae.Code != code || ae.Status != codes[from] {
			t.Errorf("%s: %v, want %s", from, err, code)
		}
	}
}
