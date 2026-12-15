package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A 428 step_up_required on a mutation asks the prompter once, confirms
// the password at /api/auth/step-up and retries the action once.
func TestStepUpRetriesAfterConfirmation(t *testing.T) {
	stepped := false
	var actions, confirms int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/step-up":
			confirms++
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b["password"] == "dead" {
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
				return
			}
			if b["password"] != "right" {
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"error":"invalid_credentials"}`))
				return
			}
			stepped = true
			_, _ = w.Write([]byte(`{"expires_at":"2026-12-14T23:00:00Z"}`))
		default:
			actions++
			if !stepped {
				w.WriteHeader(428)
				_, _ = w.Write([]byte(`{"error":"step_up_required"}`))
				return
			}
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	c, _ := NewClient(srv.URL)
	c.SetToken("tok")
	old := StepUpPrompter()
	defer SetStepUpPrompter(old)

	// No prompter: the 428 reaches the caller untouched.
	SetStepUpPrompter(nil)
	if err := c.do(context.Background(), "POST", "/api/x", map[string]string{}, true, nil); !IsStepUpRequired(err) {
		t.Fatalf("no prompter: %v", err)
	}
	// Wrong password (401 invalid_credentials): no retry, "senha incorreta".
	SetStepUpPrompter(func(context.Context) (string, error) { return "wrong", nil })
	actions = 0
	if err := c.do(context.Background(), "POST", "/api/x", map[string]string{}, true, nil); !errors.Is(err, ErrStepUpWrongPassword) || actions != 1 || err.Error() != "senha incorreta" {
		t.Fatalf("wrong password: %v (actions %d)", err, actions)
	}
	// A 401 other than invalid_credentials: the session ended.
	SetStepUpPrompter(func(context.Context) (string, error) { return "dead", nil })
	err := c.do(context.Background(), "POST", "/api/x", map[string]string{}, true, nil)
	if !errors.Is(err, ErrStepUpSessionEnded) || !errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrStepUpWrongPassword) {
		t.Fatalf("dead session: %v", err)
	}
	if !strings.Contains(err.Error(), "lumi login") {
		t.Fatalf("message %q", err.Error())
	}
	// Right password: confirmed once, action retried once.
	prompts := 0
	SetStepUpPrompter(func(context.Context) (string, error) { prompts++; return "right", nil })
	actions, confirms = 0, 0
	if err := c.do(context.Background(), "POST", "/api/x", map[string]string{}, true, nil); err != nil {
		t.Fatal(err)
	}
	if prompts != 1 || confirms != 1 || actions != 2 {
		t.Fatalf("prompts %d confirms %d actions %d", prompts, confirms, actions)
	}
	// GETs never prompt.
	stepped = false
	prompts = 0
	if err := c.do(context.Background(), "GET", "/api/x", nil, true, nil); !IsStepUpRequired(err) || prompts != 0 {
		t.Fatalf("GET: %v prompts %d", err, prompts)
	}
}

// Two requests that hit 428 at once never prompt at the same time.
func TestStepUpPromptsNeverOverlap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	old := StepUpPrompter()
	defer SetStepUpPrompter(old)
	var mu sync.Mutex
	in, maxIn := 0, 0
	SetStepUpPrompter(func(context.Context) (string, error) {
		mu.Lock()
		in++
		maxIn = max(maxIn, in)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		in--
		mu.Unlock()
		return "pw", nil
	})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _ := NewClient(srv.URL)
			c.SetToken("tok")
			_ = c.StepUp(context.Background())
		}()
	}
	wg.Wait()
	if maxIn != 1 {
		t.Fatalf("%d prompts at once", maxIn)
	}
}
