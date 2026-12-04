package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
)

// splitAccountFlag removes `--account <username>` (or `--account=<u>`)
// from args and returns the remaining args plus the username. Shared by
// every server-facing subcommand now that accounts.yaml v2 allows more
// than one account per server (SPEC-LIVROS §2.2).
func splitAccountFlag(args []string) ([]string, string, error) {
	out := make([]string, 0, len(args))
	username := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--account":
			if i+1 >= len(args) {
				return nil, "", errors.New(i18n.T(i18n.CliErrAccountNeedsValue))
			}
			username = args[i+1]
			i++
		case strings.HasPrefix(a, "--account="):
			username = strings.TrimPrefix(a, "--account=")
		default:
			out = append(out, a)
		}
	}
	return out, username, nil
}

// lookupAccount loads accounts.yaml and resolves the account for
// (server, username). On failure it writes a user-facing message to
// stderr and returns a non-zero exit code.
func lookupAccount(server, username string, stderr io.Writer) (*account.Account, int) {
	file, err := account.Load()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccounts), err)
		return nil, 1
	}
	acc, err := file.Resolve(server, username)
	switch {
	case errors.Is(err, account.ErrAmbiguousAccount):
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrManyAccounts), server)
		return nil, 1
	case err != nil:
		who := server
		if username != "" {
			who = username + "@" + server
		}
		fmt.Fprintf(stderr,
			i18n.T(i18n.CliErrNoAccount),
			who, server)
		return nil, 1
	}
	if acc.Token == "" {
		linked, code := linkFromApp(*acc, file.LinkOptedOut(acc.Server, acc.Username), stderr)
		if code != 0 {
			return nil, code
		}
		acc = linked
	}
	return acc, 0
}

// linkWait bounds how long a command waits for Lumi.app's approval.
var linkWait = 2 * time.Minute

// linkFromApp gets the TUI a session for an account it knows (shared
// registry) but holds no token for, by asking a running Lumi.app for a
// device link (SPEC-LIVROS §8.4). Without the app it explains how to
// sign in instead.
func linkFromApp(acc account.Account, optedOut bool, stderr io.Writer) (*account.Account, int) {
	ch, err := account.NewLinkChannel()
	if err != nil || optedOut || !ch.PeerAlive(account.LinkClientApple) {
		if err == nil && !optedOut {
			fmt.Fprintln(stderr, i18n.T(i18n.CliErrNotSignedInOrLink, acc.Username, acc.Server, acc.Server))
		} else {
			fmt.Fprintln(stderr, i18n.T(i18n.CliErrNotSignedIn, acc.Username, acc.Server, acc.Server))
		}
		return nil, 1
	}
	fmt.Fprintf(stderr, i18n.T(i18n.CliAskingAppLink),
		acc.Username, acc.Server)
	ctx, cancel := context.WithTimeout(context.Background(), linkWait)
	defer cancel()
	got, err := account.LinkAndSave(ctx, ch, acc.Server, acc.Username, 0, nil)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrAppLinkFailed), err)
		return nil, 1
	}
	return got, 0
}
