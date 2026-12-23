package feed

import (
	"context"
	"errors"
	"github.com/vinizap/lumi/tui-client/i18n"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/notestate"
)

// Manager runs one feed per account and keeps the per-book inputs of
// books.BookStatus up to date: it reconciles on `hello`, catches books up
// on `vault.head`, tracks access/revocation, and mirrors changes into
// book folders. One connection per account, never per book (§Performance).
type Manager struct {
	mu       sync.Mutex
	cacheMu  sync.Mutex // reading a cache file to change it; taken before mu
	store    *books.Store
	accounts []account.Account
	cacheDir string

	// Hooks (tests override).
	ConnConfig func(a account.Account) ConnConfig
	API        func(a account.Account) (ChangesAPI, VaultAPI, error)
	ListAll    func(ctx context.Context, accts []account.Account) ([]books.Listing, []error)
	Now        func() time.Time
	askAgain   time.Duration // see expireDrafts

	feeds   map[string]*feedInfo
	bstate  map[string]*bookInfo
	cancels map[string]context.CancelFunc

	notify  chan struct{}
	notices []string
	ctx     context.Context
}

// VaultAPI is the REST surface for vault metadata refreshes.
type VaultAPI interface {
	GetVault(ctx context.Context, vaultID string) (*account.RemoteVault, error)
}

type feedInfo struct {
	state   books.FeedState
	err     error
	retryIn time.Duration
	rest    books.RestHealth
	hello   map[string]HelloVault
}

type bookInfo struct {
	catchUp     books.CatchUp
	revoked     bool
	lost        bool // the server confirmed it does not have the book for this account
	told        bool // the user knows about the unsent texts of the lost book
	reason      string
	canEdit     bool
	role        string
	access      bool // canEdit / role came from the server (hello, vault.access or the listing)
	mirror      bool // the listing says this server holds a read-only mirror
	lastSynced  time.Time
	errs        []string
	dirty       []string
	pending     []string // notes modified since their base, not yet pushed
	wrote       []Wrote  // by the editor while a pass runs
	waiting     []string // canvases that wait for the person's word (BookCache.Waiting)
	slug        string   // from the listing
	conflicts   []Conflict
	running     bool
	forget      bool // its account signed out while a pass runs (ForgetBases)
	again       bool
	mirrorGen   uint64
	settingsGen uint64
	foldersGen  uint64
	// folderResync: a folder-rule change was announced; the next
	// catch-up relists the book first (SPEC-ENTERPRISE §8.8).
	folderResync bool
	// ent is the enterprise access (SPEC-ENTERPRISE §5.5) from the
	// listing (kind, group) and the feed (access); nil without an org.
	ent *books.Access
	// unread: pending is of a quick look; reading: the full one is on its way
	// (readPending).
	unread, reading bool
	// countedReadOnly: pending was counted as for a read-only book (recountLocked)
	countedReadOnly bool
	// moving: old path -> the files the running pass moved
	moving map[string]movingFile
	// rekeyed: old id -> new one, and freed: path -> when, of that pass too
	rekeyed map[string]string
	freed   map[string]time.Time
}

// BookView is a snapshot for the UI.
type BookView struct {
	Book    books.Book
	Status  books.Status
	Feed    books.FeedState
	FeedErr string
	RetryIn time.Duration
	Role    string
	// Access (SPEC-PARTE2 §2.2): CanEdit and Role are meaningful only
	// when AccessKnown (the server told this session); Mirror is set from
	// the vault listing.
	CanEdit     bool
	AccessKnown bool
	Mirror      bool
	Cursor      int64
	Head        int64
	LastSynced  time.Time
	SignedIn    bool     // its account has a token here, and still the book
	Errors      []string // last 5
	Dirty       []string // notes the mirror left alone (read-only books)
	// Pending lists notes modified since their base and not yet pushed
	// (SPEC-LIVROS §4.2 "pendente"; CRDT-CLIENT-PROTOCOL §7.1). Offline,
	// nothing is queued: this is what the status line counts.
	Pending []string
	// Waiting lists the canvases that are sent only when the person says that they
	// are new (NewCanvasCommand); Slug, "" until the server listed the book, is for
	// that command.
	Waiting   []string
	Slug      string
	Conflicts []Conflict // last pushes that had to keep both versions
	MirrorGen uint64     // bumps whenever the mirror changed files
	// SettingsGen bumps on a `vault.updated` naming `settings` (the book
	// settings changed: property schema, task statuses, folder styles).
	SettingsGen uint64
	// FoldersGen bumps on a `vault.updated` naming `folders` (a folder
	// rule changed, SPEC-ENTERPRISE §8.8): the explorer re-reads the
	// restricted folders and the notes that left this account's view.
	FoldersGen uint64
	// Ent is the enterprise access (SPEC-ENTERPRISE §5.5): kind, group,
	// level, via, ceilings. nil when the server has no organization.
	Ent *books.Access
}

