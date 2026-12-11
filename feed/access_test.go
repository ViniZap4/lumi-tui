package feed

import (
	"path/filepath"
	"testing"

	"github.com/vinizap/lumi/tui-client/books"
)

// SPEC-PARTE2 §2.2: the listing's mirror flag always lands on the view;
// its role / can_edit only until the live feed (or a first listing) has
// spoken.
func TestNoteAccessFromListings(t *testing.T) {
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b", Name: "B", Kind: books.KindBound, ServerURL: "https://s", Account: "ana", VaultID: "v"})
	reg.Add(books.Book{ID: "o", Name: "O", Kind: books.KindBound, ServerURL: "https://other", Account: "ana", VaultID: "v2"})
	m := NewManager(&books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}, nil)
	if v, _ := m.View("b"); v.AccessKnown || v.Mirror {
		t.Fatal("nothing known before the server speaks")
	}
	f, tr := false, true
	m.NoteAccess([]books.Listing{{ServerURL: "https://s/", Account: "ANA", Vaults: []books.RemoteVault{
		{VaultID: "v", Role: "Viewer", CanEdit: &f},
		{VaultID: "v2", Role: "Admin", CanEdit: &tr}, // another server's account: not this book
	}}})
	v, _ := m.View("b")
	if !v.AccessKnown || v.CanEdit || v.Role != "Viewer" || v.Mirror {
		t.Fatalf("after the listing: %+v", v)
	}
	if o, _ := m.View("o"); o.AccessKnown {
		t.Fatal("a vault listed by another server's account is not this book")
	}
	m.NoteAccess([]books.Listing{{ServerURL: "https://s", Account: "ana", Vaults: []books.RemoteVault{
		{VaultID: "v", Role: "Editor", CanEdit: &tr, Mirror: true},
	}}})
	v, _ = m.View("b")
	if v.Role != "Viewer" || !v.Mirror {
		t.Fatalf("known access stays (the feed is live), the mirror flag follows: %+v", v)
	}
}
