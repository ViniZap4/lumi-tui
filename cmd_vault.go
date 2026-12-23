package main

import (
	"crypto/rand"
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
)

func vaultUsage() string { return i18n.T(i18n.CliUsageVault) }

// runVaultCmd dispatches `lumi vault <subcommand>`. Slice 4 ships only
// `link`; `clone`, `unlink`, and `export` are queued for later slices.
func runVaultCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, vaultUsage())
		return 64
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, vaultUsage())
		return 0
	case "link":
		return runVaultLinkCmd(args[1:], stdout, stderr)
	case "unlink":
		return runVaultUnlinkCmd(args[1:], stdout, stderr)
	case "clone":
		return runVaultCloneCmd(args[1:], stdout, stderr)
	case "sync":
		return runVaultSyncCmd(args[1:], stdout, stderr)
	case "transfer":
		return runVaultTransferCmd(args[1:], os.Stdin, stdout, stderr)
	case "copy":
		return runVaultCopyCmd(args[1:], stdout, stderr)
	case "manage":
		return runVaultManageCmd(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, i18n.T(i18n.CliVaultErrUnknownSub), args[0])
		fmt.Fprint(stderr, vaultUsage())
		return 64
	}
}

// vaultLinkOpts holds parsed flags for `lumi vault link`. Extracted so
// the test can drive the planner without a tempfile dance.
type vaultLinkOpts struct {
	Path    string
	Name    string
	Server  string
	Account string
}

// parseVaultLinkArgs is the pure CLI parser. Returns an opts struct or
// an error suitable for the user. Tested directly; the I/O happens in
// the caller.
func parseVaultLinkArgs(args []string) (vaultLinkOpts, error) {
	var opts vaultLinkOpts
	i := 0
	for i < len(args) {
		a := args[i]
		switch a {
		case "--help", "-h":
			return vaultLinkOpts{}, errVaultLinkHelp
		case "--name":
			if i+1 >= len(args) {
				return opts, errors.New(i18n.T(i18n.CliErrNameNeedsValue))
			}
			opts.Name = args[i+1]
			i += 2
			continue
		case "--server":
			if i+1 >= len(args) {
				return opts, errors.New(i18n.T(i18n.CliErrServerNeedsValue))
			}
			opts.Server = args[i+1]
			i += 2
			continue
		case "--account":
			if i+1 >= len(args) {
				return opts, errors.New(i18n.T(i18n.CliErrAccountNeedsValue))
			}
			opts.Account = args[i+1]
			i += 2
			continue
		default:
			if strings.HasPrefix(a, "-") {
				return opts, fmt.Errorf(i18n.T(i18n.CliErrUnknownFlagQ), a)
			}
			if opts.Path != "" {
				return opts, fmt.Errorf(i18n.T(i18n.CliErrUnexpectedExtraQ), a)
			}
			opts.Path = a
			i++
		}
	}
	if opts.Path == "" {
		return opts, errors.New(i18n.T(i18n.CliErrPathRequired))
	}
	// If --account is set without --server, that's an underspec —
	// reject rather than guessing.
	if opts.Account != "" && opts.Server == "" {
		return opts, errors.New(i18n.T(i18n.CliErrAccountNeedsServer))
	}
	return opts, nil
}

// errVaultLinkHelp is a sentinel returned by parseVaultLinkArgs when
// the user passed --help. The caller renders usage and exits 0.
var errVaultLinkHelp = fmt.Errorf("vault link: help requested")

