//go:build !windows

package theme

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A pipe in the folder never blocks the start or the reload loop.
func TestPipeInTheFolderDoesNotHang(t *testing.T) {
	dir := home(t)
	put(t, "ok.yaml", file("Ok", "#ff7a6b"))
	p := filepath.Join(dir, "pipe.yaml")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan bool, 1)
	go func() {
		Resolve("dark", "ok", "")
		Refresh()
		_, err := ReadFile(p)
		done <- err != nil
	}()
	select {
	case refused := <-done:
		if !refused {
			t.Error("a pipe was read")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("hangs on a pipe")
	}
}
