package transclude

import "testing"

const doc = `# Nota

Intro.

## Ação Rápida

Texto da ação.

### Detalhe

Mais.

## Outra

` + "```" + `
# not a heading ^nope
` + "```" + `

Um parágrafo
em duas linhas ^para

- item um
- item dois ^li
  - filho
    continuação
- item três

> citação
> segunda ^q

| a | b |
|---|---|
| 1 | 2 |

^tab

fim`

func TestFragment(t *testing.T) {
	sec := "## Ação Rápida\n\nTexto da ação.\n\n### Detalhe\n\nMais."
	cases := []struct {
		sub, want string
		ok        bool
	}{
		{"Ação Rápida", sec, true},
		{"ação rápida", sec, true},
		{"acao rapida", sec, true},
		{"ação-rápida", sec, true},
		{"acao-rapida", sec, true},
		{"#Ação Rápida", sec, true},
		{"Detalhe", "### Detalhe\n\nMais.", true},
		{"Ação Rápida#Detalhe", "### Detalhe\n\nMais.", true},
		{"Outra#Detalhe", "", false},
		{"not a heading", "", false},
		{"^para", "Um parágrafo\nem duas linhas ^para", true},
		{"^li", "- item dois ^li\n  - filho\n    continuação", true},
		{"^q", "> citação\n> segunda ^q", true},
		{"^tab", "| a | b |\n|---|---|\n| 1 | 2 |", true},
		{"^nope", "", false},
		{"Nada", "", false},
		{"", doc, true},
	}
	for _, c := range cases {
		got, ok := Fragment(doc, c.sub)
		if ok != c.ok || got != c.want {
			t.Errorf("%q: got %q %v, want %q %v", c.sub, got, ok, c.want, c.ok)
		}
	}
}

func TestLocate(t *testing.T) {
	for sub, want := range map[string]int{"Nota": 0, "Detalhe": 8, "^para": 18, "^li": 22, "^tab": 30} {
		if got, ok := Locate(doc, sub); !ok || got != want {
			t.Errorf("Locate(%q) = %d %v, want %d", sub, got, ok, want)
		}
	}
}

func TestSplitAndMarkers(t *testing.T) {
	if n, s := SplitTarget("nota#A#B"); n != "nota" || s != "A#B" {
		t.Errorf("split %q %q", n, s)
	}
	if n, s := SplitTarget("#^id"); n != "" || s != "^id" {
		t.Errorf("split %q %q", n, s)
	}
	if StripBlockID("texto ^ab-1") != "texto" || StripBlockID("sem") != "sem" || StripBlockID("a^x") != "a^x" || !IsBlockIDLine(" ^x ") {
		t.Error("block id helpers")
	}
}
