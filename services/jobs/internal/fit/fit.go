// Package fit says how close a job's ad reads to the roles a person wants: the cosine of the embedding of the ad and of
// each role, the highest. The web app and the cv service scale the match score by it (docs/plans/2026-12-02-local-llm.md,
// phase 3). A catalog job's vector is made once, in the background, from the first request that meets it, and kept.
package fit

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"jobs/internal/data/repositories"
	"jobs/internal/identity"
)

// Model is the embedding model behind the gateway's embed alias, kept with each vector: change it when the alias points
// to another model, and every job is embedded again.
const Model = "bge-m3"

// Limits of a request's roles and of an ad's text.
const (
	MaxRoles = 8
	MaxRole  = 80
	// MaxText is the most bytes of an ad that are embedded; the agents service takes 8,000.
	MaxText = 7500
	// Batch is how many ads are embedded in one call, and Deadline how long one request's background work may take.
	Batch    = 16
	Deadline = 30 * time.Minute
	// EmbedRuns is how many background embedding runs go at once; the rest wait their turn.
	EmbedRuns = 2
)

// Embedder turns texts into vectors for a tenant; *localread.Agents is one.
type Embedder interface {
	EmbedFor(ctx context.Context, tenantID string, texts []string) ([][]float32, error)
}

// RetryAfter is how long the service leaves the embedder alone after it failed.
const RetryAfter = time.Minute

// Service keeps the vectors of the ads and the roles asked about.
type Service struct {
	embedder Embedder
	store    repositories.EmbeddingRepository
	now      func() time.Time

	mu    sync.Mutex
	roles map[string][]float32
	// embedding are the roles, and busy the jobs, being embedded in the background now.
	embedding map[string]bool
	busy      map[uuid.UUID]bool
	// slots bounds the background embedding runs, so many requests do not flood the local model.
	slots chan struct{}
	// down is until when the embedder is left alone after a failure.
	down time.Time
	wg   sync.WaitGroup
}

func New(embedder Embedder, store repositories.EmbeddingRepository) *Service {
	return &Service{embedder: embedder, store: store, now: time.Now, roles: map[string][]float32{}, embedding: map[string]bool{},
		busy: map[uuid.UUID]bool{}, slots: make(chan struct{}, EmbedRuns)}
}

// WithClock sets the clock RetryAfter is measured with.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// Wait returns when the background work started by Similarities is done; for tests.
func (s *Service) Wait() { s.wg.Wait() }

// failed leaves the embedder alone for RetryAfter.
func (s *Service) failed() {
	s.mu.Lock()
	s.down = s.now().Add(RetryAfter)
	s.mu.Unlock()
}

// resting reports whether the embedder failed within RetryAfter; the caller holds s.mu.
func (s *Service) resting() bool {
	return s.now().Before(s.down)
}

// CleanRoles is the roles a request asked about: trimmed, without repeats and empty ones, at most MaxRoles of at most
// MaxRole characters.
func CleanRoles(roles []string) []string {
	var out []string
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" || utf8.RuneCountInString(role) > MaxRole || slices.Contains(out, role) {
			continue
		}
		out = append(out, role)
	}
	return out[:min(len(out), MaxRoles)]
}

// AdText is what a job's embedding is made from: the title, the requirements, and the first responsibilities of the ad
// (the text apps/frontend/src/test/match-eval/fit-vectors.json was measured with), cut at MaxText bytes.
func AdText(ad repositories.Ad) string {
	requirements := strings.Join(append(slices.Clone(ad.MustHave), ad.NiceToHave...), ", ")
	responsibilities := strings.Join(ad.Responsibilities[:min(repositories.AdsInEmbedding, len(ad.Responsibilities))], " ")
	return cut(fmt.Sprintf("%s. Requirements: %s. Responsibilities: %s", ad.Title, requirements, responsibilities), MaxText)
}

func cut(text string, bytes int) string {
	if len(text) <= bytes {
		return text
	}
	for bytes > 0 && !utf8.RuneStart(text[bytes]) {
		bytes--
	}
	return text[:bytes]
}

// Cosine is the cosine of two vectors; 0 for vectors of different sizes or of no length.
func Cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / math.Sqrt(normA*normB)
}

// Similarities is, for each job that has a vector, how close its ad reads to the closest of the roles, to four
// decimals. It never waits for the embedder: roles and jobs with no vector yet are embedded in the background, so a
// later request has them, and until the roles have theirs every job is left out. An embedder that failed is left alone
// for RetryAfter.
func (s *Service) Similarities(ctx context.Context, ident identity.IdentityContext, roles []string, ids []uuid.UUID) map[uuid.UUID]float64 {
	roles = CleanRoles(roles)
	if len(roles) == 0 || len(ids) == 0 {
		return nil
	}
	roleVectors := s.roleVectors(ctx, ident, roles)
	vectors, err := s.store.Vectors(ctx, ident, ids, Model)
	if err != nil {
		slog.Warn("job vectors not read", "error", err)
		return nil
	}
	var missing []uuid.UUID
	similarities := map[uuid.UUID]float64{}
	for _, id := range ids {
		vector, ok := vectors[id]
		if !ok {
			missing = append(missing, id)
			continue
		}
		if roleVectors == nil {
			continue
		}
		best := 0.0
		for _, role := range roleVectors {
			best = max(best, Cosine(vector, role))
		}
		similarities[id] = math.Round(best*10000) / 10000
	}
	if len(missing) > 0 {
		s.ensure(ident, missing)
	}
	if roleVectors == nil {
		return nil
	}
	return similarities
}

