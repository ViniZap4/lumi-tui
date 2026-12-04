package ui

import (
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// English renders of Início, the book switcher and the accounts screen
// (goldens *-en-*); pt-BR stays the default of every other golden.

func TestStartEnglishGolden(t *testing.T) {
	withLang(t, i18n.En)
	m, _, _, _ := newStartModel(t)
	v := stripAnsi(m.View())
	for _, want := range []string{"Good morning", "Wednesday, December 2, 2026", "Today", "overdue 11/30", "Recent", "Books",
		"Equipe (no folder)", "server", "New note", "Calendar", "Actions"} {
		if !strings.Contains(v, want) {
			t.Errorf("Home missing %q", want)
		}
	}
	golden(t, "start-en-100x30", m.View())
}

func TestSwitcherEnglishGolden(t *testing.T) {
	withLang(t, i18n.En)
	m := newShelfModel(t)
	m.width, m.height = 100, 30
	m = keys(t, m, "esc", "g", "b")
	v := stripAnsi(m.View())
	for _, want := range []string{"New book", "Link a book from a server", "Accounts and servers", "filter books or accounts"} {
		if !strings.Contains(v, want) {
			t.Errorf("switcher missing %q", want)
		}
	}
	golden(t, "switcher-en-100x30", v)
}

func TestBookDetailsEnglish(t *testing.T) {
	withLang(t, i18n.En)
	m, _, _ := newBooksModel(t)
	if !strings.Contains(m.View(), "not linked") {
		t.Error("status line should show the book state in English")
	}
	m, _ = pressKeys(m, "g", "s")
	if v := stripAnsi(m.View()); !strings.Contains(v, "status") || !strings.Contains(v, "folder") {
		t.Fatalf("details:\n%s", v)
	}
}

func TestAccountsEnglishGolden(t *testing.T) {
	withLang(t, i18n.En)
	t.Setenv("HOME", t.TempDir())
	m := noteGoldenModel(t)
	m = keys(t, m, "g", "a", "a")
	m = typeText(t, m, "https://lumi-api.example.com")
	m = keys(t, m, "tab")
	m = typeText(t, m, "ana")
	m = keys(t, m, "tab")
	m = typeText(t, m, "hunter2")
	v := stripAnsi(m.View())
	for _, want := range []string{"sign in to a server", "username", "password", "the password is never saved"} {
		if !strings.Contains(v, want) {
			t.Errorf("login card missing %q", want)
		}
	}
	golden(t, "accounts-login-form-en-100x24", m.View())
}
