package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// slow_down adds 5 s to the interval, every later poll keeps it, and a
// 429 waits Retry-After (SPEC-ENTERPRISE §11.3, RFC 8628 §3.5).
func TestWaitDeviceTokenRespectsSlowDown(t *testing.T) {
	answers := []string{"authorization_pending", "slow_down", "authorization_pending", "429", "token"}
	i := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := answers[i]
		i++
		w.Header().Set("Content-Type", "application/json")
		switch a {
		case "token":
			_, _ = w.Write([]byte(`{"token":"s","user":{"id":"u","username":"ana"}}`))
		case "429":
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"error":"rate_limited"}`))
		default:
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"` + a + `"}`))
		}
	}))
	defer srv.Close()
	var sleeps []time.Duration
	old := DeviceSleep
	DeviceSleep = func(_ context.Context, d time.Duration) error { sleeps = append(sleeps, d); return nil }
	defer func() { DeviceSleep = old }()
	c, _ := NewClient(srv.URL)
	resp, err := c.WaitDeviceToken(context.Background(), &DeviceCode{DeviceCode: "d", ExpiresIn: 600, Interval: 5}, nil)
	if err != nil || resp.Token != "s" {
		t.Fatalf("%+v %v", resp, err)
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second, 30 * time.Second}
	if len(sleeps) != len(want) {
		t.Fatalf("sleeps %v", sleeps)
	}
	for k := range want {
		if sleeps[k] != want[k] {
			t.Fatalf("sleeps %v, want %v", sleeps, want)
		}
	}
}

func TestWaitDeviceTokenTerminalAnswers(t *testing.T) {
	for code, want := range map[string]error{"access_denied": ErrDeviceDenied, "expired_token": ErrDeviceExpired, "invalid_grant": ErrDeviceInvalid} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"` + code + `"}`))
		}))
		old := DeviceSleep
		DeviceSleep = func(context.Context, time.Duration) error { return nil }
		c, _ := NewClient(srv.URL)
		_, err := c.WaitDeviceToken(context.Background(), &DeviceCode{DeviceCode: "d", ExpiresIn: 600, Interval: 5}, nil)
		DeviceSleep = old
		srv.Close()
		if !errors.Is(err, want) {
			t.Fatalf("%s: %v", code, err)
		}
	}
}

func TestDeviceDisplayHelpers(t *testing.T) {
	if DisplayUserCode("bcdf-ghjk") != "BCDF-GHJK" || DisplayUserCode("AEIO1234") != "" {
		t.Fatal("user code")
	}
	for _, bad := range []string{"javascript:alert(1)", "https://x/\x1b[2J", "https://u:p@x/", "/rel", "", "https://lumi.example/\u202Emoc.live", "https://\u200Blumi.example/"} {
		if SafeDisplayURL(bad) != "" {
			t.Fatalf("accepted %q", bad)
		}
	}
	if SafeDisplayURL("https://lumi.example/#/dispositivo") == "" {
		t.Fatal("rejected a good URL")
	}
}

func TestStartDeviceFlowUnsupported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte("Cannot POST"))
	}))
	defer srv.Close()
	c, _ := NewClient(srv.URL)
	if _, err := c.StartDeviceFlow(context.Background(), "x"); !errors.Is(err, ErrDeviceUnsupported) {
		t.Fatal(err)
	}
}
