package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
)

// The question of another program is answered in the accounts card, by its own
// keys only: whatever is typed when it arrives does not answer it.
func TestLinkAskIsAnsweredOnlyInTheCard(t *testing.T) {
	m, _ := cloneEnv(t, "https://lumi.example.com", "")
	f, _ := account.Load()
	f.Upsert(account.Account{Server: "https://lumi.example.com", Username: "ana", Token: "t"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	m.width, m.height = 100, 30
	var answers []bool
	var fail error
	ask := LinkAskMsg{ID: "1", Name: "lumi desktop", User: "ana", Host: "lumi.example.com",
		Answer: func(allow bool) error { answers = append(answers, allow); return fail }}
	send := func(msg any) {
		t.Helper()
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	press := func(k string) {
		t.Helper()
		m = keys(t, m, k)
	}

	send(ask)
	if !strings.Contains(m.toastMsg, "lumi desktop") || !strings.Contains(m.toastMsg, "(ga)") {
		t.Fatalf("notice %q", m.toastMsg)
	}
	if m.linkAsk == nil || m.acct != nil {
		t.Fatal("the question opened something, or is gone")
	}

	m.openAccounts()
	m.acct.needCheck = false
	m = rowOf(t, m, "ana")
	v := stripAnsi(m.View())
	for _, want := range []string{"lumi desktop", "p permitir", "N recusar"} {
		if !strings.Contains(v, want) {
			t.Fatalf("card lacks %q:\n%s", want, v)
		}
	}
	press("y")
	press("s") // another question first: its y is not for the program
	press("p") // nor is this p, which cancels it
	if len(answers) != 0 || m.linkAsk == nil {
		t.Fatalf("answered by other keys: %v", answers)
	}
	press("p")
	if len(answers) != 1 || !answers[0] || m.linkAsk != nil {
		t.Fatalf("p: %v", answers)
	}
	press("p")
	if len(answers) != 1 {
		t.Fatal("answered twice")
	}

	send(ask)
	press("N")
	if len(answers) != 2 || answers[1] || m.linkAsk != nil {
		t.Fatalf("N: %v", answers)
	}

	fail = errors.New("no server")
	send(ask)
	press("p")
	if m.toastMsg != "no server" || m.toastLevel != ToastError {
		t.Fatalf("a failure says %q", m.toastMsg)
	}

	send(ask)
	send(LinkAskMsg{ID: "2"})
	if m.linkAsk == nil {
		t.Fatal("closed by another question's end")
	}
	send(LinkAskMsg{ID: "1"})
	if m.linkAsk != nil {
		t.Fatal("still open after the program withdrew it")
	}
}
