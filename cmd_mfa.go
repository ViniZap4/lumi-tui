package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// `lumi mfa status|enable|disable|recovery-codes [<server>]`: the
// account's second factor (docs/SPEC-ENTERPRISE.md §13). Secrets, codes
// and recovery codes are printed to the terminal only, never logged or
// stored. disable and recovery-codes need a fresh step-up: the CLI
// prompter asks for the password and then the code.

type mfaOpts struct {
	server, account, name, id string
	jsonOut, yes, showSecrets bool
}

// mfaInput reads codes and confirmations (codes may echo). Tests swap it.
var mfaInput io.Reader = os.Stdin

func runMFACmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, i18n.T(i18n.MfaUsage))
		if len(args) == 0 {
			return 64
		}
		return 0
	}
	verb := args[0]
	o, err := parseMFAFlags(args[1:])
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		fmt.Fprint(stderr, i18n.T(i18n.MfaUsage))
		return 64
	}
	switch verb {
	case "status", "enable", "disable", "recovery-codes":
	default:
		fmt.Fprintln(stderr, i18n.T(i18n.MfaUnknownVerb, verb))
		fmt.Fprint(stderr, i18n.T(i18n.MfaUsage))
		return 64
	}
	// The seed and recovery codes stay out of pipes and CI logs.
	if (verb == "enable" || verb == "recovery-codes") && !o.showSecrets && !isTTY(stdout) {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), i18n.T(i18n.MfaNotTTY))
		return 1
	}
	acc, code := mfaAccount(o, stderr)
	if code != 0 {
		return code
	}
	client, cerr := account.NewClient(acc.Server)
	if cerr != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), cerr)
		return 1
	}
	client.SetToken(acc.Token)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	in := bufio.NewReader(mfaInput)
	switch verb {
	case "status":
		return mfaStatusCmd(ctx, client, acc, o, stdout, stderr)
	case "enable":
		return mfaEnableCmd(ctx, client, o, in, stdout, stderr)
	case "disable":
		return mfaDisableCmd(ctx, client, o, in, stdout, stderr)
	default:
		return mfaRecoveryCmd(ctx, client, stdout, stderr)
	}
}

func parseMFAFlags(args []string) (mfaOpts, error) {
	var o mfaOpts
	args, user, err := splitAccountFlag(args)
	if err != nil {
		return o, err
	}
	o.account = user
	value := func(i *int, flag string) (string, error) {
		if *i+1 >= len(args) {
			return "", fmt.Errorf("%s ?", flag)
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			o.jsonOut = true
		case a == "--yes" || a == "-y":
			o.yes = true
		case a == "--show-secrets":
			o.showSecrets = true
		case a == "--name":
			if o.name, err = value(&i, a); err != nil {
				return o, err
			}
		case strings.HasPrefix(a, "--name="):
			o.name = strings.TrimPrefix(a, "--name=")
		case a == "--id":
			if o.id, err = value(&i, a); err != nil {
				return o, err
			}
		case strings.HasPrefix(a, "--id="):
			o.id = strings.TrimPrefix(a, "--id=")
		case a == "--server":
			if o.server, err = value(&i, a); err != nil {
				return o, err
			}
		case strings.HasPrefix(a, "-"):
			return o, fmt.Errorf("%s ?", a)
		default:
			if o.server != "" {
				return o, fmt.Errorf("%s ?", a)
			}
			o.server = a
		}
	}
	return o, nil
}

// mfaAccount resolves the account: the given server, else the only
// server with a session.
func mfaAccount(o mfaOpts, stderr io.Writer) (*account.Account, int) {
	server := strings.TrimSpace(o.server)
	if server == "" {
		f, err := account.Load()
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrReadAccounts), err)
			return nil, 1
		}
		seen := map[string]bool{}
		var servers []string
		for _, a := range f.Accounts {
			if a.Token != "" && (o.account == "" || a.Username == o.account) && !seen[serverKey(a.Server)] {
				seen[serverKey(a.Server)] = true
				servers = append(servers, a.Server)
			}
		}
		switch len(servers) {
		case 0:
			fmt.Fprintln(stderr, i18n.T(i18n.MfaNoSession))
			return nil, 1
		case 1:
			server = servers[0]
		default:
			sort.Strings(servers)
			fmt.Fprintln(stderr, i18n.T(i18n.MfaManyServers, strings.Join(servers, ", ")))
			return nil, 64
		}
	}
	return lookupAccount(server, o.account, stderr)
}

