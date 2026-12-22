package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/vinizap/lumi/tui-client/account"
)

func loginUsage() string { return i18n.T(i18n.CliUsageLogin) }

// runLoginCmd executes the 'login' subcommand. Returns the process exit
// code. stdin/stdout/stderr are passed in so tests can drive the flow.
//
// The "prompt" path: read username (echoed) from stdin, then read
// password (not echoed) from /dev/tty if stdin is a terminal — otherwise
// from stdin (lets a test or pipe drive both). The non-tty fallback is
// important: CI / scripts piping `username\npassword\n` should still work.
func runLoginCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprint(stderr, i18n.T(i18n.CliLoginNeedsURL))
		fmt.Fprint(stderr, loginUsage())
		return 64 // EX_USAGE
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(stdout, loginUsage())
		return 0
	}
	sso := false
	var rest []string
	for _, a := range args {
		if a == "--sso" {
			sso = true
			continue
		}
		rest = append(rest, a)
	}
	if len(rest) != 1 {
		fmt.Fprint(stderr, i18n.T(i18n.CliLoginNeedsURL))
		fmt.Fprint(stderr, loginUsage())
		return 64
	}
	serverURL := strings.TrimSpace(rest[0])

	if err := account.CanSave(); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccountsFile), err)
		return 1
	}
	client, err := account.NewClient(serverURL)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	if !sso {
		// A server whose password login is not enabled signs people in
		// through the browser (SPEC-ENTERPRISE §11.5, §12).
		ictx, icancel := context.WithTimeout(context.Background(), 10*time.Second)
		if info, err := client.Info(ictx); err == nil && info.PasswordLogin != "" && info.PasswordLogin != "enabled" {
			sso = true
		}
		icancel()
	}
	if sso {
		return runDeviceLogin(client, stdout, stderr)
	}

	reader := bufio.NewReader(stdin)

	fmt.Fprintf(stdout, i18n.T(i18n.CliLoginSignInTo), client.BaseURL().String())
	fmt.Fprint(stdout, i18n.T(i18n.CliLoginUsername))
	username, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(stderr, i18n.T(i18n.CliLoginErrReadUser), err)
		return 1
	}
	username = strings.TrimSpace(username)
	if username == "" {
		fmt.Fprint(stderr, i18n.T(i18n.CliLoginUserRequired))
		return 1
	}

	password, err := readPassword(stdout, stderr, reader)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliLoginErrReadPass), err)
		return 1
	}
	if password == "" {
		fmt.Fprint(stderr, i18n.T(i18n.CliLoginPassRequired))
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resp, err := client.Login(ctx, username, password)
	var mfa *account.MFARequiredError
	if errors.As(err, &mfa) {
		resp, err = finishMFALogin(ctx, client, mfa, reader, stdout, stderr)
	}
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliLoginFailed), describeLoginError(err))
		return 1
	}

	if code := storeSession(client, resp, stderr); code != 0 {
		return code
	}

	displayName := resp.User.DisplayName
	if displayName == "" {
		displayName = resp.User.Username
	}
	path, _ := account.Path()
	fmt.Fprintf(stdout, i18n.T(i18n.CliLoginSignedIn), resp.User.Username, displayName, path)
	if resp.Restricted == account.RestrictedMFAEnrolment {
		fmt.Fprintf(stdout, i18n.T(i18n.MfaRestrictedLogin), client.BaseURL().String())
	}
	if n := serveAppLinks(ctx, linkWaitAfterLogin); n > 0 {
		fmt.Fprintln(stdout, i18n.T(i18n.CliLoginAppToo))
	}
	return 0
}

