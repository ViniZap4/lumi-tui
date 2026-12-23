package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

const short = 40 * time.Millisecond

func TestOneHolderAtATime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yaml.lock")
	free, err := Exclusive(path, short, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".excl"); err != nil { // the name lumi desktop looks for
		t.Fatal(err)
	}
	if _, err := Exclusive(path, short, time.Minute); !errors.Is(err, ErrHeld) {
		t.Fatalf("a second holder: %v", err)
	}
	free()
	again, err := Exclusive(path, short, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	again()
	if _, err := os.Stat(path + ".excl"); !os.IsNotExist(err) {
		t.Fatalf("left behind: %v", err)
	}
}

// The lock of a program that died is taken over, and that program does not
// free the new holder's if it was only slow.
func TestADeadHoldersLockIsTakenOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yaml.lock")
	dead, err := Exclusive(path, short, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path+".excl", old, old); err != nil {
		t.Fatal(err)
	}
	mine, err := Exclusive(path, short, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	dead()
	if _, err := Exclusive(path, short, time.Minute); !errors.Is(err, ErrHeld) {
		t.Fatalf("freed by the one before: %v", err)
	}
	mine()
}

// Two wait for the lock of a program that died. The second one saw the old lock
// and is late: the first one's new lock stays, and only the first has it.
func TestTwoWaitersDoNotBothTakeADeadLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yaml.lock")
	if err := os.WriteFile(path+".excl", []byte("dead"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path+".excl", old, old); err != nil {
		t.Fatal(err)
	}
	var first func()
	beforeRename = func() {
		beforeRename = func() {}
		var err error
		if first, err = Exclusive(path, short, time.Minute); err != nil {
			t.Error(err)
		}
	}
	defer func() { beforeRename = func() {} }()
	if _, err := Exclusive(path, short, time.Minute); !errors.Is(err, ErrHeld) {
		t.Fatalf("two holders: %v", err)
	}
	first()
	if left, _ := filepath.Glob(path + "*"); len(left) != 0 {
		t.Fatalf("left behind, so not the first one's: %v", left)
	}
}

// Read, change and write by several at once: no change is lost.
func TestTheLockKeepsEveryChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "n")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				free, err := Exclusive(path+".lock", time.Minute, time.Minute)
				if err != nil {
					t.Error(err)
					return
				}
				data, _ := os.ReadFile(path)
				_ = os.WriteFile(path, append(data, 'x'), 0o600)
				free()
			}
		}()
	}
	wg.Wait()
	if data, _ := os.ReadFile(path); len(data) != 20 {
		t.Fatalf("%d of 20 changes", len(data))
	}
}
