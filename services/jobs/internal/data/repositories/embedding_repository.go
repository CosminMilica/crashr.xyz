package repositories

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/apperrors"
	"jobs/internal/identity"
)

// AdsInEmbedding is how many of a job's first responsibilities its embedding reads.
const AdsInEmbedding = 8

// Ad is what a job's embedding is made from.
type Ad struct {
	ID               uuid.UUID
	Title            string
	MustHave         []string
	NiceToHave       []string
	Responsibilities []string
	// Mine is whether a person added the job: its vector is theirs alone.
	Mine bool
	// AdHash is the job's ad_hash, kept with the vector so a changed ad is embedded again.
	AdHash *string
}

// Embedding is a job's vector as kept.
type Embedding struct {
	JobID  uuid.UUID
	Model  string
	Mine   bool
	AdHash *string
	Vector []float32
}

// EmbeddingRepository keeps the embeddings of the jobs' ads.
type EmbeddingRepository interface {
	// Vectors are the current vectors of the jobs that have one made by model: a vector made from an ad that has since
	// changed is left out.
	Vectors(ctx context.Context, ident identity.IdentityContext, ids []uuid.UUID, model string) (map[uuid.UUID][]float32, error)
	// Ads are the jobs the caller can read, with what their embeddings are made from.
	Ads(ctx context.Context, ident identity.IdentityContext, ids []uuid.UUID) ([]Ad, error)
	// Save keeps the vectors, replacing a job's earlier one by the same model.
	Save(ctx context.Context, ident identity.IdentityContext, rows []Embedding) error
	// RoleVectors are the caller's kept vectors of the roles, made by model.
	RoleVectors(ctx context.Context, ident identity.IdentityContext, roles []string, model string) (map[string][]float32, error)
	// SaveRoles keeps the caller's vectors of the roles, replacing earlier ones by the same model.
	SaveRoles(ctx context.Context, ident identity.IdentityContext, model string, vectors map[string][]float32) error
}

// PgEmbeddingRepository is the PostgreSQL implementation. It keeps the vectors it read decoded in memory, by job, model
// and ad_hash; the database still says, under the caller's tenant, which of them the caller may read and are current.
type PgEmbeddingRepository struct {
	scope Scope
	cache *vectorCache
}

func NewPgEmbeddingRepository(pool *pgxpool.Pool) *PgEmbeddingRepository {
	return &PgEmbeddingRepository{scope: func(_ context.Context, _ identity.IdentityContext, fn func(DBTX) error) error {
		return fn(pool)
	}, cache: newVectorCache(VectorCacheSize)}
}

// WithCacheSize returns a copy that keeps at most size vectors in memory, in a cache of its own.
func (r *PgEmbeddingRepository) WithCacheSize(size int) *PgEmbeddingRepository {
	sized := *r
	sized.cache = newVectorCache(size)
	return &sized
}

// Cached is how many vectors the repository keeps in memory.
func (r *PgEmbeddingRepository) Cached() int { return r.cache.len() }

// WithScope returns a copy whose queries run through scope.
func (r *PgEmbeddingRepository) WithScope(scope Scope) *PgEmbeddingRepository {
	scoped := *r
	scoped.scope = scope
	return &scoped
}

func (r *PgEmbeddingRepository) Vectors(ctx context.Context, ident identity.IdentityContext, ids []uuid.UUID, model string) (map[uuid.UUID][]float32, error) {
	vectors := map[uuid.UUID][]float32{}
	if len(ids) == 0 {
		return vectors, nil
	}
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT e.job_id, COALESCE(e.ad_hash, '') FROM job_embeddings e JOIN jobs j ON j.id = e.job_id "+
			"WHERE e.job_id = ANY($1) AND e.model = $2 AND e.ad_hash IS NOT DISTINCT FROM j.ad_hash", ids, model)
		if err != nil {
			return err
		}
		current := map[uuid.UUID]vectorKey{}
		var id uuid.UUID
		var adHash string
		if _, err := pgx.ForEachRow(rows, []any{&id, &adHash}, func() error {
			current[id] = vectorKey{job: id, model: model, adHash: adHash}
			return nil
		}); err != nil {
			return err
		}
		var missing []uuid.UUID
		for id, key := range current {
			if vector, ok := r.cache.get(key); ok {
				vectors[id] = vector
			} else {
				missing = append(missing, id)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if rows, err = db.Query(ctx, "SELECT job_id, COALESCE(ad_hash, ''), vector FROM job_embeddings WHERE job_id = ANY($1) AND model = $2",
			missing, model); err != nil {
			return err
		}
		var vector []float32
		_, err = pgx.ForEachRow(rows, []any{&id, &adHash, &vector}, func() error {
			if key := current[id]; key.adHash == adHash {
				vectors[id] = vector
				r.cache.put(key, vector)
			}
			vector = nil
			return nil
		})
		return err
	})
	return vectors, err
}

