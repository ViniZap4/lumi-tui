//go:build windows

package config

import "github.com/vinizap/lumi/tui-client/internal/filelock"

// lockFile takes the lock on path (settings.yaml.lock). Windows has no flock.
func lockFile(path string) (func(), error) {
	return filelock.Exclusive(path, filelock.Timeout, filelock.Timeout)
}
