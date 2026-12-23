package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
)

func booksUsage() string { return i18n.T(i18n.CliUsageBooks) }

// openBooks is swapped by tests.
var openBooks = books.Open

func runBooksCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return runBooksList(nil, stdout, stderr)
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, booksUsage())
		return 0
	case "list", "ls":
		return runBooksList(args[1:], stdout, stderr)
	case "refresh":
		return runBooksRefresh(args[1:], stdout, stderr)
	case "link":
		return runBooksLink(args[1:], stdout, stderr)
	case "unlink":
		return runBooksUnlink(args[1:], stdout, stderr)
	case "rename":
		return runBooksRename(args[1:], stdout, stderr)
	case "use", "switch":
		return runBooksUse(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, i18n.T(i18n.CliBooksErrUnknownSub), args[0])
		fmt.Fprint(stderr, booksUsage())
		return 64
	}
}

func loadBooks(stdout, stderr io.Writer) (*books.Store, int) {
	st, err := openBooks()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadBooksYaml), err)
		return nil, 1
	}
	if st.Migrated {
		fmt.Fprintf(stdout, i18n.T(i18n.CliBooksImported),
			len(st.Registry.Books), st.Path)
	}
	if st.Registry.ReadOnly {
		fmt.Fprintf(stderr, i18n.T(i18n.CliBooksWarnReadOnly),
			st.Path, strings.Join(st.Registry.Problems, "; "))
	}
	return st, 0
}

func saveBooks(st *books.Store, stderr io.Writer) int {
	if err := st.Save(); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrWriteBooksYaml), err)
		return 1
	}
	return 0
}

// bookBinding is the one-line "where does it sync" label.
func bookBinding(b books.Book) string {
	switch {
	case !b.IsBound():
		return "local"
	case b.IncompleteBinding():
		return b.Account + "@" + books.Host(b.ServerURL) + i18n.T(i18n.CliBooksIncompleteBinding)
	default:
		return b.Account + "@" + books.Host(b.ServerURL)
	}
}

func runBooksList(args []string, stdout, stderr io.Writer) int {
	withAccess := false
	for _, a := range args {
		if a == "--help" || a == "-h" {
			fmt.Fprint(stdout, booksUsage())
			return 0
		}
		if a == "--access" {
			withAccess = true
			continue
		}
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrUnknownFlagLine), a)
		return 64
	}
	st, code := loadBooks(stdout, stderr)
	if code != 0 {
		return code
	}
	reg := st.Registry
	if len(reg.Books) == 0 {
		fmt.Fprintln(stdout, i18n.T(i18n.CliBooksNone))
		return 0
	}
	active := reg.ActiveBook()
	var live *liveAccess
	if withAccess {
		live = fetchLiveAccess(reg.Books)
	}
	for i, b := range reg.Books {
		mark := " "
		if active != nil && active.ID == b.ID {
			mark = "*"
		}
		fmt.Fprintf(stdout, "%s %d  %-28s  %s\n", mark, i+1, truncateMiddle(b.Name, 28), bookBinding(b))
		if b.Path != "" {
			fmt.Fprintf(stdout, i18n.T(i18n.CliBooksPath), termsafe.Name(b.Path))
		} else if b.IsBound() {
			fmt.Fprintln(stdout, i18n.T(i18n.CliBooksPathNone))
		}
		if line := live.line(b); line != "" {
			fmt.Fprintln(stdout, "      "+line)
		}
	}
	return 0
}

// liveAccess is what the servers said about each bound book's access
// (SPEC-ENTERPRISE §5.5) for `lumi vaults --access` (the plain list stays
// offline and fast): kind, level, "via grupo …"
// and the read-only seal, or "sem acesso" when an account that answered
// no longer lists the book. Unreachable accounts say nothing.
type liveAccess struct {
	listed map[string]bool              // account key -> answered
	vaults map[string]books.RemoteVault // account key + vault id
}

func liveKey(server, user string) string {
	return strings.TrimRight(strings.ToLower(server), "/") + "|" + strings.ToLower(user)
}

// fetchLiveAccess lists the vaults of every account that has a bound
// book (4 s budget, errors ignored: the listing works offline).
func fetchLiveAccess(bs []books.Book) *liveAccess {
	file, err := account.Load()
	if err != nil || len(file.Accounts) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, b := range bs {
		if b.IsBound() && b.VaultID != "" {
			want[liveKey(b.ServerURL, b.Account)] = true
		}
	}
	var accts []account.Account
	for _, a := range file.Accounts {
		if want[liveKey(a.Server, a.Username)] && a.Token != "" {
			accts = append(accts, a)
		}
	}
	if len(accts) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	listings, _ := books.FetchListings(ctx, accts, nil)
	la := &liveAccess{listed: map[string]bool{}, vaults: map[string]books.RemoteVault{}}
	for _, l := range listings {
		k := liveKey(l.ServerURL, l.Account)
		la.listed[k] = true
		for _, v := range l.Vaults {
			la.vaults[k+"|"+strings.ToLower(v.VaultID)] = v
		}
	}
	return la
}

