package feed

import (
	"io/fs"
	"syscall"
)

// fileStamp is when the file was last changed in any way (ns), which no program
// can set, and its inode.
func fileStamp(info fs.FileInfo) (ctime int64, inode uint64) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Ctimespec.Nano(), uint64(st.Ino)
	}
	return 0, 0
}
