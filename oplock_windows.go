//go:build windows

package main

import (
	"errors"
	"github.com/vinizap/lumi/tui-client/i18n"
	"os"
	"time"
)

// acquireOpLock: Windows has no flock; an O_EXCL lock file older than the
// timeout is a crashed writer's and is taken over.
func acquireOpLock(path string, timeout time.Duration) (func(), error) {
	path += ".excl"
	deadline := time.Now().Add(timeout)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if st, serr := os.Stat(path); serr == nil && time.Since(st.ModTime()) > timeout {
			_ = os.Remove(path)
			continue
		}
		if time.Now().After(deadline) {
			return nil, errors.New(i18n.T(i18n.CliErrLockTimeout))
		}
		time.Sleep(15 * time.Millisecond)
	}
}
