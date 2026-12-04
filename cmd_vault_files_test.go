package main

import (
	"bytes"
	"github.com/vinizap/lumi/tui-client/i18n"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/internal/fakeserver"
)

// TestVaultCloneAndSyncFiles: clone downloads the book's attachments;
// sync uploads a new local image (create-only), pulls a server update,
// pushes a local edit, and a second sync transfers nothing.
func TestVaultCloneAndSyncFiles(t *testing.T) {
	withLang(t, i18n.En) // asserts the English copy
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, ".cache"))
	srv := fakeserver.New("v1", "work")
	defer srv.Close()
	seedAccount(t, srv.URL)
	srv.AddNote("n1", "home.md", "![[attachments/colado 2.png]]")
	srv.PutFile("attachments/colado 2.png", []byte("png-v1"))
	srv.PutFile("docs/manual.pdf", []byte("%PDF-1"))

	dir := filepath.Join(tmp, "work")
	var stdout, stderr bytes.Buffer
	if code := runVaultCloneCmd([]string{srv.URL + "/work", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("clone exit = %d, stderr = %s", code, stderr.String())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "attachments", "colado 2.png")); string(b) != "png-v1" {
		t.Fatalf("attachment not cloned: %q", b)
	}
	if !strings.Contains(stdout.String(), "Attachments: 2 downloaded") {
		t.Fatalf("clone summary: %s", stdout.String())
	}

	// Local: a new image and an edit; server: an update elsewhere.
	if err := os.WriteFile(filepath.Join(dir, "attachments", "nova.jpg"), []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "attachments", "colado 2.png"), []byte("png-v2-local"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv.PutFile("docs/manual.pdf", []byte("%PDF-2"))

	stdout.Reset()
	stderr.Reset()
	if code := runVaultSyncCmd([]string{srv.URL + "/work", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("sync exit = %d\nstdout %s\nstderr %s", code, stdout.String(), stderr.String())
	}
	if b, ok := srv.File("attachments/nova.jpg"); !ok || string(b) != "jpg" {
		t.Fatal("new local file not uploaded")
	}
	if b, _ := srv.File("attachments/colado 2.png"); string(b) != "png-v2-local" {
		t.Fatalf("local edit not pushed: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "docs", "manual.pdf")); string(b) != "%PDF-2" {
		t.Fatalf("server update not pulled: %q", b)
	}
	if !strings.Contains(stdout.String(), "Attachments: 1 downloaded, 2 uploaded, 0 errors.") {
		t.Fatalf("sync summary: %s", stdout.String())
	}
	// No sync state in the book folder.
	if _, err := os.Stat(filepath.Join(dir, ".lumi")); err == nil {
		t.Fatal("state written into the book folder")
	}

	n := len(srv.Uploads())
	stdout.Reset()
	stderr.Reset()
	if code := runVaultSyncCmd([]string{srv.URL + "/work", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("second sync exit = %d, stderr = %s", code, stderr.String())
	}
	if len(srv.Uploads()) != n || strings.Contains(stdout.String(), "Attachments:") {
		t.Fatalf("second sync not a no-op: %s", stdout.String())
	}

	// Deleted on the server: kept here, not re-uploaded.
	srv.DeleteFile("attachments/nova.jpg")
	stdout.Reset()
	if code := runVaultSyncCmd([]string{srv.URL + "/work", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("third sync exit = %d, stderr = %s", code, stderr.String())
	}
	if _, ok := srv.File("attachments/nova.jpg"); ok {
		t.Fatal("server delete resurrected")
	}
	if _, err := os.Stat(filepath.Join(dir, "attachments", "nova.jpg")); err != nil {
		t.Fatal("sync deleted a local file")
	}
}
