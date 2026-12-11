package main

import (
	"os"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// TestMain pins the CLI copy to pt-BR so assertions never follow the
// developer's locale; English checks switch with withLang.
func TestMain(m *testing.M) {
	os.Setenv("LUMI_LANG", "pt-BR")
	i18n.Set(i18n.PtBR)
	// Sign-out copy names the Mac on every OS so goldens and CLI checks
	// match on the Linux CI too.
	account.OnMac = true
	os.Exit(m.Run())
}

// withLang switches the CLI copy to l for one test, restoring pt-BR.
func withLang(t *testing.T, l i18n.Lang) {
	t.Helper()
	i18n.Set(l)
	t.Cleanup(func() { i18n.Set(i18n.PtBR) })
}
