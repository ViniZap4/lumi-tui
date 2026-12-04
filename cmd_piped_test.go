package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPipedPrintsPlainText(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.MkdirAll(filepath.Join(dir, ".lumi"), 0o755)
	note := "---\ntitle: Uma nota\n---\n\n# Uma nota\n\ncorpo\n"
	os.WriteFile(filepath.Join(dir, "a.md"), []byte(note), 0o644)
	os.WriteFile(filepath.Join(dir, "sub", "b.md"), []byte("# b\n"), 0o644)
	os.WriteFile(filepath.Join(dir, ".lumi", "x.md"), []byte("hidden"), 0o644)

	var out, errb bytes.Buffer
	if code := runPiped(dir, "", &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	got := out.String()
	if !strings.Contains(got, "a.md\tUma nota\n") || !strings.Contains(got, "sub/b.md\t") || strings.Contains(got, ".lumi") {
		t.Fatalf("listing:\n%s", got)
	}
	if strings.Contains(got, "\x1b") {
		t.Fatal("escape codes in piped output")
	}

	out.Reset()
	if code := runPiped(dir, filepath.Join(dir, "a.md"), &out, &errb); code != 0 || out.String() != note {
		t.Fatalf("note: exit %d, %q", code, out.String())
	}
}
