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

// Block embeds degrade to chips at the margin.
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
	// chips start at the margin; the alignment is told in the meta
	want := []string{"▣ foto.png  imagem · 400px · centro", "▣ foto.png  imagem · direita", "▣ foto.png  imagem · esquerda"}
	for i, w := range want {
		if caps[i] != w {
			t.Errorf("chip %d: %q, want %q", i, caps[i], w)
		}
	}
}

func TestMediaPlaceholdersSkipFencesAndInline(t *testing.T) {
	md, blocks := mediaPlaceholders("a ![x](y.png) b\n```\n![[z.png]]\n```\n![[w.png|300]]", "", "/b/n.md", false)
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
	_, blocks := mediaPlaceholders("![[foto.png|400|right]]", dir, note, true)
	if len(blocks) != 1 || blocks[0].path != img {
		t.Fatalf("blocks %+v", blocks)
	}
	out := expandImages(palette(), []string{"LUMIIMG0X"}, blocks, 80)
	if len(out) != 2 || out[0] != strings.Repeat(" ", 40)+row {
		t.Fatalf("%q", out)
	}
	blocks[0].embed.Align = "center"
	if out := expandImages(palette(), []string{"LUMIIMG0X"}, blocks, 80); out[0] != strings.Repeat(" ", 20)+row {
		t.Fatalf("centre %q", out)
	}
}

// Embeds resolve like the shared link resolver (SPEC-LFM §3.7): a note
// in a subfolder finds `![[attachments/x.png]]` from the book root and
// `![[x.png]]` by its unique suffix; markdown embeds are exact.
func TestEmbedResolvesFromTheBookRoot(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "attachments"))
	mustMkdir(t, filepath.Join(root, "Formatação", "deep"))
	img := filepath.Join(root, "attachments", "x.png")
	mustWrite(t, img, "png")
	mustWrite(t, filepath.Join(root, "Formatação", "local.png"), "png")
	note := filepath.Join(root, "Formatação", "Alinhamento e mídia.md")
	cases := []struct {
		src  string
		wiki bool
		want string
	}{
		{"attachments/x.png", true, img},                                    // book root
		{"x.png|480|center", true, img},                                     // unique suffix
		{"ATTACHMENTS/X.png", true, img},                                    // ignoring case
		{"local.png", true, filepath.Join(root, "Formatação", "local.png")}, // note folder first
		{"../attachments/x.png", false, img},                                // markdown: relative
		{"/attachments/x.png", false, img},                                  // markdown: book root
		{"x.png", false, ""},                                                // markdown: exact, no search
		{"../../outside.png", true, ""},                                     // never outside the book
		{"https://example.com/x.png", false, ""},
	}
	for _, c := range cases {
		if got := resolveEmbedFile(root, note, c.src, c.wiki); !samePath(got, c.want) {
			t.Errorf("%q (wiki %v) → %q, want %q", c.src, c.wiki, got, c.want)
		}
	}
	_, blocks := mediaPlaceholders("![[attachments/x.png|400]]", root, note, true)
	if len(blocks) != 1 || blocks[0].path != img {
		t.Fatalf("blocks %+v", blocks)
	}
}

// samePath: both empty, or the same file (case-insensitive file systems
// hand back the case as written).
func samePath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}
