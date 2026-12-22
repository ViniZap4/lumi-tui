package ui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// A lost registry is on the status line and on the accounts and sign-in cards
// while it lasts, and signing in sends nothing.
func TestALostRegistryIsShownAndStopsTheSignIn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			t.Error("a login request was sent")
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	m, home := cloneEnv(t, srv.URL, "tok")
	t.Cleanup(func() { SetAccountsFault(nil) })
	if strings.Contains(stripAnsi(m.View()), i18n.T(i18n.AcctFileFault)) {
		t.Fatal("a fault with good files")
	}
	reg := filepath.Join(home, ".config", "lumi", "accounts.yaml")
	good := readFile(t, reg)
	if err := os.WriteFile(reg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.openAccounts()
	m.acct.needCheck = false
	shown := func(where string) {
		t.Helper()
		if v := stripAnsi(m.View()); !strings.Contains(v, "accounts.yaml sumiu") || !strings.Contains(v, "administrador") {
			t.Fatalf("%s:\n%s", where, v)
		}
	}
	shown("accounts")
	m = keys(t, m, "j", "k") // a key does not take it away
	shown("accounts, after a key")
	m.acct.form = &loginForm{server: srv.URL, user: "ana", field: 2}
	shown("sign-in")
	m = typeText(t, m, "pw")
	next, cmd := m.submitLogin()
	m = next.(Model)
	if cmd != nil || m.acct.form.busy || m.acct.form.pass != "" || m.acct.form.err != account.ErrRegistryLost.Error() {
		t.Fatalf("%+v", m.acct.form)
	}
	m.acct = nil
	if !strings.Contains(stripAnsi(m.View()), i18n.T(i18n.AcctFileFault)) {
		t.Fatal("not on the status line")
	}
	mustWrite(t, reg, good)
	m.openAccounts()
	m.acct = nil
	if strings.Contains(stripAnsi(m.View()), i18n.T(i18n.AcctFileFault)) {
		t.Fatal("still shown with the file back")
	}
}
