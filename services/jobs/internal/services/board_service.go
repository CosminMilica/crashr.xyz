package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"jobs/internal/apperrors"
	"jobs/internal/data/repositories"
	"jobs/internal/fetch"
	"jobs/internal/identity"
	"jobs/internal/importer"
	"jobs/internal/models"
)

// BoardImporter lists company job boards and imports the newly followed ones; *importer.Importer implements it.
type BoardImporter interface {
	Listed() []importer.Board
	List(ctx context.Context, b importer.Board) (importer.Listing, error)
	Follow(l importer.Listing) bool
}

const (
	// MaxFollowed is how many boards one person may follow.
	MaxFollowed = 20
	// FollowListTimeout bounds reading a newly followed board's list while the follow waits for it.
	FollowListTimeout = 2 * time.Minute
)

type BoardService struct {
	repo     repositories.BoardRepository
	importer BoardImporter
}

// NewBoardService follows boards in repo; with an importer, a board is followed
// only once its list reads, and is then imported in the background.
func NewBoardService(repo repositories.BoardRepository, importer BoardImporter) *BoardService {
	return &BoardService{repo: repo, importer: importer}
}

// Of returns the board a job link belongs to; 404 when crashr cannot read it.
func (s *BoardService) Of(ctx context.Context, ident identity.IdentityContext, link string) (*models.BoardOf, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	platform, board, ok := fetch.BoardOf(link)
	if !ok {
		return nil, apperrors.NewNotFound("Board", link)
	}
	of := &models.BoardOf{Platform: platform, Board: board}
	known, err := s.known(ctx)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(known, func(b models.Board) bool { return b.Platform == platform && b.Board == board }); i >= 0 {
		of.Company, of.Imported = known[i].Company, true
	}
	return of, nil
}

// Follow follows the board of a job link. A board already listed or followed is
// returned as it is. A person follows at most MaxFollowed boards. With an
// importer, a new board is kept only when its list reads, under the company
// its jobs name (the request's company otherwise), and is imported in the
// background.
func (s *BoardService) Follow(ctx context.Context, ident identity.IdentityContext, in models.FollowInput) (*models.Board, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	company := strings.TrimSpace(in.Company)
	if company == "" || utf8.RuneCountInString(company) > maxLocation {
		return nil, invalid("company", "'company' is required, at most 120 characters")
	}
	platform, board, ok := fetch.BoardOf(in.URL)
	if !ok {
		return nil, invalid("url", "'url' must be a job link on a board crashr reads: Greenhouse, Lever, Ashby, SmartRecruiters, Workday, BambooHR, Recruitee, Workable or Mingle")
	}
	if s.importer != nil {
		for _, listed := range s.importer.Listed() {
			if listed.Platform == platform && listed.Board == board {
				return &models.Board{Company: listed.Company, Platform: platform, Board: board}, nil
			}
		}
	}
	known, err := s.repo.Find(ctx, platform, board)
	if err != nil || known != nil {
		return known, err
	}
	followed, err := s.repo.FollowedBy(ctx, ident.TenantID)
	if err != nil {
		return nil, err
	}
	if followed >= MaxFollowed {
		return nil, tooManyBoards()
	}
	var listing importer.Listing
	if s.importer != nil {
		listCtx, cancel := context.WithTimeout(ctx, FollowListTimeout)
		listing, err = s.importer.List(listCtx, importer.Board{Company: company, Platform: platform, Board: board})
		cancel()
		if err != nil {
			slog.Warn("a job board to follow could not be read", "platform", platform, "board", board, "error", err)
			return nil, boardUnreadable(err)
		}
		if listed := listing.Company(); listed != "" {
			company = truncate(listed, maxLocation)
		}
	}
	stored, created, err := s.repo.Follow(ctx, models.Board{Company: company, Platform: platform, Board: board}, ident.TenantID, MaxFollowed)
	if errors.Is(err, repositories.ErrFollowLimit) {
		return nil, tooManyBoards()
	}
	if err != nil {
		return nil, err
	}
	// A board followed meanwhile is already imported on every run; only a new one is imported at once.
	if created && s.importer != nil {
		listing.Board.Company = stored.Company
		if !s.importer.Follow(listing) {
			slog.Warn("a followed job board waits for the next import run", "company", stored.Company)
		}
	}
	return &stored, nil
}

// tooManyBoards refuses a follow past MaxFollowed: 409, with the limit.
func tooManyBoards() error {
	err := apperrors.New(apperrors.ConstraintViolation, fmt.Sprintf("You follow %d job boards already, the most crashr reads for one person", MaxFollowed))
	err.Context = map[string]any{"reason": "too_many_boards", "limit": MaxFollowed}
	return err
}

// boardUnreadable refuses a board whose list could not be read: 422, with why.
func boardUnreadable(cause error) error {
	reason := fetch.FetchFailed
	var failed *fetch.Error
	if errors.As(cause, &failed) {
		reason = failed.Reason
	}
	err := apperrors.New(apperrors.PageUnreadable, "the job board could not be read: "+string(reason))
	err.Context = map[string]any{"reason": string(reason)}
	return err
}

func truncate(value string, maxRunes int) string {
	if runes := []rune(value); len(runes) > maxRunes {
		return strings.TrimSpace(string(runes[:maxRunes]))
	}
	return value
}

// known returns the boards whose jobs are imported: the listed ones and the
// followed ones.
func (s *BoardService) known(ctx context.Context) ([]models.Board, error) {
	known := []models.Board{}
	if s.importer != nil {
		for _, b := range s.importer.Listed() {
			known = append(known, models.Board{Company: b.Company, Platform: b.Platform, Board: b.Board})
		}
	}
	followed, err := s.repo.Followed(ctx)
	if err != nil {
		return nil, err
	}
	return append(known, followed...), nil
}