// roleVectors are the vectors of the roles, from memory or the store; nil while any is missing, and the missing ones
// are embedded in the background.
func (s *Service) roleVectors(ctx context.Context, ident identity.IdentityContext, roles []string) [][]float32 {
	unknown := s.unknownRoles(roles)
	if len(unknown) > 0 {
		kept, err := s.store.RoleVectors(ctx, ident, unknown, Model)
		if err != nil {
			slog.Warn("role vectors not read", "error", err)
		}
		s.mu.Lock()
		for role, vector := range kept {
			s.roles[role] = vector
		}
		s.mu.Unlock()
		unknown = slices.DeleteFunc(unknown, func(role string) bool { _, ok := kept[role]; return ok })
	}
	if len(unknown) > 0 {
		s.embedRoles(ident, unknown)
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([][]float32, len(roles))
	for i, role := range roles {
		out[i] = s.roles[role]
	}
	return out
}

func (s *Service) unknownRoles(roles []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var unknown []string
	for _, role := range roles {
		if _, ok := s.roles[role]; !ok {
			unknown = append(unknown, role)
		}
	}
	return unknown
}

// embedRoles embeds the roles in the background and keeps their vectors, but the ones already being embedded, unless
// the embedder is resting.
func (s *Service) embedRoles(ident identity.IdentityContext, roles []string) {
	s.mu.Lock()
	if s.resting() {
		s.mu.Unlock()
		return
	}
	var todo []string
	for _, role := range roles {
		if !s.embedding[role] {
			s.embedding[role] = true
			todo = append(todo, role)
		}
	}
	s.mu.Unlock()
	if len(todo) == 0 {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			for _, role := range todo {
				delete(s.embedding, role)
			}
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), Deadline)
		defer cancel()
		vectors, err := s.embedder.EmbedFor(ctx, ident.TenantID.String(), todo)
		if err == nil && len(vectors) != len(todo) {
			err = fmt.Errorf("%d vectors for %d roles", len(vectors), len(todo))
		}
		if err != nil {
			s.failed()
			slog.Warn("roles not embedded", "error", err)
			return
		}
		made := map[string][]float32{}
		s.mu.Lock()
		for i, role := range todo {
			s.roles[role] = vectors[i]
			made[role] = vectors[i]
		}
		s.mu.Unlock()
		if err := s.store.SaveRoles(ctx, ident, Model, made); err != nil {
			slog.Warn("role vectors not kept", "error", err)
		}
	}()
}

// ensure embeds the jobs in the background, but the ones already being embedded for anyone, unless the embedder is
// resting. A job id is the same job for every tenant: a catalog job's vector is shared, and a person's added job is
// only ever asked about by that person.
func (s *Service) ensure(ident identity.IdentityContext, ids []uuid.UUID) {
	s.mu.Lock()
	if s.resting() {
		s.mu.Unlock()
		return
	}
	var todo []uuid.UUID
	for _, id := range ids {
		if !s.busy[id] {
			s.busy[id] = true
			todo = append(todo, id)
		}
	}
	s.mu.Unlock()
	if len(todo) == 0 {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			for _, id := range todo {
				delete(s.busy, id)
			}
			s.mu.Unlock()
		}()
		s.slots <- struct{}{}
		defer func() { <-s.slots }()
		ctx, cancel := context.WithTimeout(context.Background(), Deadline)
		defer cancel()
		made := 0
		for start := 0; start < len(todo); start += Batch {
			n, err := s.embed(ctx, ident, todo[start:min(start+Batch, len(todo))])
			made += n
			if err != nil {
				slog.Warn("jobs not embedded", "error", err, "embedded", made, "asked", len(todo))
				return
			}
		}
		slog.Info("jobs embedded", "embedded", made)
	}()
}

func (s *Service) embed(ctx context.Context, ident identity.IdentityContext, ids []uuid.UUID) (int, error) {
	// An earlier run may have embedded some of them since the request found them missing.
	have, err := s.store.Vectors(ctx, ident, ids, Model)
	if err != nil {
		return 0, err
	}
	var todo []uuid.UUID
	for _, id := range ids {
		if _, ok := have[id]; !ok {
			todo = append(todo, id)
		}
	}
	ads, err := s.store.Ads(ctx, ident, todo)
	if err != nil || len(ads) == 0 {
		return 0, err
	}
	texts := make([]string, len(ads))
	for i, ad := range ads {
		texts[i] = AdText(ad)
	}
	vectors, err := s.embedder.EmbedFor(ctx, ident.TenantID.String(), texts)
	if err == nil && len(vectors) != len(ads) {
		err = fmt.Errorf("%d vectors for %d ads", len(vectors), len(ads))
	}
	if err != nil {
		s.failed()
		return 0, err
	}
	rows := make([]repositories.Embedding, len(ads))
	for i, ad := range ads {
		rows[i] = repositories.Embedding{JobID: ad.ID, Model: Model, Mine: ad.Mine, AdHash: ad.AdHash, Vector: vectors[i]}
	}
	return len(rows), s.store.Save(ctx, ident, rows)
}
