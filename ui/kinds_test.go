package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A mirrored board without frontmatter opens as a board: its settings
// block is at the end of the file, past the 4 KB head kindOf reads.
func TestKindOfSettingsBlockInTail(t *testing.T) {
	dir := t.TempDir()
	settings := "\n\n%% kanban:settings\n```\n{\"kanban-plugin\":\"board\"}\n```\n%%\n"
	long := "## Ideias\n\n" + strings.Repeat("- [ ] um cartão com bastante texto para passar de 4 KB\n", 120) + settings
	short := "## Mercado\n\n- [ ] Café\n" + settings
	prose := "# Nota\n\n" + strings.Repeat("texto ", 1000)
	for name, c := range map[string]struct {
		text string
		want noteKind
	}{
		"long.md": {long, kindKanban}, "short.md": {short, kindKanban}, "prose.md": {prose, kindMarkdown},
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := kindOf(p); got != c.want {
			t.Errorf("%s: kindOf = %v, want %v", name, got, c.want)
		}
		if got := kindOfData(p, []byte(c.text)); got != c.want {
			t.Errorf("%s: kindOfData = %v, want %v", name, got, c.want)
		}
	}
}
