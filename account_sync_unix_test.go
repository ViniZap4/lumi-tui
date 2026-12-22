//go:build !windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/theme"
	"github.com/vinizap/lumi/tui-client/ui"
)

// L6: themes reload while the first account tick is still waiting.
func TestThemesReloadDuringAStalledFirstTick(t *testing.T) {
	themeHome(t, map[string]string{"p.yaml": cmdPitanga})
	theme.Resolve("dark", "p", "")
	defer func(old time.Duration) { syncEvery = old }(syncEvery)
	syncEvery = 20 * time.Millisecond
	reg, err := account.Path()
	if err != nil {
		t.Fatal(err)
	}
	// reading a pipe nobody writes to stands in for a slow server
	if err := syscall.Mkfifo(reg, 0o600); err != nil {
		t.Skip(err)
	}
	ch, err := account.NewLinkChannel()
	if err != nil {
		t.Fatal(err)
	}
	s := &accountSync{ch: ch, known: map[string]account.Account{}, asked: map[string]bool{}}
	got := make(chan struct{}, 100)
	s.setSend(func(m tea.Msg) {
		if _, ok := m.(ui.ThemesChangedMsg); ok {
			got <- struct{}{}
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.loop(ctx); close(done) }()
	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(theme.Dir(), "p.yaml"), []byte(cmdPitanga+"# edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Error("the reload waits for the account tick")
	}
	cancel()
	// let the tick go: only a reader that is waiting makes this open work
	w, err := os.OpenFile(reg, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("the tick was not stalled: %v", err)
	}
	_ = os.Remove(reg)
	w.Close()
	<-done
}
