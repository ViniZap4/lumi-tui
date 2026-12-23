package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
)

// Piped output: `lumi` whose stdout is not a terminal (`lumi | grep x`,
// `lumi nota.md > copia.md`) prints plain text instead of drawing the
// interface into the pipe: the note's file as it is on disk, or one
// line per note of the book ("path<TAB>title", sorted by path). No
// escape codes, no alternate screen.

// stdoutIsTerminal is swapped by tests.
var stdoutIsTerminal = func() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

func runPiped(rootDir, note string, stdout, stderr io.Writer) int {
	if note != "" {
		f, err := os.Open(note)
		if err != nil {
			fmt.Fprintf(stderr, "lumi: %v\n", err)
			return 1
		}
		defer f.Close()
		if _, err := io.Copy(stdout, f); err != nil {
			fmt.Fprintf(stderr, "lumi: %v\n", err)
			return 1
		}
		return 0
	}
	err := filepath.WalkDir(rootDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != rootDir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || !filesystem.IsNoteFile(d.Name()) {
			return nil
		}
		rel, _ := filepath.Rel(rootDir, p)
		title := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		if n, _ := filesystem.ReadNote(p); n != nil && n.Title != "" {
			title = n.Title
		}
		_, werr := fmt.Fprintf(stdout, "%s\t%s\n", termsafe.Name(filepath.ToSlash(rel)), termsafe.Name(oneLine(title)))
		return werr
	})
	if err != nil {
		return 1 // the reader went away (a closed pipe): nothing to say
	}
	return 0
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
