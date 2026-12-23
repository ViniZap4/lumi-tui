package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/bookclone"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
)

// cloneOpts captures parsed flags + positional args for `lumi vault clone`.
type cloneOpts struct {
	Server string // accept either explicit --server or <url>/<slug>
	Slug   string
	Path   string // optional; defaults to ./<slug>
	Name   string // optional display name; defaults to vault's server-side name
	Force  bool   // overwrite existing files in <path>
}

func cloneUsage() string { return i18n.T(i18n.CliUsageClone) }

// parseCloneArgs interprets the CLI surface as either:
//
//	lumi vault clone <server-url>/<slug> [<path>]
//	lumi vault clone --server <url> --slug <slug> [<path>]
//
// Tested directly without I/O.
func parseCloneArgs(args []string) (cloneOpts, error) {
	var opts cloneOpts
	positional := []string{}
	i := 0
	for i < len(args) {
		a := args[i]
		switch a {
		case "--help", "-h":
			return cloneOpts{}, errCloneHelp
		case "--server":
			if i+1 >= len(args) {
				return opts, errors.New(i18n.T(i18n.CliErrServerNeedsValue))
			}
			opts.Server = args[i+1]
			i += 2
			continue
		case "--slug":
			if i+1 >= len(args) {
				return opts, errors.New(i18n.T(i18n.CliErrSlugNeedsValue))
			}
			opts.Slug = args[i+1]
			i += 2
			continue
		case "--name":
			if i+1 >= len(args) {
				return opts, errors.New(i18n.T(i18n.CliErrNameNeedsValue))
			}
			opts.Name = args[i+1]
			i += 2
			continue
		case "--force":
			opts.Force = true
			i++
			continue
		default:
			if strings.HasPrefix(a, "-") {
				return opts, fmt.Errorf(i18n.T(i18n.CliErrUnknownFlagQ), a)
			}
			positional = append(positional, a)
			i++
		}
	}

	// First positional may be `<server-url>/<slug>` or, when --server/--slug
	// are set, the optional <path>.
	switch len(positional) {
	case 0:
		// No positionals — --server + --slug must both be set.
	case 1:
		if opts.Server == "" || opts.Slug == "" {
			// Treat as `<server-url>/<slug>` shorthand.
			s, sl, err := splitServerAndSlug(positional[0])
			if err != nil {
				return opts, err
			}
			opts.Server = s
			opts.Slug = sl
		} else {
			// --server + --slug set; positional is the path.
			opts.Path = positional[0]
		}
	case 2:
		// First positional is `<server-url>/<slug>`, second is <path>.
		s, sl, err := splitServerAndSlug(positional[0])
		if err != nil {
			return opts, err
		}
		// Allow --server/--slug to override the embedded form if they
		// disagree — we'd rather fail than silently pick.
		if opts.Server != "" && opts.Server != s {
			return opts, fmt.Errorf(i18n.T(i18n.CliErrServerConflicts), opts.Server, s)
		}
		if opts.Slug != "" && opts.Slug != sl {
			return opts, fmt.Errorf(i18n.T(i18n.CliErrSlugConflicts), opts.Slug, sl)
		}
		opts.Server = s
		opts.Slug = sl
		opts.Path = positional[1]
	default:
		return opts, fmt.Errorf(i18n.T(i18n.CliErrExtraArgs), positional[2:])
	}

	if opts.Server == "" {
		return opts, errors.New(i18n.T(i18n.CliErrServerRequired))
	}
	if opts.Slug == "" {
		return opts, errors.New(i18n.T(i18n.CliErrSlugRequired))
	}
	return opts, nil
}

var errCloneHelp = errors.New("vault clone: help requested")

// splitServerAndSlug breaks `https://host/path/slug` into
// (`https://host/path`, `slug`). The slug is the last path segment;
// everything before is the server URL. Required: a non-empty scheme + host.
func splitServerAndSlug(combined string) (string, string, error) {
	idx := strings.LastIndex(combined, "/")
	if idx < 0 {
		return "", "", fmt.Errorf(i18n.T(i18n.CliErrExpectedURLSlug), combined)
	}
	server := combined[:idx]
	slug := combined[idx+1:]
	if !strings.HasPrefix(server, "http://") && !strings.HasPrefix(server, "https://") {
		return "", "", fmt.Errorf(i18n.T(i18n.CliErrURLScheme), combined)
	}
	if slug == "" {
		return "", "", fmt.Errorf(i18n.T(i18n.CliErrSlugEmpty), combined)
	}
	return server, slug, nil
}