// mfaFail prints an MFA command error in plain words.
func mfaFail(stderr io.Writer, err error) int {
	msg := err.Error()
	var ae *account.APIError
	switch {
	case errors.Is(err, account.ErrMFAUnsupported):
		msg = i18n.T(i18n.MfaUnsupported)
	case errors.Is(err, account.ErrUnauthorized):
		msg = i18n.T(i18n.CliRemoteSessionExpired)
	case errors.As(err, &ae):
		switch ae.Code {
		case "secret_key_missing":
			msg = i18n.T(i18n.MfaEnableNoKey)
		case "mfa_required_by_policy":
			msg = i18n.T(i18n.MfaDisablePolicy)
		case "mfa_enrolment_required":
			msg = i18n.T(i18n.MfaRestrictedOnly)
		case "step_up_required":
			msg = i18n.T(i18n.EntStepUpNeedsTTY)
		default:
			msg = describeLoginError(err)
		}
	}
	fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), msg)
	return 1
}

func mfaStatusCmd(ctx context.Context, c *account.Client, acc *account.Account, o mfaOpts, stdout, stderr io.Writer) int {
	st, err := c.MFAStatus(ctx)
	if err != nil {
		return mfaFail(stderr, err)
	}
	if o.jsonOut {
		printJSON(stdout, map[string]any{
			"server":              acc.Server,
			"username":            acc.Username,
			"factors":             st.Factors,
			"recovery_remaining":  st.RecoveryRemaining,
			"required":            st.Required,
			"policy":              st.Policy,
			"enrolment_available": st.EnrolmentAvailable,
			"restricted":          st.Restricted,
		})
		return 0
	}
	fmt.Fprintf(stdout, i18n.T(i18n.MfaStatusHeader), termSafe(acc.Username), termSafe(acc.Server))
	fmt.Fprintf(stdout, i18n.T(i18n.MfaStatusPolicy), termSafe(st.Policy))
	if st.Required {
		fmt.Fprint(stdout, i18n.T(i18n.MfaStatusRequired))
	}
	if st.Restricted == account.RestrictedMFAEnrolment {
		fmt.Fprint(stdout, i18n.T(i18n.MfaStatusRestricted))
	}
	if len(st.Factors) == 0 {
		fmt.Fprint(stdout, i18n.T(i18n.MfaStatusNone))
		if !st.EnrolmentAvailable {
			fmt.Fprint(stdout, i18n.T(i18n.MfaStatusNoEnrol))
		}
		return 0
	}
	for _, f := range st.Factors {
		used := ""
		if f.LastUsedAt != nil {
			used = i18n.T(i18n.MfaStatusLastUsed, f.LastUsedAt.Local().Format("2006-01-02 15:04"))
		}
		name := f.Name
		if name == "" {
			name = "—"
		}
		fmt.Fprintf(stdout, i18n.T(i18n.MfaStatusFactor), termSafe(f.Kind), termSafe(name), termSafe(f.ID), f.CreatedAt.Local().Format("2006-01-02"), used)
	}
	fmt.Fprintf(stdout, i18n.T(i18n.MfaStatusRecovery), st.RecoveryRemaining)
	return 0
}

// groupSecret shows a base32 seed in groups of 4.
func groupSecret(s string) string {
	s = strings.Join(strings.Fields(s), "")
	var parts []string
	for len(s) > 4 {
		parts = append(parts, s[:4])
		s = s[4:]
	}
	if s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func readLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if err != nil && line == "" {
		return "", io.EOF
	}
	return strings.TrimSpace(line), nil
}