func runVaultLinkCmd(args []string, stdout, stderr io.Writer) int {
	opts, err := parseVaultLinkArgs(args)
	if err != nil {
		if err == errVaultLinkHelp {
			fmt.Fprint(stdout, vaultUsage())
			return 0
		}
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV2), err)
		fmt.Fprint(stderr, vaultUsage())
		return 64
	}

	abs, err := filepath.Abs(opts.Path)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrResolvePath), opts.Path, err)
		return 1
	}
	info, err := os.Stat(abs)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrCannotStat), abs, err)
		return 1
	}
	if !info.IsDir() {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrNotDir), abs)
		return 1
	}
	if st, err := openBooks(); err == nil {
		if err := st.Registry.KeptBy(abs); err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
			return 1
		}
	}

	// Optional cross-check: when --server is given, prefer it to also
	// be a server the user has signed in to. This catches typos like
	// `https://lumi.work.com/` vs `https://lumi.work.com`. Pure warning
	// — the registry entry still writes, since the user might be
	// linking ahead of a future `lumi login`.
	if opts.Server != "" {
		if file, err := account.Load(); err == nil && file != nil {
			matched := false
			for _, a := range file.Accounts {
				if strings.EqualFold(a.Server, opts.Server) {
					matched = true
					if opts.Account != "" && !strings.EqualFold(a.Username, opts.Account) {
						continue
					}
					break
				}
			}
			if !matched {
				fmt.Fprintf(stderr,
					i18n.T(i18n.CliVaultWarnNoAccount),
					opts.Server, opts.Server)
			}
		}
	}

	name := opts.Name
	if name == "" {
		name = filepath.Base(abs)
		if name == "" || name == "." || name == "/" {
			fmt.Fprintf(stderr, i18n.T(i18n.CliVaultCannotDeriveName), abs)
			return 1
		}
	}

	id, err := newVaultID()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrGenerateID), err)
		return 1
	}
	rawPath := account.EncodeHomeRelative(abs)
	entry := account.VaultEntry{
		ID:      id,
		Name:    name,
		Path:    abs,
		RawPath: rawPath,
		Server:  opts.Server,
		Account: opts.Account,
		AddedAt: time.Now().UTC().Truncate(time.Second),
	}
	if _, err := account.UpsertVault(entry); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrWriteVaultsYaml), err)
		return 1
	}
	bind := "local"
	if opts.Server != "" {
		bind = opts.Server
		if opts.Account != "" {
			bind = opts.Account + "@" + opts.Server
		}
	}
	updateBooks(stderr, func(reg *books.Registry) bool {
		if reg.ByPath(abs) != nil {
			return false
		}
		b := books.Book{ID: id, Name: name, Kind: books.KindLocal, Path: books.EncodeHome(abs)}
		if opts.Server != "" {
			// No vault_id yet: shows as "ligação incompleta" until
			// 'lumi books link <path> --server' resolves it.
			b.Kind, b.ServerURL, b.Account = books.KindBound, opts.Server, opts.Account
			if n, err := account.NormalizeServerURL(opts.Server); err == nil {
				b.ServerURL = n
			}
			b.VaultID = books.ReadFolderVaultID(abs)
		}
		_, err := reg.Add(b)
		return err == nil
	})
	fmt.Fprintf(stdout, i18n.T(i18n.CliVaultLinked), name, bind, abs)
	return 0
}

// runVaultUnlinkCmd implements `lumi vault unlink <id-or-path>`. Removes
// the matching row from vaults.yaml. Files on disk are untouched —
// this is purely a registry operation. UUID match wins over path match
// (so a path that happens to look like a UUID gets the id path).
func runVaultUnlinkCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, i18n.T(i18n.CliVaultUnlinkNeedsArg))
		fmt.Fprint(stderr, vaultUsage())
		return 64
	}
	for _, a := range args[1:] {
		// link's flags shouldn't bleed into unlink — be strict.
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(stderr, i18n.T(i18n.CliVaultUnlinkUnknownFlag), a)
			return 64
		}
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(stdout, vaultUsage())
		return 0
	}

	target := args[0]
	if len(args) > 1 {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrUnexpectedExtra), args[1])
		return 64
	}

	// UUID-shaped target → id match. Anything else → path match (after
	// abs+clean so the user can pass `./notes/foo` and we still find
	// the row stored at /Users/u/notes/foo).
	if looksLikeUUID(target) {
		removed, remaining, err := account.RemoveVaultByID(target)
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
			return 1
		}
		if !removed {
			fmt.Fprintf(stderr, i18n.T(i18n.CliVaultNoID), target)
			return 2
		}
		updateBooks(stderr, func(reg *books.Registry) bool { return reg.Remove(target) })
		fmt.Fprintf(stdout, i18n.T(i18n.CliVaultUnlinked), target, len(remaining))
		return 0
	}

	abs, err := filepath.Abs(target)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrResolvePath), target, err)
		return 1
	}
	removed, remaining, err := account.RemoveVaultByPath(abs)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	if !removed {
		fmt.Fprintf(stderr, i18n.T(i18n.CliVaultNoneAt), abs)
		return 2
	}
	updateBooks(stderr, func(reg *books.Registry) bool {
		if b := reg.ByPath(abs); b != nil {
			return reg.Remove(b.ID)
		}
		return false
	})
	fmt.Fprintf(stdout, i18n.T(i18n.CliVaultUnlinkedAt), abs, len(remaining))
	return 0
}

// looksLikeUUID is the CLI-side counterpart to account.isLikelyUUID
// (which is unexported). Inlined here so cmd_vault.go doesn't grow a
// dependency on internal account-package helpers.
func looksLikeUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	low := strings.ToLower(s)
	for i, r := range low {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
				return false
			}
		}
	}
	return true
}

// newVaultID generates a v4 UUID without pulling in a third-party
// package. Format matches what Apple's UUID().uuidString.lowercased()
// emits: 8-4-4-4-12 hex digits, lowercase.
func newVaultID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	// RFC 4122 §4.4: set version (4) and variant (10xx).
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	// %x on a byte slice emits 2 hex chars per byte, lowercase, no
	// separator — so each segment naturally lands at the right width.
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
