package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"cv/internal/identity"
	"cv/internal/models"
)

// Stories keeps a person's story bank, one per language, and how writing it went.
type Stories interface {
	// StoryBank is the bank in language: how writing it went (nil when it was never asked for) and its stories.
	StoryBank(ctx context.Context, ident identity.IdentityContext, language string) (*models.StoryBank, error)
	// StartStoryBank marks the bank in language writing.
	StartStoryBank(ctx context.Context, ident identity.IdentityContext, language string) (*models.StoryBank, error)
	// FinishStoryBank keeps how writing the bank ended; when it is ready, stories replace those the person did not edit.
	FinishStoryBank(ctx context.Context, ident identity.IdentityContext, bank models.StoryBank) error
	// EditStory keeps the person's wording of story id; nil when they have no such story.
	EditStory(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edit models.StoryEdit) (*models.Story, error)
	DeleteStory(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error)
	// RewriteStories marks the stories ids to be written again.
	RewriteStories(ctx context.Context, ident identity.IdentityContext, ids []uuid.UUID) error
}

// RefusedClaims keeps the sentences a person said they cannot defend.
type RefusedClaims interface {
	RefusedClaims(ctx context.Context, ident identity.IdentityContext) ([]models.RefusedClaim, error)
	// RefuseClaim keeps text, or returns the claim already kept with the same text in any case.
	RefuseClaim(ctx context.Context, ident identity.IdentityContext, text string) (*models.RefusedClaim, error)
	DeleteRefusedClaim(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error)
}

const storyColumns = "id, title, owner, about, from_entry, situation, task, action, result, reflection, topics, facts, sources, status, edited_at"

func scanStory(row pgx.CollectableRow) (models.Story, error) {
	var story models.Story
	err := row.Scan(&story.ID, &story.Title, &story.Owner, &story.About, &story.From, &story.Situation, &story.Task, &story.Action,
		&story.Result, &story.Reflection, &story.Topics, &story.Facts, &story.Sources, &story.Status, &story.EditedAt)
	return story.NonNil(), err
}

func (r *PgCvRepository) StoryBank(ctx context.Context, ident identity.IdentityContext, language string) (*models.StoryBank, error) {
	var found *models.StoryBank
	err := r.run(ctx, ident, func(db DBTX) error {
		bank := models.StoryBank{Language: language, Status: models.InterviewNone, Stories: []models.Story{}}
		var updated time.Time
		err := db.QueryRow(ctx, "SELECT status, reason, limit_until, updated_at FROM story_banks WHERE "+owner+" AND language = $2",
			ident.TenantID, language).Scan(&bank.Status, &bank.Reason, &bank.LimitUntil, &updated)
		switch {
		case err == nil:
			bank.UpdatedAt = &updated
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		rows, err := db.Query(ctx, "SELECT "+storyColumns+" FROM stories WHERE "+owner+" AND language = $2 ORDER BY position, created_at, id",
			ident.TenantID, language)
		if err != nil {
			return err
		}
		if bank.Stories, err = pgx.CollectRows(rows, scanStory); err != nil {
			return err
		}
		if bank.UpdatedAt != nil || len(bank.Stories) > 0 {
			found = &bank
		}
		return nil
	})
	return found, err
}

func (r *PgCvRepository) StartStoryBank(ctx context.Context, ident identity.IdentityContext, language string) (*models.StoryBank, error) {
	if err := r.run(ctx, ident, func(db DBTX) error {
		_, err := db.Exec(ctx, `INSERT INTO story_banks (customer_id, language, status) VALUES ($1, $2, 'writing')
ON CONFLICT (customer_id, language) DO UPDATE SET status = 'writing', reason = '', limit_until = NULL, updated_at = NOW()`, ident.TenantID, language)
		return err
	}); err != nil {
		return nil, err
	}
	return r.StoryBank(ctx, ident, language)
}

func (r *PgCvRepository) FinishStoryBank(ctx context.Context, ident identity.IdentityContext, bank models.StoryBank) error {
	return r.run(ctx, ident, func(db DBTX) error {
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE story_banks SET status = $3, reason = $4, limit_until = $5, updated_at = NOW()
WHERE `+owner+` AND language = $2 AND status = 'writing'`, ident.TenantID, bank.Language, bank.Status, bank.Reason, bank.LimitUntil)
			if err != nil || tag.RowsAffected() == 0 || bank.Status != models.InterviewReady {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM stories WHERE "+owner+" AND language = $2 AND edited_at IS NULL", ident.TenantID, bank.Language); err != nil {
				return err
			}
			var kept int
			if err := tx.QueryRow(ctx, "SELECT COALESCE(MAX(position), -1) + 1 FROM stories WHERE "+owner+" AND language = $2",
				ident.TenantID, bank.Language).Scan(&kept); err != nil {
				return err
			}
			for i, story := range bank.Stories {
				story = story.NonNil()
				if _, err := tx.Exec(ctx, `INSERT INTO stories (customer_id, language, title, owner, about, from_entry, situation, task, action, result,
reflection, topics, facts, sources, position) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
					ident.TenantID, bank.Language, story.Title, story.Owner, story.About, story.From, story.Situation, story.Task, story.Action,
					story.Result, story.Reflection, story.Topics, story.Facts, story.Sources, kept+i); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func (r *PgCvRepository) EditStory(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edit models.StoryEdit) (*models.Story, error) {
	var found *models.Story
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, `UPDATE stories SET title = $3, situation = $4, task = $5, action = $6, result = $7, reflection = $8,
status = 'ok', edited_at = NOW() WHERE `+owner+` AND id = $2 RETURNING `+storyColumns,
			ident.TenantID, id, edit.Title, edit.Situation, edit.Task, edit.Action, edit.Result, edit.Reflection)
		if err != nil {
			return err
		}
		story, err := pgx.CollectExactlyOneRow(rows, scanStory)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = &story
		return err
	})
	return found, err
}

