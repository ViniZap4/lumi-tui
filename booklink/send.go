package booklink

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
)

// ImportAPI is the slice of account.Client the batch sender needs.
type ImportAPI interface {
	Import(ctx context.Context, vaultID string, req account.ImportRequest) (*account.ImportResponse, error)
}

// Item is one note to send.
type Item struct {
	Key, Path, Content, MTime string
}

// Sleeper waits d or until ctx ends; tests replace it.
type Sleeper func(ctx context.Context, d time.Duration) error

// RealSleep is the production Sleeper.
func RealSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

const (
	maxAttempts  = 6
	maxBackoff   = 30 * time.Second
	busyAttempts = 4
)

// retryable: network trouble, 429 and 5xx. A 401 (session expired) and
// everything else is final.
func retryable(err error) (time.Duration, bool) {
	if err == nil || errors.Is(err, account.ErrUnauthorized) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return 0, false
	}
	var api *account.APIError
	if errors.As(err, &api) {
		if api.Status == http.StatusTooManyRequests || api.Status >= 500 {
			return api.RetryAfter, true
		}
		return 0, false
	}
	return 0, true
}

func backoff(attempt int, hint time.Duration) time.Duration {
	if hint > 0 {
		return hint
	}
	d := time.Second << uint(attempt)
	if d > maxBackoff {
		d = maxBackoff
	}
	return d
}

// SendBatches posts items in batches (≤ 100 notes and ≤ 7 MiB of text each)
// under one policy, with the same keys on every retry, backoff that
// honours Retry-After, and a split on 413. onBatch gets every response in
// order; returning an error stops the send (the batch is already
// accounted for by the caller).
func SendBatches(ctx context.Context, api ImportAPI, vaultID, jobID, policy string, dry bool, items []Item,
	sleep Sleeper, onBatch func(batch []Item, resp *account.ImportResponse) error) error {
	if sleep == nil {
		sleep = RealSleep
	}
	batches := split(items)
	workers := Concurrency
	if workers < 1 {
		workers = 1
	}
	if workers > len(batches) {
		workers = len(batches)
	}
	// Requests run in parallel; onBatch (job bookkeeping and the job-file
	// write) is serialised, so the file has a single writer.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		firstErr error
		next     int
	)
	fail := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
		cancel()
	}
	locked := func(b []Item, r *account.ImportResponse) error {
		mu.Lock()
		defer mu.Unlock()
		if firstErr != nil {
			// Another batch already aborted the run: leave this one
			// pending; a resume replays it (idempotent keys).
			return firstErr
		}
		if err := onBatch(b, r); err != nil {
			firstErr = err
			cancel()
			return err
		}
		return nil
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if firstErr != nil || next >= len(batches) {
					mu.Unlock()
					return
				}
				b := batches[next]
				next++
				mu.Unlock()
				if err := sendOne(ctx, api, vaultID, jobID, policy, dry, b, sleep, locked); err != nil {
					fail(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}

// batchNotes is the notes-per-request cap (a var so tests and vectors can
// force small batches).
var batchNotes = MaxBatchNotes

// Concurrency is the number of batches in flight (SPEC-LIVROS-SERVIDORES §2.3).
var Concurrency = 4

func split(items []Item) [][]Item {
	var out [][]Item
	var cur []Item
	size := 0
	for _, it := range items {
		if len(cur) > 0 && (len(cur) >= batchNotes || size+len(it.Content) > MaxBatchBytes) {
			out = append(out, cur)
			cur, size = nil, 0
		}
		cur = append(cur, it)
		size += len(it.Content)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func sendOne(ctx context.Context, api ImportAPI, vaultID, jobID, policy string, dry bool, batch []Item,
	sleep Sleeper, onBatch func([]Item, *account.ImportResponse) error) error {
	req := account.ImportRequest{Job: jobID, DryRun: dry, OnConflict: policy}
	for _, it := range batch {
		req.Notes = append(req.Notes, account.ImportNote{Key: it.Key, Path: it.Path, Content: it.Content, MTime: it.MTime})
	}
	var resp *account.ImportResponse
	var err error
	for attempt := 0; ; attempt++ {
		resp, err = api.Import(ctx, vaultID, req)
		hint, again := retryable(err)
		if err == nil || !again || attempt+1 >= maxAttempts {
			break
		}
		if serr := sleep(ctx, backoff(attempt, hint)); serr != nil {
			return serr
		}
	}
	var apiErr *account.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusRequestEntityTooLarge && len(batch) > 1 {
		half := len(batch) / 2
		if e := sendOne(ctx, api, vaultID, jobID, policy, dry, batch[:half], sleep, onBatch); e != nil {
			return e
		}
		return sendOne(ctx, api, vaultID, jobID, policy, dry, batch[half:], sleep, onBatch)
	}
	if err != nil {
		return err
	}
	// Entries another request of ours still holds come back "skipped /
	// request_in_progress": wait and resend just those.
	var busy []Item
	byKey := map[string]Item{}
	for _, it := range batch {
		byKey[it.Key] = it
	}
	kept := resp.Results[:0:0]
	for _, r := range resp.Results {
		if r.Status == "skipped" && r.Error == "request_in_progress" {
			if it, ok := byKey[r.Key]; ok {
				busy = append(busy, it)
				continue
			}
		}
		kept = append(kept, r)
	}
	if len(busy) > 0 && !dry {
		resp.Results = kept
		if e := onBatch(batch, resp); e != nil {
			return e
		}
		for i := 0; i < busyAttempts && len(busy) > 0; i++ {
			if serr := sleep(ctx, backoff(i, 0)); serr != nil {
				return serr
			}
			rr := account.ImportRequest{Job: jobID, OnConflict: policy}
			for _, it := range busy {
				rr.Notes = append(rr.Notes, account.ImportNote{Key: it.Key, Path: it.Path, Content: it.Content, MTime: it.MTime})
			}
			r2, e := api.Import(ctx, vaultID, rr)
			if e != nil {
				if _, again := retryable(e); again {
					continue
				}
				return e
			}
			var left []Item
			var done []account.ImportResult
			for _, r := range r2.Results {
				if r.Status == "skipped" && r.Error == "request_in_progress" {
					left = append(left, byKey[r.Key])
				} else {
					done = append(done, r)
				}
			}
			r2.Results = done
			if e := onBatch(busy, r2); e != nil {
				return e
			}
			busy = left
		}
		// Still busy after the attempts: leave them to a resume.
		return nil
	}
	return onBatch(batch, resp)
}

// SplitRetryable reports whether err is a transient network/HTTP failure
// a resume can ride out.
func SplitRetryable(err error) bool {
	_, ok := retryable(err)
	return ok
}

// IsAuth reports an expired session ("Precisa entrar").
func IsAuth(err error) bool { return errors.Is(err, account.ErrUnauthorized) }
