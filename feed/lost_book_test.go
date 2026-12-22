package feed

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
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
		!strings.Contains(told[0], "desde "+i18n.DayMonthYear(time.Now())) || !strings.Contains(told[0], "recovered") || !strings.Contains(told[0], "drafts") {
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

// drafts saves a draft in each note of a book and makes their files as old as
// said.
func (l *lostBook) drafts(t *testing.T, book string, ages map[string]time.Duration) {
	t.Helper()
	cache, err := notestate.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	files := func() map[string]bool {
		out := map[string]bool{}
		_ = filepath.WalkDir(filepath.Join(cache, "lumi", "drafts"), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				out[p] = true
			}
			return nil
		})
		return out
	}
	for note, age := range ages {
		k := l.key
		k.Book, k.Note = book, note
		before := files()
		if err := notestate.SaveDraft(k, notestate.Draft{Body: "x"}); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		for f := range files() {
			if !before[f] {
				if err := os.Chtimes(f, at, at); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// Old drafts of a lost book, and its read markers, go 30 days after the loss
// was first confirmed, once the server has said twice in this run that there is
// no such book, and the user is told how many. Nothing else goes: not a draft
// changed since, nor any of a book lost today, or that the user still has, or
// had in this run, or whose second answer is another.
func TestOnlyOldDraftsOfALostBookExpire(t *testing.T) {
	day := 24 * time.Hour
	forbidden := error(&account.APIError{Status: 403, Code: "forbidden"})
	for name, c := range map[string]struct {
		hellos []string
		since  time.Duration // how long ago the loss was first confirmed, 0: never
		second error         // the answer when asked again
		asks   int
		gone   int
	}{
		"lost 31 days ago":       {[]string{helloNone}, 31 * day, noSuchBook, 2, 2},
		"lost 29 days ago":       {[]string{helloNone}, 29 * day, noSuchBook, 1, 0},
		"lost today":             {[]string{helloNone}, 0, noSuchBook, 1, 0},
		"there when asked again": {[]string{helloNone}, 31 * day, nil, 2, 0},
		"forbidden then":         {[]string{helloNone}, 31 * day, forbidden, 2, 0},
		"still there":            {[]string{helloBook}, 31 * day, noSuchBook, 0, 0},
		"back meanwhile":         {[]string{helloNone, helloBook}, 31 * day, noSuchBook, 2, 0},
		"there in this run":      {[]string{helloBook, helloNone}, 31 * day, noSuchBook, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			l := startWithBook(t, "u1")
			t.Cleanup(func() { _ = notestate.WipeAccount(l.a.Server, l.a.Username) })
			l.askAgain = 200 * time.Millisecond
			l.drafts(t, "b", map[string]time.Duration{"a.md": 31 * day, "b.md": 90 * day, "novo.md": 29 * day})
			l.drafts(t, "outro", map[string]time.Duration{"a.md": 90 * day})
			if err := notestate.MarkSeen(l.key, "2026-12-22 10:00"); err != nil {
				t.Fatal(err)
			}
			if c.since > 0 {
				notestate.LostSince(l.a.Server, l.a.Username, "b", time.Now().Add(-c.since))
			}
			answers := make(chan error, 2)
			answers <- noSuchBook
			answers <- c.second
			asked := make(chan struct{}, 9)
			l.API = func(account.Account) (ChangesAPI, VaultAPI, error) {
				err := <-answers
				return nil, vaultAnswer{&err, asked}, nil
			}
			for i, hello := range c.hellos {
				l.hello(t, hello)
				if i == 0 && hello == helloNone {
					waitFor(t, l.Manager, func() bool { return notestate.Hidden(l.key) })
				}
			}
			for range c.asks {
				select {
				case <-asked:
				case <-time.After(5 * time.Second):
					t.Fatal("not asked")
				}
			}
			var told []string
			if c.gone > 0 {
				waitFor(t, l.Manager, func() bool {
					told = append(told, l.PopNotices()...)
					return strings.Contains(strings.Join(told, "\n"), "2 rascunhos sem mudanças há mais de 30 dias foram apagados")
				})
			} else {
				time.Sleep(300 * time.Millisecond)
				if told = l.PopNotices(); strings.Contains(strings.Join(told, "\n"), "apagado") {
					t.Fatalf("%q", told)
				}
			}
			if n, _ := notestate.Unsent(l.a.Server, l.a.Username, "b"); n != 3-c.gone {
				t.Fatalf("%d drafts left", n)
			}
			if n, _ := notestate.Unsent(l.a.Server, l.a.Username, "outro"); n != 1 {
				t.Fatal("a draft of another book went")
			}
			notestate.Hide(l.a.Server, l.a.Username, "b", false)
			k := l.key
			if k.Note = "a.md"; (notestate.LoadDraft(k).Body == "") != (c.gone > 0) {
				t.Fatal("what is read is not what is on the disk")
			}
			if k.Note = "novo.md"; notestate.LoadDraft(k).Body == "" {
				t.Fatal("a draft changed 29 days ago went")
			}
			if _, ok := notestate.Seen(l.key); ok != (c.gone == 0) {
				t.Fatalf("read marker %v", ok)
			}
		})
	}
}

// The 30 days start again when the book was there in between, seen by the hello
// or by the question about it.
func TestALostBookThatWasBackCountsFromTheNewLoss(t *testing.T) {
	old := time.Now().Add(-31 * 24 * time.Hour)
	for name, back := range map[string]func(t *testing.T, l *lostBook){
		"hello":    func(t *testing.T, l *lostBook) { l.hello(t, helloBook) },
		"question": func(t *testing.T, l *lostBook) { l.hello(t, helloNone) },
		"listing": func(t *testing.T, l *lostBook) {
			l.NoteAccess([]books.Listing{{ServerURL: l.a.Server, Account: l.a.Username, Vaults: []books.RemoteVault{{VaultID: vid}}}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := startWithBook(t, "u1")
			t.Cleanup(func() { _ = notestate.WipeAccount(l.a.Server, l.a.Username) })
			l.drafts(t, "b", map[string]time.Duration{"a.md": 90 * 24 * time.Hour})
			if at := notestate.LostSince(l.a.Server, l.a.Username, "b", old); !at.Equal(old) {
				t.Fatalf("lost since %v", at)
			}
			back(t, l)
			l.settle()

			l = startWithBook(t, "u1") // lost again
			l.answer, l.askAgain = noSuchBook, time.Millisecond
			l.hello(t, helloNone)
			waitFor(t, l.Manager, func() bool { return notestate.Hidden(l.key) })
			l.settle()
			if n, _ := notestate.Unsent(l.a.Server, l.a.Username, "b"); n != 1 {
				t.Fatal("the draft went")
			}
			if at := notestate.LostSince(l.a.Server, l.a.Username, "b", time.Now()); time.Since(at) > time.Hour {
				t.Fatalf("lost since %v", at)
			}
		})
	}
}
