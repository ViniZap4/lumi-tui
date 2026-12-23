package main

import (
	"os"
	"path/filepath"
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

// A tokens.yaml that is gone signs nobody out; the last sign-out leaves one.
func TestAMissingTokensFileSignsNobodyOut(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	seedAccount(t, "https://a.example")
	path, err := account.Path()
	if err != nil {
		t.Fatal(err)
	}
	says := func() bool {
		f, err := account.Load()
		if err != nil {
			t.Fatal(err)
		}
		return saysWhoSignedOut(f)
	}
	if !says() {
		t.Fatal("a whole file")
	}
	tokens := filepath.Join(filepath.Dir(path), "tokens.yaml")
	if err := os.Rename(tokens, tokens+".away"); err != nil {
		t.Fatal(err)
	}
	if says() {
		t.Fatal("no tokens.yaml, and everybody signed out")
	}
	if err := os.Rename(tokens+".away", tokens); err != nil {
		t.Fatal(err)
	}
	f, err := account.Load()
	if err != nil {
		t.Fatal(err)
	}
	f.Accounts[0].Token = ""
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if !says() {
		t.Fatal("the last sign-out")
	}
}