func (la *liveAccess) line(b books.Book) string {
	if la == nil || !b.IsBound() || b.VaultID == "" {
		return ""
	}
	k := liveKey(b.ServerURL, b.Account)
	if !la.listed[k] {
		return ""
	}
	v, ok := la.vaults[k+"|"+strings.ToLower(b.VaultID)]
	if !ok {
		return i18n.T(i18n.EntAccessNone)
	}
	return accessSummary(v)
}

// accessSummary is "acesso: edição · grupo Engenharia · via grupo
// engenharia" ("" when the server has no organization and nothing
// beyond the role is known).
func accessSummary(v books.RemoteVault) string {
	e := v.Access
	if e == nil {
		return ""
	}
	var parts []string
	lvl := ""
	switch {
	case v.Mirror || e.HasCeiling("mirror"):
		lvl = i18n.T(i18n.AccessMirror)
	case e.Level == "admin":
		lvl = i18n.T(i18n.AccessAdmin)
	case e.Level == "edit":
		lvl = i18n.T(i18n.AccessEdit)
	case e.Level == "comment":
		lvl = i18n.T(i18n.AccessComments)
	case e.Level == "read":
		lvl = i18n.T(i18n.AccessRead)
	}
	if lvl != "" {
		parts = append(parts, i18n.T(i18n.AccessMenuNoRole, lvl))
	}
	if e.ReadOnly {
		parts = append(parts, i18n.T(i18n.AccessReadOnly))
	}
	for _, p := range []string{e.KindText(), e.ViaText(), e.CeilingsText()} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " · ")
}

func runBooksRefresh(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "--help" || args[0] == "-h" {
			fmt.Fprint(stdout, booksUsage())
			return 0
		}
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrUnexpectedArg), args[0])
		return 64
	}
	st, code := loadBooks(stdout, stderr)
	if code != 0 {
		return code
	}
	file, err := account.Load()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccounts), err)
		return 1
	}
	if len(file.Accounts) == 0 {
		fmt.Fprintln(stdout, i18n.T(i18n.CliNoAccounts))
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	listings, errs := books.FetchListings(ctx, file.Accounts, nil)
	for _, e := range errs {
		fmt.Fprintf(stderr, i18n.T(i18n.CliWarnV), e)
	}
	res := books.Reconcile(st.Registry, listings, time.Now(), mustNewID)
	for srv, n := range res.AddedByServer {
		fmt.Fprintf(stdout, i18n.T(i18n.CliBooksAddedFrom), n, books.Host(srv))
	}
	for _, bn := range res.Banners {
		fmt.Fprintf(stdout, i18n.T(i18n.CliBooksNoticeSwitch), bn.BookName, bn.Text(), bn.BookName)
	}
	for _, id := range res.Missing {
		if b := st.Registry.Get(id); b != nil {
			fmt.Fprintf(stdout, i18n.T(i18n.CliBooksLostAccess), b.Name, books.Host(b.ServerURL), b.ID)
		}
	}
	if res.Changed() {
		if code := saveBooks(st, stderr); code != 0 {
			return code
		}
	}
	if !res.Changed() && len(res.Missing) == 0 {
		fmt.Fprintln(stdout, i18n.T(i18n.CliBooksUpToDate))
	}
	if len(errs) > 0 {
		return 2
	}
	return 0
}

func mustNewID() string {
	id, err := newVaultID()
	if err != nil {
		panic(err)
	}
	return id
}

type booksLinkOpts struct {
	Target, Name, Server, Account, Vault string

	// Upload mode (SPEC-LIVROS-SERVIDORES §2.1).
	Create, DryRun, Resume, JSON, Yes, JobInBook, NoWriteIDs bool
	Into                                                     string
}

// upload reports the flags that turn `link` into an upload job.
func (o booksLinkOpts) upload() bool { return o.Create || o.Into != "" || o.Resume }

