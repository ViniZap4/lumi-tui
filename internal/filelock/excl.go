// Package filelock is the lock on systems without flock (Windows): a file
// `<path>.excl` that exists while the lock is held, the same one lumi desktop
// uses there. It is built everywhere, so that its tests run everywhere.
package filelock

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"runtime"
	"time"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Timeout is how long a lock is waited for, and the age at which one was left
// by a program that died and is taken over.
const Timeout = 10 * time.Second

// ErrHeld: another process kept the lock for the whole wait.
var ErrHeld error = i18n.Error(i18n.CliErrLockOther)

// Exclusive takes the lock on path, waiting for it for up to wait. The
// function it returns frees it.
func Exclusive(path string, wait, stale time.Duration) (func(), error) {
	path += ".excl"
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	mark := hex.EncodeToString(id)
	deadline := time.Now().Add(wait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, err = f.WriteString(mark)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				_ = os.Remove(path)
				return nil, err
			}
			return func() { free(path, mark) }, nil
		}
		switch {
		case errors.Is(err, os.ErrExist):
			if takeOver(path, mark, stale) {
				continue
			}
		case runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission):
			// Windows says this for a moment about a file being removed
		default:
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, ErrHeld
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// takeOver clears the lock at path when it was left by a program that died.
// Several may find it at once, and one of them may have a new lock there by the
// time another acts: so it is renamed, which only one can do, and looked at
// again before it goes. A lock that is not the old one goes back.
func takeOver(path, mark string, stale time.Duration) bool {
	old := func(p string) (string, bool) {
		data, err := os.ReadFile(p)
		st, serr := os.Stat(p)
		return string(data), err == nil && serr == nil && time.Since(st.ModTime()) > stale
	}
	seen, dead := old(path)
	if !dead {
		return false
	}
	beforeRename()
	aside := path + "." + mark
	if os.Rename(path, aside) != nil {
		return false // another one was first
	}
	if now, dead := old(aside); !dead || now != seen {
		if os.Link(aside, path) != nil { // which never replaces a file
			if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
				_ = os.Rename(aside, path) // a disk without links
			}
		}
		_ = os.Remove(aside)
		return false
	}
	_ = os.Remove(aside)
	return true
}

// beforeRename is where a test lets another one take the lock over.
var beforeRename = func() {}

// free removes the lock file while it is still this holder's: one held for so
// long that somebody took it over is theirs now.
func free(path, mark string) {
	for range 20 { // Windows refuses while another process looks at it
		if data, err := os.ReadFile(path); errors.Is(err, os.ErrNotExist) || err == nil && string(data) != mark {
			return
		} else if err == nil && os.Remove(path) == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}
