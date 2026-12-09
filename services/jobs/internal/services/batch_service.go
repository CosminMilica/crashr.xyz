package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/google/uuid"

	"jobs/internal/apperrors"
	"jobs/internal/data/repositories"
	"jobs/internal/fetch"
	"jobs/internal/identity"
	"jobs/internal/models"
)

const (
	// MaxBatchLinks is the most links one batch reads.
	MaxBatchLinks = 50
	// BatchReadsPerPerson and BatchReads are how many links are read at once for one person and in the whole service.
	BatchReadsPerPerson = 2
	BatchReads          = 4
)

// BatchService reads a person's batch of job links in the background and adds each job, as POST /jobs/read and
// POST /jobs would.
type BatchService struct {
	repo repositories.BatchRepository
	jobs *JobService

	mu     sync.Mutex
	base   context.Context
	people map[uuid.UUID]chan struct{}
	total  chan struct{}
	wg     sync.WaitGroup
}

func NewBatchService(repo repositories.BatchRepository, jobs *JobService) *BatchService {
	return &BatchService{repo: repo, jobs: jobs, base: context.Background(), people: map[uuid.UUID]chan struct{}{},
		total: make(chan struct{}, BatchReads)}
}

// LinkKey is how links are compared: without a #fragment or trailing slashes.
func LinkKey(link string) string {
	link, _, _ = strings.Cut(link, "#")
	return strings.TrimRight(link, "/")
}

// CleanLinks trims the links, drops blank ones and repeats (by LinkKey), and checks each and how many there are.
func CleanLinks(urls []string) ([]string, error) {
	cleaned, seen := []string{}, map[string]bool{}
	for i, link := range urls {
		link = strings.TrimSpace(link)
		if link == "" {
			continue
		}
		if !validURL(link) {
			err := apperrors.NewValidation(fmt.Sprintf("each of 'urls' must be an http(s) link of at most %d characters", maxURL))
			err.Context = map[string]any{"field": "urls", "index": i}
			return nil, err
		}
		if key := LinkKey(link); !seen[key] {
			seen[key] = true
			cleaned = append(cleaned, link)
		}
	}
	if len(cleaned) == 0 {
		return nil, invalid("urls", "'urls' must hold at least one link")
	}
	if len(cleaned) > MaxBatchLinks {
		return nil, invalid("urls", fmt.Sprintf("'urls' must hold at most %d links", MaxBatchLinks))
	}
	return cleaned, nil
}

// Start replaces the person's finished batch with the links, and starts reading them.
func (s *BatchService) Start(ctx context.Context, ident identity.IdentityContext, req models.BatchRequest) (*models.Batch, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	urls, err := CleanLinks(req.URLs)
	if err != nil {
		return nil, err
	}
	batch, err := s.repo.Start(ctx, ident, urls)
	if errors.Is(err, repositories.ErrBatchRunning) {
		running := apperrors.New(apperrors.ConstraintViolation, "Wait for the links being read to finish")
		running.Context = map[string]any{"reason": "batch_running"}
		return nil, running
	}
	if err != nil {
		return nil, err
	}
	s.read(ident, batch.ID)
	return batch, nil
}

// Latest is the person's batch.
func (s *BatchService) Latest(ctx context.Context, ident identity.IdentityContext) (*models.Batch, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	batch, err := s.repo.Latest(ctx, ident)
	if err != nil {
		return nil, err
	}
	if batch == nil {
		return nil, apperrors.NewNotFound("Batch", "latest")
	}
	return batch, nil
}

// Clear deletes the person's batch; the links being read finish, and their outcome is dropped.
func (s *BatchService) Clear(ctx context.Context, ident identity.IdentityContext) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	return s.repo.Clear(ctx, ident)
}

// Resume reads under ctx from now on: it puts the links a stopped service left reading back in the queue and reads
// every unfinished batch. Cancelling ctx stops the reading, leaving the links being read for the next start.
func (s *BatchService) Resume(ctx context.Context) error {
	s.mu.Lock()
	s.base = ctx
	s.mu.Unlock()
	batches, err := s.repo.Recover(ctx)
	if err != nil {
		return err
	}
	for _, batch := range batches {
		s.read(batch.Owner, batch.ID)
	}
	return nil
}

// Wait blocks until no batch is being read.
func (s *BatchService) Wait() {
	s.wg.Wait()
}

// read starts the readers of a batch: as many as one person may have, each taking the next queued link.
func (s *BatchService) read(ident identity.IdentityContext, batchID uuid.UUID) {
	s.mu.Lock()
	ctx := identity.WithContext(s.base, ident)
	slots, ok := s.people[ident.TenantID]
	if !ok {
		slots = make(chan struct{}, BatchReadsPerPerson)
		s.people[ident.TenantID] = slots
	}
	s.mu.Unlock()
	for range BatchReadsPerPerson {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for s.readNext(ctx, ident, batchID, slots) {
			}
		}()
	}
}

// readNext reads the batch's next queued link within the person's and the service's slots; false when there is none
// left or ctx is done.
func (s *BatchService) readNext(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID, slots chan struct{}) bool {
	for _, slot := range []chan struct{}{slots, s.total} {
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		case <-ctx.Done():
			return false
		}
	}
	link, err := s.repo.Next(ctx, ident, batchID)
	if err != nil || link == nil {
		if err != nil && ctx.Err() == nil {
			slog.Error("batch link not taken", "batch_id", batchID, "error", err)
		}
		return false
	}
	outcome, keep := s.outcome(ctx, ident, batchID, *link)
	if !keep || ctx.Err() != nil {
		return ctx.Err() == nil
	}
	if err := s.repo.Finish(ctx, ident, batchID, outcome); err != nil {
		slog.Error("batch link outcome not kept", "batch_id", batchID, "position", link.Position, "error", err)
	}
	return true
}

// outcome reads one link and adds its job; keep is false when the batch was cleared meanwhile.
func (s *BatchService) outcome(ctx context.Context, ident identity.IdentityContext, batchID uuid.UUID, link models.BatchLink) (models.BatchLink, bool) {
	key := LinkKey(link.URL)
	if known, err := s.repo.KnownJob(ctx, ident, key); err != nil || known != nil {
		return ended(link, known, err), true
	}
	draft, err := s.jobs.readLink(ctx, models.ReadRequest{URL: link.URL})
	if err != nil {
		var unreadable *fetch.Error
		if errors.As(err, &unreadable) {
			return failed(link, unreadable.Reason), true
		}
		return failed(link, fetch.FetchFailed), true
	}
	input, err := CleanJob(draft.JobInput)
	if err != nil {
		return failed(link, fetch.NoJobData), true
	}
	if reading, err := s.repo.Reading(ctx, ident, batchID, link.Position); err != nil || !reading {
		return failed(link, fetch.FetchFailed), err != nil
	}
	if known, err := s.repo.KnownJob(ctx, ident, key); err != nil || known != nil {
		return ended(link, known, err), true
	}
	job, err := s.jobs.Create(ctx, ident, input)
	if err != nil {
		return failed(link, fetch.FetchFailed), true
	}
	link.Status, link.JobID = models.LinkAdded, &job.ID
	return link, true
}

// ended is a link found among the person's jobs, or failed when looking for it did.
func ended(link models.BatchLink, known *uuid.UUID, err error) models.BatchLink {
	if err != nil {
		return failed(link, fetch.FetchFailed)
	}
	link.Status, link.JobID = models.LinkExists, known
	return link
}

func failed(link models.BatchLink, reason fetch.Reason) models.BatchLink {
	why := string(reason)
	link.Status, link.Reason = models.LinkFailed, &why
	return link
}
