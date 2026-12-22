//go:build !windows

package theme

import "syscall"

// openFlags: opening a pipe returns at once, and a terminal device never
// becomes the controlling one.
const openFlags = syscall.O_NONBLOCK | syscall.O_NOCTTY
