package ui

import (
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Warnings of work that runs outside the model (the ops the CLI layer
// executes for a view): shown once the message that ends it arrives.
var warnings struct {
	sync.Mutex
	msg string
}

// Warn shows msg, already in the interface language, as a toast after the
// next message. Safe from any goroutine; the last one wins.
func Warn(msg string) {
	warnings.Lock()
	defer warnings.Unlock()
	warnings.msg = msg
}

func (m *Model) showWarning() tea.Cmd {
	warnings.Lock()
	msg := warnings.msg
	warnings.msg = ""
	warnings.Unlock()
	if msg == "" {
		return nil
	}
	return m.showToast(msg, ToastError, 10*time.Second)
}
