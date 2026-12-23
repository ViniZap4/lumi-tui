package main

import (
	"context"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"os"
	"path/filepath"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/notestate"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/ui"
)

// accountSync keeps the interactive TUI in step with Lumi.app on the same
// machine (SPEC-LIVROS §8): it notices accounts.yaml / tokens.yaml
// changes within a second, answers the app's device-link requests with
// this TUI's sessions, has the person answer those of lumi desktop, asks the app for a link for accounts the TUI has
// no session for (account.Load ends the ones the app removed or signed out
// on this Mac). The same one-second loop watches the themes folder
// (SPEC-THEMES §8.3).
type accountSync struct {
	ch    *account.LinkChannel
	mgr   *feed.Manager
	mu    sync.Mutex
	send  func(tea.Msg)
	known map[string]account.Account // by account key, with its session
	asked map[string]bool
	stamp string
	needs []account.Account
	ready bool
	// asking is the request the person was asked about, by the program in send.
	asking string
}

func startAccountSync(ctx context.Context, mgr *feed.Manager, initial []account.Account) *accountSync {
	ch, err := account.NewLinkChannel()
	if err != nil {
		return nil
	}
	s := &accountSync{ch: ch, mgr: mgr, known: map[string]account.Account{}, asked: map[string]bool{}}
	for _, a := range initial {
		s.known[syncKey(a)] = a
	}
	if err := ch.WritePresence(); err != nil {
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliWarnLinkPresence), err)
	}
	go s.loop(ctx)
	return s
}

func (s *accountSync) stop() {
	if s != nil {
		s.ch.RemovePresence()
	}
}

// setSend points UI notifications at the current Bubbletea program.
func (s *accountSync) setSend(f func(tea.Msg)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.send = f
	s.asking = "" // the new program has not asked
	s.mu.Unlock()
}

func (s *accountSync) notify(msg tea.Msg) {
	s.mu.Lock()
	f := s.send
	s.mu.Unlock()
	if f != nil {
		f(msg)
	}
}

func syncKey(a account.Account) string { return a.Server + "#" + a.Username }

func fileStamp(paths ...string) string {
	out := ""
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil {
			out += fmt.Sprintf("%s:%d:%d;", p, st.ModTime().UnixNano(), st.Size())
		}
	}
	return out
}

// syncEvery is how often the loop looks (tests shorten it).
var syncEvery = time.Second

func (s *accountSync) loop(ctx context.Context) {
	t := time.NewTicker(syncEvery)
	defer t.Stop()
	go s.watchThemes(ctx) // first: a tick can wait on the network
	s.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick(ctx)
		}
	}
}

// watchThemes reports edits in the themes folder. It has a loop of its
// own: the account tick can wait on the network, and the folder on a mount
// that stopped answering.
func (s *accountSync) watchThemes(ctx context.Context) {
	t := time.NewTicker(syncEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if theme.Refresh() {
				s.notify(ui.ThemesChangedMsg{})
			}
		}
	}
}

func (s *accountSync) tick(ctx context.Context) {
	reg, err := account.Path()
	if err != nil {
		return
	}
	dir := filepath.Dir(reg)
	stamp := fileStamp(reg, filepath.Join(dir, "tokens.yaml"))
	auto, ask := s.linkRequests()
	pending := auto || ask != nil
	if stamp != s.stamp || pending || !s.ready || ui.AccountsFault() != nil {
		f, err := account.Load()
		if ui.SetAccountsFault(err) {
			s.notify(ui.AccountsChangedMsg{})
		}
		if err != nil {
			return
		}
		s.ready = true
		if ask != nil {
			s.askPerson(ctx, f, *ask)
		}
		if auto {
			if n := account.ServeLinkRequests(ctx, s.ch, f, nil); n > 0 {
				s.notify(ui.AccountsChangedMsg{Toast: i18n.T(i18n.CliToastAppSignedIn)})
			}
		}
		if stamp != s.stamp {
			s.stamp = stamp
			s.reconcile(f)
		}
		s.needs = f.NeedsLink()
	}
	if len(s.needs) == 0 || !s.ch.PeerAlive(account.LinkClientApple) {
		return
	}
	for _, a := range s.needs {
		k := syncKey(a)
		if s.asked[k] {
			continue
		}
		s.asked[k] = true
		go func(a account.Account) {
			s.notify(ui.AccountsChangedMsg{Toast: i18n.T(i18n.CliToastAskingApp, a.Username, books.Host(a.Server))})
			cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			if got, err := account.LinkAndSave(cctx, s.ch, a.Server, a.Username, 0, nil); err == nil {
				s.notify(ui.AccountsChangedMsg{Toast: i18n.T(i18n.CliToastSignedInViaApp, got.Username, books.Host(got.Server))})
			}
		}(a)
	}
}

