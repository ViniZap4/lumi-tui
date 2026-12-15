package account

import (
	"context"
	"fmt"
	"net/url"
)

// ImportNote is one entry of `POST /api/vaults/:vault/import`
// (SPEC-LIVROS-SERVIDORES §2.4): the file text verbatim, frontmatter
// included.
type ImportNote struct {
	Key     string `json:"key"`
	Path    string `json:"path"`
	Content string `json:"content"`
	MTime   string `json:"mtime,omitempty"`
}

// ImportRequest is the body of one import batch.
type ImportRequest struct {
	Job        string       `json:"job"`
	DryRun     bool         `json:"dry_run"`
	OnConflict string       `json:"on_conflict"`
	Notes      []ImportNote `json:"notes"`
}

// ImportConflict says what an entry collided with on the server.
type ImportConflict struct {
	Kind        string `json:"kind"` // "id" | "path"
	OtherNoteID string `json:"other_note_id"`
	OtherPath   string `json:"other_path"`
}

// ImportResult is one entry's outcome, in request order.
type ImportResult struct {
	Key        string          `json:"key"`
	NoteID     string          `json:"note_id"`
	Path       string          `json:"path"`
	Status     string          `json:"status"` // created|exists|conflict|skipped|invalid|updated
	Epoch      *string         `json:"epoch"`
	Conflict   *ImportConflict `json:"conflict"`
	Resolution string          `json:"resolution,omitempty"`
	Clamped    bool            `json:"clamped,omitempty"`
	Error      string          `json:"error,omitempty"`
}

// ImportResponse is the 200 body of an import batch.
type ImportResponse struct {
	Job       string         `json:"job,omitempty"`
	DryRun    bool           `json:"dry_run"`
	VaultHead int64          `json:"vault_head"`
	Counts    map[string]int `json:"counts"`
	Results   []ImportResult `json:"results"`
}

// Import posts one batch (≤ 100 notes, ≤ 8 MiB of text).
func (c *Client) Import(ctx context.Context, vaultID string, req ImportRequest) (*ImportResponse, error) {
	if vaultID == "" {
		return nil, fmt.Errorf("Import: vaultID is required")
	}
	var resp ImportResponse
	path := fmt.Sprintf("/api/vaults/%s/import", url.PathEscape(vaultID))
	if err := c.do(ctx, "POST", path, req, true, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// CreateVault calls `POST /api/vaults` (the caller becomes its owner).
func (c *Client) CreateVault(ctx context.Context, name string) (*RemoteVault, error) {
	var v RemoteVault
	if err := c.do(ctx, "POST", "/api/vaults", map[string]string{"name": name}, true, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// ServerInfo is the public `GET /api/info` payload (the fields the link
// job needs).
type ServerInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	MaxFileMB int    `json:"max_file_mb"`
	// PasswordLogin is the server's password-login policy
	// (SPEC-ENTERPRISE §12): enabled | admin_only | disabled; "" on
	// servers that predate it (= enabled).
	PasswordLogin string `json:"password_login,omitempty"`
}

// Info calls `GET /api/info`. MaxFileMB is 0 on servers that predate it.
func (c *Client) Info(ctx context.Context) (*ServerInfo, error) {
	var out ServerInfo
	if err := c.do(ctx, "GET", "/api/info", nil, false, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
