package account

import (
	"context"
	"sync"
	"time"
)

// endTimeout is how long one server gets to end its sessions.
var endTimeout = 10 * time.Second

// ending counts the sessions being ended in the background.
var ending endings

type endings struct {
	mu   sync.Mutex
	n    int
	none chan struct{} // closed when n is 0 again
}

func (e *endings) begin() (done func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.n == 0 {
		e.none = make(chan struct{})
	}
	e.n++
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.n--; e.n == 0 {
			close(e.none)
		}
	}
}

// WaitEnded waits, up to limit, until the sessions that Load dropped are ended.
// It returns at once when there are none.
func WaitEnded(limit time.Duration) {
	ending.mu.Lock()
	n, none := ending.n, ending.none
	ending.mu.Unlock()
	if n == 0 {
		return
	}
	select {
	case <-none:
	case <-time.After(limit):
	}
}

// endSessions logs out, best effort, tokens nobody has any more. Each server has
// its own time: one that does not answer does not keep the others from being
// asked.
func endSessions(accs []Account) {
	servers := map[string][]Account{}
	for _, a := range accs {
		if a.Token != "" {
			k := normalizeOrSelf(a.Server)
			servers[k] = append(servers[k], a)
		}
	}
	var wg sync.WaitGroup
	for server, accs := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), endTimeout)
			defer cancel()
			for _, a := range accs {
				c, err := NewClient(server)
				if err != nil {
					return
				}
				c.SetToken(a.Token)
				_ = c.Logout(ctx)
			}
		}()
	}
	wg.Wait()
}