func (r *PgCvRepository) DeleteStory(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error) {
	return r.remove(ctx, ident, "DELETE FROM stories WHERE "+owner+" AND id = $2", id)
}

func (r *PgCvRepository) RewriteStories(ctx context.Context, ident identity.IdentityContext, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return r.run(ctx, ident, func(db DBTX) error {
		_, err := db.Exec(ctx, "UPDATE stories SET status = 'rewrite' WHERE "+owner+" AND id = ANY($2) AND edited_at IS NULL", ident.TenantID, ids)
		return err
	})
}

// remove runs a DELETE of the $2 id through the caller's scope and says whether it removed a row.
func (r *PgCvRepository) remove(ctx context.Context, ident identity.IdentityContext, query string, id uuid.UUID) (bool, error) {
	removed := false
	err := r.run(ctx, ident, func(db DBTX) error {
		tag, err := db.Exec(ctx, query, ident.TenantID, id)
		removed = err == nil && tag.RowsAffected() > 0
		return err
	})
	return removed, err
}

func scanRefusedClaim(row pgx.CollectableRow) (models.RefusedClaim, error) {
	var claim models.RefusedClaim
	err := row.Scan(&claim.ID, &claim.Text, &claim.CreatedAt)
	return claim, err
}

func (r *PgCvRepository) RefusedClaims(ctx context.Context, ident identity.IdentityContext) ([]models.RefusedClaim, error) {
	claims := []models.RefusedClaim{}
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT id, text, created_at FROM refused_claims WHERE "+owner+" ORDER BY created_at, id", ident.TenantID)
		if err != nil {
			return err
		}
		claims, err = pgx.CollectRows(rows, scanRefusedClaim)
		return err
	})
	return claims, err
}

func (r *PgCvRepository) RefuseClaim(ctx context.Context, ident identity.IdentityContext, text string) (*models.RefusedClaim, error) {
	var claim models.RefusedClaim
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, `WITH added AS (
    INSERT INTO refused_claims (customer_id, text) VALUES ($1, $2) ON CONFLICT (customer_id, lower(text)) DO NOTHING RETURNING id, text, created_at)
SELECT id, text, created_at FROM added
UNION ALL SELECT id, text, created_at FROM refused_claims WHERE `+owner+` AND lower(text) = lower($2) AND NOT EXISTS (SELECT 1 FROM added)`,
			ident.TenantID, text)
		if err != nil {
			return err
		}
		claim, err = pgx.CollectExactlyOneRow(rows, scanRefusedClaim)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &claim, nil
}

func (r *PgCvRepository) DeleteRefusedClaim(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (bool, error) {
	return r.remove(ctx, ident, "DELETE FROM refused_claims WHERE "+owner+" AND id = $2", id)
}

// refusedTexts is the text of each claim tenant refused, through db bound to the tenant.
func refusedTexts(ctx context.Context, db DBTX, tenant uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, "SELECT text FROM refused_claims WHERE customer_id = $1 ORDER BY created_at, id", tenant)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
