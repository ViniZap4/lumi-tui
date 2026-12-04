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

// copyOpts captures parsed positional args for `lumi vault copy`.
type copyOpts struct {
	Server    string
	Slug      string
	Recipient string
}

func copyUsage() string { return i18n.T(i18n.CliUsageCopy) }

var errCopyHelp = errors.New("vault copy: help requested")

// parseCopyArgs parses the CLI surface. Tested directly without I/O.
func parseCopyArgs(args []string) (copyOpts, error) {
	var opts copyOpts
	positional := []string{}
	for _, a := range args {
		switch a {
		case "--help", "-h":
			return copyOpts{}, errCopyHelp
		default:
			if strings.HasPrefix(a, "-") {
				return opts, fmt.Errorf(i18n.T(i18n.CliErrUnknownFlagQ), a)
			}
			positional = append(positional, a)
		}
	}
	if len(positional) < 2 {
		return opts, errors.New(i18n.T(i18n.CliCopyExpected))
	}
	if len(positional) > 2 {
		return opts, fmt.Errorf(i18n.T(i18n.CliErrExtraArgs), positional[2:])
	}
	server, slug, err := splitServerAndSlug(positional[0])
	if err != nil {
		return opts, err
	}
	opts.Server = server
	opts.Slug = slug
	opts.Recipient = positional[1]
	return opts, nil
}

// runVaultCopyCmd implements `lumi vault copy`.
func runVaultCopyCmd(args []string, stdout, stderr io.Writer) int {
	args, accountFlag, aerr := splitAccountFlag(args)
	if aerr != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), aerr)
		return 64
	}
	opts, err := parseCopyArgs(args)
	if err != nil {
		if err == errCopyHelp {
			fmt.Fprint(stdout, copyUsage())
			return 0
		}
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV2), err)
		fmt.Fprint(stderr, copyUsage())
		return 64
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, vault, code := resolveRemoteVault(ctx, opts.Server, accountFlag, opts.Slug, stderr)
	if code != 0 {
		return code
	}

	fork, err := client.CopyVault(ctx, vault.ID, opts.Recipient)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliCopyErr), describeCopyError(err, opts))
		return 1
	}

	fmt.Fprintf(stdout, i18n.T(i18n.CliCopyShared),
		vault.Name, fork.Name, fork.Slug, opts.Recipient)
	fmt.Fprintln(stdout, i18n.T(i18n.CliCopyIndependent))
	return 0
}

// describeCopyError maps the copy endpoint's failure modes to
// user-friendly text. Unknown errors pass through verbatim.
func describeCopyError(err error, opts copyOpts) string {
	if errors.Is(err, account.ErrUnauthorized) {
		return i18n.T(i18n.CliSessionExpired)
	}
	var apiErr *account.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.Code == "recipient_not_found":
			return fmt.Sprintf(i18n.T(i18n.CliCopyNoUser),
				opts.Recipient, opts.Server)
		case apiErr.Status == 403:
			return i18n.T(i18n.CliCopyNeedsExport)
		case apiErr.Status == 400 && apiErr.Detail != "":
			return apiErr.Detail
		}
	}
	return err.Error()
}
