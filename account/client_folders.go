package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// ListRestrictedFolders calls `GET /api/vaults/:vault/folders`
// (SPEC-ENTERPRISE §8.9): the restricted folders this account can see,
// as book-relative folder paths (NFC, no leading or trailing slash,
// sorted). The explorer draws a lock on them; it hides nothing (the
// server filters what this account may see).
//
// The E5 payload is read defensively while it settles: a bare array or
// `{folders | rules: [...]}`; each entry's `prefix` (or `path`); an entry
// with `restricted: false` or a level (`folder_level` / `level`) of
// `none` is skipped. A server without the route (404, 405, 501) has no
// restricted folders: nil, nil.
func (c *Client) ListRestrictedFolders(ctx context.Context, vaultID string) ([]string, error) {
	if vaultID == "" {
		return nil, fmt.Errorf("ListRestrictedFolders: vaultID is required")
	}
	var raw json.RawMessage
	if err := c.do(ctx, "GET", "/api/vaults/"+url.PathEscape(vaultID)+"/folders", nil, true, &raw); err != nil {
		var ae *APIError
		if errors.As(err, &ae) && (ae.Status == 404 || ae.Status == 405 || ae.Status == 501) {
			return nil, nil
		}
		return nil, err
	}
	return ParseRestrictedFolders(raw), nil
}

// ParseRestrictedFolders reads the rules payload (see
// ListRestrictedFolders); anything it cannot read is skipped.
func ParseRestrictedFolders(body []byte) []string {
	var list []map[string]any
	if err := json.Unmarshal(body, &list); err != nil {
		var obj map[string]json.RawMessage
		if json.Unmarshal(body, &obj) != nil {
			return nil
		}
		inner := obj["folders"]
		if inner == nil {
			inner = obj["rules"]
		}
		if json.Unmarshal(inner, &list) != nil {
			return nil
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range list {
		if r == nil {
			continue
		}
		if v, ok := r["restricted"].(bool); ok && !v {
			continue
		}
		level, _ := r["folder_level"].(string)
		if level == "" {
			level, _ = r["level"].(string)
		}
		if level == "none" {
			continue
		}
		p, _ := r["prefix"].(string)
		if p == "" {
			p, _ = r["path"].(string)
		}
		p = strings.Trim(strings.ReplaceAll(norm.NFC.String(p), `\`, "/"), "/")
		if p == "" || seen[p] || !cleanRel(p) {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// cleanRel: no empty, "." or ".." segment.
func cleanRel(p string) bool {
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// ErrFolderRenameUnsupported: the server has no folder rename route (an
// older server, 404 / 405 / 501): the caller renames locally as before
// and the sync carries the moves.
var ErrFolderRenameUnsupported = errors.New("folder rename route unsupported")

// RenameFolder calls `POST /api/vaults/:vault/folders/rename {from, to}`
// (E5): the server moves the folder's notes and its restriction rules in
// one transaction. from and to are book-relative folder paths. A move out
// of a restriction without folder.manage answers 403 folder_declassify
// (an *APIError with that Code).
func (c *Client) RenameFolder(ctx context.Context, vaultID, from, to string) error {
	if vaultID == "" || from == "" || to == "" {
		return fmt.Errorf("RenameFolder: vaultID, from and to are required")
	}
	body := map[string]string{"from": strings.Trim(from, "/"), "to": strings.Trim(to, "/")}
	var out json.RawMessage
	err := c.do(ctx, "POST", "/api/vaults/"+url.PathEscape(vaultID)+"/folders/rename", body, true, &out)
	var ae *APIError
	if errors.As(err, &ae) && (ae.Status == 404 || ae.Status == 405 || ae.Status == 501) {
		// an older server only when the folders routes are missing
		// altogether: a server with folders answers 404 not_found when
		// nothing moved, and that is an answer, not a fallback
		var probe json.RawMessage
		perr := c.do(ctx, "GET", "/api/vaults/"+url.PathEscape(vaultID)+"/folders", nil, true, &probe)
		var pe *APIError
		if errors.As(perr, &pe) && (pe.Status == 404 || pe.Status == 405 || pe.Status == 501) {
			return ErrFolderRenameUnsupported
		}
	}
	return err
}
