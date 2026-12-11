package ui

import (
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/books"
)

// spec/vectors/home/books-order.cases.json (SPEC-PARTE2 §2.1, LUMI-292):
// Início lists the manual order grouped by account, and J/K move a book
// within its account group; never by last opened.
func TestHomeBooksOrderVectors(t *testing.T) {
	var file struct {
		Cases []struct {
			ID    string `json:"id"`
			Books []struct {
				ID      string `json:"id"`
				Account string `json:"account"`
				Sort    int    `json:"sort"`
			} `json:"books"`
			Filtering bool `json:"filtering"`
			Move      *struct {
				ID  string `json:"id"`
				Dir string `json:"dir"`
			} `json:"move"`
			Expect struct {
				Order []string `json:"order"`
				Moved *bool    `json:"moved"`
			} `json:"expect"`
		} `json:"cases"`
	}
	specVectorJSON(t, "home/books-order.cases.json", &file)
	for _, c := range file.Cases {
		t.Run(c.ID, func(t *testing.T) {
			var reg []books.Book
			for _, b := range c.Books {
				bk := books.Book{ID: b.ID, Name: b.ID, Sort: b.Sort, Kind: books.KindLocal}
				if user, host, ok := strings.Cut(b.Account, "@"); ok {
					bk.Kind, bk.Account, bk.ServerURL = books.KindBound, user, "https://"+host
				}
				reg = append(reg, bk)
			}
			if c.Move != nil {
				d := 1
				if c.Move.Dir == "up" {
					d = -1
				}
				next := homeMoveOrder(reg, c.Move.ID, d, c.Filtering)
				if c.Expect.Moved != nil && (next != nil) != *c.Expect.Moved {
					t.Fatalf("moved = %v, want %v", next != nil, *c.Expect.Moved)
				}
				if next != nil {
					reg = next
				}
			}
			reg = homeManualOrder(reg)
			var got []string
			for _, ix := range shelfFlat(shelfGroups(reg)) {
				got = append(got, reg[ix].ID)
			}
			if strings.Join(got, ",") != strings.Join(c.Expect.Order, ",") {
				t.Fatalf("order = %v, want %v", got, c.Expect.Order)
			}
		})
	}
}