// NewManager builds a manager over a loaded registry and accounts.
func NewManager(store *books.Store, accounts []account.Account) *Manager {
	dir, _ := CacheDir()
	m := &Manager{
		store:    store,
		accounts: accounts,
		cacheDir: dir,
		feeds:    map[string]*feedInfo{},
		bstate:   map[string]*bookInfo{},
		cancels:  map[string]context.CancelFunc{},
		notify:   make(chan struct{}, 1),
		Now:      time.Now,
		askAgain: 2 * time.Minute,
	}
	m.ConnConfig = func(a account.Account) ConnConfig {
		return ConnConfig{ServerURL: a.Server, Token: a.Token}
	}
	m.API = func(a account.Account) (ChangesAPI, VaultAPI, error) {
		c, err := account.NewClient(a.Server)
		if err != nil {
			return nil, nil, err
		}
		c.SetToken(a.Token)
		return c, c, nil
	}
	m.ListAll = func(ctx context.Context, accts []account.Account) ([]books.Listing, []error) {
		return books.FetchListings(ctx, accts, nil)
	}
	return m
}

// SetCacheDir overrides where per-book caches live (tests).
func (m *Manager) SetCacheDir(d string) { m.cacheDir = d }

func acctKey(server, user string) string {
	return strings.ToLower(strings.TrimRight(server, "/")) + "#" + strings.ToLower(user)
}

// Start opens one stream per account. Returns immediately.
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	m.ctx = ctx
	for _, b := range m.store.Registry.Books {
		m.infoLocked(b)
	}
	accts := append([]account.Account(nil), m.accounts...)
	for _, a := range accts {
		m.feeds[acctKey(a.Server, a.Username)] = &feedInfo{state: books.FeedConnecting}
	}
	m.mu.Unlock()
	for _, a := range accts {
		m.startFeed(ctx, a)
	}
	m.ping()
}

// startFeed opens one account's stream with its own cancel.
func (m *Manager) startFeed(ctx context.Context, a account.Account) {
	fctx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancels[acctKey(a.Server, a.Username)] = cancel
	m.mu.Unlock()
	ch := make(chan Update, 16)
	go Run(fctx, m.ConnConfig(a), ch)
	go func() {
		for {
			select {
			case <-fctx.Done():
				return
			case u := <-ch:
				m.handle(a, u)
			}
		}
	}()
}

// Accounts returns a copy of the accounts the manager runs feeds for.
func (m *Manager) Accounts() []account.Account {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]account.Account(nil), m.accounts...)
}

// AddAccount starts (or restarts, after a new sign-in) an account's feed
// and reconciles its books. Safe before Start (the feed opens on Start).
func (m *Manager) AddAccount(a account.Account) {
	m.RemoveAccount(a.Server, a.Username)
	m.mu.Lock()
	m.accounts = append(m.accounts, a)
	started := m.ctx != nil
	if started {
		m.feeds[acctKey(a.Server, a.Username)] = &feedInfo{state: books.FeedConnecting}
	}
	ctx := m.ctx
	m.mu.Unlock()
	if started {
		m.startFeed(ctx, a)
		go m.refreshBooks()
	}
	m.ping()
}

// RemoveAccount stops an account's feed (sign out / remove). Its books
// stay in the registry and show "Precisa entrar".
func (m *Manager) RemoveAccount(server, username string) {
	key := acctKey(server, username)
	m.mu.Lock()
	if c := m.cancels[key]; c != nil {
		c()
		delete(m.cancels, key)
	}
	delete(m.feeds, key)
	kept := m.accounts[:0]
	for _, a := range m.accounts {
		if acctKey(a.Server, a.Username) != key {
			kept = append(kept, a)
		}
	}
	m.accounts = kept
	m.mu.Unlock()
	m.ping()
}

// Notify fires (coalesced) whenever any view may have changed.
func (m *Manager) Notify() <-chan struct{} { return m.notify }

func (m *Manager) ping() {
	select {
	case m.notify <- struct{}{}:
	default:
	}
}

// PopNotices returns and clears one-time user notices (new books,
// federation banners).
func (m *Manager) PopNotices() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.notices
	m.notices = nil
	for i := range n {
		n[i] = termsafe.Name(n[i]) // they name files and books
	}
	return n
}

// Registry returns a copy of the books in picker order.
func (m *Manager) Registry() []books.Book {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]books.Book(nil), m.store.Registry.Books...)
}

func (m *Manager) infoLocked(b books.Book) *bookInfo {
	bi, ok := m.bstate[b.ID]
	if !ok {
		bi = &bookInfo{canEdit: true}
		if b.IsBound() && b.VaultID != "" {
			c := LoadCache(m.cacheDir, b.ID, b.VaultID, b.ServerURL)
			bi.catchUp.Cursor = c.Cursor
			bi.lastSynced = c.LastSyncedAt
			bi.waiting = waitingIn(bookRoot(b), c)
			bi.pending = (&Syncer{Root: bookRoot(b), Cache: c, Bases: BasesFor(m.cacheDir, b.ID), NoPush: !bi.canEdit, quick: true}).Pending()
			bi.unread = true
		}
		m.bstate[b.ID] = bi
	}
	if bi.unread && !bi.reading && m.ctx != nil {
		bi.unread, bi.reading = false, true
		go m.readPending(b, bi, !bi.canEdit)
	}
	return bi
}

