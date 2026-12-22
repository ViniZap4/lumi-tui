//go:build !windows

package bookyaml

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"time"
)

// flock is syscall.Flock (tests stand in for a disk without it).
var flock = syscall.Flock

// lockDir takes the book's lock, trying until the time given. dir may be a
// link; one that is not there is being replaced, so that is tried again.
func lockDir(dir string, until time.Time) (unlock func(), err error) {
	for {
		f, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY, 0) // and O_CLOEXEC
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			if err := again(until); err != nil {
				return nil, err
			}
			continue
		}
		err = flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			// .lumi may have been replaced while we waited: then this is
			// the lock of a directory nobody else will open
			held, herr := f.Stat()
			now, nerr := os.Stat(dir)
			if herr == nil && nerr == nil && os.SameFile(held, now) { // device and inode
				return func() { _ = f.Close() }, nil
			}
			if err := errors.Join(herr, nerr); err != nil && !errors.Is(err, fs.ErrNotExist) {
				_ = f.Close()
				return nil, err
			}
		case !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR):
			_ = f.Close()
			return func() {}, nil // no flock here
		}
		_ = f.Close()
		if err := again(until); err != nil {
			return nil, err
		}
	}
}

// again waits before the next try, ErrBusy when the time is over.
func again(until time.Time) error {
	if time.Now().After(until) {
		return ErrBusy
	}
	time.Sleep(retryEvery)
	return nil
}
