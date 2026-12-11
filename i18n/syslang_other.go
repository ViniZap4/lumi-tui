//go:build !darwin

package i18n

// systemLanguages: only macOS keeps a preferred-languages list apart
// from the POSIX locale variables.
func systemLanguages() []string { return nil }
