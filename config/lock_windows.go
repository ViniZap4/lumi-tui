//go:build windows

package config

// lockFile is a no-op on Windows: the write is still atomic (rename).
func lockFile(string) (func(), error) { return func() {}, nil }
