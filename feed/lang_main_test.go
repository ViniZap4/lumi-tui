package feed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// TestMain keeps every test off the real home folder, and pins the copy to pt-BR so assertions never follow the
// developer's locale.
func TestMain(m *testing.M) {
	os.Setenv("LUMI_LANG", "pt-BR")
	i18n.Set(i18n.PtBR)
	home, err := os.MkdirTemp("", "lumi-feed-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	os.Setenv("LOCALAPPDATA", filepath.Join(home, "cache"))
	os.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