// readPending is the full Pending after the quick one of infoLocked: every file is
// read once by each run of the program, away from the interface. It gives way to a
// pass, or an edit, that counted meanwhile, and to another folder (another bi).
func (m *Manager) readPending(b books.Book, bi *bookInfo, readOnly bool) {
	for {
		m.cacheMu.Lock()
		c := LoadCache(m.cacheDir, b.ID, b.VaultID, b.ServerURL)
		m.cacheMu.Unlock()
		pending := (&Syncer{Root: bookRoot(b), Cache: c, Bases: BasesFor(m.cacheDir, b.ID), NoPush: readOnly}).Pending()
		fullRead()
		m.mu.Lock()
		if m.bstate[b.ID] != bi || !bi.reading || bi.running {
			bi.reading = false
			m.mu.Unlock()
			return
		}
		if readOnly == bi.canEdit { // the role changed: what is pending is another thing
			readOnly = !bi.canEdit
			m.mu.Unlock()
			continue
		}
		bi.counted(pending, readOnly)
		break
	}
	a, ok := m.accountFor(b)
	send := false
	if ok && len(bi.pending) > 0 && bi.canEdit {
		f := m.feeds[acctKey(a.Server, a.Username)]
		send = f != nil && f.state == books.FeedOpen && !f.rest.NetworkError
	}
	m.mu.Unlock()
	if send { // the hello found nothing to send
		m.scheduleCatchUp(a, b)
	}
	m.ping()
}

// fullRead is told of each full read (tests).
var fullRead = func() {}

// counted: pending is of a full look, made for the role that readOnly says.
func (bi *bookInfo) counted(pending []string, readOnly bool) {
	bi.pending, bi.countedReadOnly = pending, readOnly
	bi.unread, bi.reading = false, false
}

// recountLocked is for a book that may have become read-only: there a push without
// an answer waits for nothing any more, only edits do.
func (m *Manager) recountLocked(bi *bookInfo, b books.Book) {
	// (a running pass and a read count when they end)
	if bi.canEdit || bi.countedReadOnly || len(bi.pending) == 0 || bi.running {
		return
	}
	c := LoadCache(m.cacheDir, b.ID, b.VaultID, b.ServerURL)
	s := &Syncer{Root: bookRoot(b), Cache: c, NoPush: true, quick: true}
	bi.pending, bi.countedReadOnly = s.Pending(), true
	if s.partial && !bi.reading {
		bi.unread = true // infoLocked reads the rest
	}
}

func (m *Manager) accountFor(b books.Book) (account.Account, bool) {
	for _, a := range m.accounts {
		if account.SameServer(a.Server, b.ServerURL) && strings.EqualFold(a.Username, b.Account) {
			return a, true
		}
	}
	return account.Account{}, false
}

// View computes the snapshot for one book (nil-safe for unknown ids).
func (m *Manager) View(bookID string) (BookView, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.store.Registry.Get(bookID)
	if b == nil {
		return BookView{}, false
	}
	bi := m.infoLocked(*b)
	// The TUI has no live CRDT session (editor closed); "pending" is the
	// set of notes modified since their base whose push has not returned
	// 2xx (SPEC-LIVROS §4.2, CRDT-CLIENT-PROTOCOL §7.1).
	in := books.StatusInput{Book: *b, Revoked: bi.revoked, RevokeReason: bi.reason, CanEdit: bi.canEdit, CatchUp: bi.catchUp,
		Editor: books.Editor{Pending: len(bi.pending) > 0}}
	v := BookView{Book: *b, Role: bi.role, CanEdit: bi.canEdit, AccessKnown: bi.access, Mirror: bi.mirror, Cursor: bi.catchUp.Cursor, Head: bi.catchUp.Head,
		LastSynced: bi.lastSynced, Errors: append([]string(nil), bi.errs...), Dirty: append([]string(nil), bi.dirty...),
		Pending: append([]string(nil), bi.pending...), Conflicts: append([]Conflict(nil), bi.conflicts...),
		Waiting: append([]string(nil), bi.waiting...), Slug: bi.slug, MirrorGen: bi.mirrorGen, SettingsGen: bi.settingsGen, FoldersGen: bi.foldersGen}
	if bi.ent != nil {
		e := *bi.ent
		v.Ent = &e
	}
	if a, ok := m.accountFor(*b); ok {
		in.HasAccount = true
		in.TokenPresent = a.Token != ""
		v.SignedIn = in.TokenPresent && !bi.revoked
		if f := m.feeds[acctKey(a.Server, a.Username)]; f != nil {
			in.Feed, in.Rest = f.state, f.rest
			v.Feed, v.RetryIn = f.state, f.retryIn
			if f.err != nil {
				v.FeedErr = f.err.Error()
			}
		} else {
			in.Feed = books.FeedDisabled
		}
	}
	v.Status = books.BookStatus(in)
	return v, true
}

// bookFor returns the bound book for vaultID reached through account a;
// events for a vault arriving via an alternate account are ignored
// (§2.4.4).
func (m *Manager) bookForLocked(a account.Account, vaultID string) *books.Book {
	b := m.store.Registry.ByVaultID(vaultID)
	if b == nil || !account.SameServer(b.ServerURL, a.Server) || !strings.EqualFold(b.Account, a.Username) {
		return nil
	}
	return b
}

