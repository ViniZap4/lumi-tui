package main

// Waiting for a person (docs/SPEC-AI.md §6.3, §6.4). When the executor
// answers an agent write with 409 needs_confirmation, `lumi mcp` tells the
// user how to decide (an MCP progress notification when the host asked for
// progress, an MCP log message, and a line on stderr), polls
// GET /api/ai/confirmations/:id at most once a second until the person
// approves or denies it or it expires, and lets execRemote re-send the
// same request with the confirm token. lumi mcp holds only the lpk_ token:
// it can read the status, never decide.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Test hooks.
var (
	confirmPoll  = time.Second      // SPEC-AI §6.3: ≤ 1 request per second
	confirmGrace = 2 * time.Second  // past expires_at, for clock skew
	confirmMax   = 10 * time.Minute // bound when expires_at is unreadable
)

// confirmStatus is GET /api/ai/confirmations/:id.
type confirmStatus struct {
	ID        string    `json:"id"`
	VaultID   string    `json:"vault_id"`
	TokenID   string    `json:"token_id"`
	RunID     string    `json:"run_id"`
	Reasons   []string  `json:"reasons"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Summary   struct {
		Ops            []string `json:"ops"`
		Notes          []string `json:"notes"`
		AddsRemoteURLs bool     `json:"adds_remote_urls"`
	} `json:"summary"`
	DecidedByClient string `json:"decided_by_client,omitempty"`
}

// getConfirmation reads one confirmation's status with s (the lpk_ that
// caused it, or the owner's session).
func getConfirmation(s *opSession, id string) (*confirmStatus, *cliErr) {
	status, h, data, cerr := s.do(http.MethodGet, "/api/ai/confirmations/"+url.PathEscape(id), nil)
	if cerr != nil {
		return nil, cerr
	}
	if status != http.StatusOK {
		ce, _ := s.failure(status, h, data)
		return nil, ce
	}
	var c confirmStatus
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, newCliErr("internal", "resposta ilegível: "+err.Error(), nil)
	}
	return &c, nil
}

// reasonsPT renders the confirmation reasons for people.
func reasonsPT(rs []string) string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		switch r {
		case "destructive":
			out = append(out, "apaga conteúdo")
		case "tainted":
			out = append(out, "a IA leu um livro compartilhado ou conteúdo externo")
		default:
			out = append(out, r)
		}
	}
	return strings.Join(out, "; ")
}

func detailStrings(v any) []string {
	var out []string
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
	}
	return out
}

// waitForDecision polls a confirmation until it is decided, it expires or
// ctx ends. nil = approved. tick runs before every poll (progress).
func waitForDecision(ctx context.Context, s *opSession, id string, expires time.Time, tick func(elapsed time.Duration)) *cliErr {
	start := time.Now()
	deadline := start.Add(confirmMax)
	if !expires.IsZero() {
		deadline = expires.Add(confirmGrace)
	}
	details := map[string]any{"confirmation_id": id}
	for {
		if tick != nil {
			tick(time.Since(start))
		}
		c, cerr := getConfirmation(s, id)
		switch {
		case cerr != nil && (cerr.Code == "offline" || cerr.Code == "internal" || cerr.Code == "rate_limited"):
			// transient: keep waiting until the deadline
		case cerr != nil:
			return cerr
		default:
			switch c.Status {
			case "approved":
				return nil
			case "denied":
				return newCliErr("confirmation_denied", "", details)
			case "expired", "used":
				d := map[string]any{"confirmation_id": id, "status": c.Status}
				return newCliErr("confirmation_expired", "", d)
			}
		}
		if !time.Now().Before(deadline) {
			return newCliErr("confirmation_expired", "", details)
		}
		select {
		case <-ctx.Done():
			return newCliErr("confirmation_expired", "a espera pela aprovação foi cancelada; nada foi aplicado", details)
		case <-time.After(confirmPoll):
		}
	}
}

// confirmWaiter is the MCP side of a needs_confirmation: notify, then wait.
func (m *lumiMCP) confirmWaiter(ctx context.Context, req *mcp.CallToolRequest) func(*opSession, *cliErr) *cliErr {
	var ss *mcp.ServerSession
	var progress any
	if req != nil {
		ss = req.Session
		if req.Params != nil {
			progress = req.Params.GetProgressToken()
		}
	}
	return func(s *opSession, ce *cliErr) *cliErr {
		id, _ := ce.Details["confirmation_id"].(string)
		if id == "" {
			return ce
		}
		var expires time.Time
		if e, ok := ce.Details["expires_at"].(string); ok {
			expires, _ = time.Parse(time.RFC3339Nano, e)
		}
		msg := fmt.Sprintf("lumi: a IA pediu uma alteração que precisa da sua aprovação (%s). Aprove ou recuse no app lumi, ou num terminal: lumi ai approve %s / lumi ai deny %s",
			reasonsPT(detailStrings(ce.Details["reasons"])), id, id)
		if !expires.IsZero() {
			msg += fmt.Sprintf(" (vale até %s)", expires.Local().Format("15:04:05"))
		}
		if b, _ := ce.Details["adds_remote_urls"].(bool); b {
			msg += ". Atenção: a alteração adiciona um link externo"
		}
		if m.stderr != nil {
			fmt.Fprintln(m.stderr, msg)
		}
		if ss != nil {
			_ = ss.Log(ctx, &mcp.LoggingMessageParams{Level: "warning", Logger: "lumi", Data: msg})
		}
		notify := func(elapsed time.Duration) {
			if ss == nil || progress == nil {
				return
			}
			_ = ss.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
				ProgressToken: progress, Progress: elapsed.Seconds(), Message: msg,
			})
		}
		lastTick := time.Duration(-1)
		return waitForDecision(ctx, s, id, expires, func(el time.Duration) {
			// one progress notification now and then every ~5 s
			if lastTick < 0 || el-lastTick >= 5*time.Second {
				lastTick = el
				notify(el)
			}
		})
	}
}
