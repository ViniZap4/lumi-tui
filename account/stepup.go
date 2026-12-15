package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// Step-up (docs/SPEC-ENTERPRISE.md §13.4): the public API's privilege
// actions answer `428 {"error":"step_up_required"}` without a fresh
// confirmation. The client confirms the password with
// `POST /api/auth/step-up {password}` (a 5-minute mark on the session)
// and retries the action once.

const stepUpPath = "/api/auth/step-up"

// StepUpPrompt asks the person for their password.
type StepUpPrompt func(ctx context.Context) (string, error)

var (
	promptMu sync.Mutex // guards prompter
	prompter StepUpPrompt
	// askMu serialises prompts: two requests that hit 428 at once never
	// show two password prompts on the same terminal.
	askMu sync.Mutex
)

// SetStepUpPrompter installs the password prompt. nil (the default, and
// always inside the full-screen TUI) leaves a 428 to the caller; CLI
// subcommands install one that reads the terminal without echo. The
// password is sent once and never stored or logged.
func SetStepUpPrompter(p StepUpPrompt) {
	promptMu.Lock()
	prompter = p
	promptMu.Unlock()
}

// StepUpPrompter returns the installed prompt (nil when none).
func StepUpPrompter() StepUpPrompt {
	promptMu.Lock()
	defer promptMu.Unlock()
	return prompter
}

// Step-up outcomes.
var (
	ErrStepUpWrongPassword error = i18n.Error(i18n.EntStepUpWrong)
	ErrStepUpRateLimited   error = i18n.Error(i18n.EntStepUpRateLimit)
)

func needsStepUp(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusPreconditionRequired && ae.Code == "step_up_required"
}

// IsStepUpRequired reports a 428 step_up_required answer.
func IsStepUpRequired(err error) bool { return needsStepUp(err) }

// StepUp asks StepUpPrompter for the password and confirms it.
func (c *Client) StepUp(ctx context.Context) error {
	ask := StepUpPrompter()
	if ask == nil {
		return &APIError{Status: http.StatusPreconditionRequired, Code: "step_up_required"}
	}
	askMu.Lock()
	defer askMu.Unlock()
	pw, err := ask(ctx)
	if err != nil {
		return err
	}
	if pw == "" {
		return ErrStepUpWrongPassword
	}
	kctx := context.WithValue(ctx, keep401Key{}, true)
	err = c.doOnce(kctx, "POST", stepUpPath, map[string]string{"password": pw}, true, nil)
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized && ae.Code == "mfa_required" {
		// The password was right and the account has a factor: ask for
		// it and send both (§13.4). The code is never stored or logged.
		askCode := stepUpCodePrompter()
		if askCode == nil {
			return ErrStepUpNeedsCode
		}
		var body struct {
			Methods []string `json:"methods"`
		}
		_ = json.Unmarshal(ae.Raw, &body)
		code, cerr := askCode(ctx, body.Methods)
		if cerr != nil {
			return cerr
		}
		method, clean := MFAMethodFor(code)
		if clean == "" {
			return ErrMFAInvalidCode
		}
		err = c.doOnce(kctx, "POST", stepUpPath, map[string]string{"password": pw, "method": method, "code": clean}, true, nil)
		ae = nil
	}
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ae) && ae.Status == http.StatusUnauthorized:
		if ae.Code == "invalid_credentials" {
			return ErrStepUpWrongPassword
		}
		if ae.Code == "invalid_code" {
			return ErrMFAInvalidCode
		}
		// Any other 401: the session itself is gone.
		return ErrStepUpSessionEnded
	case errors.As(err, &ae) && ae.Status == http.StatusTooManyRequests:
		return ErrStepUpRateLimited
	}
	return err
}

// keep401Key makes doOnce return a 401's error code as *APIError
// instead of the bare ErrUnauthorized.
type keep401Key struct{}

// ErrStepUpSessionEnded is a step-up refused because the session ended
// (a 401 other than invalid_credentials). It matches ErrUnauthorized, so
// callers treat it like every other dead session ("rode lumi login").
var ErrStepUpSessionEnded error = sessionEndedErr{}

type sessionEndedErr struct{}

func (sessionEndedErr) Error() string { return i18n.T(i18n.CliRemoteSessionExpired) }
func (sessionEndedErr) Unwrap() error { return ErrUnauthorized }