func (m *Manager) handle(a account.Account, u Update) {
	defer m.ping()
	m.mu.Lock()
	f := m.feeds[acctKey(a.Server, a.Username)]
	if f == nil {
		// The account was removed (sign-out / remove) while its feed
		// goroutine was still delivering; drop the late update.
		m.mu.Unlock()
		return
	}
	f.state, f.retryIn = u.State, u.RetryIn
	if u.Err != nil {
		f.err = u.Err
	}
	if u.State == books.FeedOpen {
		f.rest.NetworkError = false
	}
	var schedule []books.Book
	refresh := false
	var lost, revoked []books.Book
	switch p := u.Payload.(type) {
	case *Hello:
		f.err = nil
		complete := p.Protocol > 0 && p.Vaults != nil && a.UserID != "" && strings.EqualFold(a.UserID, p.UserID)
		f.hello = map[string]HelloVault{}
		for _, v := range p.Vaults {
			f.hello[v.VaultID] = v
			if m.store.Registry.ByVaultID(v.VaultID) == nil && m.store.Registry.OtherByVaultID(v.VaultID) == nil {
				refresh = true
			}
		}
		for _, b := range m.store.Registry.Books {
			if !b.IsBound() || b.VaultID == "" || !account.SameServer(b.ServerURL, a.Server) || !strings.EqualFold(b.Account, a.Username) {
				continue
			}
			bi := m.infoLocked(b)
			hv, ok := f.hello[b.VaultID]
			if !ok {
				bi.revoked, bi.reason = true, "removed"
				if complete && !bi.lost {
					lost = append(lost, b)
				}
				continue
			}
			bi.revoked, bi.reason = false, ""
			m.reachable(bi, b)
			bi.canEdit, bi.role, bi.access = hv.CanEdit, hv.Role, true
			m.recountLocked(bi, b)
			bi.ent = mergeAccess(bi.ent, hv.Access)
			bi.catchUp.Head = hv.Seq
			// Pending local edits (made offline) are flushed on reconnect
			// through the same loop. A lower seq may be a restored server: only
			// the answer of /changes says so (WentBack).
			if hv.Seq != bi.catchUp.Cursor || bi.catchUp.Phase == books.CatchUpFailed || len(bi.pending) > 0 {
				schedule = append(schedule, b)
			} else {
				bi.lastSynced = m.Now()
			}
		}
	case *VaultHead:
		if b := m.bookForLocked(a, p.VaultID); b != nil {
			bi := m.infoLocked(*b)
			if p.Seq > bi.catchUp.Head {
				bi.catchUp.Head = p.Seq
			}
			if bi.catchUp.Head > bi.catchUp.Cursor {
				schedule = append(schedule, *b)
			}
		}
	case *VaultAccess:
		if b := m.bookForLocked(a, p.VaultID); b != nil {
			bi := m.infoLocked(*b)
			bi.canEdit, bi.role, bi.revoked, bi.reason, bi.access = p.CanEdit, p.Role, false, "", true
			m.recountLocked(bi, *b)
			m.reachable(bi, *b)
			bi.ent = mergeAccess(bi.ent, p.Access)
		} else if m.store.Registry.ByVaultID(p.VaultID) == nil && m.store.Registry.OtherByVaultID(p.VaultID) == nil {
			refresh = true
		}
	case *VaultRevoked:
		if b := m.bookForLocked(a, p.VaultID); b != nil {
			bi := m.infoLocked(*b)
			bi.revoked, bi.reason, bi.lost = true, p.Reason, true
			revoked = append(revoked, *b)
			n, _ := notestate.Unsent(b.ServerURL, b.Account, b.ID)
			_ = notestate.WipeBook(b.ServerURL, b.Account, b.ID) // drafts, read markers, recovered texts (LGPD)
			if n > 0 {
				m.notices = append(m.notices, i18n.N(i18n.CliFeedRevokedUnsent, n, b.Name, n))
			} else {
				m.notices = append(m.notices, i18n.T(i18n.CliFeedLostAccess, b.Name))
			}
		}
	case *VaultUpdated:
		if b := m.bookForLocked(a, p.VaultID); b != nil {
			if slices.Contains(p.Fields, "settings") {
				m.infoLocked(*b).settingsGen++
			}
			if slices.Contains(p.Fields, "folders") {
				m.infoLocked(*b).folderResync = true
				m.infoLocked(*b).foldersGen++
				schedule = append(schedule, *b)
			}
			go m.refreshVault(a, *b)
		}
	}
	m.mu.Unlock()
	for _, b := range schedule {
		m.scheduleCatchUp(a, b)
	}
	if len(revoked) > 0 {
		go func() {
			for _, b := range revoked { // the texts kept to merge with (LGPD)
				m.forgetIf(b, false, func(bi *bookInfo) bool { return bi.revoked })
			}
			m.ping()
		}()
	}
	if len(lost) > 0 && m.ctx != nil {
		go func() {
			for _, b := range lost {
				m.confirmLost(a, b)
			}
		}()
	}
	if refresh {
		go m.refreshBooks()
	}
}