// linkRequests looks at the open requests: whether some are answered without
// the person, and the next one to ask about, nil while a question is open.
func (s *accountSync) linkRequests() (auto bool, ask *account.LinkRequest) {
	s.mu.Lock()
	asking, up := s.asking, s.send != nil
	s.mu.Unlock()
	open := false
	for _, r := range s.ch.Pending() {
		switch {
		case !r.Asks():
			auto = true
		case r.ID == asking:
			open = true
		case ask == nil:
			ask = &r
		}
	}
	if open || !up {
		return auto, nil
	}
	if asking != "" { // answered, or withdrawn by the program that asked
		s.mu.Lock()
		if s.asking == asking {
			s.asking = ""
		}
		s.mu.Unlock()
		s.notify(ui.LinkAskMsg{ID: asking})
	}
	return auto, ask
}

// askPerson shows the question about r. Without a session there is nothing to
// give, and nothing to ask.
func (s *accountSync) askPerson(ctx context.Context, f *account.File, r account.LinkRequest) {
	a := f.Find(r.Server, r.Username)
	if a == nil || a.Token == "" {
		_ = account.AnswerLinkRequest(ctx, s.ch, f, r, true, nil)
		return
	}
	s.mu.Lock()
	send := s.send
	if send != nil {
		s.asking = r.ID
	}
	s.mu.Unlock()
	if send == nil {
		return
	}
	send(ui.LinkAskMsg{ID: r.ID, Name: r.Name(), User: a.Username, Host: books.Host(a.Server), Answer: func(allow bool) (err error) {
		var f *account.File
		if allow {
			f, err = account.Load()
		}
		if err == nil {
			err = account.AnswerLinkRequest(ctx, s.ch, f, r, allow, nil)
		}
		if err != nil { // asked again if the request is still open
			s.mu.Lock()
			s.asking = ""
			s.mu.Unlock()
		}
		return err
	}})
}

// reconcile tells the feed manager about accounts added, removed or
// re-tokened by another process. An account that signed out leaves nothing here
// (LGPD), but only when the registry says so: its row has a new signed_out_at,
// or is gone from a registry with a valid version. A session that
// is just missing from tokens.yaml says nothing.
func (s *accountSync) reconcile(f *account.File) {
	seen := map[string]bool{}
	changed := false
	for _, a := range f.Accounts {
		k := syncKey(a)
		seen[k] = true
		had, ok := s.known[k]
		s.known[k] = a
		if !ok || had.Token != a.Token {
			if s.mgr != nil {
				s.mgr.AddAccount(a)
			}
			changed = true
		}
		if ok && a.Token == "" && a.SignedOutAt.After(had.SignedOutAt) && !had.SignedInAt.Truncate(time.Second).After(a.SignedOutAt) {
			_ = notestate.WipeAccount(a.Server, a.Username)
			s.forgetBases(a)
		}
	}
	for k, had := range s.known {
		if seen[k] {
			continue
		}
		delete(s.known, k)
		if s.mgr != nil {
			for i := len(k) - 1; i >= 0; i-- {
				if k[i] == '#' {
					s.mgr.RemoveAccount(k[:i], k[i+1:])
					break
				}
			}
		}
		if f.Version >= account.RegistryVersion && !f.ReadOnly {
			_ = notestate.WipeAccount(had.Server, had.Username)
			s.forgetBases(had)
		}
		changed = true
	}
	if changed {
		s.notify(ui.AccountsChangedMsg{})
	}
}

// forgetBases drops the texts kept for the merges of a's books, but the unsent ones.
func (s *accountSync) forgetBases(a account.Account) {
	if s.mgr != nil {
		s.mgr.ForgetBases(a.Server, a.Username)
	}
}
