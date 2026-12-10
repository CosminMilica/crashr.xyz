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
)

// Embedder turns texts into vectors for a tenant; *localread.Agents is one.
type Embedder interface {
	EmbedFor(ctx context.Context, tenantID string, texts []string) ([][]float32, error)
}

// Service keeps the vectors of the ads and the roles asked about.
type Service struct {
	embedder Embedder
	store    repositories.EmbeddingRepository

	mu    sync.Mutex
	roles map[string][]float32
	busy  map[uuid.UUID]bool
	wg    sync.WaitGroup
}

func New(embedder Embedder, store repositories.EmbeddingRepository) *Service {
	return &Service{embedder: embedder, store: store, roles: map[string][]float32{}, busy: map[uuid.UUID]bool{}}
}

// Wait returns when the background work started by Similarities is done; for tests.
func (s *Service) Wait() { s.wg.Wait() }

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
// decimals. A job with no vector yet is left out and embedded in the background, so a later request has it; an
// embedder that does not answer leaves every job out.
func (s *Service) Similarities(ctx context.Context, ident identity.IdentityContext, roles []string, ids []uuid.UUID) map[uuid.UUID]float64 {
	roles = CleanRoles(roles)
	if len(roles) == 0 || len(ids) == 0 {
		return nil
	}
	roleVectors, err := s.roleVectors(ctx, ident, roles)
	if err != nil {
		slog.Warn("roles not embedded", "error", err)
		return nil
	}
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
		best := 0.0
		for _, role := range roleVectors {
			best = max(best, Cosine(vector, role))
		}
		similarities[id] = math.Round(best*10000) / 10000
	}
	if len(missing) > 0 {
		s.ensure(ident, missing)
	}
	return similarities
}

func (s *Service) roleVectors(ctx context.Context, ident identity.IdentityContext, roles []string) ([][]float32, error) {
	s.mu.Lock()
	var unknown []string
	for _, role := range roles {
		if _, ok := s.roles[role]; !ok {
			unknown = append(unknown, role)
		}
	}
	s.mu.Unlock()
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
		vectors, err := s.embedder.EmbedFor(ctx, ident.TenantID.String(), unknown)
		if err != nil {
			return nil, err
		}
		if len(vectors) != len(unknown) {
			return nil, fmt.Errorf("%d vectors for %d roles", len(vectors), len(unknown))
		}
		made := map[string][]float32{}
		s.mu.Lock()
		for i, role := range unknown {
			s.roles[role] = vectors[i]
			made[role] = vectors[i]
		}
		s.mu.Unlock()
		if err := s.store.SaveRoles(ctx, ident, Model, made); err != nil {
			slog.Warn("role vectors not kept", "error", err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([][]float32, len(roles))
	for i, role := range roles {
		out[i] = s.roles[role]
	}
	return out, nil
}

// ensure embeds the jobs in the background for the tenant, unless it is already doing so.
func (s *Service) ensure(ident identity.IdentityContext, ids []uuid.UUID) {
	s.mu.Lock()
	if s.busy[ident.TenantID] {
		s.mu.Unlock()
		return
	}
	s.busy[ident.TenantID] = true
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.busy, ident.TenantID)
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), Deadline)
		defer cancel()
		made := 0
		for start := 0; start < len(ids); start += Batch {
			n, err := s.embed(ctx, ident, ids[start:min(start+Batch, len(ids))])
			made += n
			if err != nil {
				slog.Warn("jobs not embedded", "error", err, "embedded", made, "asked", len(ids))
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
	if err != nil {
		return 0, err
	}
	if len(vectors) != len(ads) {
		return 0, fmt.Errorf("%d vectors for %d ads", len(vectors), len(ads))
	}
	rows := make([]repositories.Embedding, len(ads))
	for i, ad := range ads {
		rows[i] = repositories.Embedding{JobID: ad.ID, Model: Model, Mine: ad.Mine, AdHash: ad.AdHash, Vector: vectors[i]}
	}
	return len(rows), s.store.Save(ctx, ident, rows)
}