// reachable: the server shows b to its account, so its texts are in view.
func (m *Manager) reachable(bi *bookInfo, b books.Book) {
	bi.lost = false
	notestate.Found(b.ServerURL, b.Account, b.ID)
}

// confirmLost asks the server for a book its hello did not list. Its "no such
// book for you" takes the book's unsent texts out of view and says where they
// are, once. It deletes none of them: a server can give that answer by a fault,
// and one restored from a backup gives it truthfully. Only old drafts go, 30
// days after the first confirmed loss (expireDrafts).
func (m *Manager) confirmLost(a account.Account, b books.Book) {
	if !m.saysLost(a, b) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.bookForLocked(a, b.VaultID)
	if cur == nil || cur.ID != b.ID || m.feeds[acctKey(a.Server, a.Username)] == nil {
		return
	}
	bi := m.infoLocked(*cur)
	if !bi.revoked || bi.lost {
		return
	}
	bi.lost = true
	notestate.Hide(cur.ServerURL, cur.Account, cur.ID, true)
	since := notestate.LostSince(cur.ServerURL, cur.Account, cur.ID, m.Now())
	if n, dirs := notestate.Unsent(cur.ServerURL, cur.Account, cur.ID); n > 0 && !bi.told {
		bi.told = true
		m.notices = append(m.notices, i18n.N(i18n.CliFeedLostUnsent, n, cur.Name, i18n.DayMonthYear(since.Local()), n, shortDirs(dirs)))
	}
	if !bi.access && m.Now().Sub(since) > notestate.RecoveredFor {
		go m.expireDrafts(a, b)
	}
	m.ping()
}

// saysLost asks the server for the book: true only for its own "no such book
// for you".
func (m *Manager) saysLost(a account.Account, b books.Book) bool {
	_, vapi, err := m.API(a)
	if err != nil || vapi == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
	defer cancel()
	v, err := vapi.GetVault(ctx, b.VaultID)
	if err == nil && v != nil && strings.EqualFold(v.ID, b.VaultID) {
		m.mu.Lock()
		m.reachable(m.infoLocked(b), b)
		m.mu.Unlock()
	}
	var ae *account.APIError
	return errors.As(err, &ae) && ae.Status == 404 && ae.Code == "not_found"
}

// expireDrafts deletes the comment drafts of a book lost for longer than
// notestate.RecoveredFor that nobody changed for as long, and its read markers.
// The server is asked again first, later than a
// failed read of its database can last (30 s), and a book it gave access to at
// any time in this run keeps them all.
func (m *Manager) expireDrafts(a account.Account, b books.Book) {
	select {
	case <-m.ctx.Done():
		return
	case <-time.After(m.askAgain):
	}
	if !m.saysLost(a, b) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.bookForLocked(a, b.VaultID)
	if cur == nil || cur.ID != b.ID || m.feeds[acctKey(a.Server, a.Username)] == nil {
		return
	}
	if bi := m.infoLocked(*cur); !bi.lost || bi.access {
		return
	}
	if n := notestate.ExpireLost(cur.ServerURL, cur.Account, cur.ID, m.Now()); n > 0 {
		m.notices = append(m.notices, i18n.N(i18n.CliFeedLostExpired, n, cur.Name, n))
		m.ping()
	}
}

// shortDirs joins folders for a notice, the home folder as ~.
func shortDirs(dirs []string) string {
	home, _ := os.UserHomeDir()
	out := slices.Clone(dirs)
	for i, d := range out {
		if rest, ok := strings.CutPrefix(d, home+string(filepath.Separator)); ok && home != "" {
			out[i] = filepath.Join("~", rest)
		}
	}
	return strings.Join(out, ", ")
}

func (m *Manager) refreshVault(a account.Account, b books.Book) {
	_, vapi, err := m.API(a)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
	defer cancel()
	v, err := vapi.GetVault(ctx, b.VaultID)
	if err != nil || v.Name == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur := m.store.Registry.Get(b.ID); cur != nil && cur.Name != v.Name {
		cur.Name = v.Name
		_ = m.store.Save()
	}
	if v.Federation != nil && v.Federation.Status == "severed" {
		m.notices = append(m.notices, i18n.T(i18n.CliFeedSevered, books.Host(v.Federation.HomeURL)))
	}
	m.ping()
}

// refreshBooks lists every account's vaults and reconciles (§2.4).
func (m *Manager) refreshBooks() {
	ctx, cancel := context.WithTimeout(m.ctx, 60*time.Second)
	defer cancel()
	listings, _ := m.ListAll(ctx, m.Accounts())
	m.mu.Lock()
	res := books.Reconcile(m.store.Registry, listings, m.Now(), func() string { return newUUID() })
	if res.Changed() && !m.store.Registry.ReadOnly {
		_ = m.store.Save()
	}
	m.noteAccessLocked(listings)
	for srv, n := range res.AddedByServer {
		m.notices = append(m.notices, i18n.N(i18n.CliFeedBooksAdded, n, n, books.Host(srv)))
	}
	for _, bn := range res.Banners {
		m.notices = append(m.notices, bn.Text())
	}
	m.mu.Unlock()
	m.ping()
}

