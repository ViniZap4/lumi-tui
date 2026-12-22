package feed

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/notestate"
)

type vaultAnswer struct {
	err   *error
	asked chan struct{}
}

func (v vaultAnswer) GetVault(context.Context, string) (*account.RemoteVault, error) {
	defer func() { v.asked <- struct{}{} }()
	if *v.err != nil {
		return nil, *v.err
	}
	return &account.RemoteVault{ID: vid}, nil
}

var noSuchBook error = &account.APIError{Status: 404, Code: "not_found"}

// lostBook is a fresh start of lumi with a book of ana's; answer is what the
// server says about the book on its own.
type lostBook struct {
	*Manager
	a      account.Account
	key    notestate.Key
	answer error
	asked  chan struct{}
}

func startWithBook(t *testing.T, userID string) *lostBook {
	t.Helper()
	l := &lostBook{a: account.Account{Server: "https://s.example", Username: "ana", UserID: userID, Token: "t"}, asked: make(chan struct{}, 9)}
	reg := &books.Registry{}
	reg.Add(books.Book{ID: "b", Name: "Livro", Kind: books.KindBound, ServerURL: l.a.Server, Account: l.a.Username, VaultID: vid})
	l.Manager = NewManager(&books.Store{Registry: reg}, []account.Account{l.a})
	l.SetCacheDir(t.TempDir())
	l.API = func(account.Account) (ChangesAPI, VaultAPI, error) { return nil, vaultAnswer{&l.answer, l.asked}, nil }
	l.ctx = context.Background()
	l.feeds[acctKey(l.a.Server, l.a.Username)] = &feedInfo{}
	l.key = notestate.Key{Server: l.a.Server, Account: l.a.Username, Book: "b", Note: "Segredo.md"}
	notestate.Hide(l.a.Server, l.a.Username, "b", false) // as in a new process
	t.Cleanup(func() { notestate.Hide(l.a.Server, l.a.Username, "b", false) })
	return l
}

// keepTexts leaves an unsent comment, a recovered text and a read marker.
func (l *lostBook) keepTexts(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { _ = notestate.WipeAccount(l.a.Server, l.a.Username) })
	if err := errors.Join(notestate.SaveDraft(l.key, notestate.Draft{Body: "comentário"}), notestate.MarkSeen(l.key, "2026-12-22 10:00")); err != nil {
		t.Fatal(err)
	}
	if _, err := notestate.Recover(l.key, notestate.Gen(), "texto", time.Now()); err != nil {
		t.Fatal(err)
	}
}

