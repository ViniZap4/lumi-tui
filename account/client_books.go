package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"net/http"
	"net/url"
	"strconv"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// Federation is the `federation` object SPEC-LIVROS §3.5 adds to each
// vault in `GET /api/vaults`. Role is "home", "follower" or "" (null).
type Federation struct {
	Role    string `json:"role"`
	HomeURL string `json:"home_url"`
	Status  string `json:"status"`
}

// ChangedNote is one entry of `GET /api/vaults/:vault/changes`.
type ChangedNote struct {
	RemoteNote
	ChangeSeq int64 `json:"change_seq"`
}

// DeletedNote is a tombstone from `GET /api/vaults/:vault/changes`.
// Reason (SPEC-ENTERPRISE §8.8) tells a real delete from a note that
// became hidden to the caller (moved into a restricted folder) or was
// re-keyed to an opaque id (NewID). Servers without restricted folders
// omit it: absent means "deleted".
type DeletedNote struct {
	ID     string `json:"id"`
	Seq    int64  `json:"seq"`
	Reason string `json:"reason,omitempty"`
	NewID  string `json:"new_id,omitempty"`
}

// Tombstone reasons (SPEC-ENTERPRISE §8.8).
const (
	ReasonDeleted = "deleted"
	ReasonHidden  = "hidden"
	ReasonRekeyed = "rekeyed"
)

// IsDelete reports a real delete: reason "deleted" or absent (older
// servers). Only a real delete may turn unsent edits into a conflict
// copy; any other (or unknown) reason means "access lost".
func (d DeletedNote) IsDelete() bool {
	return d.Reason == "" || d.Reason == ReasonDeleted
}

// ChangesPage is the body of `GET /api/vaults/:vault/changes?after=N`.
type ChangesPage struct {
	Notes   []ChangedNote `json:"notes"`
	Deleted []DeletedNote `json:"deleted"`
	// Files are attachment changes (SPEC.md "Files"); their seqs count
	// for the cursor like the others.
	Files []ChangedFile `json:"files"`
	Head  int64         `json:"head"`
	More  bool          `json:"more"`
}

// MaxSeq is the highest seq in the page (0 when empty).
func (p *ChangesPage) MaxSeq() int64 {
	var m int64
	for _, n := range p.Notes {
		m = max(m, n.ChangeSeq)
	}
	for _, d := range p.Deleted {
		m = max(m, d.Seq)
	}
	for _, f := range p.Files {
		m = max(m, f.Seq)
	}
	return m
}

// ResyncRequiredError is returned by Changes on `410 resync_required`:
// the cursor fell below the server's tombstone floor. The client must
// record Head first, relist every note, then set cursor = Head.
type ResyncRequiredError struct {
	Head int64
}

func (e *ResyncRequiredError) Error() string {
	return fmt.Sprintf("resync required (head %d)", e.Head)
}

// ErrFeedUnsupported marks a server that does not serve the wave-2 feed
// endpoints yet (404/405/501). Callers degrade instead of retrying hot.
var ErrFeedUnsupported error = i18n.Error(i18n.CliErrFeedUnsupported)