// NoteAccess records the access the listings report (what refreshBooks
// does after reconciling; also how tests give a book an access level).
func (m *Manager) NoteAccess(listings []books.Listing) {
	m.mu.Lock()
	m.noteAccessLocked(listings)
	m.mu.Unlock()
	m.ping()
}

// noteAccessLocked records what the vault listings say about each bound
// book's access (SPEC-PARTE2 §2.2): the mirror flag always, role and
// can_edit only until the feed's hello / vault.access (which are live)
// have spoken.
func (m *Manager) noteAccessLocked(listings []books.Listing) {
	for _, l := range listings {
		for _, v := range l.Vaults {
			for _, b := range m.store.Registry.Books {
				if !b.IsBound() || b.VaultID != v.VaultID || !account.SameServer(b.ServerURL, l.ServerURL) || !strings.EqualFold(b.Account, l.Account) {
					continue
				}
				bi := m.infoLocked(b)
				bi.mirror, bi.slug = v.Mirror, v.Slug
				m.reachable(bi, b)
				if v.Access != nil {
					// Kind and group come from the listing; a live
					// feed's access object wins over a listed one.
					e := *v.Access
					if bi.ent != nil && bi.access && bi.ent.Level != "" {
						e.Level, e.ReadOnly, e.Via, e.Ceilings = bi.ent.Level, bi.ent.ReadOnly, bi.ent.Via, bi.ent.Ceilings
					}
					bi.ent = &e
				} else {
					bi.ent = nil
				}
				if !bi.access && v.CanEdit != nil {
					bi.canEdit, bi.role, bi.access = *v.CanEdit, v.Role, true
					m.recountLocked(bi, b)
				}
			}
		}
	}
}

func (m *Manager) scheduleCatchUp(a account.Account, b books.Book) {
	m.mu.Lock()
	bi := m.infoLocked(b)
	if bi.running {
		bi.again = true
		m.mu.Unlock()
		return
	}
	bi.running = true
	bi.catchUp.Phase = books.CatchUpRunning
	m.mu.Unlock()
	go m.runCatchUp(a, b)
}

