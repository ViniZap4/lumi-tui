package image

import (
	"reflect"
	"testing"
)

func TestParseSize(t *testing.T) {
	ok := map[string]string{"400": "400", "640x360": "640x360", "100%x800": "100%x800", "50%": "50%", " 30 ": "30",
		"0400": "400", "150%": "100%", "99999999999999999999x123456": "10000x10000", "0x300": "-x300", "0": "-"}
	for in, want := range ok {
		s, good := ParseSize(in)
		if !good {
			t.Fatalf("%q not a size", in)
		}
		got := "-"
		if s.Width != nil {
			got = s.Width.String()
		}
		if s.Height != nil {
			got += "x" + s.Height.String()
		}
		if got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "x", "400px", "-4", "4x", "x4", "1x2x3", "foto", "4.5", "400X300"} {
		if _, good := ParseSize(bad); good {
			t.Errorf("%q parsed as a size", bad)
		}
	}
}

// Block-embed cases of spec/vectors/lfm/embeds-size.json (LFM 1.1,
// SPEC-LFM §3.14) on the TUI's embed parser.
func TestEmbedsSizeVectors(t *testing.T) {
	type vec struct {
		id, md string
		kind   Kind
		alt    string
		w, h   *Length
		align  string
	}
	cases := []vec{
		{"es-wiki-width", `![[foto.png|400]]`, KindImage, "foto.png", &Length{400, false}, nil, ""},
		{"es-wiki-width-center", `![[foto.png|400|center]]`, KindImage, "foto.png", &Length{400, false}, nil, "center"},
		{"es-wiki-align-first", `![[foto.png|center|400]]`, KindImage, "foto.png", &Length{400, false}, nil, "center"},
		{"es-wiki-only-align", `![[foto.png|right]]`, KindImage, "foto.png", nil, nil, "right"},
		{"es-wiki-left-kept", `![[foto.png|left]]`, KindImage, "foto.png", nil, nil, "left"},
		{"es-wiki-alias-size", `![[foto.png|praia|400]]`, KindImage, "praia", &Length{400, false}, nil, ""},
		{"es-wiki-size-middle", `![[foto.png|400|praia]]`, KindImage, "400|praia", nil, nil, ""},
		{"es-wiki-double-size", `![[foto.png|300|400]]`, KindImage, "300", &Length{400, false}, nil, ""},
		{"es-wiki-two-aligns", `![[foto.png|left|right]]`, KindImage, "left", nil, nil, "right"},
		{"es-wiki-align-case", `![[foto.png|CENTER]]`, KindImage, "foto.png", nil, nil, "center"},
		{"es-wiki-spaces", `![[foto.png| 400 | center ]]`, KindImage, "foto.png", &Length{400, false}, nil, "center"},
		{"es-wiki-upper-ext", `![[FOTO.PNG|200]]`, KindImage, "FOTO.PNG", &Length{200, false}, nil, ""},
		{"es-wiki-video", `![[aula.mp4|640x360|left]]`, KindVideo, "aula.mp4", &Length{640, false}, &Length{360, false}, "left"},
		{"es-wiki-video-plain", `![[aula.webm]]`, KindVideo, "aula.webm", nil, nil, ""},
		{"es-wiki-audio", `![[podcast.mp3|300x50|right]]`, KindAudio, "podcast.mp3", &Length{300, false}, nil, "right"},
		{"es-wiki-pdf-percent", `![[manual.pdf|100%x800]]`, KindPDF, "manual.pdf", &Length{100, true}, &Length{800, false}, ""},
		{"es-wiki-pdf-page", `![[manual.pdf#page=3|80%]]`, KindPDF, "manual.pdf", &Length{80, true}, nil, ""},
		{"es-wiki-encoded", `![[foto da praia.jpg|praia|50%]]`, KindImage, "praia", &Length{50, true}, nil, ""},
		{"es-note-size", `![[Plano|50%|center]]`, KindNote, "", &Length{50, true}, nil, "center"},
		{"es-note-heading-alias", `![[Plano#Riscos|riscos|400]]`, KindNote, "riscos", &Length{400, false}, nil, ""},
		{"es-zero", `![[foto.png|0]]`, KindImage, "foto.png", nil, nil, ""},
		{"es-zero-width", `![[foto.png|0x300]]`, KindImage, "foto.png", nil, &Length{300, false}, ""},
		{"es-zero-percent", `![[foto.png|0%]]`, KindImage, "foto.png", nil, nil, ""},
		{"es-leading-zero", `![[foto.png|0400]]`, KindImage, "foto.png", &Length{400, false}, nil, ""},
		{"es-not-size-abc", `![[foto.png|abc]]`, KindImage, "abc", nil, nil, ""},
		{"es-not-size-trailing-x", `![[foto.png|400x]]`, KindImage, "400x", nil, nil, ""},
		{"es-not-size-leading-x", `![[foto.png|x300]]`, KindImage, "x300", nil, nil, ""},
		{"es-not-size-px", `![[foto.png|400px]]`, KindImage, "400px", nil, nil, ""},
		{"es-not-size-upper-x", `![[foto.png|400X300]]`, KindImage, "400X300", nil, nil, ""},
		{"es-clamp-px", `![[foto.png|99999999999999999999x123456]]`, KindImage, "foto.png", &Length{10000, false}, &Length{10000, false}, ""},
		{"es-clamp-percent", `![[foto.png|150%]]`, KindImage, "foto.png", &Length{100, true}, nil, ""},
		{"es-escaped-pipe-alias", `![[foto.png|a\|b|400]]`, KindImage, "a|b", &Length{400, false}, nil, ""},
		{"es-escaped-pipe-not-param", `![[foto.png|a\|400]]`, KindImage, "a|400", nil, nil, ""},
		{"es-md-size-align", `![Diagrama|600|right](https://exemplo.com/d.png)`, KindImage, "Diagrama", &Length{600, false}, nil, "right"},
		{"es-md-empty-alt", `![|400](a.png)`, KindImage, "", &Length{400, false}, nil, ""},
		{"es-md-title", `![a|300](a.png "Legenda")`, KindImage, "a", &Length{300, false}, nil, ""},
		{"es-md-alt-pipe", `![a|b](x.png)`, KindImage, "a|b", nil, nil, ""},
		{"es-md-escaped-pipe", `![a\|400](x.png)`, KindImage, "a|400", nil, nil, ""},
		{"es-md-youtube", `![|560|center](https://youtu.be/abc123)`, KindYouTube, "", &Length{560, false}, nil, "center"},
		{"es-md-vimeo", `![v|640x360](https://vimeo.com/76979871)`, KindVimeo, "", &Length{640, false}, &Length{360, false}, ""},
		{"es-md-video", `![aula|720](aula.mp4)`, KindVideo, "aula", &Length{720, false}, nil, ""},
		{"es-md-audio", `![](som.ogg)`, KindAudio, "", nil, nil, ""},
		{"es-md-pdf-url", `![manual|100%x800](https://exemplo.com/m.pdf?x=1)`, KindPDF, "manual", &Length{100, true}, &Length{800, false}, ""},
	}
	for _, c := range cases {
		e, ok := ParseEmbed(c.md)
		if !ok {
			t.Errorf("%s: not a block embed", c.id)
			continue
		}
		var w, h *Length
		if e.Size != nil {
			w, h = e.Size.Width, e.Size.Height
		}
		if e.Kind != c.kind || e.Align != c.align || !reflect.DeepEqual(w, c.w) || !reflect.DeepEqual(h, c.h) {
			t.Errorf("%s: kind %s align %q w %v h %v", c.id, e.Kind, e.Align, w, h)
		}
		switch {
		case c.kind == KindYouTube || c.kind == KindVimeo:
		case c.kind == KindNote || c.alt == "":
			if e.Label != c.alt {
				t.Errorf("%s: label %q, want %q", c.id, e.Label, c.alt)
			}
		case e.Name() != c.alt:
			t.Errorf("%s: name %q, want %q", c.id, e.Name(), c.alt)
		}
	}
}

