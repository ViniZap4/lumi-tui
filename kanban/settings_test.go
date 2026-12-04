package kanban

import (
	"strings"
	"testing"
)

const settingsOnly = "\n## Mercado\n\n- [ ] Café\n\n## No carrinho\n\n\n\n%% kanban:settings\n```\n{\"kanban-plugin\":\"board\",\"show-checkboxes\":true}\n```\n%%"

// A board body without frontmatter (an old mirror, a copied body) is
// still a board when it ends in the plugin's settings block naming a
// format — the Mac's Kanban.hasSettingsBlock rule.
func TestHasSettingsBlock(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{settingsOnly, true},
		{settingsOnly + "\n", true},
		{strings.Replace(settingsOnly, `"board"`, `"basic"`, 1), true},
		{strings.Replace(settingsOnly, `"board"`, `"lista"`, 1), false},
		{strings.Replace(settingsOnly, `"kanban-plugin":"board",`, "", 1), false},
		{"# Nota\n\nfala de `%% kanban:settings` no texto", false},
		{"# Nota\n\nsem quadro", false},
	}
	for i, c := range cases {
		if got := HasSettingsBlock(c.text); got != c.want {
			t.Errorf("case %d: HasSettingsBlock = %v, want %v", i, got, c.want)
		}
		if got := IsBoard(c.text); got != c.want {
			t.Errorf("case %d: IsBoard = %v, want %v", i, got, c.want)
		}
	}
	if b := Parse(settingsOnly); len(b.Columns) != 2 || !b.ShowCheckboxes {
		t.Fatalf("parse %+v", b)
	}
}
