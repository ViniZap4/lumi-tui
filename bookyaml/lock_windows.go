//go:build windows

package bookyaml

import "time"

// lockDir: no flock here, only the comparison before the rename.
func lockDir(string, time.Time) (func(), error) { return func() {}, nil }