func mfaEnableCmd(ctx context.Context, c *account.Client, o mfaOpts, in *bufio.Reader, stdout, stderr io.Writer) int {
	e, err := c.BeginTOTP(ctx, o.name)
	if err != nil {
		return mfaFail(stderr, err)
	}
	fmt.Fprintf(stdout, i18n.T(i18n.MfaEnableSecret), groupSecret(termSafe(e.Secret)))
	if strings.HasPrefix(strings.ToLower(e.OTPAuthURI), "otpauth://totp/") {
		fmt.Fprintf(stdout, i18n.T(i18n.MfaEnableURI), termSafe(e.OTPAuthURI))
	}
	for attempt := 0; ; attempt++ {
		fmt.Fprint(stdout, i18n.T(i18n.MfaEnableCode))
		code, rerr := readLine(in)
		if rerr != nil || code == "" {
			fmt.Fprintln(stdout)
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), i18n.T(i18n.MfaCodeRequired))
			return 1
		}
		codes, err := c.ConfirmTOTP(ctx, e.ID, code)
		if errors.Is(err, account.ErrMFAInvalidCode) && attempt < 2 {
			fmt.Fprint(stderr, i18n.T(i18n.MfaCodeRetry))
			continue
		}
		if err != nil {
			return mfaFail(stderr, err)
		}
		fmt.Fprint(stdout, i18n.T(i18n.MfaEnableDone))
		if len(codes) > 0 {
			fmt.Fprintln(stdout)
			printRecoveryCodes(stdout, codes)
		}
		return 0
	}
}

func printRecoveryCodes(w io.Writer, codes []string) {
	fmt.Fprint(w, i18n.T(i18n.MfaRecoveryHeader))
	for _, c := range codes {
		fmt.Fprintf(w, "  %s\n", termSafe(c))
	}
}

func mfaDisableCmd(ctx context.Context, c *account.Client, o mfaOpts, in *bufio.Reader, stdout, stderr io.Writer) int {
	st, err := c.MFAStatus(ctx)
	if err != nil {
		return mfaFail(stderr, err)
	}
	var target *account.MFAFactor
	switch {
	case len(st.Factors) == 0:
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), i18n.T(i18n.MfaDisableNone))
		return 1
	case o.id != "":
		for i := range st.Factors {
			if st.Factors[i].ID == o.id {
				target = &st.Factors[i]
			}
		}
		if target == nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), i18n.T(i18n.MfaDisableNoFactor, termSafe(o.id)))
			return 1
		}
	case len(st.Factors) > 1:
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), i18n.T(i18n.MfaDisableMany, len(st.Factors)))
		return 64
	default:
		target = &st.Factors[0]
	}
	if !o.yes {
		name := target.Name
		if name == "" {
			name = target.ID
		}
		fmt.Fprintf(stdout, i18n.T(i18n.MfaDisableConfirm), termSafe(target.Kind), termSafe(name))
		ans, _ := readLine(in)
		ans = strings.ToLower(ans)
		if ans != i18n.T(i18n.MfaDisableYes) && ans != "sim" && ans != "yes" {
			fmt.Fprint(stdout, i18n.T(i18n.MfaDisableCancelled))
			return 1
		}
	}
	if err := c.RemoveFactor(ctx, target.ID); err != nil {
		return mfaFail(stderr, err)
	}
	fmt.Fprint(stdout, i18n.T(i18n.MfaDisableDone))
	return 0
}

func mfaRecoveryCmd(ctx context.Context, c *account.Client, stdout, stderr io.Writer) int {
	codes, err := c.RegenerateRecovery(ctx)
	if err != nil {
		return mfaFail(stderr, err)
	}
	printRecoveryCodes(stdout, codes)
	fmt.Fprint(stdout, i18n.T(i18n.MfaRecoveryDone))
	return 0
}

// ttyStepUpCode asks for the second factor during a CLI step-up, on the
// terminal only (codes may echo; never read from a pipe here).
func ttyStepUpCode(context.Context, []string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", i18n.Error(i18n.EntStepUpNeedsTTY)
	}
	fmt.Fprint(os.Stderr, i18n.T(i18n.MfaCodePrompt))
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// termSafe drops what a server string could use to drive the terminal:
// C0 controls (newline and tab included), DEL, C1 controls and format
// characters (bidi overrides such as U+202E).
func termSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// isTTY reports whether w is a terminal (secrets stay out of pipes).
func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
