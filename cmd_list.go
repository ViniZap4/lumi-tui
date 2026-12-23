package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/recents"
)

func accountsUsage() string { return i18n.T(i18n.CliUsageAccounts) }

// runAccountsCmd implements `lumi accounts`. Lists every signed-in server.
// With --verify, each row also probes /api/users/me to confirm the token.
func runAccountsCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "link":
			return runAccountsLink(args[1:], stdout, stderr)
		case "signout", "logout":
			return runAccountsSignOut(args[1:], false, stdout, stderr)
		case "remove", "rm":
			return runAccountsSignOut(args[1:], true, stdout, stderr)
		}
	}
	verify := false
	for _, a := range args {
		switch a {
		case "--help", "-h":
			fmt.Fprint(stdout, accountsUsage())
			return 0
		case "--verify":
			verify = true
		default:
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrUnknownFlag), a)
			fmt.Fprint(stderr, accountsUsage())
			return 64
		}
	}

	file, err := account.Load()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccountsFile), err)
		return 1
	}
	if len(file.Accounts) == 0 {
		path, _ := account.Path()
		fmt.Fprintf(stdout, i18n.T(i18n.CliNoAccountsFile), path)
		return 0
	}
	exitCode := 0
	for _, a := range file.Accounts {
		status := i18n.T(i18n.CliAcctSignedIn)
		if a.Token == "" {
			status = i18n.T(i18n.CliAcctNeedsSignIn)
			exitCode = 2
		} else if a.IsExpired() {
			status = "expired"
			exitCode = 2
		}
		if verify && a.Token != "" {
			active, msg := verifyAccount(a)
			if active {
				status = "active"
			} else {
				status = i18n.T(i18n.CliAcctDead, msg)
				exitCode = 2
			}
		}
		display := a.DisplayName
		if display == "" {
			display = a.Username
		}
		fmt.Fprintf(stdout, "%-40s  %-20s  %s\n",
			truncateMiddle(a.Server, 40),
			a.Username,
			status,
		)
		if display != a.Username {
			fmt.Fprintf(stdout, i18n.T(i18n.CliAcctDisplayName), display)
		}
		if !a.ExpiresAt.IsZero() {
			fmt.Fprintf(stdout, i18n.T(i18n.CliAcctTokenExpires), a.ExpiresAt.Format(time.RFC3339))
		}
	}
	return exitCode
}

// verifyAccount calls /api/users/me to confirm a token is still live.
// Returns (active=true, "") on 200, otherwise (false, reason).
func verifyAccount(a account.Account) (bool, string) {
	client, err := account.NewClient(a.Server)
	if err != nil {
		return false, err.Error()
	}
	client.SetToken(a.Token)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := client.CurrentUser(ctx); err != nil {
		if errors.Is(err, account.ErrUnauthorized) {
			return false, i18n.T(i18n.CliAcct401)
		}
		return false, err.Error()
	}
	return true, ""
}

// truncateMiddle compresses long strings with `…` for column alignment.
func truncateMiddle(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max < 4 {
		return s[:max]
	}
	keep := (max - 1) / 2
	return s[:keep] + "…" + s[len(s)-(max-1-keep):]
}

// redactURLPath strips the path portion of a URL for compact display.
// `https://lumi.work.com/foo/bar` -> `https://lumi.work.com`. Malformed
// URLs pass through unchanged.
func redactURLPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Scheme + "://" + u.Host
}

// runAccountsLink asks Lumi.app for a device link for one account, or for
// every account this terminal has no session for.
func runAccountsLink(args []string, stdout, stderr io.Writer) int {
	rest, username, err := splitAccountFlag(args)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 64
	}
	file, err := account.Load()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccountsFile), err)
		return 1
	}
	var targets []account.Account
	if len(rest) > 0 {
		acc, err := file.Resolve(rest[0], username)
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrSeeAccounts), err)
			return 1
		}
		if acc.Token != "" {
			fmt.Fprintf(stdout, i18n.T(i18n.CliAcctAlreadySignedIn), acc.Username, acc.Server)
			return 0
		}
		targets = []account.Account{*acc}
	} else {
		for _, a := range file.Accounts {
			if a.Token == "" {
				targets = append(targets, a)
			}
		}
		if len(targets) == 0 {
			fmt.Fprintln(stdout, i18n.T(i18n.CliAcctAllSignedIn))
			return 0
		}
	}
	code := 0
	for _, a := range targets {
		// Explicit request: ignore (and clear on success) the opt-out.
		got, c := linkFromApp(a, false, stderr)
		if c != 0 {
			code = c
			continue
		}
		fmt.Fprintf(stdout, i18n.T(i18n.CliAcctSignedInViaApp), got.Username, got.Server)
	}
	return code
}

