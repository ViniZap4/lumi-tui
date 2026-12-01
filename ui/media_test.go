package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mediaSample = `# Mídia

Texto antes.

![[foto.png|400|center]]

![[aula.mp4|640x360|left]]

![[manual.pdf|100%x800]]

![Diagrama|200|right](https://exemplo.com/d.png)

![|560|center](https://youtu.be/abc123)

Um ![inline](x.png) fica no texto.

` + "```" + `
![[codigo.png|400|center]]
` + "```" + `
`

// Block embeds degrade to captions placed by their alignment.
func TestMediaCaptionsGolden(t *testing.T) {
	lines := renderBody(newProseCache(), mediaSample, "/book/nota.md", 60, false)
	golden(t, "media-60", strings.Join(lines, "\n"))
}

func TestMediaCaptionAlignment(t *testing.T) {
	lines := renderBody(newProseCache(), "![[foto.png|400|center]]\n\n![[foto.png|right]]\n\n![[foto.png|left]]", "/b/n.md", 60, false)
	var caps []string
	for _, l := range lines {
		if strings.Contains(stripAnsi(l), "▣") {
			caps = append(caps, strings.TrimRight(stripAnsi(l), " "))
		}
	}
	if len(caps) != 3 {
		t.Fatalf("captions %q", caps)
	}
	c := "▣ foto.png · 400px · centro"
	if want := strings.Repeat(" ", (60-len([]rune(c)))/2) + c; caps[0] != want {
		t.Errorf("centre: %q", caps[0])
	}
	r := "▣ foto.png · direita"
	if want := strings.Repeat(" ", 60-len([]rune(r))) + r; caps[1] != want {
		t.Errorf("right: %q", caps[1])
	}
	if caps[2] != "▣ foto.png · esquerda" {
		t.Errorf("left: %q", caps[2])
	}
}

func TestMediaPlaceholdersSkipFencesAndInline(t *testing.T) {
	md, blocks := mediaPlaceholders("a ![x](y.png) b\n```\n![[z.png]]\n```\n![[w.png|300]]", "/b/n.md", false)
	if len(blocks) != 1 || blocks[0].embed.Src != "w.png" {
		t.Fatalf("blocks %+v", blocks)
	}
	if !strings.Contains(md, "![[z.png]]") || !strings.Contains(md, "a ![x](y.png) b") || !strings.Contains(md, "LUMIIMG0X") {
		t.Fatalf("md %q", md)
	}
}

// With a text renderer, a sized local image is drawn at its width in
// cells (400 px ≈ 50 cols) and aligned within the measure.
func TestMediaImageSizedAndAligned(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "foto.png")
	if err := os.WriteFile(img, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	row := strings.Repeat("#", 40) // renderers keep the aspect: narrower than asked
	imageRenders.Store(img+"@50x0", []string{row, row})
	note := filepath.Join(dir, "nota.md")
	_, blocks := mediaPlaceholders("![[foto.png|400|right]]", note, true)
	if len(blocks) != 1 || blocks[0].path != img {
		t.Fatalf("blocks %+v", blocks)
	}
	out := expandImages([]string{"LUMIIMG0X"}, blocks, 80)
	if len(out) != 2 || out[0] != strings.Repeat(" ", 40)+row {
		t.Fatalf("%q", out)
	}
	blocks[0].embed.Align = "center"
	if out := expandImages([]string{"LUMIIMG0X"}, blocks, 80); out[0] != strings.Repeat(" ", 20)+row {
		t.Fatalf("centre %q", out)
	}
}
