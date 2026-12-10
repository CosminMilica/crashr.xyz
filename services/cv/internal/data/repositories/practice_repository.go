package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"cv/internal/identity"
	"cv/internal/models"
)

// Practices keeps a person's practice sessions and the A2UI messages that draw them.
type Practices interface {
	// LatestPractice is the newest session for the job, language and round; nil when there is none.
	LatestPractice(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language, round string) (*models.PracticeSession, error)
	// PracticeByID is the session id; nil when the person has no such session.
	PracticeByID(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.PracticeSession, error)
	// StartPractice keeps a new session, with its id, and its first messages.
	StartPractice(ctx context.Context, ident identity.IdentityContext, session models.PracticeSession, messages []json.RawMessage) (*models.PracticeSession, error)
	// AdvancePractice moves session id, while it is still in status from at question at, to next's status, reason,
	// question and answers, and appends messages; nil when the session moved on before.
	AdvancePractice(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, from string, at int, next models.PracticeSession,
		messages []json.RawMessage) (*models.PracticeSession, error)
	// PracticeMessages are the messages of session id after seq, in order.
	PracticeMessages(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, after int) ([]models.PracticeMessage, error)
}

const practiceColumns = "id, job_id, round, language, status, reason, current, questions, answers, last_seq, created_at, updated_at"

func scanPractice(row pgx.CollectableRow) (models.PracticeSession, error) {
	var (
		session          models.PracticeSession
		id               uuid.UUID
		created, updated time.Time
	)
	if err := row.Scan(&id, &session.JobID, &session.Round, &session.Language, &session.Status, &session.Reason, &session.Current,
		&session.Questions, &session.Answers, &session.LastSeq, &created, &updated); err != nil {
		return session, err
	}
	session.ID, session.CreatedAt, session.UpdatedAt, session.Total = &id, &created, &updated, len(session.Questions)
	for len(session.Answers) < len(session.Questions) {
		session.Answers = append(session.Answers, models.PracticeTurn{})
	}
	return session, nil
}

func onePractice(ctx context.Context, db DBTX, query string, args ...any) (*models.PracticeSession, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	session, err := pgx.CollectExactlyOneRow(rows, scanPractice)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &session, err
}

func (r *PgCvRepository) practice(ctx context.Context, ident identity.IdentityContext, query string, args ...any) (*models.PracticeSession, error) {
	var found *models.PracticeSession
	err := r.run(ctx, ident, func(db DBTX) error {
		var err error
		found, err = onePractice(ctx, db, query, args...)
		return err
	})
	return found, err
}

func (r *PgCvRepository) LatestPractice(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language, round string) (*models.PracticeSession, error) {
	return r.practice(ctx, ident, "SELECT "+practiceColumns+" FROM practice_sessions WHERE "+owner+
		" AND job_id = $2 AND language = $3 AND round = $4 ORDER BY created_at DESC, id LIMIT 1", ident.TenantID, jobID, language, round)
}

func (r *PgCvRepository) PracticeByID(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.PracticeSession, error) {
	return r.practice(ctx, ident, "SELECT "+practiceColumns+" FROM practice_sessions WHERE "+owner+" AND id = $2", ident.TenantID, id)
}

// appendMessages inserts messages after seq last, which they follow.
func appendMessages(ctx context.Context, tx pgx.Tx, ident identity.IdentityContext, id uuid.UUID, last int, messages []json.RawMessage) error {
	for i, message := range messages {
		if _, err := tx.Exec(ctx, "INSERT INTO practice_messages (session_id, customer_id, seq, message) VALUES ($1, $2, $3, $4)",
			id, ident.TenantID, last+i+1, message); err != nil {
			return err
		}
	}
	return nil
}

func nonNilTurns(answers []models.PracticeTurn) []models.PracticeTurn {
	if answers == nil {
		return []models.PracticeTurn{}
	}
	return answers
}

func (r *PgCvRepository) StartPractice(ctx context.Context, ident identity.IdentityContext, session models.PracticeSession, messages []json.RawMessage) (*models.PracticeSession, error) {
	var found *models.PracticeSession
	err := r.run(ctx, ident, func(db DBTX) error {
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			var err error
			found, err = onePractice(ctx, tx, `INSERT INTO practice_sessions (id, customer_id, subject, job_id, round, language, status, current, questions,
answers, last_seq) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING `+practiceColumns,
				*session.ID, ident.TenantID, ident.Subject, session.JobID, session.Round, session.Language, session.Status, session.Current,
				session.Questions, nonNilTurns(session.Answers), len(messages))
			if err != nil {
				return err
			}
			return appendMessages(ctx, tx, ident, *session.ID, 0, messages)
		})
	})
	return found, err
}

func (r *PgCvRepository) AdvancePractice(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, from string, at int, next models.PracticeSession,
	messages []json.RawMessage) (*models.PracticeSession, error) {
	var found *models.PracticeSession
	err := r.run(ctx, ident, func(db DBTX) error {
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			var err error
			found, err = onePractice(ctx, tx, `UPDATE practice_sessions SET status = $5, reason = $6, current = $7, answers = $8, last_seq = last_seq + $9,
updated_at = NOW() WHERE `+owner+` AND id = $2 AND status = $3 AND current = $4 RETURNING `+practiceColumns,
				ident.TenantID, id, from, at, next.Status, next.Reason, next.Current, nonNilTurns(next.Answers), len(messages))
			if err != nil || found == nil {
				return err
			}
			return appendMessages(ctx, tx, ident, id, found.LastSeq-len(messages), messages)
		})
	})
	return found, err
}

func (r *PgCvRepository) PracticeMessages(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, after int) ([]models.PracticeMessage, error) {
	messages := []models.PracticeMessage{}
	err := r.run(ctx, ident, func(db DBTX) error {
		rows, err := db.Query(ctx, "SELECT seq, message FROM practice_messages WHERE "+owner+" AND session_id = $2 AND seq > $3 ORDER BY seq",
			ident.TenantID, id, after)
		if err != nil {
			return err
		}
		messages, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.PracticeMessage, error) {
			var message models.PracticeMessage
			err := row.Scan(&message.Seq, &message.Message)
			return message, err
		})
		return err
	})
	return messages, err
}
