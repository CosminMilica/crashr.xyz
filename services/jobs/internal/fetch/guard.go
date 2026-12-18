package fetch

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrPaused is a site the reader stopped calling after guardFailures failed requests in a row, or that answered with
// Retry-After: until the next run (NewRun), or until the time the site asked.
var ErrPaused = errors.New("paused after repeated failures")

// guardFailures is how many failed requests in a row pause a guarded site.
const guardFailures = 2

// guard paces the requests to one site, each a pause after the last, and pauses the site after it fails.
type guard struct {
	mu       sync.Mutex
	last     time.Time
	failures int
	paused   bool
	until    time.Time
}

// statusError is an answer that is not a 2xx, with the Retry-After it sent.
type statusError struct {
	code       int
	retryAfter string
}

func (e *statusError) Error() string { return fmt.Sprintf("status %d", e.code) }

func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fail(FetchFailed, ctx.Err())
	case <-timer.C:
		return nil
	}
}

// NewRun starts an import run: a site paused in the last run is called again, unless its Retry-After has not passed.
func (r *Reader) NewRun() {
	for _, g := range []*guard{&r.posturi, &r.posta, &r.bnr, &r.dedeman, &r.digi, &r.raiffeisen, &r.workdays} {
		g.mu.Lock()
		g.failures = 0
		if g.until.IsZero() || !r.opts.Now().Before(g.until) {
			g.paused, g.until = false, time.Time{}
		}
		g.mu.Unlock()
	}
}

// polite gets target from a guarded site, a page unless media names other types (guarded).
func (r *Reader) polite(ctx context.Context, g *guard, pause time.Duration, target *url.URL, limit int64, media ...string) ([]byte, error) {
	if len(media) == 0 {
		media = []string{"text/html"}
	}
	body, _, err := r.guarded(ctx, g, pause, request{method: http.MethodGet, target: target, limit: limit, media: media})
	return body, err
}

// guarded makes a request to a guarded site: pause after its last request, plus up to a tenth more, and ErrPaused
// while the site is paused. The lock is held only to reserve the request's time slot and to record its outcome; the
// wait and the request run outside it, and the wait ends with ctx.
func (r *Reader) guarded(ctx context.Context, g *guard, pause time.Duration, call request) ([]byte, http.Header, error) {
	g.mu.Lock()
	now := r.opts.Now()
	if g.pausedAt(now) {
		g.mu.Unlock()
		return nil, nil, fail(FetchFailed, ErrPaused)
	}
	g.paused, g.until = false, time.Time{}
	start := now
	if !g.last.IsZero() {
		if next := g.last.Add(pause + rand.N(pause/10+1)); next.After(now) { // #nosec G404 -- jitter between fetches, not a secret
			start = next
		}
	}
	g.last = start
	g.mu.Unlock()
	if d := start.Sub(now); d > 0 {
		if err := r.opts.Sleep(ctx, d); err != nil {
			return nil, nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, fail(FetchFailed, err)
		}
		g.mu.Lock()
		paused := g.pausedAt(r.opts.Now())
		g.mu.Unlock()
		if paused {
			return nil, nil, fail(FetchFailed, ErrPaused)
		}
	}
	body, _, header, err := r.exchange(ctx, call)
	g.mu.Lock()
	defer g.mu.Unlock()
	if end := r.opts.Now(); end.After(g.last) {
		g.last = end
	}
	if err == nil || !siteFailed(ctx, err) {
		g.failures = 0
		return body, header, err
	}
	g.failures++
	until := retryAfter(err, r.opts.Now())
	if until.IsZero() && g.failures < guardFailures {
		return nil, nil, err
	}
	g.paused, g.until = true, until
	return nil, nil, fail(FetchFailed, fmt.Errorf("%w: %w", ErrPaused, err))
}

// pausedAt reports whether the site is paused at now; the caller holds g.mu.
func (g *guard) pausedAt(now time.Time) bool {
	return g.paused && (g.until.IsZero() || now.Before(g.until))
}

// siteFailed reports a failure of the site rather than of the request: no answer in time, no connection, or a 403,
// 429 or 5xx answer.
func siteFailed(ctx context.Context, err error) bool {
	var status *statusError
	var transport *url.Error
	switch {
	case ctx.Err() != nil:
		return false
	case errors.As(err, &status):
		return status.code == http.StatusForbidden || status.code == http.StatusTooManyRequests || status.code >= 500
	}
	return errors.As(err, &transport)
}

// retryAfter is when a 429 or 503 answer asks to be called again, or zero.
func retryAfter(err error, now time.Time) time.Time {
	var status *statusError
	if !errors.As(err, &status) || (status.code != http.StatusTooManyRequests && status.code != http.StatusServiceUnavailable) {
		return time.Time{}
	}
	value := strings.TrimSpace(status.retryAfter)
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return now.Add(time.Duration(seconds) * time.Second)
	}
	if at, err := http.ParseTime(value); err == nil && at.After(now) {
		return at
	}
	return time.Time{}
}
