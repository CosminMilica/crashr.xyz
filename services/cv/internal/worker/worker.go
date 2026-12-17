// Package worker writes the queued CVs, one at a time, in the service's process.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"cv/internal/cvdoc"
	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
)

// Writer writes one CV; it fails only when ctx ends.
type Writer interface {
	Write(ctx context.Context, task *repositories.Task) (models.Written, models.Authorship, error)
}

// Worker takes queued CVs and writes them, as of the moment each was asked for.
type Worker struct {
	queue     repositories.Queue
	writer    Writer
	wake      chan struct{}
	poll      time.Duration
	heartbeat time.Duration
}

// New polls the queue every poll interval, and at once when Wake is called.
func New(queue repositories.Queue, writer Writer, poll time.Duration) *Worker {
	return &Worker{queue: queue, writer: writer, wake: make(chan struct{}, 1), poll: poll, heartbeat: repositories.HeartbeatEvery}
}

// WithHeartbeat touches the CV being written every interval instead of repositories.HeartbeatEvery.
func (w *Worker) WithHeartbeat(every time.Duration) *Worker {
	w.heartbeat = every
	return w
}

// Wake makes a waiting worker look at the queue now; it never blocks.
func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// sweepEvery is how often the worker takes back CVs left in writing or checking for repositories.StaleAfter.
const sweepEvery = time.Minute

// releaseDeadline is how long a stopping worker has to put its CV back in the queue.
const releaseDeadline = 5 * time.Second

// Keeping a written CV: up to finishAttempts tries per step, finishBackoff apart and doubling, all within
// finishDeadline even when the worker is stopping.
const (
	finishAttempts = 4
	finishBackoff  = 250 * time.Millisecond
	finishDeadline = 10 * time.Second
)

// Run writes every queued CV until ctx ends, and takes back the CVs a worker left behind: at start and every
// sweepEvery.
func (w *Worker) Run(ctx context.Context) {
	w.recover(ctx)
	ticker := time.NewTicker(w.poll)
	defer ticker.Stop()
	swept := time.Now()
	for {
		for w.Next(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-ticker.C:
			if time.Since(swept) >= sweepEvery {
				w.recover(ctx)
				swept = time.Now()
			}
		}
	}
}

func (w *Worker) recover(ctx context.Context) {
	if err := w.queue.Recover(ctx, repositories.StaleAfter); err != nil && ctx.Err() == nil {
		slog.Error("cv queue recovery failed", "error", err)
	}
}

// Next writes the oldest queued CV and reports whether there was one. A CV interrupted by ctx ending goes back in
// the queue.
func (w *Worker) Next(ctx context.Context) bool {
	task, err := w.queue.Claim(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("cv queue claim failed", "error", err)
		}
		return false
	}
	if task == nil {
		return false
	}
	// The CV is written for its tenant: the services it calls see that person.
	ctx = identity.WithContext(ctx, identity.New(task.Tenant, "svc-cv"))
	err = w.write(ctx, task)
	switch {
	case err == nil:
	case errors.Is(err, repositories.ErrNotWriting):
		slog.Warn("cv no longer being written: what was written is dropped", "cv_id", task.ID)
	case ctx.Err() != nil:
		released, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseDeadline)
		defer cancel()
		if err := w.queue.Release(released, task.ID); err != nil {
			slog.Error("cv could not be queued again", "cv_id", task.ID, "error", err)
		}
	default:
		slog.Error("cv writing failed", "cv_id", task.ID, "error", err)
		if err := w.queue.Fail(ctx, task.ID); err != nil {
			slog.Error("cv could not be marked failed", "cv_id", task.ID, "error", err)
		}
	}
	return ctx.Err() == nil
}

func (w *Worker) write(ctx context.Context, task *repositories.Task) error {
	written, by, err := w.writeAlive(ctx, task)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishDeadline)
	defer cancel()
	preview := cvdoc.RewritePreview(task.Profile, cvdoc.ReadJob(task.Job), task.Request)
	if err := retry(ctx, func(ctx context.Context) error { return w.queue.Checking(ctx, task.ID, preview) }); err != nil {
		return err
	}
	return retry(ctx, func(ctx context.Context) error { return w.queue.Complete(ctx, task.ID, written, by) })
}

// writeAlive writes the CV and touches it every heartbeat meanwhile, so Recover leaves it.
func (w *Worker) writeAlive(ctx context.Context, task *repositories.Task) (models.Written, models.Authorship, error) {
	done := make(chan struct{})
	var beating sync.WaitGroup
	beating.Go(func() {
		ticker := time.NewTicker(w.heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				touch, cancel := context.WithTimeout(ctx, releaseDeadline)
				if err := w.queue.Touch(touch, task.ID); err != nil && ctx.Err() == nil {
					slog.Warn("cv heartbeat failed", "cv_id", task.ID, "error", err)
				}
				cancel()
			}
		}
	})
	defer beating.Wait()
	defer close(done)
	return w.writer.Write(ctx, task)
}

// retry runs step until it succeeds, the CV is no longer being written, or finishAttempts tries failed.
func retry(ctx context.Context, step func(context.Context) error) error {
	wait := finishBackoff
	for attempt := 1; ; attempt++ {
		err := step(ctx)
		if err == nil || errors.Is(err, repositories.ErrNotWriting) || attempt == finishAttempts {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
		}
		wait *= 2
	}
}
