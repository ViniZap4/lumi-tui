package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Second factors (docs/SPEC-ENTERPRISE.md §13). A password login on an
// account with a factor answers 401 {"error":"mfa_required","mfa_token",
// "methods","expires_at"}; the client finishes it with
// POST /api/auth/mfa/verify {mfa_token, method, code}. Codes, secrets and
// recovery codes pass through memory only: never logged or stored.

// Restricted session marker: an enrolment-only session (§13.3).
const RestrictedMFAEnrolment = "mfa_enrolment"

// MFA methods.
const (
	MFAMethodTOTP     = "totp"
	MFAMethodRecovery = "recovery"
)

// MFARequiredError is a right password on an account with a factor.
// The token is a single-use challenge, never persisted.
type MFARequiredError struct {
	Token     string
	Methods   []string
	ExpiresAt time.Time
}

func (e *MFARequiredError) Error() string { return i18n.T(i18n.MfaUseCLI) }

// ErrMFAUnsupported is a server without the MFA routes (404).
var ErrMFAUnsupported error = i18n.Error(i18n.MfaUnsupported)

// ErrMFAInvalidCode is a wrong TOTP or recovery code.
var ErrMFAInvalidCode error = i18n.Error(i18n.MfaInvalidCode)

// ErrMFAChallengeGone is an mfa_token that expired or ran out of tries.
var ErrMFAChallengeGone error = i18n.Error(i18n.MfaChallengeGone)

// MFAMethodFor picks the method for a typed code: six digits (spaces
// allowed) is a TOTP code, anything else a recovery code.
func MFAMethodFor(code string) (method, clean string) {
	digits := strings.Map(func(r rune) rune {
		if r == ' ' {
			return -1
		}
		return r
	}, strings.TrimSpace(code))
	if len(digits) == 6 && strings.Trim(digits, "0123456789") == "" {
		return MFAMethodTOTP, digits
	}
	return MFAMethodRecovery, strings.TrimSpace(code)
}

func mfaRequiredFrom(raw []byte) *MFARequiredError {
	var body struct {
		Error     string    `json:"error"`
		Token     string    `json:"mfa_token"`
		Methods   []string  `json:"methods"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if json.Unmarshal(raw, &body) != nil || body.Error != "mfa_required" {
		return nil
	}
	return &MFARequiredError{Token: body.Token, Methods: body.Methods, ExpiresAt: body.ExpiresAt}
}

// VerifyMFA finishes a login challenged for a second factor.
func (c *Client) VerifyMFA(ctx context.Context, token, code string) (*SessionResponse, error) {
	method, clean := MFAMethodFor(code)
	var resp SessionResponse
	err := c.doOnce(context.WithValue(ctx, keep401Key{}, true), "POST", "/api/auth/mfa/verify",
		map[string]string{"mfa_token": token, "method": method, "code": clean}, false, &resp)
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
		switch ae.Code {
		case "invalid_code":
			return nil, ErrMFAInvalidCode
		case "invalid_mfa_token":
			return nil, ErrMFAChallengeGone
		}
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// MFAFactor is one confirmed factor (metadata only).
type MFAFactor struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// MFAStatus is GET /api/auth/mfa.
type MFAStatus struct {
	Factors            []MFAFactor `json:"factors"`
	RecoveryRemaining  int         `json:"recovery_remaining"`
	Required           bool        `json:"required"`
	Policy             string      `json:"policy"`
	EnrolmentAvailable bool        `json:"enrolment_available"`
	Restricted         string      `json:"restricted,omitempty"`
}

// TOTPEnrolment is the seed of a new TOTP factor, shown once.
type TOTPEnrolment struct {
	ID         string `json:"id"`
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

// mfaErr maps a route-level 404 (no JSON error code: the server has no
// such route) to ErrMFAUnsupported; a coded 404 (an unknown factor id)
// stays as it is.
func mfaErr(err error) error {
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusNotFound && ae.Code == "" {
		return ErrMFAUnsupported
	}
	return err
}

// MFAStatus reads the account's factors and the server's policy.
func (c *Client) MFAStatus(ctx context.Context) (*MFAStatus, error) {
	var st MFAStatus
	if err := c.do(ctx, "GET", "/api/auth/mfa", nil, true, &st); err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, ErrMFAUnsupported
		}
		return nil, err
	}
	if st.Factors == nil {
		st.Factors = []MFAFactor{}
	}
	return &st, nil
}

// BeginTOTP starts a TOTP enrolment (step-up when a factor exists).
func (c *Client) BeginTOTP(ctx context.Context, name string) (*TOTPEnrolment, error) {
	var e TOTPEnrolment
	if err := c.do(ctx, "POST", "/api/auth/mfa/totp", map[string]string{"name": name}, true, &e); err != nil {
		return nil, mfaErr(err)
	}
	return &e, nil
}

// ConfirmTOTP proves the new factor; the first factor returns the
// recovery codes (shown once).
func (c *Client) ConfirmTOTP(ctx context.Context, id, code string) ([]string, error) {
	var out struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_, clean := MFAMethodFor(code)
	err := c.do(context.WithValue(ctx, keep401Key{}, true), "POST", "/api/auth/mfa/totp/"+url.PathEscape(id)+"/confirm",
		map[string]string{"code": clean}, true, &out)
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
		if ae.Code == "invalid_code" {
			return nil, ErrMFAInvalidCode
		}
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, mfaErr(err)
	}
	return out.RecoveryCodes, nil
}

// RemoveFactor deletes a factor (step-up).
func (c *Client) RemoveFactor(ctx context.Context, id string) error {
	return mfaErr(c.do(ctx, "DELETE", "/api/auth/mfa/factors/"+url.PathEscape(id), nil, true, nil))
}

// RegenerateRecovery voids the old recovery codes and returns 10 new
// ones (step-up).
func (c *Client) RegenerateRecovery(ctx context.Context) ([]string, error) {
	var out struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if err := c.do(ctx, "POST", "/api/auth/mfa/recovery-codes", nil, true, &out); err != nil {
		return nil, mfaErr(err)
	}
	return out.RecoveryCodes, nil
}

// StepUpCodePrompt asks for the second factor during a step-up, after
// the password was accepted (the server answered mfa_required).
type StepUpCodePrompt func(ctx context.Context, methods []string) (string, error)

var (
	codePromptMu sync.Mutex
	codePrompter StepUpCodePrompt
)

// SetStepUpCodePrompter installs the factor prompt (nil: a step-up on an
// account with a factor fails with ErrStepUpNeedsCode).
func SetStepUpCodePrompter(p StepUpCodePrompt) {
	codePromptMu.Lock()
	codePrompter = p
	codePromptMu.Unlock()
}

func stepUpCodePrompter() StepUpCodePrompt {
	codePromptMu.Lock()
	defer codePromptMu.Unlock()
	return codePrompter
}

// ErrStepUpNeedsCode is a step-up on an account with a factor and no
// way to ask for the code.
var ErrStepUpNeedsCode error = i18n.Error(i18n.MfaStepUpNeedsCode)
