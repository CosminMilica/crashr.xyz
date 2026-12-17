package worker

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
)

// CatalogJobs lists the catalog jobs whose ad the rules read no requirement from, and records each try; *upstream.Client
// is one.
type CatalogJobs interface {
	Unread(ctx context.Context, limit int) ([]models.Job, error)
	ReadTried(ctx context.Context, id uuid.UUID) error
}

// AdReader reads a job's ad and writes its requirements back; *writer.Writer is one.
type AdReader interface {
	Available() bool
	ReadAd(ctx context.Context, job models.Job) (models.AdReading, error)
}

// People says whether people's own analyses leave Claude free; *services.CvService is one.
type People interface {
	AnalysesIdle() bool
	Analyzing(jobID uuid.UUID) bool
}

const (
	// CatalogEvery is how often the reader looks for catalog jobs to read.
	CatalogEvery = 15 * time.Minute
	// CatalogStart is how long the reader waits after start, so the services it calls are up.
	CatalogStart = time.Minute
	// CatalogWindow is the span the daily cap counts reads over.
	CatalogWindow = 24 * time.Hour
	// DefaultCatalogReadsPerDay is the cap when CATALOG_READS_PER_DAY is not set.
	DefaultCatalogReadsPerDay = 40
	// CatalogTimeout bounds one read: the analysis and its retry, each up to Claude's deadline, plus a margin.
	CatalogTimeout    = 8 * time.Minute
	catalogCandidates = 5
)

// CatalogReader reads, one at a time, the ads of catalog jobs the rules read no requirement from, at most perDay
// within CatalogWindow, only while Claude can be asked and no person's analysis waits.
type CatalogReader struct {
	jobs   CatalogJobs
	reader AdReader
	people People
	reads  repositories.CatalogReads
	perDay int
	every  time.Duration
	now    func() time.Time
}

// NewCatalogReader reads at most perDay ads a day, looking every interval; perDay 0 turns it off.
func NewCatalogReader(jobs CatalogJobs, reader AdReader, people People, reads repositories.CatalogReads, perDay int,
	every time.Duration) *CatalogReader {
	return &CatalogReader{jobs: jobs, reader: reader, people: people, reads: reads, perDay: perDay, every: every, now: time.Now}
}

// WithClock reads the time from now.
func (c *CatalogReader) WithClock(now func() time.Time) *CatalogReader {
	c.now = now
	return c
}

// CatalogReadsPerDay is CATALOG_READS_PER_DAY, DefaultCatalogReadsPerDay when it is unset or not a whole number of at
// least 0.
func CatalogReadsPerDay() int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv("CATALOG_READS_PER_DAY")))
	if err != nil || value < 0 {
		return DefaultCatalogReadsPerDay
	}
	return value
}

// catalogIdentity is who the reader calls the jobs service as: catalog jobs belong to no person.
var catalogIdentity = identity.New(uuid.Nil, "svc-cv")

// Run reads until ctx ends; it does nothing when turned off.
func (c *CatalogReader) Run(ctx context.Context) {
	if c.perDay <= 0 {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(min(c.every, CatalogStart)):
	}
	ticker := time.NewTicker(c.every)
	defer ticker.Stop()
	for {
		for c.Next(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Next reads the newest catalog job's ad no person is having read, when the reader may, and reports whether it read
// one. A read that fails is recorded and the job waits a week, unless Claude stopped being available meanwhile. A job
// whose analysis is already kept asks Claude nothing: it waits a week without counting against the daily cap.
func (c *CatalogReader) Next(ctx context.Context) bool {
	if c.perDay <= 0 || ctx.Err() != nil || !c.reader.Available() || !c.people.AnalysesIdle() {
		return false
	}
	ctx = identity.WithContext(ctx, catalogIdentity)
	count, err := c.reads.CatalogReadsSince(ctx, c.now().Add(-CatalogWindow))
	if err != nil {
		slog.Error("catalog reads could not be counted", "error", err)
		return false
	}
	if count >= c.perDay {
		return false
	}
	candidates, err := c.jobs.Unread(ctx, catalogCandidates)
	if err != nil {
		slog.Warn("catalog jobs to read could not be listed", "error", err)
		return false
	}
	var job *models.Job
	for i := range candidates {
		if !c.people.Analyzing(candidates[i].ID) {
			job = &candidates[i]
			break
		}
	}
	if job == nil {
		return false
	}
	readCtx, cancel := context.WithTimeout(ctx, CatalogTimeout)
	reading, err := c.reader.ReadAd(readCtx, *job)
	cancel()
	if ctx.Err() != nil || errors.Is(err, models.ErrClaudeUnavailable) || (err != nil && !c.reader.Available()) {
		return false
	}
	if err == nil && reading.FromKept {
		if err := c.jobs.ReadTried(ctx, job.ID); err != nil {
			slog.Warn("catalog job not marked tried", "job_id", job.ID, "error", err)
			return false
		}
		slog.Info("catalog job ad already read", "job_id", job.ID, "kept", reading.Kept)
		return true
	}
	outcome := "read"
	if err != nil {
		outcome = "failed"
	}
	if err := c.reads.RecordCatalogRead(ctx, repositories.CatalogRead{JobID: job.ID, At: c.now(), Outcome: outcome,
		Kept: reading.Kept, Dropped: reading.Dropped}); err != nil {
		slog.Error("catalog read not recorded", "job_id", job.ID, "error", err)
	}
	if err := c.jobs.ReadTried(ctx, job.ID); err != nil {
		slog.Warn("catalog job not marked tried", "job_id", job.ID, "error", err)
		return false
	}
	slog.Info("catalog job ad read", "job_id", job.ID, "outcome", outcome, "kept", reading.Kept, "dropped", reading.Dropped)
	return true
}
