package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/attachments"
)

// RemoteFile is one attachment as the server lists it (SPEC.md "Files").
type RemoteFile struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	MIME      string `json:"mime"`
	SHA256    string `json:"sha256"`
	UpdatedAt string `json:"updated_at"`
}

// ChangedFile is a `files` entry of `GET /api/vaults/:vault/changes`.
type ChangedFile struct {
	Kind   string `json:"kind"` // "file"
	Path   string `json:"path"`
	Op     string `json:"op"` // "put" | "delete"
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Seq    int64  `json:"seq"`
}

// ErrFilesUnsupported marks a server without the attachment routes (an
// unknown route answers a plain 404/405). Callers skip files quietly.
var ErrFilesUnsupported error = i18n.Error(i18n.CliErrFilesUnsupported)

// ErrFileExists is a create-only upload that found the path taken (412).
var ErrFileExists error = i18n.Error(i18n.CliErrFileExists)

// filesHTTP is the transport for file bodies: no overall timeout (a 25 MB
// transfer can outlast the JSON client's 30 s); the caller's ctx bounds it.
func (c *Client) filesHTTP() *http.Client {
	return &http.Client{Transport: c.http.Transport, CheckRedirect: c.http.CheckRedirect, Jar: c.http.Jar}
}

func (c *Client) fileURL(vaultID, rel, query string) string {
	u := *c.baseURL
	base := "/api/vaults/" + url.PathEscape(vaultID) + "/files"
	if rel != "" {
		base += "/" + attachments.EscapePath(rel)
	}
	raw := singleJoinPath(u.EscapedPath(), base)
	u.Path, u.RawPath = "", ""
	s := u.String() + raw
	if query != "" {
		s += "?" + query
	}
	return s
}

func (c *Client) fileRequest(ctx context.Context, method, target string, body io.Reader) (*http.Request, error) {
	if c.token == "" {
		return nil, ErrUnauthorized
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("X-Lumi-Token", c.token)
	return req, nil
}

// fileError turns a non-2xx response into ErrUnauthorized, a quiet
// ErrFilesUnsupported (plain-text 404/405 of an older server) or *APIError.
func fileError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	var env errorEnvelope
	_ = json.Unmarshal(b, &env)
	if env.Error == "" && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented) {
		return fmt.Errorf("%w (HTTP %d)", ErrFilesUnsupported, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusPreconditionFailed {
		return ErrFileExists
	}
	return &APIError{Status: resp.StatusCode, Code: env.Error, Detail: env.Detail, Raw: b,
		RetryAfter: ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now())}
}

// ListFiles calls `GET /api/vaults/:vault/files?prefix=` (every
// allow-listed attachment of the book, in path order).
func (c *Client) ListFiles(ctx context.Context, vaultID, prefix string) ([]RemoteFile, error) {
	q := ""
	if prefix != "" {
		q = "prefix=" + url.QueryEscape(prefix)
	}
	req, err := c.fileRequest(ctx, http.MethodGet, c.fileURL(vaultID, "", q), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("network: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		err := fileError(resp)
		// The list route only 404s when it does not exist (the vault was
		// already resolved): an older server, whatever its error body.
		var api *APIError
		if errors.As(err, &api) && (api.Status == http.StatusNotFound || api.Status == http.StatusMethodNotAllowed) {
			return nil, fmt.Errorf("%w: %v", ErrFilesUnsupported, err)
		}
		return nil, err
	}
	var out []RemoteFile
	if err := json.NewDecoder(resp.Body).Decode(&out); errors.Is(err, io.EOF) {
		return nil, ErrNoAnswer // not a book without files
	} else if err != nil {
		return nil, fmt.Errorf("decode file list: %w", err)
	}
	return out, nil
}

// DownloadFile streams `GET /api/vaults/:vault/files/*path` into w and
// returns the server's ETag (quoted sha256).
func (c *Client) DownloadFile(ctx context.Context, vaultID, rel string, w io.Writer) (string, error) {
	req, err := c.fileRequest(ctx, http.MethodGet, c.fileURL(vaultID, rel, ""), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.filesHTTP().Do(req)
	if err != nil {
		return "", fmt.Errorf("network: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fileError(resp)
	}
	if _, err := io.Copy(w, resp.Body); err != nil {
		return "", fmt.Errorf("download %s: %w", rel, err)
	}
	return strings.Trim(resp.Header.Get("ETag"), `"`), nil
}

// UploadFile calls `PUT /api/vaults/:vault/files/*path` with the raw
// body. createOnly sends `If-None-Match: *` (ErrFileExists on 412).
func (c *Client) UploadFile(ctx context.Context, vaultID, rel string, body io.Reader, size int64, createOnly bool) (*RemoteFile, error) {
	req, err := c.fileRequest(ctx, http.MethodPut, c.fileURL(vaultID, rel, ""), body)
	if err != nil {
		return nil, err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", attachments.MIME(rel))
	req.Header.Set("Accept", "application/json")
	if createOnly {
		req.Header.Set("If-None-Match", "*")
	}
	resp, err := c.filesHTTP().Do(req)
	if err != nil {
		return nil, fmt.Errorf("network: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fileError(resp)
	}
	var out RemoteFile
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode upload reply: %w", err)
	}
	return &out, nil
}