func parseBooksLinkArgs(args []string) (booksLinkOpts, error) {
	var o booksLinkOpts
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf(i18n.T(i18n.CliErrFlagNeedsValue), a)
			}
			i++
			return args[i], nil
		}
		var err error
		switch a {
		case "--name":
			o.Name, err = val()
		case "--server":
			o.Server, err = val()
		case "--account":
			o.Account, err = val()
		case "--vault":
			o.Vault, err = val()
		case "--into":
			o.Into, err = val()
		case "--create":
			o.Create = true
		case "--dry-run":
			o.DryRun = true
		case "--resume":
			o.Resume = true
		case "--json":
			o.JSON = true
		case "--yes", "-y":
			o.Yes = true
		case "--job-in-book":
			o.JobInBook = true
		case "--no-write-ids":
			o.NoWriteIDs = true
		default:
			if strings.HasPrefix(a, "-") {
				return o, fmt.Errorf(i18n.T(i18n.CliErrUnknownFlagQ), a)
			}
			pos = append(pos, a)
		}
		if err != nil {
			return o, err
		}
	}
	if len(pos) != 1 {
		return o, errors.New(i18n.T(i18n.CliBooksLinkOneArg))
	}
	o.Target = pos[0]
	if o.Create && o.Into != "" {
		return o, errors.New(i18n.T(i18n.LinkErrCreateInto))
	}
	if o.upload() {
		if o.Vault != "" {
			return o, errors.New(i18n.T(i18n.LinkErrVaultFlag))
		}
		if o.Server == "" && !o.Resume {
			return o, errors.New(i18n.T(i18n.LinkErrNeedsServer))
		}
		return o, nil
	}
	if (o.Account != "" || o.Vault != "") && o.Server == "" {
		return o, errors.New(i18n.T(i18n.CliBooksLinkNeedsServer))
	}
	return o, nil
}

func runBooksLink(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprint(stdout, booksUsage())
		return 0
	}
	o, err := parseBooksLinkArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorUsage), err, booksUsage())
		return 64
	}
	if o.upload() {
		return runBooksLinkUpload(o, stdout, stderr)
	}
	st, code := loadBooks(stdout, stderr)
	if code != 0 {
		return code
	}
	reg := st.Registry

	// Resolve the target: an existing directory, or an existing book.
	var book *books.Book
	abs := ""
	if info, err := os.Stat(books.ExpandHome(o.Target)); err == nil && info.IsDir() {
		abs, _ = filepath.Abs(books.ExpandHome(o.Target))
		book = reg.ByPath(abs)
	} else if book = reg.Find(o.Target); book == nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliBooksNotDirNorBook), o.Target)
		return 1
	}

	dir := abs
	if dir == "" {
		dir = book.AbsPath()
	}
	if dir != "" {
		if err := reg.KeptBy(dir); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
			return 1
		}
	}

	if o.Server == "" {
		if book != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliBooksAlreadyRegistered), abs, book.Name)
			return 2
		}
		name := o.Name
		if name == "" {
			name = filepath.Base(abs)
		}
		b, err := reg.Add(books.Book{ID: mustNewID(), Name: name, Kind: books.KindLocal, Path: books.EncodeHome(abs)})
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
			return 1
		}
		if code := saveBooks(st, stderr); code != 0 {
			return code
		}
		fmt.Fprintf(stdout, i18n.T(i18n.CliBooksLinkedLocal), b.Name, abs)
		return 0
	}

	// Binding to a server vault.
	server, err := account.NormalizeServerURL(o.Server)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 64
	}
	if !account.IsInsecureAllowed(server) {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrPlainHTTP), server)
		return 1
	}
	acc, code := lookupAccount(server, o.Account, stderr)
	if code != 0 {
		return code
	}
	client, err := account.NewClient(server)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	client.SetToken(acc.Token)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vaults, err := client.ListVaults(ctx)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrListVaults), err)
		return 1
	}
	want := o.Vault
	var hint []string
	if book != nil {
		hint = append(hint, book.ID, book.VaultID, book.Name)
	}
	if abs != "" {
		hint = append(hint, filepath.Base(abs), books.ReadFolderVaultID(abs))
	}
	remote := matchVault(vaults, want, hint)
	if remote == nil {
		if want == "" {
			fmt.Fprintf(stderr, i18n.T(i18n.CliBooksInferVault), len(vaults), server)
		} else {
			fmt.Fprintf(stderr, i18n.T(i18n.CliBooksVaultNotFound), want, server)
		}
		return 1
	}
	if other := reg.ByVaultID(remote.ID); other != nil && (book == nil || other.ID != book.ID) {
		fmt.Fprintf(stderr, i18n.T(i18n.CliBooksVaultAlreadyBound), remote.Name, other.Name)
		return 1
	}
	if other := reg.OtherByVaultID(remote.ID); other != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), &books.KeptError{Path: other.AbsPath(), Keeper: other.Keeper})
		return 1
	}
	if book == nil {
		name := o.Name
		if name == "" {
			name = remote.Name
		}
		nb := books.Book{ID: mustNewID(), Name: name, Kind: books.KindBound, Path: books.EncodeHome(abs)}
		if !reg.HasID(remote.ID) {
			nb.ID = strings.ToLower(remote.ID)
		}
		if book, err = reg.Add(nb); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
			return 1
		}
	}
	book.Kind = books.KindBound
	book.ServerURL = server
	book.Account = acc.Username
	book.VaultID = strings.ToLower(remote.ID)
	book.Name = remote.Name // bound books cache the server name; no local alias
	if code := saveBooks(st, stderr); code != 0 {
		return code
	}
	fmt.Fprintf(stdout, i18n.T(i18n.CliBooksBound), book.Name, acc.Username, books.Host(server), remote.Slug)
	if book.Path != "" {
		fmt.Fprintf(stdout, i18n.T(i18n.CliBooksPushHint), server, remote.Slug, book.AbsPath(), acc.Username)
	}
	return 0
}