func (r *PgEmbeddingRepository) Ads(ctx context.Context, ident identity.IdentityContext, ids []uuid.UUID) ([]Ad, error) {
	var ads []Ad
	if len(ids) == 0 {
		return ads, nil
	}
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT id, title, must_have, nice_to_have, responsibilities[1:$2], customer_id IS NOT NULL, ad_hash "+
			"FROM jobs WHERE id = ANY($1) ORDER BY id", ids, AdsInEmbedding)
		if err != nil {
			return err
		}
		ads, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Ad, error) {
			var ad Ad
			err := row.Scan(&ad.ID, &ad.Title, &ad.MustHave, &ad.NiceToHave, &ad.Responsibilities, &ad.Mine, &ad.AdHash)
			return ad, err
		})
		return err
	})
	return ads, err
}

func (r *PgEmbeddingRepository) Save(ctx context.Context, ident identity.IdentityContext, rows []Embedding) error {
	if len(rows) == 0 {
		return nil
	}
	return r.run(ctx, ident, func(db DBTX) error {
		for _, row := range rows {
			var owner *uuid.UUID
			if row.Mine {
				owner = &ident.TenantID
			}
			if _, err := db.Exec(ctx, "INSERT INTO job_embeddings (job_id, model, customer_id, ad_hash, vector) VALUES ($1, $2, $3, $4, $5) "+
				"ON CONFLICT (job_id, model) DO UPDATE SET customer_id = EXCLUDED.customer_id, ad_hash = EXCLUDED.ad_hash, "+
				"vector = EXCLUDED.vector, created_at = NOW()", row.JobID, row.Model, owner, row.AdHash, row.Vector); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *PgEmbeddingRepository) RoleVectors(ctx context.Context, ident identity.IdentityContext, roles []string, model string) (map[string][]float32, error) {
	vectors := map[string][]float32{}
	if len(roles) == 0 || ident.TenantID == uuid.Nil {
		return vectors, nil
	}
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT role, vector FROM role_embeddings WHERE customer_id = $1 AND model = $2 AND role = ANY($3)",
			ident.TenantID, model, roles)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var role string
			var vector []float32
			if err := rows.Scan(&role, &vector); err != nil {
				return err
			}
			vectors[role] = vector
		}
		return rows.Err()
	})
	return vectors, err
}

func (r *PgEmbeddingRepository) SaveRoles(ctx context.Context, ident identity.IdentityContext, model string, vectors map[string][]float32) error {
	if len(vectors) == 0 || ident.TenantID == uuid.Nil {
		return nil
	}
	return r.run(ctx, ident, func(db DBTX) error {
		for role, vector := range vectors {
			if _, err := db.Exec(ctx, "INSERT INTO role_embeddings (customer_id, role, model, vector) VALUES ($1, $2, $3, $4) "+
				"ON CONFLICT (customer_id, model, role) DO UPDATE SET vector = EXCLUDED.vector, created_at = NOW()",
				ident.TenantID, role, model, vector); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *PgEmbeddingRepository) run(ctx context.Context, ident identity.IdentityContext, fn func(DBTX) error) error {
	if err := r.scope(ctx, ident, fn); err != nil {
		return apperrors.FromDatabase(err)
	}
	return nil
}
