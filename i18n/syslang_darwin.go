//go:build darwin

package i18n

import (
	"context"
	"os/exec"
	"sync"
	"time"
)

var sysLangs struct {
	once sync.Once
	list []string
}

// systemLanguages reads the user's AppleLanguages (the order of System
// Settings → Language & Region, what Locale.preferredLanguages gives the
// Lumi app) once per process. `defaults` is used so the build stays
// cgo-free; it runs only when LUMI_LANG is unset and the config says
// auto, with a short timeout, and any failure falls back on LANG.
func systemLanguages() []string {
	sysLangs.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
		if err == nil {
			sysLangs.list = parseAppleLanguages(string(out))
		}
	})
	return sysLangs.list
}
