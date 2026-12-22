package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ClientKind is the client kind every session this binary mints declares
// at sign-in (`client` in login and device-link redeem, SPEC-OPS §10.5):
// the server derives the op origin (`op:tui`) from it. The TUI and the
// CLI verbs share one session (tokens.yaml), so both are "tui". Servers
// before the ops layer ignore the field.
const ClientKind = "tui"

// LoginRequest matches the server's `POST /api/auth/login` body.
type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Client   string `json:"client,omitempty"`
}

// SessionResponse matches the server's session envelope returned by
// `/api/auth/login` and `/api/auth/register`.
type SessionResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	User      User      `json:"user"`
	// Restricted is "mfa_enrolment" for an enrolment-only session
	// (SPEC-ENTERPRISE §13.3): only `lumi mfa enable` works until a
	// factor is confirmed.
	Restricted string `json:"restricted,omitempty"`
}

// User mirrors the server's user DTO.
type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

// errorEnvelope matches the server's `{ "error": code, "detail": msg }`.
type errorEnvelope struct {
	Error  string `json:"error"`
	Detail string `json:"detail,omitempty"`
	// RetryAfter (seconds) rides in the body on 423 account_locked, next
	// to the Retry-After header.
	RetryAfter int `json:"retry_after,omitempty"`
}

// APIError carries a server-side failure code. Caller-friendly errors
// surface via `Code` (e.g. "invalid_credentials", "validation_failed") and
// optional `Detail`.
type APIError struct {
	Status int
	Code   string
	Detail string
	// Raw is the undecoded response body, for endpoints whose error
	// envelope carries extra fields (e.g. `head` on 410 resync_required).
	Raw []byte
	// RetryAfter is the parsed Retry-After header, when present.
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s (HTTP %d)", e.Code, e.Detail, e.Status)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Code, e.Status)
}

// ErrUnauthorized is the canonical "credentials wrong / token expired"
// signal. Returned alongside an APIError so callers can either type-assert
// for the typed error or check via errors.Is.
var ErrUnauthorized = errors.New("unauthorized")

// ErrNoAnswer: a 2xx without the body the call needs. A failing server can
// send one, so it says nothing about what was asked.
var ErrNoAnswer error = i18n.Error(i18n.CliErrNoAnswer)

// Client is a small `net/http` wrapper for the server's auth endpoints.
// Keeps a base URL + optional token; safe for single-thread use.
type Client struct {
	baseURL *url.URL
	token   string
	http    *http.Client
}