// Changes calls `GET /api/vaults/:vault/changes?after=N&limit=L`.
func (c *Client) Changes(ctx context.Context, vaultID string, after int64, limit int) (*ChangesPage, error) {
	if vaultID == "" {
		return nil, fmt.Errorf("Changes: vaultID is required")
	}
	q := url.Values{}
	q.Set("after", strconv.FormatInt(after, 10))
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := fmt.Sprintf("/api/vaults/%s/changes?%s", url.PathEscape(vaultID), q.Encode())
	var page ChangesPage
	err := c.do(ctx, "GET", path, nil, true, &page)
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Status {
		case http.StatusGone:
			var body struct {
				Head int64 `json:"head"`
			}
			_ = json.Unmarshal(apiErr.Raw, &body)
			return nil, &ResyncRequiredError{Head: body.Head}
		case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
			// An unknown route answers without the JSON error envelope
			// (Fiber's plain "Cannot GET"); a real missing vault has one.
			if apiErr.Code == "" {
				return nil, fmt.Errorf("%w: %v", ErrFeedUnsupported, err)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return &page, nil
}

// GetVault calls `GET /api/vaults/:vault`.
func (c *Client) GetVault(ctx context.Context, vaultID string) (*RemoteVault, error) {
	if vaultID == "" {
		return nil, fmt.Errorf("GetVault: vaultID is required")
	}
	var v RemoteVault
	if err := c.do(ctx, "GET", "/api/vaults/"+url.PathEscape(vaultID), nil, true, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// RenameVault calls `PATCH /api/vaults/:vault {name}` (requires
// `vault.manage`). Renames the book for every member — there is no local
// alias (SPEC-LIVROS §2.3, owner decision 22/11/2026).
func (c *Client) RenameVault(ctx context.Context, vaultID, name string) (*RemoteVault, error) {
	if vaultID == "" || name == "" {
		return nil, fmt.Errorf("RenameVault: vaultID and name are required")
	}
	body := struct {
		Name string `json:"name"`
	}{Name: name}
	var v RemoteVault
	if err := c.do(ctx, "PATCH", "/api/vaults/"+url.PathEscape(vaultID), body, true, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// GetBookSettings calls `GET /api/vaults/:vault/settings` and returns the
// templates folder and folder rules (SPEC-TEMPLATES §3).
func (c *Client) GetBookSettings(ctx context.Context, vaultID string) (string, []ops.FolderRule, error) {
	if vaultID == "" {
		return "", nil, fmt.Errorf("GetBookSettings: vaultID is required")
	}
	var v struct {
		Templates struct {
			Folder string `json:"folder"`
		} `json:"templates"`
		Rules []ops.FolderRule `json:"rules"`
	}
	if err := c.do(ctx, "GET", "/api/vaults/"+url.PathEscape(vaultID)+"/settings", nil, true, &v); err != nil {
		return "", nil, err
	}
	return v.Templates.Folder, v.Rules, nil
}

// FolderStyleEntry is one `explorer.folders` entry of the book settings
// (docs/SPEC-CORES-TIPOS.md §7.1). Inherit nil means true.
type FolderStyleEntry struct {
	Path    string `json:"path"`
	Tone    string `json:"tone,omitempty"`
	Icon    string `json:"icon,omitempty"`
	Inherit *bool  `json:"inherit,omitempty"`
}

// GetFolderStyles calls `GET /api/vaults/:vault/settings` and returns
// `explorer.folders` (needs note.read).
func (c *Client) GetFolderStyles(ctx context.Context, vaultID string) ([]FolderStyleEntry, error) {
	if vaultID == "" {
		return nil, fmt.Errorf("GetFolderStyles: vaultID is required")
	}
	var v struct {
		Explorer struct {
			Folders []FolderStyleEntry `json:"folders"`
		} `json:"explorer"`
	}
	if err := c.do(ctx, "GET", "/api/vaults/"+url.PathEscape(vaultID)+"/settings", nil, true, &v); err != nil {
		return nil, err
	}
	return v.Explorer.Folders, nil
}

// SetFolderStyles calls `PATCH /api/vaults/:vault/settings` with the whole
// `explorer.folders` list (needs vault.manage; 403 otherwise) and returns
// the list the server stored.
func (c *Client) SetFolderStyles(ctx context.Context, vaultID string, folders []FolderStyleEntry) ([]FolderStyleEntry, error) {
	if vaultID == "" {
		return nil, fmt.Errorf("SetFolderStyles: vaultID is required")
	}
	if folders == nil {
		folders = []FolderStyleEntry{}
	}
	body := map[string]any{"explorer": map[string]any{"folders": folders}}
	var v struct {
		Explorer struct {
			Folders []FolderStyleEntry `json:"folders"`
		} `json:"explorer"`
	}
	if err := c.do(ctx, "PATCH", "/api/vaults/"+url.PathEscape(vaultID)+"/settings", body, true, &v); err != nil {
		return nil, err
	}
	return v.Explorer.Folders, nil
}

// PatchBookSettings calls `PATCH /api/vaults/:vault/settings` with a raw
// patch body (needs vault.manage). Used by `lumi books link` to carry a
// folder's .lumi/book.yaml to a new vault (LUMI-248).
func (c *Client) PatchBookSettings(ctx context.Context, vaultID string, body map[string]any) error {
	if vaultID == "" {
		return fmt.Errorf("PatchBookSettings: vaultID is required")
	}
	return c.do(ctx, "PATCH", "/api/vaults/"+url.PathEscape(vaultID)+"/settings", body, true, nil)
}
