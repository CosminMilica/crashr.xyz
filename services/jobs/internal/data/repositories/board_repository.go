package repositories

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/apperrors"
	"jobs/internal/models"
)

// BoardRepository keeps the company job boards people follow. Boards are
// shared: their jobs are imported for everyone.
type BoardRepository interface {
	Followed(ctx context.Context) ([]models.Board, error)
	// Find returns a followed board, or nil.
	Find(ctx context.Context, platform, board string) (*models.Board, error)
	// FollowedBy counts the boards a tenant followed first.
	FollowedBy(ctx context.Context, tenant uuid.UUID) (int, error)
	// Follow adds a board followed by tenant, or keeps the one already followed; it returns the board as stored and
	// whether it is new. A new board is refused with ErrFollowLimit once tenant followed limit boards first.
	Follow(ctx context.Context, board models.Board, tenant uuid.UUID, limit int) (models.Board, bool, error)
}

// ErrFollowLimit refuses a new board to a tenant who followed the most boards already.
var ErrFollowLimit = errors.New("follow limit reached")

type PgBoardRepository struct {
	pool *pgxpool.Pool
}

func NewPgBoardRepository(pool *pgxpool.Pool) *PgBoardRepository {
	return &PgBoardRepository{pool: pool}
}

func (r *PgBoardRepository) Followed(ctx context.Context) ([]models.Board, error) {
	rows, err := r.pool.Query(ctx, "SELECT platform, board, company, created_at FROM followed_boards ORDER BY created_at, platform, board")
	if err != nil {
		return nil, apperrors.FromDatabase(err)
	}
	boards, err := pgx.CollectRows(rows, scanBoard)
	if err != nil {
		return nil, apperrors.FromDatabase(err)
	}
	return nonNil(boards), nil
}

func (r *PgBoardRepository) Find(ctx context.Context, platform, board string) (*models.Board, error) {
	rows, err := r.pool.Query(ctx, "SELECT platform, board, company, created_at FROM followed_boards WHERE platform = $1 AND board = $2",
		platform, board)
	if err != nil {
		return nil, apperrors.FromDatabase(err)
	}
	boards, err := pgx.CollectRows(rows, scanBoard)
	if err != nil {
		return nil, apperrors.FromDatabase(err)
	}
	if len(boards) == 0 {
		return nil, nil
	}
	return &boards[0], nil
}

func (r *PgBoardRepository) FollowedBy(ctx context.Context, tenant uuid.UUID) (int, error) {
	count := 0
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM followed_boards WHERE customer_id = $1", tenant).Scan(&count); err != nil {
		return 0, apperrors.FromDatabase(err)
	}
	return count, nil
}

func (r *PgBoardRepository) Follow(ctx context.Context, b models.Board, tenant uuid.UUID, limit int) (models.Board, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Board{}, false, apperrors.FromDatabase(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// One follow at a time per tenant, so two at once cannot both pass the limit.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "followed_boards:"+tenant.String()); err != nil {
		return models.Board{}, false, apperrors.FromDatabase(err)
	}
	var stored models.Board
	created := false
	err = tx.QueryRow(ctx, "INSERT INTO followed_boards (platform, board, company, customer_id) "+
		"SELECT $1, $2, $3, $4 WHERE (SELECT count(*) FROM followed_boards WHERE customer_id = $4) < $5 "+
		"ON CONFLICT (platform, board) DO UPDATE SET platform = EXCLUDED.platform RETURNING platform, board, company, created_at, xmax = 0",
		b.Platform, b.Board, b.Company, tenant, limit).Scan(&stored.Platform, &stored.Board, &stored.Company, &stored.FollowedAt, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, "SELECT platform, board, company, created_at FROM followed_boards WHERE platform = $1 AND board = $2",
			b.Platform, b.Board).Scan(&stored.Platform, &stored.Board, &stored.Company, &stored.FollowedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return models.Board{}, false, ErrFollowLimit
		}
	}
	if err != nil {
		return models.Board{}, false, apperrors.FromDatabase(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Board{}, false, apperrors.FromDatabase(err)
	}
	return stored, created, nil
}

func scanBoard(row pgx.CollectableRow) (models.Board, error) {
	var b models.Board
	err := row.Scan(&b.Platform, &b.Board, &b.Company, &b.FollowedAt)
	return b, err
}
