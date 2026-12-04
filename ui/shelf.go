package ui

import (
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/recents"
	"github.com/vinizap/lumi/tui-client/theme"
)

// Books grouped by account: the order the book switcher (switcher.go)
// and Início's Livros section list them in. Book numbers (g1–g9) follow
// the selector order (the registry order), so the number on a row is the
// one that opens it.

// shelfGroup is one account's books, in selector order.
type shelfGroup struct {
	key     string // "local" or "user@host"
	server  string
	account string
	idx     []int // registry indexes
}

// bookGroup is the account a book belongs to ("local" when unbound).
func bookGroup(b books.Book) string {
	if !b.IsBound() {
		return "local"
	}
	return b.Account + "@" + books.Host(b.ServerURL)
}

// shelfGroups groups the registry by account, each account where its
// first book appears (local books are just another group).
func shelfGroups(reg []books.Book) []shelfGroup {
	var out []shelfGroup
	at := map[string]int{}
	for i, b := range reg {
		k := bookGroup(b)
		g, ok := at[k]
		if !ok {
			g = len(out)
			at[k] = g
			out = append(out, shelfGroup{key: k, server: b.ServerURL, account: b.Account})
		}
		out[g].idx = append(out[g].idx, i)
	}
	return out
}

// shelfFlat is every book's registry index in shelf order.
func shelfFlat(groups []shelfGroup) []int {
	var out []int
	for _, g := range groups {
		out = append(out, g.idx...)
	}
	return out
}

// groupOf is the group holding flat index i.
func groupOf(groups []shelfGroup, i int) int {
	for g := range groups {
		if i < len(groups[g].idx) {
			return g
		}
		i -= len(groups[g].idx)
	}
	return max(0, len(groups)-1)
}

// firstOf is the flat index of group g's first book.
func firstOf(groups []shelfGroup, g int) int {
	n := 0
	for i := 0; i < g && i < len(groups); i++ {
		n += len(groups[i].idx)
	}
	return n
}

// filterGroups keeps the books whose name matches query (groups left
// empty drop out).
func filterGroups(groups []shelfGroup, reg []books.Book, query string) []shelfGroup {
	if strings.TrimSpace(query) == "" {
		return groups
	}
	var out []shelfGroup
	for _, g := range groups {
		ng := g
		ng.idx = nil
		for _, ix := range g.idx {
			if startMatch(query, reg[ix].Name, bookAccountLabel(reg[ix])) {
				ng.idx = append(ng.idx, ix)
			}
		}
		if len(ng.idx) > 0 {
			out = append(out, ng)
		}
	}
	return out
}

func (m Model) shelfRegistry() []books.Book {
	if m.bookMgr == nil {
		return nil
	}
	return m.bookMgr.Registry()
}

// acctState is whether this device holds a session for an account.
type acctState int

const (
	acctLocal acctState = iota
	acctOK
	acctNeedsLogin
)

// acctStates memoises shelfAccountStates: Início and the books level
// draw it on every frame, and reading accounts.yaml (with its legacy
// migration) is disk work a frame must not pay. Sign-in and sign-out
// in this process drop it at once; a change from another process
// shows within acctStatesFresh.
var acctStates struct {
	sync.Mutex
	at  time.Time
	out map[string]acctState
}

const acctStatesFresh = 2 * time.Second

// forgetAccountStates drops the memo (a session started or ended).
func forgetAccountStates() {
	acctStates.Lock()
	acctStates.out = nil
	acctStates.Unlock()
}

func shelfAccountStates() map[string]acctState {
	acctStates.Lock()
	defer acctStates.Unlock()
	if acctStates.out != nil && time.Since(acctStates.at) < acctStatesFresh {
		return acctStates.out
	}
	acctStates.out, acctStates.at = readAccountStates(), time.Now()
	return acctStates.out
}

func readAccountStates() map[string]acctState {
	out := map[string]acctState{}
	f, err := account.Load()
	if err != nil {
		return out
	}
	for _, a := range f.Accounts {
		st := acctNeedsLogin
		if a.Token != "" {
			st = acctOK
		}
		out[a.Username+"@"+books.Host(a.Server)] = st
	}
	return out
}

// groupState: local books have no account; a bound group without a
// session on this device needs a sign-in.
func groupState(g shelfGroup, states map[string]acctState) acctState {
	if g.key == "local" {
		return acctLocal
	}
	if st, ok := states[g.key]; ok {
		return st
	}
	return acctNeedsLogin
}

func acctDot(st acctState) (glyph, label string, c lipgloss.Color) {
	t := theme.Current
	switch st {
	case acctOK:
		return "●", i18n.T(i18n.CoreConnected), t.Accent
	case acctNeedsLogin:
		return "◌", i18n.T(i18n.CoreNeedsSignIn), t.Warning
	}
	return "", "", t.TextDim
}

// groupTitle is the header's name and host ("Local", "este aparelho").
func groupTitle(g shelfGroup) (name, host string) {
	if g.key == "local" {
		return i18n.T(i18n.CoreLocal), i18n.T(i18n.CoreThisDevice)
	}
	return g.account, books.Host(g.server)
}

// recentsAll is the device's recents (Início's when loaded).
func (m Model) recentsAll() []recents.Entry {
	if m.bk != nil && m.bk.recent != nil {
		return m.bk.recent
	}
	if m.start != nil && m.start.recent != nil {
		return m.start.recent
	}
	return recents.Load()
}

// syncGlyphPlain is syncGlyph without colour (inside a selected row).
func (m Model) syncGlyphPlain(st books.State) string { return stripAnsi(m.syncGlyph(st)) }

// selectRow paints the cursor row (accent slab).
func selectRow(s string, w int) string {
	t := theme.Current
	return lipgloss.NewStyle().Width(w).Foreground(t.Background).Background(accentColor).Reverse(mono).Bold(true).Render(cutVisual(s, 0, w))
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return "?"
}

// avatarColor is a stable theme colour per account (web: avatarSlot).
func avatarColor(key string) lipgloss.Color {
	t := theme.Current
	var h uint32
	for _, c := range key {
		h = h*31 + uint32(c)
	}
	return [...]lipgloss.Color{t.Primary, t.Secondary, t.Accent, t.Info}[h%4]
}
