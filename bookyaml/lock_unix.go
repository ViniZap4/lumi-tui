//go:build !windows

package bookyaml

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// flock is syscall.Flock (tests stand in for a disk without it).
var flock = syscall.Flock

// lockDir takes the book's lock, trying until the time given.
func lockDir(dir string, until time.Time) (unlock func(), err error) {
	for {
		f, err := os.Open(dir)
		if err != nil {
			return nil, err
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
		case !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR):
			_ = f.Close()
			return func() {}, nil // no flock here
		}
		_ = f.Close()
		if time.Now().After(until) {
			return nil, ErrBusy
		}
		time.Sleep(retryEvery)
	}
}