func TestParseEmbed(t *testing.T) {
	cases := []struct {
		line, caption string
		kind          Kind
		align         string
	}{
		{"![[foto.png|400|center]]", "▣ foto.png · 400px · centro", KindImage, "center"},
		{"![[aula.mp4|640x360|left]]", "▶ aula.mp4 · 640px × 360px · esquerda", KindVideo, "left"},
		{"![[manual.pdf|100%x800]]", "▤ manual.pdf · 100% × 800px", KindPDF, ""},
		{"![Diagrama|600|right](https://exemplo.com/d.png)", "▣ Diagrama · 600px · direita", KindImage, "right"},
		{"![|560|center](https://youtu.be/abc123)", "▶ youtube abc123 · 560px · centro", KindYouTube, "center"},
		{"![[som.mp3]]", "♪ som.mp3", KindAudio, ""},
		{"![[foto.png|Minha foto|300]]", "▣ Minha foto · 300px", KindImage, ""},
		{"![[foto.png|right|Minha foto|outra]]", "▣ right|Minha foto|outra", KindImage, ""},
		{"![[foto.png|0x300|left]]", "▣ foto.png · auto × 300px · esquerda", KindImage, "left"},
		{"![[Plano|400]]", "↪ Plano · 400px", KindNote, ""},
		{"  ![Gato](img/gato%20preto.jpg)  ", "▣ Gato", KindImage, ""},
		{"![](img/gato%20preto.jpg)", "▣ gato preto.jpg", KindImage, ""},
		{"![v](https://vimeo.com/76979871)", "▶ v", KindVimeo, ""},
	}
	for _, c := range cases {
		e, ok := ParseEmbed(c.line)
		if !ok {
			t.Fatalf("%q: not an embed", c.line)
		}
		if e.Kind != c.kind || e.Align != c.align || e.Caption() != c.caption {
			t.Errorf("%q → kind %s align %q caption %q", c.line, e.Kind, e.Align, e.Caption())
		}
	}
	for _, not := range []string{"texto ![[foto.png]]", "![[foto.png]] fim", "![[]]", "[[nota]]", "![a](b) ![c](d)", "plain"} {
		if _, ok := ParseEmbed(not); ok {
			t.Errorf("%q parsed as a block embed", not)
		}
	}
}

func TestEmbedCellsAndOffset(t *testing.T) {
	if got := (Length{Value: 400}).Cells(80); got != 50 {
		t.Errorf("400px → %d cells", got)
	}
	if got := (Length{Value: 4000}).Cells(80); got != 80 {
		t.Errorf("clamped to the measure: %d", got)
	}
	if got := (Length{Value: 50, Percent: true}).Cells(80); got != 40 {
		t.Errorf("50%% → %d", got)
	}
	if got := (Length{Value: 360}).Rows(80); got != 23 {
		t.Errorf("360px → %d rows", got)
	}
	sized := Embed{Size: &Size{Width: &Length{Value: 400}}}
	for align, want := range map[string]int{"left": 0, "center": 15, "right": 30, "": 15} {
		e := sized
		e.Align = align
		if got := e.Offset(50, 80); got != want {
			t.Errorf("align %q → offset %d, want %d", align, got, want)
		}
	}
	if got := (Embed{}).Offset(20, 80); got != 0 {
		t.Errorf("unsized, unaligned → %d", got)
	}
	if got := (Embed{Align: "right"}).Offset(100, 80); got != 0 {
		t.Errorf("wider than the measure → %d", got)
	}
}
