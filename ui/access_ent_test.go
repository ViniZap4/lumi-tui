package ui

import (
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// SPEC-ENTERPRISE §6.6: the server's level wins over the role-name table
// (custom roles, group grants), and the row menu says where access came
// from.
func TestAccessFromEnterpriseLevel(t *testing.T) {
	bound := books.Book{ID: "b", Kind: books.KindBound, ServerURL: "https://s", Account: "ana", VaultID: "v"}
	cases := []struct {
		ent  books.Access
		want accessLevel
	}{
		{books.Access{Level: "admin"}, accessFull},
		{books.Access{Level: "edit"}, accessEdit},
		{books.Access{Level: "comment", ReadOnly: true}, accessComments},
		{books.Access{Level: "read", ReadOnly: true}, accessRead},
		{books.Access{Level: "read", Ceilings: []string{"mirror"}}, accessMirror},
	}
	for _, c := range cases {
		e := c.ent
		// Role says Admin and can_edit: the enterprise level still wins.
		v := feed.BookView{Book: bound, AccessKnown: true, CanEdit: true, Role: "Custom", Ent: &e}
		if got := accessOfView(v); got != c.want {
			t.Errorf("%+v: got %v want %v", c.ent, got, c.want)
		}
	}
	e := books.Access{Kind: "group", GroupName: "Engenharia", Level: "edit", Via: []string{"direct", "group:engenharia"}, Ceilings: []string{"archived"}}
	got := entDetail(feed.BookView{Book: bound, Ent: &e})
	if got != "grupo Engenharia · via direto, grupo engenharia · arquivado" {
		t.Fatalf("detail %q", got)
	}
	plain := books.Access{Kind: "standard", Level: "edit", Via: []string{"direct"}}
	if got := entDetail(feed.BookView{Book: bound, Ent: &plain}); got != "" {
		t.Fatalf("plain access says %q", got)
	}
}

// The notes the mirror left alone are named, and only a read-only book is
// called read-only.
func TestUnsentRowsNameTheNotes(t *testing.T) {
	dirty := []string{"a.md", "b.md", "c.md", "d.md"}
	for _, c := range []struct {
		v    feed.BookView
		want string
	}{
		{feed.BookView{AccessKnown: true, CanEdit: true, Dirty: dirty[:1]}, "1 nota(s) — ficaram como estão neste aparelho|a.md"},
		{feed.BookView{Dirty: dirty[:1]}, "1 nota(s) — ficaram como estão neste aparelho|a.md"},
		{feed.BookView{AccessKnown: true, Dirty: dirty}, "4 nota(s) — livro somente leitura|a.md|b.md|c.md|" + i18n.T(i18n.BookAndMore, 1)},
	} {
		if got := strings.Join(unsentRows(c.v), "|"); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
