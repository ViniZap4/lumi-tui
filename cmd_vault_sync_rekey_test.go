package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

// `lumi vault sync` after a re-key (SPEC-ENTERPRISE §8.7): the unsent
// local edit is pushed under the new id, the file's frontmatter takes the
// new id, and nothing is re-imported as a new note.
func TestVaultSyncFollowsRekey(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	srv := fakeserver.New("v1", "work")
	defer srv.Close()
	seedAccount(t, srv.URL)
	srv.AddNote("n1", "plan.md", "hello world")
	vaultDir := filepath.Join(tmp, "work")
	var stdout, stderr bytes.Buffer
	if code := runVaultCloneCmd([]string{srv.URL + "/work", vaultDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("clone: %d %s", code, stderr.String())
	}
	writeBody(t, filepath.Join(vaultDir, "plan.md"), "hello brave world")
	srv.RekeyNote("n1", "n01jf8x3", "")

	stdout.Reset()
	stderr.Reset()
	if code := runVaultSyncCmd([]string{srv.URL + "/work", vaultDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("sync: %d %s", code, stderr.String())
	}
	if got := srv.Text("n01jf8x3"); got != "hello brave world" {
		t.Fatalf("server text %q\n%s\n%s", got, stdout.String(), stderr.String())
	}
	if n := readBody(t, filepath.Join(vaultDir, "plan.md")); n.ID != "n01jf8x3" {
		t.Fatalf("file id %q", n.ID)
	}
	if imp := srv.ImportedPaths(); len(imp) != 0 {
		t.Fatalf("re-imported %v", imp)
	}
	if strings.Contains(stdout.String(), "conflict") || strings.Contains(stdout.String(), "conflito") {
		t.Fatalf("a re-key is not a conflict:\n%s", stdout.String())
	}
}
