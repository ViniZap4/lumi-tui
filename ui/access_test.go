package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/feed"
)

// SPEC-PARTE2 §2.2 table: the first match wins.
func TestAccessOf(t *testing.T) {
	for _, c := range []struct {
		bound, known, canEdit, mirror bool
		role                          string
		want                          accessLevel
	}{
		{false, true, false, true, "Viewer", accessFull},
		{true, true, true, true, "Admin", accessMirror},
		{true, false, false, true, "", accessMirror},
		{true, false, false, false, "", accessFull},
		{true, true, false, false, "Commenter", accessComments},
		{true, true, false, false, "Viewer", accessRead},
		{true, true, false, false, "Leitor externo", accessRead},
		{true, true, true, false, "Admin", accessFull},
		{true, true, true, false, "Editor", accessEdit},
		{true, true, true, false, "Revisora", accessEdit},
	} {
		if got := accessOf(c.bound, c.known, c.canEdit, c.mirror, c.role); got != c.want {
			t.Errorf("%+v: %v, want %v", c, got, c.want)
		}
	}
}

func accessModel(t *testing.T, active string) Model {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "l", Name: "Diário", Kind: books.KindLocal, Path: t.TempDir()})
	srv := "https://lumi.a.dev"
	for _, b := range []struct{ id, name string }{{"v1", "Leitura"}, {"v2", "Espelho"}, {"v3", "Comentar"}, {"v4", "Editar"}, {"v5", "Gerir"}} {
		reg.Add(books.Book{ID: b.id, Name: b.name, Kind: books.KindBound, ServerURL: srv, Account: "ana", VaultID: b.id, Path: t.TempDir()})
	}
	st := &books.Store{Path: filepath.Join(t.TempDir(), "books.yaml"), Registry: reg}
	mgr := feed.NewManager(st, nil)
	f, tr := false, true
	mgr.NoteAccess([]books.Listing{{ServerURL: srv, Account: "ana", Vaults: []books.RemoteVault{
		{VaultID: "v1", Role: "Viewer", CanEdit: &f},
		{VaultID: "v2", Role: "Viewer", CanEdit: &f, Mirror: true},
		{VaultID: "v3", Role: "Commenter", CanEdit: &f},
		{VaultID: "v4", Role: "Editor", CanEdit: &tr},
		{VaultID: "v5", Role: "Admin", CanEdit: &tr},
	}}})
	root := reg.Get(active).AbsPath()
	m := NewStartModel(root).WithBooks(mgr, active)
	m.width, m.height = 100, 30
	return m
}

func startLine(t *testing.T, v, name string) string {
	t.Helper()
	for _, l := range strings.Split(v, "\n") {
		if strings.Contains(l, " "+name+" ") {
			return l
		}
	}
	t.Fatalf("no row %q:\n%s", name, v)
	return ""
}

// J / K on an Início book row reorder it within its account (its g<n>);
// the list stays in last-opened order.
func TestInicioReorderWithinAccount(t *testing.T) {
	m := newShelfModel(t)
	m = keys(t, m, "g", "b", "j") // Trabalho (ana@lumi.a.dev), registry 2nd
	ids := func() string {
		var out []string
		for _, b := range m.bookMgr.Registry() {
			out = append(out, b.ID)
		}
		return strings.Join(out, ",")
	}
	m = keys(t, m, "J")
	if got := ids(); got != "l1,r3,r2,r1,r4" {
		t.Fatalf("J swaps with the next book of the same account: %s", got)
	}
	if b, _ := m.startCursorBook(); b.ID != "r1" {
		t.Fatalf("cursor follows the book: %s", b.ID)
	}
	m = keys(t, m, "J") // no later book of that account: nothing
	if got := ids(); got != "l1,r3,r2,r1,r4" {
		t.Fatalf("J at the account's end: %s", got)
	}
	m = keys(t, m, "K")
	if got := ids(); got != "l1,r1,r2,r3,r4" {
		t.Fatalf("K: %s", got)
	}
}

// LUMI-165: the Início rows say the access level and show the seal; the
// chip shows the seal; m shows "Acesso: <level> (<role>)".
func TestInicioAccessLevelsAndSeal(t *testing.T) {
	m := accessModel(t, "v1")
	v := stripAnsi(m.View())
	for name, want := range map[string]string{"Leitura": "RO", "Espelho": "RO espelho", "Comentar": "RO comentários", "Editar": "edição"} {
		if l := startLine(t, v, name); !strings.Contains(l, want) {
			t.Errorf("%s row %q, want %q", name, l, want)
		}
	}
	for _, name := range []string{"Gerir", "Diário"} {
		if l := startLine(t, v, name); strings.Contains(l, " RO") || strings.Contains(l, "edição") {
			t.Errorf("full access says nothing: %q", l)
		}
	}
	if l := startLine(t, v, "Leitura"); strings.Contains(l, "Somente leitura") {
		t.Errorf("the seal says read-only, not the state badge: %q", l)
	}
	if chip := strings.Split(v, "\n")[0]; !strings.Contains(chip, "RO") {
		t.Errorf("chip without the seal: %q", chip)
	}
	// the row menu's read-only access line
	m = keys(t, m, "g", "b", "m")
	if m.popup == nil || m.popup.note != "Acesso: leitura (Viewer)" {
		t.Fatalf("menu note %+v", m.popup)
	}
	if v := stripAnsi(m.View()); !strings.Contains(v, "Acesso: leitura (Viewer)") {
		t.Fatalf("menu:\n%s", v)
	}
	// Nerd icons: the fa-lock glyph, never an emoji; ASCII: RO
	m = accessModel(t, "l")
	setIcons(config.IconsNerd)
	defer setIcons(config.IconsAuto)
	if l := startLine(t, stripAnsi(m.View()), "Espelho"); !strings.Contains(l, "\uf023 espelho") || strings.Contains(l, "🔒") {
		t.Errorf("nerd seal: %q", l)
	}
	setIcons(config.IconsASCII)
	if l := startLine(t, stripAnsi(m.View()), "Espelho"); !strings.Contains(l, "RO espelho") {
		t.Errorf("ascii seal: %q", l)
	}
	if chip := strings.Split(stripAnsi(m.View()), "\n")[0]; strings.Contains(chip, "RO") {
		t.Errorf("a local book's chip has no seal: %q", chip)
	}
}