// runVaultCloneCmd implements `lumi vault clone`.
func runVaultCloneCmd(args []string, stdout, stderr io.Writer) int {
	stdout, stderr = termsafe.Writer(stdout), termsafe.Writer(stderr) // errors name files too
	args, accountFlag, aerr := splitAccountFlag(args)
	if aerr != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), aerr)
		return 64
	}
	opts, err := parseCloneArgs(args)
	if err != nil {
		if err == errCloneHelp {
			fmt.Fprint(stdout, cloneUsage())
			return 0
		}
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV2), err)
		fmt.Fprint(stderr, cloneUsage())
		return 64
	}

	// Find an account for the server. Without one we can't authenticate.
	acc, code := lookupAccount(opts.Server, accountFlag, stderr)
	if code != 0 {
		return 1
	}
	if acc.IsExpired() {
		fmt.Fprintf(stderr,
			i18n.T(i18n.CliErrTokenExpired),
			opts.Server, opts.Server)
		return 1
	}

	client, err := account.NewClient(opts.Server)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	client.SetToken(acc.Token)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Decide on-disk location.
	targetPath := opts.Path
	if targetPath == "" {
		targetPath = opts.Slug
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrResolve), targetPath, err)
		return 1
	}

	// The shared clone path (bookclone.Run) — the TUI's clone-in-place
	// runs exactly the same steps.
	res, err := bookclone.Run(ctx, bookclone.Options{
		Client: client, Server: opts.Server, Account: acc.Username,
		Slug: opts.Slug, Path: absTarget, Name: opts.Name, Force: opts.Force,
		OnStart: func(_ account.RemoteVault, total int) {
			fmt.Fprintf(stdout, i18n.T(i18n.CliCloneCloning),
				total, opts.Server, opts.Slug, absTarget)
		},
		OnNote: func(_, _ int, rel string, wrote bool) {
			if wrote {
				fmt.Fprintf(stdout, "  %s\n", termsafe.Name(rel))
			}
		},
		OnFile: func(action, rel string) {
			if action == "downloaded" {
				fmt.Fprintf(stdout, "  %s\n", termsafe.Name(rel))
			}
		},
		OnFileError: func(rel string, err error) {
			if errors.Is(err, filesystem.ErrOutside) {
				fmt.Fprintf(stderr, i18n.T(i18n.CliSyncLinkOutside), termsafe.Name(rel), err)
				return
			}
			fmt.Fprintf(stderr, i18n.T(i18n.CliWarnAttachment), termsafe.Name(rel), err)
		},
		UpdateBooks: func(fn func(reg *books.Registry) bool) error {
			updateBooks(stderr, fn)
			return nil
		},
		NewSyncer: func(api feed.NoteAPI, server, vaultID, root string) (*feed.Syncer, func()) {
			s, save := newBookSyncer(api, server, vaultID, root)
			return s, func() { save(stderr) }
		},
	})
	switch bookclone.StageOf(err) {
	case "":
		if err != nil {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
			return 1
		}
	case bookclone.StageNotFound:
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrSlugNotFound),
			opts.Slug, opts.Server, res.Visible)
		return 1
	case bookclone.StageMkdir:
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrCreate), absTarget, errors.Unwrap(err))
		return 1
	case bookclone.StageVaultsYAML:
		fmt.Fprintf(stdout, i18n.T(i18n.CliCloneWrote), res.Written, res.Skipped)
		// Files downloaded fine; registry write failure is reported but
		// doesn't roll back the disk state — the user can rerun
		// `lumi vault link` to fix it.
		fmt.Fprintf(stderr, i18n.T(i18n.CliWarnRegistryWrite), errors.Unwrap(err))
		fmt.Fprintf(stderr, i18n.T(i18n.CliCloneReregister),
			absTarget, opts.Server, acc.Username)
		return 2
	default:
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	fmt.Fprintf(stdout, i18n.T(i18n.CliCloneWrote), res.Written, res.Skipped)
	if f := res.Files; f.Downloaded+f.Skipped+f.Failed > 0 {
		fmt.Fprintf(stdout, i18n.T(i18n.CliCloneAttachments), f.Downloaded, f.Skipped, f.Failed)
	}
	fmt.Fprintf(stdout, i18n.T(i18n.CliCloneRegistered), res.Name, absTarget)
	if res.BaseMisses > 0 {
		fmt.Fprintf(stderr, i18n.T(i18n.CliCloneNoBase), res.BaseMisses)
	}
	if res.Files.Failed > 0 {
		return 2
	}
	return 0
}