// runAccountsSignOut ends this terminal's session (default), the
// sessions of the whole Mac (--mac), or removes the account (remove=true,
// which implies --mac). SPEC-LIVROS §8.5.
func runAccountsSignOut(args []string, remove bool, stdout, stderr io.Writer) int {
	mac := remove
	var clean []string
	for _, a := range args {
		if a == "--mac" {
			mac = true
			continue
		}
		clean = append(clean, a)
	}
	rest, username, err := splitAccountFlag(clean)
	if err != nil || len(rest) != 1 {
		fmt.Fprint(stderr, accountsUsage())
		return 64
	}
	file, err := account.Load()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccountsFile), err)
		return 1
	}
	acc, err := file.Resolve(rest[0], username)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrSeeAccounts), err)
		return 1
	}
	a := *acc
	who := account.Display(file.Accounts, a.Server, a.Username)
	if a.Token != "" {
		if c, err := account.NewClient(a.Server); err == nil {
			c.SetToken(a.Token)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if mac {
				err = c.LogoutDevice(ctx)
			} else {
				err = c.Logout(ctx)
			}
			cancel()
			if err != nil && !errors.Is(err, account.ErrUnauthorized) {
				fmt.Fprintf(stderr, i18n.T(i18n.CliAcctSignoutUnreachable), a.Server, err)
			}
		}
	}
	switch {
	case remove:
		file.SignOutMac(a.Server, a.Username, time.Now())
		file.Remove(a.Server, a.Username)
	case mac:
		file.SignOutMac(a.Server, a.Username, time.Now())
	default:
		acc.Token = ""
		file.SetLinkOptOut(a.Server, a.Username, true)
	}
	if err := file.Save(); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrWriteAccountsFile), err)
		return 1
	}
	// LGPD: the account's notes leave Início's Recentes.
	_ = recents.ClearAccount(a.Username + "@" + books.Host(a.Server))
	_ = notestate.WipeAccount(a.Server, a.Username) // comment drafts, read markers
	// SPEC-LIVROS §8.1 (owner decision 2026-12-11): "Saiu de @user", the
	// scope only when it goes beyond this terminal; "neste computador"
	// off macOS, where --mac still ends every linked session here.
	scopeIn, scopeFrom, both, stays := i18n.T(i18n.AcctScopeInComputer), i18n.T(i18n.AcctScopeFromComputer), "", ""
	if account.OnMac {
		scopeIn, scopeFrom = i18n.T(i18n.AcctScopeInMac), i18n.T(i18n.AcctScopeFromMac)
		both, stays = i18n.T(i18n.AcctTailBothClients), i18n.T(i18n.CliAcctTailAppStays)
	}
	switch {
	case remove:
		fmt.Fprintf(stdout, i18n.T(i18n.CliAcctRemovedMac), who, scopeFrom, both)
	case mac:
		fmt.Fprintf(stdout, i18n.T(i18n.CliAcctSignedOutMac), who, scopeIn, both)
	default:
		fmt.Fprintf(stdout, i18n.T(i18n.CliAcctSignedOutTerminal), who, stays)
	}
	kept := forgetBases(a)
	if n := kept.Unsent; n > 0 {
		fmt.Fprintln(stdout, i18n.N(i18n.AcctUnsentStays, n))
	}
	if n := kept.Unknown; n > 0 {
		fmt.Fprintln(stdout, i18n.N(i18n.AcctNotChecked, n))
	}
	return 0
}

// forgetBases drops the texts kept for the merges of a's books, and says how many
// notes keep theirs.
func forgetBases(a account.Account) (kept feed.Kept) {
	st, err := openBooks()
	if err != nil {
		return kept
	}
	dir, err := feed.CacheDir()
	if err != nil {
		return kept
	}
	for _, b := range st.Registry.Books {
		if b.IsBound() && account.SameServer(b.ServerURL, a.Server) && strings.EqualFold(b.Account, a.Username) {
			k := feed.ForgetBases(dir, b)
			kept.Unsent += k.Unsent
			kept.Unknown += k.Unknown
		}
	}
	return kept
}
