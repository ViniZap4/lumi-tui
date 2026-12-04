package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/theme"
)

// proseRich is the reader's reference note: everything the owner's
// "Formatação" note uses (headings, sized/aligned embeds, inline code in
// punctuation, bullets with bold labels, an aligned table) plus the rest
// of LFM.
const proseRich = `---
title: Formatação de mídia
tags: [docs, lfm]
---

# Mídia e anexos

Anexos vivem em ` + "`attachments/`" + ` ao lado das notas (veja o PDF ` + "`manual.pdf`" + ` (` + "`#page=1`" + `), ` + "`![[x]]`" + `, e o resto). Uma linha longa o bastante para quebrar com um ` + "`:imgalign left|center|right|none`" + ` no fim.
Uma quebra simples vira quebra de linha (LFM §3.1).

## Tamanho e alinhamento

![[foto.png|480|center]]

![[aula.mp4|640x360|left]]

![[manual.pdf#page=3|100%x800]]

![[podcast.mp3|right]]

- **Imagens:** ` + "`![[foto.png|400]]`" + ` define a largura em pixels; a altura segue a proporção da imagem, sem distorcer nada no caminho.
- **Vídeo:** ` + "`![[aula.mp4|640x360]]`" + ` desenha uma caixa; o vídeo cabe nela.
  - Aninhado: um item dentro de outro, com texto longo o bastante para quebrar a linha e mostrar o recuo.
    1. Numerado dentro do aninhado.
    2. Segundo.
- Link [externo](https://example.com/docs/guia) e [[Outra nota|um wikilink]], [[Nota#Seção]] e uma tag #projeto/lumi.

### Tabela alinhada

| Campo | Exemplo | Largura | Notas |
|:------|:-------:|--------:|-------|
| tamanho | ` + "`400`" + ` | 400px | Largura em pixels; a altura acompanha. |
| caixa | ` + "`640x360`" + ` | 640px | Vídeo e PDF cabem dentro da caixa, mantendo a proporção original. |
| alinhamento | ` + "`center`" + ` | — | ` + "`left`" + `, ` + "`center`" + ` ou ` + "`right`" + `. |

#### Ênfase

Texto **negrito**, *itálico*, ~~riscado~~, ==marcado== e <kbd>Ctrl</kbd>+<kbd>K</kbd>. Nota de rodapé.[^a] E outra.[^b]

Uma URL longa: https://example.com/um/caminho/muito/longo/que/nao/cabe/em/uma/linha/so/de/jeito/nenhum?com=parametros&e=mais

Largura: 日本語のテキストは二倍の幅で表示されます。絵文字も 🎉🚀 同じです。

##### Quinto nível

###### Sexto nível

## Tarefas

- [ ] escrever a especificação com um texto longo que quebra a linha para testar o recuo da tarefa
- [x] entregar o TUI
- [/] em andamento
- [-] cancelada
- [!] importante
- [x!] feita e importante

1. primeiro
2. segundo com **negrito**
10. décimo

> Uma citação simples, longa o bastante para quebrar a linha e mostrar a barra lateral continuando.
> — Alguém

> [!note]
> Uma nota.

> [!tip] Dica com **título**
> Corpo da dica.

> [!warning]+ Dobrável aberto
> Conteúdo visível.

> [!danger]- Dobrável fechado
> Conteúdo recolhido.

> [!question] Pergunta
> - item na callout
> - [ ] tarefa na callout

> [!success]
> > [!quote] Aninhada
> > Citação dentro de sucesso.

` + "```go" + `
func main() {
	fmt.Println("olá, mundo") // uma linha de código longa o bastante para quebrar dentro da caixa de código com certeza
}
` + "```" + `

` + "```" + `
sem linguagem
` + "```" + `

---

Fim.

[^a]: A primeira nota, com ` + "`código`" + `.
[^b]: A segunda.
`

// renderRichGolden renders proseRich under a profile/theme and records it.
func renderRichGolden(t *testing.T, name string, width int) string {
	t.Helper()
	lines := renderBody(newProseCache(), proseRich, "/book/nota.md", width, false)
	return strings.Join(lines, "\n")
}

func TestProseRichGolden(t *testing.T) {
	for _, w := range []int{80, 100, 160} {
		golden(t, fmt.Sprintf("prose-rich-%d", w), renderRichGolden(t, "", readerWidth(w)))
	}
	golden(t, "prose-rich-narrow-40", renderRichGolden(t, "", 40))
}

// TestProseRichANSI renders the sample with colours (dark, light,
// 16 colours and NO_COLOR) into testdata/ansi for a visual check with
// `cat` (LUMI_PROSE_DUMP=1 go test ./ui -run ProseRichANSI).
func TestProseRichANSI(t *testing.T) {
	if os.Getenv("LUMI_PROSE_DUMP") == "" {
		t.Skip("set LUMI_PROSE_DUMP=1 to write the ANSI renders")
	}
	cases := []struct {
		name  string
		prof  termenv.Profile
		mode  string
		noCol bool
	}{
		{"dark-truecolor", termenv.TrueColor, "dark", false},
		{"light-truecolor", termenv.TrueColor, "light", false},
		{"dark-256", termenv.ANSI256, "dark", false},
		{"dark-16", termenv.ANSI, "dark", false},
		{"nocolor", termenv.ANSI, "dark", true},
	}
	os.MkdirAll("testdata/ansi", 0o755)
	for _, c := range cases {
		if c.noCol {
			t.Setenv("NO_COLOR", "1")
		}
		lipgloss.SetColorProfile(c.prof)
		SetBackgroundMode(config.BackgroundAuto)
		theme.Resolve(c.mode, "tokyo-night", "catppuccin-latte")
		ApplyTheme()
		for _, w := range []int{80, 100} {
			out := renderRichGolden(t, "", readerWidth(w))
			os.WriteFile(fmt.Sprintf("testdata/ansi/prose-%s-%d.ans", c.name, w), []byte(out+"\n"), 0o644)
		}
		os.Unsetenv("NO_COLOR")
	}
	lipgloss.SetColorProfile(termenv.Ascii)
	theme.Resolve("dark", "tokyo-night", "catppuccin-latte")
	ApplyTheme()
}
