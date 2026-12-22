//go:build !windows

package bookyaml

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hold takes the lock like another program: on its own descriptor.
func hold(t *testing.T, dir string) (release func()) {
	t.Helper()
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		t.Fatal("the lock is taken: ", err)
	}
	return func() { f.Close() }
}

func seq(n int) func(any) any { return func(any) any { return n } }

// While another program has the lock nothing is written; what it wrote is
// read after the lock is free.
func TestWaitsForTheLockAndReadsAfterIt(t *testing.T) {
	root := book(t, "issues:\n  seq: 1\n")
	dir := filepath.Dir(Path(root))
	release := hold(t, dir)
	start := time.Now()
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(5)); !errors.Is(err, ErrBusy) {
		t.Errorf("without the lock: %v", err)
	}
	if d := time.Since(start); d < WaitUI || d > WaitUI+time.Second {
		t.Errorf("waited %v", d)
	}
	if err := CanSetScalar(root, "issues", "seq", 5); err != nil {
		t.Errorf("the check only reads: %v", err)
	}
	seen := any(nil)
	done := make(chan error, 1)
	go func() {
		done <- SetScalar(root, "issues", "seq", WaitCommand, func(old any) any { seen = old; return 9 })
	}()
	time.Sleep(50 * time.Millisecond)
	put(t, root, "timezone: UTC\nissues:\n  seq: 8\n")
	release()
	if err := <-done; err != nil || seen != 8 || text(t, root) != "timezone: UTC\nissues:\n  seq: 9\n" {
		t.Errorf("%v, read %v\n%s", err, seen, text(t, root))
	}
	hold(t, dir)() // free again
}

// The lock is held from the read until the file is replaced, also for the
// first settings of a book, whose .lumi is made before.
func TestLockIsHeldUntilTheRename(t *testing.T) {
	t.Cleanup(func() { beforeReplace = func() {} })
	free := func(dir string) bool {
		f, err := os.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
	}
	for _, root := range []string{book(t, "issues:\n  seq: 1\n"), t.TempDir()} {
		dir := filepath.Dir(Path(root))
		looked := 0
		beforeReplace = func() {
			if looked++; free(dir) {
				t.Error("free before the rename")
			}
		}
		err := SetScalar(root, "issues", "seq", WaitUI, func(any) any {
			if _, err := os.Stat(dir); err == nil && free(dir) {
				t.Error("free while the file is read")
			}
			return 5
		})
		if err != nil || looked != 1 || !free(dir) {
			t.Errorf("%v, looked %d", err, looked)
		}
	}
}

// .lumi replaced while waiting: the lock of the old directory is none.
func TestLockOfAReplacedDirectoryIsTakenAgain(t *testing.T) {
	t.Cleanup(func() { flock = syscall.Flock })
	root := book(t, "issues:\n  seq: 1\n")
	dir := filepath.Dir(Path(root))
	n := 0
	flock = func(fd, how int) error {
		if n++; n == 1 {
			if err := os.Rename(dir, dir+".old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			put(t, root, "issues:\n  seq: 2\n")
		}
		return syscall.Flock(fd, how)
	}
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(5)); err != nil || n != 2 || text(t, root) != "issues:\n  seq: 5\n" {
		t.Errorf("%v after %d locks\n%s", err, n, text(t, root))
	}
}

// A disk without flock still works, on the comparison before the rename.
func TestDiskWithoutLocks(t *testing.T) {
	t.Cleanup(func() { flock, beforeReplace = syscall.Flock, func() {} })
	flock = func(int, int) error { return syscall.ENOTSUP }
	root := book(t, "issues:\n  seq: 1\n")
	n := 0
	beforeReplace = func() {
		if n++; n == 1 {
			put(t, root, "timezone: UTC\n")
		}
	}
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(5)); err != nil || text(t, root) != "timezone: UTC\nissues:\n  seq: 5\n" {
		t.Errorf("%v\n%s", err, text(t, root))
	}
}

// N1: the check also finds a .lumi where no file can be made, and leaves
// nothing behind.
func TestCheckNeedsAWritableDirectory(t *testing.T) {
	root := book(t, "timezone: UTC\n")
	dir := filepath.Dir(Path(root))
	if err := CanSetScalar(root, "issues", "seq", 5); err != nil {
		t.Fatal(err)
	}
	if l, _ := os.ReadDir(dir); len(l) != 1 {
		t.Errorf("left behind: %v", l)
	}
	t.Cleanup(func() { createTemp = os.CreateTemp })
	createTemp = func(string, string) (*os.File, error) { return nil, syscall.EACCES } // also as root
	if err := CanSetScalar(root, "issues", "seq", 5); !errors.Is(err, syscall.EACCES) {
		t.Errorf("the write would fail: %v", err)
	}
	// without .lumi it is the book's folder that has to take it
	bare := t.TempDir()
	createTemp = func(dir, name string) (*os.File, error) {
		if dir == bare {
			return nil, syscall.EACCES
		}
		return os.CreateTemp(dir, name)
	}
	if err := CanSetScalar(bare, "issues", "seq", 5); !errors.Is(err, syscall.EACCES) {
		t.Errorf("the folder would fail: %v", err)
	}
}