// finishMFALogin asks for the TOTP or recovery code (it may echo; it is
// never logged) and completes the challenged login. A wrong code is asked
// again up to three times in all; the server caps the challenge too.
func finishMFALogin(ctx context.Context, client *account.Client, mfa *account.MFARequiredError, reader *bufio.Reader, stdout, stderr io.Writer) (*account.SessionResponse, error) {
	for attempt := 0; ; attempt++ {
		fmt.Fprint(stdout, i18n.T(i18n.MfaCodePrompt))
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		code := strings.TrimSpace(line)
		if code == "" {
			fmt.Fprintln(stdout)
			return nil, i18n.Error(i18n.MfaCodeRequired)
		}
		resp, err := client.VerifyMFA(ctx, mfa.Token, code)
		if errors.Is(err, account.ErrMFAInvalidCode) && attempt < 2 {
			fmt.Fprint(stderr, i18n.T(i18n.MfaCodeRetry))
			continue
		}
		return resp, err
	}
}

// storeSession saves a new session for the account like every sign-in
// does: the account in accounts.yaml, the token in tokens.yaml. One that cannot
// be saved is ended.
func storeSession(client *account.Client, resp *account.SessionResponse, stderr io.Writer) int {
	acct := account.Account{
		Server:      client.BaseURL().String(),
		Username:    resp.User.Username,
		UserID:      resp.User.ID,
		DisplayName: resp.User.DisplayName,
		Token:       resp.Token,
		ExpiresAt:   resp.ExpiresAt,
		AddedAt:     time.Now().UTC(),
	}
	file, err := account.Load()
	if err != nil {
		account.EndUnsaved(acct)
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccountsFile), err)
		return 1
	}
	file.Upsert(acct)
	file.SetLinkOptOut(client.BaseURL().String(), resp.User.Username, false)
	if err := file.Save(); err != nil {
		account.EndUnsaved(acct)
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrWriteAccountsFile), err)
		return 1
	}
	return 0
}

// runDeviceLogin signs in through lumi's device flow (SPEC-ENTERPRISE
// §11): it prints the user code and the verification address (never
// opens a browser itself), polls at the server's interval, and stores
// the session exactly like a password login.
func runDeviceLogin(client *account.Client, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 11*time.Minute)
	defer cancel()
	host, _ := os.Hostname()
	label := i18n.T(i18n.EntDeviceLabel)
	if host = strings.TrimSpace(host); host != "" {
		label += " (" + host + ")"
	}
	dc, err := client.StartDeviceFlow(ctx, label)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliLoginFailed), describeLoginError(err))
		return 1
	}
	code := account.DisplayUserCode(dc.UserCode)
	uri := account.SafeDisplayURL(dc.VerificationURI)
	if code == "" || uri == "" {
		fmt.Fprintf(stderr, i18n.T(i18n.CliLoginFailed), i18n.T(i18n.EntDeviceUnsupp))
		return 1
	}
	fmt.Fprintf(stdout, i18n.T(i18n.EntDeviceStart), client.BaseURL().String())
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, i18n.T(i18n.EntDeviceCode), code)
	fmt.Fprintf(stdout, i18n.T(i18n.EntDeviceURL), uri)
	if full := account.SafeDisplayURL(dc.VerificationURIComplete); full != "" && full != uri {
		fmt.Fprintf(stdout, i18n.T(i18n.EntDeviceURLFull), full)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, i18n.T(i18n.EntDeviceWaiting), (dc.ExpiresIn+59)/60)
	resp, err := client.WaitDeviceToken(ctx, dc, nil)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliLoginFailed), describeLoginError(err))
		return 1
	}
	if code := storeSession(client, resp, stderr); code != 0 {
		return code
	}
	fmt.Fprintf(stdout, i18n.T(i18n.EntDeviceSignedIn), client.BaseURL().String(), resp.User.Username)
	if n := serveAppLinks(ctx, linkWaitAfterLogin); n > 0 {
		fmt.Fprintln(stdout, i18n.T(i18n.CliLoginAppToo))
	}
	return 0
}

// linkWaitAfterLogin is how long `lumi login` waits for a running
// Lumi.app to notice the new account and ask for a device link.
var linkWaitAfterLogin = 3 * time.Second