// matchVault resolves --vault (slug or id) or, without it, the first hint
// that equals a vault id or slug.
func matchVault(vaults []account.RemoteVault, want string, hints []string) *account.RemoteVault {
	try := []string{want}
	if want == "" {
		try = hints
	}
	for _, h := range try {
		if h == "" {
			continue
		}
		for i, v := range vaults {
			if strings.EqualFold(v.ID, h) || v.Slug == h {
				return &vaults[i]
			}
		}
	}
	return nil
}

func runBooksUnlink(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
			fmt.Fprint(stdout, booksUsage())
			return 0
		}
		fmt.Fprint(stderr, i18n.T(i18n.CliBooksUnlinkOneArg))
		return 64
	}
	st, code := loadBooks(stdout, stderr)
	if code != 0 {
		return code
	}
	b := st.Registry.Find(args[0])
	if b == nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliBooksNoMatch), args[0])
		return 2
	}
	name := b.Name
	if b.IsBound() && b.Path != "" {
		b.Unbind()
		fmt.Fprintf(stdout, i18n.T(i18n.CliBooksNowLocal), name)
	} else {
		st.Registry.Remove(b.ID)
		fmt.Fprintf(stdout, i18n.T(i18n.CliBooksRemoved), name)
	}
	return saveBooks(st, stderr)
}

func runBooksRename(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprint(stderr, i18n.T(i18n.CliBooksRenameUsage))
		return 64
	}
	st, code := loadBooks(stdout, stderr)
	if code != 0 {
		return code
	}
	b := st.Registry.Find(args[0])
	if b == nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliBooksNoMatch), args[0])
		return 2
	}
	newName := strings.TrimSpace(args[1])
	if newName == "" {
		fmt.Fprintln(stderr, i18n.T(i18n.CliBooksNameEmpty))
		return 64
	}
	if b.IsBound() {
		if b.IncompleteBinding() {
			fmt.Fprintln(stderr, i18n.T(i18n.CliBooksIncompleteRelink))
			return 1
		}
		acc, code := lookupAccount(b.ServerURL, b.Account, stderr)
		if code != 0 {
			return code
		}
		client, err := account.NewClient(b.ServerURL)
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
			return 1
		}
		client.SetToken(acc.Token)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		v, err := client.RenameVault(ctx, b.VaultID, newName)
		if err != nil {
			var apiErr *account.APIError
			if errors.As(err, &apiErr) && apiErr.Status == 403 {
				fmt.Fprintln(stderr, i18n.T(i18n.CliBooksRenameNeedsManage))
				return 1
			}
			fmt.Fprintf(stderr, i18n.T(i18n.CliBooksRenameServerErr), err)
			return 1
		}
		newName = v.Name
		if newName == "" {
			newName = strings.TrimSpace(args[1])
		}
	}
	old := b.Name
	b.Name = newName
	if code := saveBooks(st, stderr); code != 0 {
		return code
	}
	fmt.Fprintf(stdout, i18n.T(i18n.CliBooksRenamed), old, newName)
	return 0
}

func runBooksUse(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, i18n.T(i18n.CliBooksUseUsage))
		return 64
	}
	st, code := loadBooks(stdout, stderr)
	if code != 0 {
		return code
	}
	b := st.Registry.Find(args[0])
	if b == nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliBooksNoMatch), args[0])
		return 2
	}
	if err := st.Registry.SetActive(b.ID, time.Now()); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	if code := saveBooks(st, stderr); code != 0 {
		return code
	}
	fmt.Fprintf(stdout, i18n.T(i18n.CliBooksActive), b.Name)
	if b.Path == "" {
		fmt.Fprintln(stdout, i18n.T(i18n.CliBooksNoFolder))
	}
	return 0
}

// updateBooks applies fn to the book registry and saves it. Used by the
// legacy `lumi vault link|clone|unlink` commands so books.yaml stays the
// canonical list while vaults.yaml keeps being written for older clients.
// Best-effort: failures are reported as warnings, never fatal.
func updateBooks(stderr io.Writer, fn func(reg *books.Registry) bool) {
	st, err := openBooks()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliWarnBooksNotUpdated), err)
		return
	}
	if !fn(st.Registry) {
		return
	}
	if err := st.Save(); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliWarnBooksNotUpdated), err)
	}
}