// bookRoot is the book's folder when it exists on this device.
func bookRoot(b books.Book) string {
	if p := b.AbsPath(); p != "" {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return ""
}

// LocalEdit tells the manager a note in the book was changed on disk by
// this client (editor closed, checkbox toggled). The pending set is
// recomputed at once; when the account's feed is open the edit is pushed
// right away through the same catch-up + flush loop. Offline nothing is
// queued — the pending count stays visible until the next sync.
func (m *Manager) LocalEdit(bookID string) {
	m.mu.Lock()
	b := m.store.Registry.Get(bookID)
	if b == nil || !b.IsBound() || b.VaultID == "" {
		m.mu.Unlock()
		return
	}
	book := *b
	bi := m.infoLocked(book)
	running, readOnly := bi.running, !bi.canEdit
	a, ok := m.accountFor(book)
	var open bool
	if ok {
		if f := m.feeds[acctKey(a.Server, a.Username)]; f != nil {
			open = f.state == books.FeedOpen && !f.rest.NetworkError
		}
	}
	m.mu.Unlock()
	if ok && open && m.ctx != nil {
		m.scheduleCatchUp(a, book)
		return
	}
	if running {
		return // the running loop recomputes pending when it ends
	}
	c := LoadCache(m.cacheDir, book.ID, book.VaultID, book.ServerURL)
	pending := (&Syncer{Root: bookRoot(book), Cache: c, Bases: BasesFor(m.cacheDir, book.ID), NoPush: readOnly}).Pending()
	m.mu.Lock()
	if m.bstate[book.ID] == bi && !bi.running {
		bi.counted(pending, readOnly)
		m.recountLocked(bi, book) // the role may have changed
	}
	m.mu.Unlock()
	m.ping()
}

// flushResult reports a pending-edit flush.
type flushResult struct {
	pushed    int
	conflicts []Conflict
	errs      []string
	err       error // first network error (flush stopped)
}

// flushPending pushes every note modified since its base (Syncer.Push:
// 3-way merge, or keep-both on conflict). It stops at the first network
// error; other per-note failures are recorded and the note stays pending.
func flushPending(ctx context.Context, s *Syncer) flushResult {
	var fr flushResult
	for _, p := range s.PendingPaths() {
		res, err := s.Push(ctx, p)
		if err != nil {
			if isNetworkErr(err) || ctx.Err() != nil || errors.Is(err, account.ErrUnauthorized) {
				fr.err = err
				return fr
			}
			fr.errs = append(fr.errs, s.rel(p)+": "+err.Error())
			continue
		}
		switch res.Outcome {
		case PushMerged:
			fr.pushed++
		case PushConflict:
			fr.pushed++
			fr.conflicts = append(fr.conflicts, Conflict{Path: res.Path, Copy: res.Copies(), Lineage: res.Lineage})
		}
	}
	return fr
}

func (m *Manager) runCatchUp(a account.Account, b books.Book) {
	for {
		api, _, err := m.API(a)
		var res CatchUpResult
		var fr flushResult
		m.cacheMu.Lock()
		cache := LoadCache(m.cacheDir, b.ID, b.VaultID, b.ServerURL)
		m.cacheMu.Unlock()
		root := bookRoot(b)
		if root != "" && err == nil {
			// The mark in the folder wins over a row that says nothing: an older
			// program may have dropped its `keeper`.
			if kept := books.Marked(root); kept != nil {
				err = kept
			}
		}
		m.mu.Lock()
		canEdit := m.infoLocked(b).canEdit
		folderResync := m.infoLocked(b).folderResync
		m.infoLocked(b).folderResync = false
		m.mu.Unlock()
		s := &Syncer{VaultID: b.VaultID, Root: root, Cache: cache, Bases: BasesFor(m.cacheDir, b.ID), NoPush: !canEdit, Now: m.Now, FolderResync: folderResync}
		s.SaveCache = func() error {
			m.cacheMu.Lock()
			defer m.cacheMu.Unlock()
			return cache.Save(m.cacheDir, b.ID)
		}
		s.Moving = m.moving(b)
		s.Rekeyed = func(oldID, newID string) {
			m.mu.Lock()
			defer m.mu.Unlock()
			bi := m.infoLocked(b)
			if bi.rekeyed == nil {
				bi.rekeyed = map[string]string{}
			}
			bi.rekeyed[oldID] = newID
		}
		s.Freed = func(rel string, at time.Time) {
			m.mu.Lock()
			defer m.mu.Unlock()
			bi := m.infoLocked(b)
			if bi.freed == nil {
				bi.freed = map[string]time.Time{}
			}
			bi.freed[rel] = at
		}
		if err == nil {
			if napi, ok := api.(NoteAPI); ok {
				s.API = napi
			} else {
				s.API, s.NoPush = pullOnly{api}, true
			}
			ctx, cancel := context.WithTimeout(m.ctx, 5*time.Minute)
			res, err = s.CatchUp(ctx, api)
			if err == nil && root != "" && !s.NoPush {
				fr = flushPending(ctx, s)
				err = fr.err
			}
			cancel()
		}
		var pending []string
		if root != "" {
			pending = s.Pending()
		}
		m.cacheMu.Lock()
		m.mu.Lock()
		bi := m.infoLocked(b)
		for _, w := range bi.wrote {
			cache.wrote(root, w)
		}
		bi.wrote = nil
		f := m.feeds[acctKey(a.Server, a.Username)]
		bi.catchUp.Cursor = cache.Cursor
		if res.Restored || res.Head > bi.catchUp.Head {
			bi.catchUp.Head = res.Head
		}
		if res.Stats.Changed() || fr.pushed > 0 {
			bi.mirrorGen++
		}
		bi.dirty = res.Stats.Dirty
		bi.counted(pending, s.NoPush)
		for _, c := range append(res.Stats.Conflicts, fr.conflicts...) {
			bi.conflicts = append(bi.conflicts, c)
			if c.Lineage {
				m.notices = append(m.notices, i18n.T(i18n.CliFeedConflictLineage, c.Path, c.Copy))
			} else {
				m.notices = append(m.notices, i18n.T(i18n.CliFeedConflict, c.Path, c.Copy))
			}
		}
		if len(bi.conflicts) > 5 {
			bi.conflicts = bi.conflicts[len(bi.conflicts)-5:]
		}
		for _, e := range append(res.Stats.Errors, fr.errs...) {
			bi.errs = append(bi.errs, i18n.T(i18n.CliFeedPushErr, m.Now().Format("15:04:05"), e))
		}
		if n := len(res.Stats.Restored); n > 0 {
			m.notices = append(m.notices, i18n.N(i18n.CliFeedRestored, n, b.Name, n))
		}
		for _, p := range res.Stats.Unsynced {
			m.notices = append(m.notices, i18n.T(i18n.EntFeedUnsynced, p))
		}
		if err != nil && folderResync && s.FolderResync {
			bi.folderResync = true // the relist failed: try again next pass
		}
		for _, e := range res.Stats.Refused {
			bi.errs = append(bi.errs, i18n.T(i18n.CliFeedPullErr, m.Now().Format("15:04:05"), e))
		}
		switch {
		case err == nil:
			bi.catchUp.Phase, bi.catchUp.Failures, bi.catchUp.Reason = books.CatchUpIdle, 0, ""
			if f != nil {
				f.rest = books.RestHealth{}
			}
			if bi.catchUp.Cursor >= bi.catchUp.Head && len(pending) == 0 {
				bi.lastSynced = m.Now()
				cache.LastSyncedAt = bi.lastSynced
			}
		case errors.Is(err, account.ErrUnauthorized):
			bi.catchUp.Phase = books.CatchUpIdle
			if f != nil {
				f.rest.Unauthorized = true
			}
		case isNetworkErr(err):
			bi.catchUp.Phase = books.CatchUpIdle
			if f != nil {
				f.rest.NetworkError = true
			}
		default:
			bi.catchUp.Phase = books.CatchUpFailed
			bi.catchUp.Failures++
			bi.catchUp.Reason = err.Error()
		}
		if err != nil {
			bi.errs = append(bi.errs, m.Now().Format("15:04:05")+" "+err.Error())
		}
		if len(bi.errs) > 5 {
			bi.errs = bi.errs[len(bi.errs)-5:]
		}
		again := bi.again && err == nil
		bi.again = false
		if !again {
			bi.running = false
		} else {
			bi.catchUp.Phase = books.CatchUpRunning
		}
		m.mu.Unlock()
		_ = cache.Save(m.cacheDir, b.ID)
		m.mu.Lock()
		done := m.infoLocked(b)
		done.moving, done.rekeyed, done.freed = nil, nil, nil // the cache has them now
		m.waitLocked(done, b, waitingIn(root, cache))
		if !again {
			m.recountLocked(done, b) // the role may have changed
		}
		forget := !again && done.forget
		if forget {
			done.forget = false
		}
		m.mu.Unlock()
		if forget {
			m.forgetBases(b, false)
		}
		m.cacheMu.Unlock()
		m.ping()
		if !again {
			return
		}
	}
}

// waitingIn is the canvases of c that wait and are there, sorted.
func waitingIn(root string, c *BookCache) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(c.Waiting)), func(rel string) bool {
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
		return root == "" || err != nil
	})
}