func (l *lostBook) hello(t *testing.T, data string) {
	t.Helper()
	p, err := Decode(Event{Name: EvHello, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	l.handle(l.a, Update{State: books.FeedOpen, Payload: p})
}

// settle waits for the question about the book, if there is one.
func (l *lostBook) settle() {
	select {
	case <-l.asked:
	case <-time.After(50 * time.Millisecond):
	}
	time.Sleep(20 * time.Millisecond)
}

func (l *lostBook) kept(t *testing.T) {
	t.Helper()
	n, _ := notestate.Unsent(l.a.Server, l.a.Username, "b")
	if _, seen := notestate.Seen(l.key); n != 2 || !seen {
		t.Fatalf("%d texts left, marker %v", n, seen)
	}
}

const (
	helloNone = `{"protocol":1,"user_id":"u1","vaults":[]}`
	helloBook = `{"protocol":1,"user_id":"u1","vaults":[{"vault_id":"` + vid + `","seq":0}]}`
)

// Only the server's own "no such book for you", to the account it is about,
// takes the texts of a book out of view. Nothing deletes them.
func TestALostBookIsHiddenOnlyWhenTheServerConfirms(t *testing.T) {
	for name, c := range map[string]struct {
		hello  string
		userID string
		answer error
		hidden bool
	}{
		"no such book":            {helloNone, "u1", noSuchBook, true},
		"forbidden":               {helloNone, "u1", &account.APIError{Status: 403, Code: "forbidden"}, false},
		"there after all":         {helloNone, "u1", nil, false},
		"server failing":          {helloNone, "u1", &account.APIError{Status: 500, Code: "internal"}, false},
		"a proxy's 404":           {helloNone, "u1", &account.APIError{Status: 404}, false},
		"empty answer":            {helloNone, "u1", account.ErrNoAnswer, false},
		"no connection":           {helloNone, "u1", errors.New("network"), false},
		"session over":            {helloNone, "u1", account.ErrUnauthorized, false},
		"account without an id":   {helloNone, "", noSuchBook, false},
		"another account's hello": {helloNone, "u2", noSuchBook, false},
		"no list":                 {`{"protocol":1,"user_id":"u1"}`, "u1", noSuchBook, false},
		"null list":               {`{"protocol":1,"user_id":"u1","vaults":null}`, "u1", noSuchBook, false},
		"listed":                  {helloBook, "u1", noSuchBook, false},
	} {
		t.Run(name, func(t *testing.T) {
			l := startWithBook(t, c.userID)
			l.keepTexts(t)
			l.answer = c.answer
			l.hello(t, c.hello)
			if c.hidden {
				waitFor(t, l.Manager, func() bool { return notestate.Hidden(l.key) })
			}
			l.settle()
			if notestate.Hidden(l.key) != c.hidden || (notestate.LoadDraft(l.key).Body == "") != c.hidden {
				t.Fatalf("hidden %v", !c.hidden)
			}
			if told := l.PopNotices(); (len(told) == 1) != c.hidden {
				t.Fatalf("%q", told)
			}
			l.kept(t)
		})
	}
}

// The server says there is no such book for a while (30 s after a failed read
// of its database, or until a backup is put right): twice within a minute, and
// at the next start. The texts are told once per start, stay, and are in view
// again as soon as the access is.
func TestALostBooksUnsentTextsStay(t *testing.T) {
	l := startWithBook(t, "u1")
	l.keepTexts(t)
	l.answer = noSuchBook
	var told []string
	for _, hello := range []string{helloNone, helloNone, helloBook, helloNone} {
		l.hello(t, hello)
		if hello == helloNone {
			waitFor(t, l.Manager, func() bool { return notestate.Hidden(l.key) })
		}
		l.settle()
		told = append(told, l.PopNotices()...)
		l.kept(t)
	}
	if len(told) != 1 || !strings.Contains(told[0], "2 textos não enviados") || strings.Contains(told[0], "Segredo") ||
		!strings.Contains(told[0], "recovered") || !strings.Contains(told[0], "drafts") {
		t.Fatalf("%q", told)
	}

	l = startWithBook(t, "u1") // still lost
	l.answer = noSuchBook
	l.hello(t, helloNone)
	waitFor(t, l.Manager, func() bool { return notestate.Hidden(l.key) })
	l.kept(t)

	for _, live := range []bool{false, true} {
		l = startWithBook(t, "u1") // the access is back
		if live {
			l.answer = noSuchBook
			l.hello(t, helloNone)
			waitFor(t, l.Manager, func() bool { return notestate.Hidden(l.key) })
			l.handle(l.a, Update{State: books.FeedOpen, Payload: &VaultAccess{VaultID: vid, CanEdit: true}})
		} else {
			l.hello(t, helloBook)
		}
		l.settle()
		if notestate.LoadDraft(l.key).Body != "comentário" {
			t.Fatalf("live %v: the draft is not in view", live)
		}
		l.kept(t)
	}
}

// A live revoke acts at once, and its one notice has the number, no titles.
func TestARevokeSaysHowManyUnsentTextsWent(t *testing.T) {
	l := startWithBook(t, "u1")
	t.Cleanup(func() { _ = notestate.WipeAccount(l.a.Server, l.a.Username) })
	for n, want := range []string{
		`Você não tem mais acesso a "Livro"`,
		`Você não tem mais acesso a "Livro"; 1 texto não enviado foi apagado`,
		`Você não tem mais acesso a "Livro"; 2 textos não enviados foram apagados`,
	} {
		for i := range n {
			k := l.key
			k.Note = strings.Repeat("Segredo", i+1) + ".md"
			if err := notestate.SaveDraft(k, notestate.Draft{Body: "x"}); err != nil {
				t.Fatal(err)
			}
		}
		l.handle(l.a, Update{State: books.FeedOpen, Payload: &VaultRevoked{VaultID: vid, Reason: "removed"}})
		if got := l.PopNotices(); len(got) != 1 || got[0] != want {
			t.Fatalf("%d unsent: %q", n, got)
		}
		if left, _ := notestate.Unsent(l.a.Server, l.a.Username, "b"); left != 0 {
			t.Fatalf("%d left", left)
		}
	}
}
