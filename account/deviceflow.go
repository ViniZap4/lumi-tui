package account

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/ViniZap4/lumi-spec/go/deviceflow"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// lumi's device flow (docs/SPEC-ENTERPRISE.md §11): the TUI asks the
// server for a device code, shows the user code and the verification
// address, and polls until a person approves it in a signed-in browser
// (where the IdP and any MFA factor run). The device code is a bearer
// secret until it is consumed: it is never printed, logged or put in a
// URL (T13).

// DeviceCode is the answer of `POST /api/auth/device/code`.
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// Device-flow outcomes that end the wait.
var (
	ErrDeviceDenied      error = i18n.Error(i18n.EntDeviceDenied)
	ErrDeviceExpired     error = i18n.Error(i18n.EntDeviceExpired)
	ErrDeviceInvalid     error = i18n.Error(i18n.EntDeviceInvalid)
	ErrDeviceUnsupported error = i18n.Error(i18n.EntDeviceUnsupp)
)

// StartDeviceFlow calls `POST /api/auth/device/code {client, label}`.
// A server without the route (no envelope 404/405/501) answers
// ErrDeviceUnsupported.
func (c *Client) StartDeviceFlow(ctx context.Context, label string) (*DeviceCode, error) {
	var dc DeviceCode
	body := map[string]string{"client": ClientKind, "label": label}
	err := c.do(ctx, "POST", "/api/auth/device/code", body, false, &dc)
	var ae *APIError
	if errors.As(err, &ae) && ae.Code == "" &&
		(ae.Status == http.StatusNotFound || ae.Status == http.StatusMethodNotAllowed || ae.Status == http.StatusNotImplemented) {
		return nil, ErrDeviceUnsupported
	}
	if err != nil {
		return nil, err
	}
	if dc.DeviceCode == "" || dc.UserCode == "" || dc.VerificationURI == "" {
		return nil, ErrDeviceUnsupported
	}
	if dc.Interval <= 0 {
		dc.Interval = deviceflow.Interval
	}
	if dc.ExpiresIn <= 0 || dc.ExpiresIn > deviceflow.ExpiresIn {
		dc.ExpiresIn = deviceflow.ExpiresIn
	}
	return &dc, nil
}

// PollDeviceToken calls `POST /api/auth/device/token {device_code}` once.
// Pending states come back as *APIError with Code authorization_pending
// or slow_down.
func (c *Client) PollDeviceToken(ctx context.Context, deviceCode string) (*SessionResponse, error) {
	var resp SessionResponse
	if err := c.do(ctx, "POST", "/api/auth/device/token", map[string]string{"device_code": deviceCode}, false, &resp); err != nil {
		return nil, err
	}
	if resp.Token == "" {
		return nil, ErrDeviceInvalid
	}
	return &resp, nil
}

// DeviceSleep waits d or until ctx ends (a seam for tests).
var DeviceSleep = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// maxDeviceNetErrors is how many network failures in a row end the wait.
const maxDeviceNetErrors = 5

// WaitDeviceToken polls until the code is approved, denied or expired
// (§11.3). It never polls faster than the interval, adds 5 s on every
// slow_down (as the server does), honours Retry-After on 429, and gives
// up at the code's expiry.
func (c *Client) WaitDeviceToken(ctx context.Context, dc *DeviceCode, now func() time.Time) (*SessionResponse, error) {
	if now == nil {
		now = time.Now
	}
	deadline := now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	interval := time.Duration(dc.Interval) * time.Second
	netErrs := 0
	wait := interval
	for {
		if now().Add(wait).After(deadline.Add(time.Second)) {
			return nil, ErrDeviceExpired
		}
		if err := DeviceSleep(ctx, wait); err != nil {
			return nil, err
		}
		wait = interval
		resp, err := c.PollDeviceToken(ctx, dc.DeviceCode)
		if err == nil {
			return resp, nil
		}
		var ae *APIError
		switch {
		case errors.As(err, &ae):
			netErrs = 0
			switch ae.Code {
			case "authorization_pending":
			case "slow_down":
				interval += deviceflow.SlowDownStep * time.Second
				wait = interval
			case "access_denied":
				return nil, ErrDeviceDenied
			case "expired_token":
				return nil, ErrDeviceExpired
			case "invalid_grant":
				return nil, ErrDeviceInvalid
			case "rate_limited":
				if ae.RetryAfter > wait {
					wait = ae.RetryAfter
				}
			default:
				if ae.Status == http.StatusTooManyRequests {
					if ae.RetryAfter > wait {
						wait = ae.RetryAfter
					}
					continue
				}
				return nil, err
			}
		case strings.HasPrefix(err.Error(), "network:"):
			if netErrs++; netErrs >= maxDeviceNetErrors {
				return nil, err
			}
		default:
			return nil, err
		}
	}
}

// DisplayUserCode is the user code as people read it (XXXX-XXXX), or ""
// when the server sent something that is not a user code.
func DisplayUserCode(code string) string {
	n := deviceflow.NormalizeUserCode(code)
	if n == "" {
		return ""
	}
	return deviceflow.FormatUserCode(n)
}

// SafeDisplayURL returns raw when it is an absolute http(s) URL with no
// control, space or format (Cf, bidi) characters (so a hostile server cannot drive the terminal),
// else "".
func SafeDisplayURL(raw string) string {
	if raw == "" || len(raw) > 2048 {
		return ""
	}
	for _, r := range raw {
		// Cf: bidi overrides (U+202E) and other invisible format
		// characters could make the shown address lie about its host.
		if unicode.IsControl(r) || unicode.IsSpace(r) || unicode.In(r, unicode.Cf) {
			return ""
		}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return ""
	}
	return raw
}
