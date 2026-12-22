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

// accountsFault is why the accounts files cannot be used, nil when they can.
var accountsFault struct {
	sync.Mutex
	err error
}

// SetAccountsFault notes how the last account.Load went and says whether that
// is news. A fault stays on screen until a Load works.
func SetAccountsFault(err error) bool {
	accountsFault.Lock()
	defer accountsFault.Unlock()
	was := accountsFault.err
	accountsFault.err = err
	return (was == nil) != (err == nil) || err != nil && was.Error() != err.Error()
}

// AccountsFault is the fault SetAccountsFault noted last.
func AccountsFault() error {
	accountsFault.Lock()
	defer accountsFault.Unlock()
	return accountsFault.err
}