// serveAppLinks answers Lumi.app's pending device-link requests with the
// TUI's sessions (SPEC-LIVROS §8.4). When the app is running it keeps
// looking for up to `wait` for a request to show up. Returns how many
// requests got a code.
func serveAppLinks(ctx context.Context, wait time.Duration) int {
	ch, err := account.NewLinkChannel()
	if err != nil {
		return 0
	}
	deadline := time.Now().Add(wait)
	served := 0
	for {
		if len(ch.Pending()) > 0 {
			if f, err := account.Load(); err == nil {
				served += account.ServeLinkRequests(ctx, ch, f, nil)
			}
		}
		if served > 0 || time.Now().After(deadline) || !ch.PeerAlive(account.LinkClientApple) {
			return served
		}
		select {
		case <-ctx.Done():
			return served
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// readPassword reads a password from /dev/tty without echo when stdin is
// a terminal; otherwise reads a line from `reader` so piped input works
// (CI, tests). The piped path always echoes — that's fine because in a
// non-tty context there's no real terminal to redact on.
func readPassword(stdout, stderr io.Writer, fallback *bufio.Reader) (string, error) {
	fmt.Fprint(stdout, i18n.T(i18n.CliLoginPassword))
	if term.IsTerminal(int(os.Stdin.Fd())) {
		// Read from the controlling terminal directly so we can suppress
		// echo even if stdin has been redirected to /dev/null elsewhere.
		// On a normal interactive run, /dev/tty == stdin.
		fd := int(os.Stdin.Fd())
		raw, err := term.ReadPassword(fd)
		fmt.Fprintln(stdout)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(raw)), nil
	}
	// Non-terminal stdin: read a line. No echo concern here — there is
	// no human at this end.
	line, err := fallback.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	fmt.Fprintln(stdout)
	return strings.TrimSpace(line), nil
}

// describeLoginError turns the typed account.* errors into user-friendly
// messages. Keeps server-coded errors intact so operators can grep them.
func describeLoginError(err error) string {
	if errors.Is(err, account.ErrUnauthorized) {
		return i18n.T(i18n.CliLoginInvalidCreds)
	}
	if wait, ok := account.Locked(err); ok {
		// pt-BR like every client (the server only says this when the
		// password was right).
		return account.LockedMessage(wait)
	}
	var apiErr *account.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case "invalid_credentials":
			return i18n.T(i18n.CliLoginInvalidCreds)
		case "validation_failed":
			if apiErr.Detail != "" {
				return apiErr.Detail
			}
			return i18n.T(i18n.CliLoginValidation)
		case "rate_limited":
			return i18n.T(i18n.CliLoginTooMany)
		default:
			if apiErr.Detail != "" {
				return fmt.Sprintf("%s (%s)", apiErr.Detail, apiErr.Code)
			}
			return apiErr.Code
		}
	}
	return err.Error()
}

// enableCLIStepUp installs the terminal step-up prompt for a CLI
// subcommand (never for `lumi mcp`).
func enableCLIStepUp(sub string) {
	if sub == "mcp" {
		account.SetStepUpPrompter(nil)
		account.SetStepUpCodePrompter(nil)
		return
	}
	account.SetStepUpPrompter(ttyStepUp)
	account.SetStepUpCodePrompter(ttyStepUpCode)
}

// disableStepUpForTUI removes the prompt before the full-screen TUI
// starts: a password prompt there would fight Bubbletea for the tty.
func disableStepUpForTUI() {
	account.SetStepUpPrompter(nil)
	account.SetStepUpCodePrompter(nil)
}

// ttyStepUp is the CLI's step-up prompt: it explains why on
// stderr and reads the password from the terminal without echo. Without
// a terminal it refuses (no password is ever read from a pipe here).
func ttyStepUp(context.Context) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", i18n.Error(i18n.EntStepUpNeedsTTY)
	}
	fmt.Fprint(os.Stderr, i18n.T(i18n.EntStepUpWhy))
	fmt.Fprint(os.Stderr, i18n.T(i18n.EntStepUpPrompt))
	raw, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}
