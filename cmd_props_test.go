package main

import (
	"os"
	"path/filepath"
	"testing"
)

// localPropertiesSchema tells "the book has no schema" (empty, the view
// replaces what it had) from "the file cannot be read" (nil, the view
// keeps what it had).
func TestLocalPropertiesSchemaEmptyVsUnreadable(t *testing.T) {
	root := t.TempDir()
	if s := localPropertiesSchema(root); s == nil || len(s) != 0 {
		t.Fatalf("no book.yaml: %#v", s)
	}
	if err := os.MkdirAll(filepath.Dir(bookYAMLPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(s string) {
		if err := os.WriteFile(bookYAMLPath(root), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("projects:\n  model: 2\n")
	if s := localPropertiesSchema(root); s == nil || len(s) != 0 {
		t.Fatalf("no properties: %#v", s)
	}
	write("properties:\n  horas: number\n")
	if s := localPropertiesSchema(root); s["horas"] != "number" {
		t.Fatalf("schema: %#v", s)
	}
	write("properties: [\n")
	if s := localPropertiesSchema(root); s != nil {
		t.Fatalf("malformed: %#v", s)
	}
}