// Nothing to store: a book without .lumi does not get one.
func TestNoDirectoryForNothing(t *testing.T) {
	root := t.TempDir()
	_, err := EditList(root, "explorer", "folders", WaitUI, func([]any) ([]Edit, [][]KV, error) { return nil, nil, nil })
	if err == nil {
		err = CanSetScalar(root, "issues", "seq", 5)
	}
	if l, _ := os.ReadDir(root); err != nil || len(l) != 0 {
		t.Errorf("%v, %s", err, strings.TrimSpace(filepath.Join(root, ".lumi")))
	}
}

// .lumi gone for a moment (synced, replaced) is waited for within the same
// time; anything else in its place is an error and nothing is written.
func TestLockWaitsForADirectoryThatIsBeingReplaced(t *testing.T) {
	t.Cleanup(func() { flock = syscall.Flock })
	for _, back := range []bool{true, false} {
		root := book(t, "issues:\n  seq: 1\n")
		dir := filepath.Dir(Path(root))
		n := 0
		flock = func(fd, how int) error {
			if n++; n == 1 {
				if err := os.Rename(dir, dir+".old"); err != nil {
					t.Fatal(err)
				}
				if back {
					time.AfterFunc(50*time.Millisecond, func() { _ = os.Rename(dir+".old", dir) })
				}
			}
			return syscall.Flock(fd, how)
		}
		start := time.Now()
		err := SetScalar(root, "issues", "seq", WaitUI, seq(5))
		if back && (err != nil || text(t, root) != "issues:\n  seq: 5\n") {
			t.Errorf("back: %v", err)
		}
		if _, there := os.Stat(dir); !back && (!errors.Is(err, ErrBusy) || there == nil || time.Since(start) < WaitUI) {
			t.Errorf("gone: %v after %v", err, time.Since(start))
		}
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".lumi"), []byte("a file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(5)); !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("a file: %v", err)
	}
	// a pipe is not opened: that would wait for a writer
	_ = os.Remove(filepath.Join(root, ".lumi"))
	if err := syscall.Mkfifo(filepath.Join(root, ".lumi"), 0o644); err != nil {
		t.Skip(err)
	}
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(5)); !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("a pipe: %v", err)
	}
}

// A linked .lumi is locked at the directory it leads to.
func TestLinkedDirectoryIsLockedWhereItLeads(t *testing.T) {
	root := book(t, "issues:\n  seq: 1\n")
	link := t.TempDir()
	if err := os.Symlink(filepath.Dir(Path(root)), filepath.Join(link, ".lumi")); err != nil {
		t.Skip(err)
	}
	release := hold(t, filepath.Dir(Path(root)))
	if err := SetScalar(link, "issues", "seq", WaitUI, seq(5)); !errors.Is(err, ErrBusy) {
		t.Errorf("held there: %v", err)
	}
	release()
	if err := SetScalar(link, "issues", "seq", WaitUI, seq(5)); err != nil || text(t, root) != "issues:\n  seq: 5\n" {
		t.Errorf("%v\n%s", err, text(t, root))
	}
}

// One time for everything: tries that keep losing end with it too, and a
// file that appears meanwhile counts as another text.
func TestOneDeadlineForLockAndTries(t *testing.T) {
	t.Cleanup(func() { beforeReplace = func() {} })
	root := book(t, "issues:\n  seq: 1\n")
	n := 0
	beforeReplace = func() {
		n++
		time.Sleep(WaitUI * 3 / 4)
		put(t, root, "issues:\n  seq: "+strings.Repeat("1", n+1)+"\n")
	}
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(5)); !errors.Is(err, ErrBusy) || n > 2 {
		t.Errorf("%v after %d tries", err, n)
	}
	n, root = 0, t.TempDir()
	beforeReplace = func() {
		if n++; n == 1 {
			put(t, root, "timezone: UTC\n")
		}
	}
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(5)); err != nil || text(t, root) != "timezone: UTC\nissues:\n  seq: 5\n" {
		t.Errorf("appeared: %v\n%s", err, text(t, root))
	}
	beforeReplace = func() {
		if n++; n == 3 {
			_ = os.Remove(Path(root))
		}
	}
	if err := SetScalar(root, "issues", "seq", WaitUI, seq(6)); err != nil || text(t, root) != "issues:\n  seq: 6\n" {
		t.Errorf("vanished: %v\n%s", err, text(t, root))
	}
}

// An empty file that appears is another file too: its mode is kept.
func TestEmptyFileThatAppearsCounts(t *testing.T) {
	t.Cleanup(func() { beforeReplace = func() {} })
	root := t.TempDir()
	n := 0
	beforeReplace = func() {
		if n++; n == 1 {
			if err := os.WriteFile(Path(root), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	err := SetScalar(root, "issues", "seq", WaitUI, seq(5))
	if st, serr := os.Stat(Path(root)); err != nil || serr != nil || n != 2 || st.Mode().Perm() != 0o600 {
		t.Errorf("%v %v after %d tries", err, serr, n)
	}
}
