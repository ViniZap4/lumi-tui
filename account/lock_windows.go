//go:build windows

package account

import (
	"time"

	"github.com/vinizap/lumi/tui-client/internal/filelock"
)

// Windows has no flock.
func acquireLock(path string, timeout time.Duration) (func(), error) {
	return filelock.Exclusive(path, timeout, timeout)
}

// pidAlive: Lumi.app does not exist on Windows; no peer is ever alive.
func pidAlive(pid int) bool { return false }