// NewClient parses `serverURL` and returns a ready-to-use Client.
// Returns an error when `serverURL` is empty or malformed.
func NewClient(serverURL string) (*Client, error) {
	if strings.TrimSpace(serverURL) == "" {
		return nil, errors.New(i18n.T(i18n.CliErrServerURLRequired))
	}
	u, err := url.Parse(serverURL)
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.CliErrParseServerURL), err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf(i18n.T(i18n.CliErrServerURLScheme), u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New(i18n.T(i18n.CliErrServerURLHost))
	}
	return &Client{
		baseURL: u,
		http:    &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// SetToken attaches an `X-Lumi-Token` header to authenticated requests.
func (c *Client) SetToken(token string) {
	c.token = token
}

// SetHTTPClient swaps the underlying http.Client. Useful for tests.
func (c *Client) SetHTTPClient(h *http.Client) {
	if h != nil {
		c.http = h
	}
}

// BaseURL returns the configured server URL.
func (c *Client) BaseURL() *url.URL {
	return c.baseURL
}

// Login posts to `/api/auth/login` and returns the session envelope.
// HTTP 401 surfaces as ErrUnauthorized; other 4xx/5xx as *APIError.
func (c *Client) Login(ctx context.Context, username, password string) (*SessionResponse, error) {
	var resp SessionResponse
	err := c.do(context.WithValue(ctx, keep401Key{}, true), "POST", "/api/auth/login", loginRequest{Username: username, Password: password, Client: ClientKind}, false, &resp)
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
		// A right password on an account with a second factor
		// (SPEC-ENTERPRISE §13.3); every other 401 stays ErrUnauthorized.
		if mr := mfaRequiredFrom(ae.Raw); mr != nil && mr.Token != "" {
			return nil, mr
		}
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// CurrentUser validates the current token by calling `/api/users/me`.
// Returns the User on success, ErrUnauthorized when the token is dead.
func (c *Client) CurrentUser(ctx context.Context) (*User, error) {
	var u User
	if err := c.do(ctx, "GET", "/api/users/me", nil, true, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// Logout invalidates the current token server-side. Caller is still
// responsible for removing the local account entry.
func (c *Client) Logout(ctx context.Context) error {
	return c.do(ctx, "POST", "/api/auth/logout", nil, true, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body any, requireToken bool, out any) error {
	err := c.doOnce(ctx, method, path, body, requireToken, out)
	if !needsStepUp(err) || method == "GET" || path == stepUpPath || StepUpPrompter() == nil || c.token == "" {
		return err
	}
	// SPEC-ENTERPRISE §13.4: a privilege action without a fresh step-up
	// answers 428; confirm the password, then retry once.
	if serr := c.StepUp(ctx); serr != nil {
		return serr
	}
	return c.doOnce(ctx, method, path, body, requireToken, out)
}

func (c *Client) doOnce(ctx context.Context, method, path string, body any, requireToken bool, out any) error {
	u := *c.baseURL
	// `path` may carry a query string (e.g. "/api/.../notes?limit=200").
	// Split before assigning to u.Path so the query lands in
	// u.RawQuery — otherwise net/url percent-encodes the `?` and the
	// server sees a single weird path with no query.
	pathPart, queryPart := path, ""
	if idx := strings.IndexByte(path, '?'); idx >= 0 {
		pathPart = path[:idx]
		queryPart = path[idx+1:]
	}
	// Callers escape their segments (url.PathEscape on note ids, file
	// paths): pathPart is already the wire form. Assigning it to u.Path
	// alone made String() escape every '%' again, so a non-ASCII id like
	// "documentação-briefs" went out as "documenta%25C3%25A7…" and got 404
	// (LUMI-254). Keep the escaped form in RawPath, its decoding in Path.
	raw := singleJoinPath(u.EscapedPath(), pathPart)
	if dec, err := url.PathUnescape(raw); err == nil {
		u.Path, u.RawPath = dec, raw
	} else {
		u.Path, u.RawPath = singleJoinPath(u.Path, pathPart), ""
	}
	if queryPart != "" {
		u.RawQuery = queryPart
	}

	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
		reqBody = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), reqBody)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if requireToken {
		if c.token == "" {
			return ErrUnauthorized
		}
		req.Header.Set("X-Lumi-Token", c.token)
	} else if c.token != "" {
		req.Header.Set("X-Lumi-Token", c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("network: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized && ctx.Value(keep401Key{}) != nil {
		// The caller tells a wrong password from a dead session by the
		// error code (step-up, §13.4).
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var env errorEnvelope
		_ = json.Unmarshal(b, &env)
		return &APIError{Status: resp.StatusCode, Code: env.Error, Detail: env.Detail, Raw: b}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		// Drain the body so the connection can be reused, then return the
		// canonical sentinel.
		_, _ = io.Copy(io.Discard, resp.Body)
		return ErrUnauthorized
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var env errorEnvelope
		_ = json.Unmarshal(respBytes, &env)
		wait := ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
		if wait == 0 && env.RetryAfter > 0 {
			wait = time.Duration(env.RetryAfter) * time.Second
		}
		return &APIError{Status: resp.StatusCode, Code: env.Error, Detail: env.Detail, Raw: respBytes, RetryAfter: wait}
	}

	if out == nil {
		return nil
	}
	if len(bytes.TrimSpace(respBytes)) == 0 {
		return ErrNoAnswer
	}
	if err := json.Unmarshal(respBytes, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// singleJoinPath joins two URL paths with exactly one separator.
func singleJoinPath(base, suffix string) string {
	if base == "" {
		return suffix
	}
	if strings.HasSuffix(base, "/") && strings.HasPrefix(suffix, "/") {
		return base + suffix[1:]
	}
	if !strings.HasSuffix(base, "/") && !strings.HasPrefix(suffix, "/") {
		return base + "/" + suffix
	}
	return base + suffix
}

// ParseRetryAfter decodes a Retry-After header (delta-seconds or an
// HTTP-date). Returns 0 when absent or unparseable.
func ParseRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// Token returns the token attached to the client ("" when none).
func (c *Client) Token() string { return c.token }

// HTTPClient returns the underlying http.Client.
func (c *Client) HTTPClient() *http.Client { return c.http }
