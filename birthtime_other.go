//go:build !darwin

package main

import (
	"io/fs"
	"time"
)

// fileInstant is the modification time where no birth time is portable.
func fileInstant(info fs.FileInfo) time.Time { return info.ModTime() }