// waitLocked keeps which canvases wait and says once when there are new ones.
func (m *Manager) waitLocked(bi *bookInfo, b books.Book, now []string) {
	fresh := slices.DeleteFunc(slices.Clone(now), func(rel string) bool { return slices.Contains(bi.waiting, rel) })
	bi.waiting = now
	if n := len(fresh); n > 0 {
		m.notices = append(m.notices, i18n.N(i18n.CliFeedCanvasWaits, n, b.Name, n, fresh[0]))
	}
}

// movingFile is where a file is now and the id of its note; at is zero while it
// is being moved.
type movingFile struct {
	to, id string
	at     time.Time
}

// moving is Syncer.Moving for a pass of b: the cache on disk knows of a move
// only when the pass is over.
func (m *Manager) moving(b books.Book) func(from, to, id string) func(time.Time, error) {
	return func(from, to, id string) func(time.Time, error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		bi := m.infoLocked(b)
		was, now := bi.moving, map[string]movingFile{}
		for k, mv := range was {
			if mv.to == from { // moved before in this pass
				mv.to, mv.id = to, id
			}
			now[k] = mv
		}
		now[from] = movingFile{to: to, id: id}
		bi.moving = now
		return func(at time.Time, err error) {
			m.mu.Lock()
			defer m.mu.Unlock()
			bi := m.infoLocked(b)
			if err != nil {
				bi.moving = was
				return
			}
			now[from] = movingFile{to, id, at}
		}
	}
}

func isNetworkErr(err error) bool {
	return err != nil && (strings.HasPrefix(err.Error(), "network:") || errors.Is(err, context.DeadlineExceeded))
}

// Ensure *account.Client satisfies the interfaces.
var (
	_ ChangesAPI = (*account.Client)(nil)
	_ VaultAPI   = (*account.Client)(nil)
)

// SetActive records the active book in books.yaml (TUI-only `active`).
func (m *Manager) SetActive(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.store.Registry.SetActive(id, m.Now()); err != nil {
		return err
	}
	return m.store.Save()
}

// Move reorders a book in picker order (J/K) and saves.
func (m *Manager) Move(id string, delta int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.store.Registry.Move(id, delta) {
		return nil
	}
	return m.store.Save()
}

// BookByPath returns the registered book whose folder is absPath.
func (m *Manager) BookByPath(absPath string) (books.Book, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b := m.store.Registry.ByPath(absPath); b != nil {
		return *b, true
	}
	return books.Book{}, false
}

// UpdateRegistry applies fn to the in-memory registry and, when fn reports
// a change, saves books.yaml. Books whose folder changed lose their cached
// per-book state (pending set, cursor) so it is recomputed from the new
// folder. Used by clone-in-place and "link existing folder" so the file
// and the manager never disagree.
func (m *Manager) UpdateRegistry(fn func(reg *books.Registry) bool) error {
	m.mu.Lock()
	before := map[string]string{}
	for _, b := range m.store.Registry.Books {
		before[b.ID] = b.Path
	}
	changed := fn(m.store.Registry)
	var err error
	if changed {
		err = m.store.Save()
		for _, b := range m.store.Registry.Books {
			if p, ok := before[b.ID]; !ok || p != b.Path {
				delete(m.bstate, b.ID)
			}
		}
	}
	m.mu.Unlock()
	if changed {
		m.ping()
	}
	return err
}

// mergeAccess applies a feed "access" object onto the known enterprise
// access (keeping the listed kind and group). nil in = unchanged.
func mergeAccess(cur *books.Access, in *account.VaultAccess) *books.Access {
	if in == nil {
		return cur
	}
	var e books.Access
	if cur != nil {
		e = *cur
	}
	n := books.AccessFrom(account.RemoteVault{Access: in})
	e.Level, e.ReadOnly, e.Via, e.Ceilings = n.Level, n.ReadOnly, n.Via, n.Ceilings
	return &e
}
