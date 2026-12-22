//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// S2: the lock is held until config.yaml is written too, so another
// client's change cannot fall between the two files.
func TestSaveHoldsTheLockUntilConfigYamlIsWritten(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	c := Load()
	c.Zen = true
	// writing to a pipe waits for a reader: Save stops between the files
	if err := syscall.Mkfifo(legacy, 0o600); err != nil {
		t.Skip(err)
	}
	saved := make(chan error, 1)
	go func() { saved <- c.Save() }()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if b, _ := os.ReadFile(p); strings.Contains(string(b), "appearance.zen: true") {
			break
		}
		if time.Now().After(end) {
			t.Fatal("settings.yaml is not written")
		}
	}
	time.Sleep(50 * time.Millisecond)
	free := func() bool {
		f, err := os.OpenFile(p+".lock", os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
	}
	between := free()
	if !strings.Contains(readFile(t, legacy), "zen: true") {
		t.Error("config.yaml is not written")
	}
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if between {
		t.Error("the lock was free before config.yaml was written")
	}
	if !free() {
		t.Error("the lock stays taken")
	}
}
