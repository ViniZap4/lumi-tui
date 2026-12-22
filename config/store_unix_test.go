//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// S2: the lock is held until config.yaml is written too, so another
// client's change cannot fall between the two files.
func TestSaveHoldsTheLockUntilConfigYamlIsWritten(t *testing.T) {
	d := cfgDir(t)
	p, legacy := filepath.Join(d, "settings.yaml"), filepath.Join(d, "config.yaml")
	free := func() bool {
		f, err := os.OpenFile(p+".lock", os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
	}
	looked := false
	t.Cleanup(func() { betweenFiles = func() {} })
	betweenFiles = func() {
		looked = true
		if !strings.Contains(readFile(t, p), "appearance.zen: true") {
			t.Error("settings.yaml is not written")
		}
		if _, err := os.Stat(legacy); err == nil {
			t.Error("config.yaml is written already")
		}
		if free() {
			t.Error("the lock is free before config.yaml is written")
		}
	}
	c := Load()
	c.Zen = true
	mustSave(t, c)
	if !looked || !strings.Contains(readFile(t, legacy), "zen: true") {
		t.Error("config.yaml is not written")
	}
	if !free() {
		t.Error("the lock stays taken")
	}
}
