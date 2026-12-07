package main

import (
	"io/fs"
	"syscall"
	"time"
)

// fileInstant is the creation instant of a file where the file system
// keeps one (macOS birth time), else its modification time.
func fileInstant(info fs.FileInfo) time.Time {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Birthtimespec.Sec > 0 {
		return time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
	}
	return info.ModTime()
}
