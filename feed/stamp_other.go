//go:build !darwin && !linux

package feed

import "io/fs"

// fileStamp: Pending goes by the size and the time alone, and reads every file
// when the program starts.
func fileStamp(fs.FileInfo) (ctime int64, inode uint64) { return 0, 0 }
