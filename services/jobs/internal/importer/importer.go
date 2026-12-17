// Package importer reads the jobs of the companies in boards.yaml from their
// public job boards, on a schedule, and keeps the ones based in Romania in the
// domains a person can pick (extract.Domains).
package importer

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"jobs/internal/data/repositories"
	"jobs/internal/extract"
	"jobs/internal/fetch"
	"jobs/internal/models"
)

//go:embed boards.yaml
var boardsYAML []byte

// Board is a company's job board on one of the platforms fetch.List reads.
type Board struct {
	Company  string `yaml:"company"`
	Platform string `yaml:"platform"`
	Board    string `yaml:"board"`
	// Romanian marks a company founded in Romania, whoever owns it now.
	Romanian bool `yaml:"romanian"`
}

// RomanianBoards are the platform and board of every listed company marked romanian, as two lists.
var RomanianBoards = sync.OnceValues(func() ([]string, []string) {
	boards, err := ParseBoards(boardsYAML)
	if err != nil {
		panic(err)
	}
	platforms, names := []string{}, []string{}
	for _, b := range boards {
		if b.Romanian {
			platforms, names = append(platforms, b.Platform), append(names, b.Board)
		}
	}
	return platforms, names
})

// Lister reads every job a board lists, and the description of a job whose
// list has none; *fetch.Reader implements it.
type Lister interface {
	List(ctx context.Context, platform, board string, country fetch.Country) (postings []fetch.Posting, complete bool, err error)
	Describe(ctx context.Context, posting *fetch.Posting) error
}

// Romania is the market the importer keeps to.
var Romania = fetch.Country{Code: "RO", Name: "Romania", In: func(place string) bool {
	_, country := extract.Place(place)
	return country == "Romania"
}}

// Lock takes a lock only one importer holds at a time; ok is false when
// another holds it.
type Lock func(ctx context.Context) (unlock func(), ok bool, err error)

// Result is what one board's run did. Unread counts the jobs whose
// description could not be read, which stay open as listed; Partial is set
// when the board had more jobs than its list reads.
type Result struct {
	Board   Board
	Partial bool
	Listed  int
	Kept    int
	New     int
	Unread  int
	Closed  int64
	Err     error
}

// Followed gives the boards people follow; repositories.BoardRepository implements it.
type Followed interface {
	Followed(ctx context.Context) ([]models.Board, error)
}

type Importer struct {
	store     repositories.ImportStore
	lister    Lister
	boards    []Board
	followed  Followed
	lock      Lock
	pause     time.Duration
	now       func() time.Time
	follows   chan Listing
	worker    sync.Once
	snapshots Snapshots
	changed   func()
}

// listingOf is a digest of what a board's list shows of a job, before its page is read: a maybe the list shows
// otherwise is read again.
func listingOf(p fetch.Posting) string {
	posted := ""
	if p.PostedAt != nil {
		posted = p.PostedAt.UTC().Format(time.RFC3339)
	}
	return AdHash(strings.Join(append([]string{p.Page.Title, p.Page.Location, p.Page.City, posted}, p.Places...), "\n"))
}

// Announcer reads the announcement a public-sector job's page attaches; *fetch.Reader implements it.
type Announcer interface {
	Announce(ctx context.Context, posting *fetch.Posting) error
}

// dated are the platforms whose list reads by posting date and whose jobs state their last day to apply: a board's
// first complete run reads this many days back (its backfill), the later ones fetch.PosturiRecent days. Their jobs
// close when that day passes (CloseExpired) or the list shows them cancelled, never because a list missed them.
var dated = map[string]int{"posturi-gov": 45}

// Checker tells whether the job at a link is gone; *fetch.Reader implements it.
type Checker interface {
	Gone(ctx context.Context, url string) (bool, error)
}

// Days reads a dated platform's list over the last days days; *fetch.Reader implements it.
type Days interface {
	ListDays(ctx context.Context, platform, board string, country fetch.Country, days int) ([]fetch.Posting, bool, error)
}

// WithClock sets the clock the importer reads the time from.
func (im *Importer) WithClock(now func() time.Time) *Importer {
	im.now = now
	return im
}

// Snapshots writes the day's counts of the open catalog jobs; repositories.PgInsightRepository implements it.
type Snapshots interface {
	Snapshot(ctx context.Context, now time.Time) error
}

// WithSnapshots has the importer write the day's snapshot when it starts and after every run.
func (im *Importer) WithSnapshots(s Snapshots) *Importer {
	im.snapshots = s
	return im
}

// WithChanged has the importer call changed after it wrote jobs or the day's snapshot, so what is counted from them is
// counted again.
func (im *Importer) WithChanged(changed func()) *Importer {
	im.changed = changed
	return im
}

func (im *Importer) notify() {
	if im.changed != nil {
		im.changed()
	}
}

// snapshot writes the day's snapshot; a failure is logged.
func (im *Importer) snapshot(ctx context.Context) {
	defer im.notify()
	if im.snapshots == nil {
		return
	}
	if err := im.snapshots.Snapshot(ctx, im.now()); err != nil {
		slog.Error("job snapshot could not be written", "error", err)
	}
}

// New imports boards, then the followed ones when followed is not nil,
// through lister into store, pausing between boards.
func New(store repositories.ImportStore, lister Lister, boards []Board, followed Followed, lock Lock, pause time.Duration) *Importer {
	return &Importer{store: store, lister: lister, boards: boards, followed: followed, lock: lock, pause: pause, now: time.Now,
		follows: make(chan Listing, FollowQueue)}
}

// Listing is a board's list as read once.
type Listing struct {
	Board    Board
	Postings []fetch.Posting
	Complete bool
}

// Company is the employer most of the listing's jobs name, or "" when none names one.
func (l Listing) Company() string {
	counts := map[string]int{}
	best := ""
	for _, p := range l.Postings {
		name := strings.TrimSpace(extract.FirstOf(p.Employer, p.Page.Company))
		if name == "" {
			continue
		}
		counts[name]++
		if counts[name] > counts[best] {
			best = name
		}
	}
	return best
}

// List reads a board's list now, outside the schedule and the lock.
func (im *Importer) List(ctx context.Context, b Board) (Listing, error) {
	postings, complete, err := im.lister.List(ctx, b.Platform, b.Board, Romania)
	return Listing{Board: b, Postings: postings, Complete: complete}, err
}

// FollowQueue is how many newly followed boards may wait for their first import.
const FollowQueue = 32

// FollowTimeout bounds a followed board's first import, the wait for the lock included.
const FollowTimeout = time.Hour

// Follow queues the first import of a newly followed board's listing and reports whether it was queued. One worker
// imports the queued boards in turn, each under the lock; a board it does not import waits for the next run.
func (im *Importer) Follow(l Listing) bool {
	im.worker.Do(func() { go im.work() })
	select {
	case im.follows <- l:
		return true
	default:
		return false
	}
}

func (im *Importer) work() {
	for l := range im.follows {
		ctx, cancel := context.WithTimeout(context.Background(), FollowTimeout)
		logResult(im.ImportListing(ctx, l))
		cancel()
	}
}

// ImportListing imports a board's listing once it holds the lock, waiting for the lock while ctx lasts.
func (im *Importer) ImportListing(ctx context.Context, l Listing) Result {
	for {
		unlock, ok, err := im.lock(ctx)
		if err != nil {
			return Result{Board: l.Board, Err: err}
		}
		if ok {
			defer unlock()
			defer im.notify()
			return im.imports(ctx, l)
		}
		if !sleep(ctx, 5*im.pause) {
			return Result{Board: l.Board, Err: ctx.Err()}
		}
	}
}

// Listed returns the boards in boards.yaml.
func (im *Importer) Listed() []Board {
	return slices.Clone(im.boards)
}

// Boards returns the boards a run reads: the listed ones, then the followed
// ones not listed. A failure to read the followed ones is logged.
func (im *Importer) Boards(ctx context.Context) []Board {
	boards, _ := im.allBoards(ctx)
	return boards
}

// allBoards is Boards, and whether it holds every board: false when the
// followed ones could not be read.
func (im *Importer) allBoards(ctx context.Context) ([]Board, bool) {
	boards := im.Listed()
	if im.followed == nil {
		return boards, true
	}
	followed, err := im.followed.Followed(ctx)
	if err != nil {
		slog.Error("followed job boards could not be read", "error", err)
		return boards, false
	}
	for _, f := range followed {
		b := Board{Company: f.Company, Platform: f.Platform, Board: f.Board}
		if !slices.ContainsFunc(boards, func(listed Board) bool { return listed.Platform == b.Platform && listed.Board == b.Board }) {
			boards = append(boards, b)
		}
	}
	return boards, true
}

// Import reads one board now, outside the schedule.
func (im *Importer) Import(ctx context.Context, b Board) Result {
	defer im.notify()
	r := im.board(ctx, b)
	logResult(r)
	return r
}

// Interval is how often the importer runs unless JOBS_IMPORT_INTERVAL says otherwise.
const Interval = 6 * time.Hour

// Refresh is how long a description read with an extra request stays: a job still listed is not read again before.
const Refresh = 7 * 24 * time.Hour

// StaleAfter is how long an imported job stays open without any list showing it, whatever happened to its board's
// list: a list cut short or a board that keeps failing never closes its jobs otherwise. A job shown again reopens.
const StaleAfter = 14 * 24 * time.Hour

// CheckEvery is how often the link of a job a person added is opened again, and CheckBatch how many links one run
// opens: a link that answers 404 or 410 closes its job.
const (
	CheckEvery = 7 * 24 * time.Hour
	CheckBatch = 50
)

// FromEnv returns the importer JOBS_IMPORT=on asks for, over the boards in
// boards.yaml and the followed ones, and how often it runs; nil without
// JOBS_IMPORT=on.
func FromEnv(store repositories.ImportStore, followed Followed, pool *pgxpool.Pool) (*Importer, time.Duration, error) {
	if os.Getenv("JOBS_IMPORT") != "on" {
		return nil, 0, nil
	}
	interval := Interval
	if raw := os.Getenv("JOBS_IMPORT_INTERVAL"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed < time.Minute {
			return nil, 0, fmt.Errorf("JOBS_IMPORT_INTERVAL must be a duration of at least 1m, got %q", raw)
		}
		interval = parsed
	}
	boards, err := ParseBoards(boardsYAML)
	if err != nil {
		return nil, 0, err
	}
	reader := fetch.New(fetch.Options{Timeout: 30 * time.Second, MaxAPIBytes: 32 << 20, PagePause: 200 * time.Millisecond,
		WorkdayPause: 2 * time.Second})
	im := New(store, reader, boards, followed, PgLock(pool), time.Second).WithSnapshots(repositories.NewPgInsightRepository(pool))
	return im, interval, nil
}

// ParseBoards reads a boards file and checks every entry.
func ParseBoards(raw []byte) ([]Board, error) {
	var file struct {
		Boards []Board `yaml:"boards"`
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("boards: %w", err)
	}
	seen := map[string]bool{}
	for _, b := range file.Boards {
		key := b.Platform + "/" + b.Board
		switch {
		case strings.TrimSpace(b.Company) == "" || strings.TrimSpace(b.Board) == "":
			return nil, fmt.Errorf("boards: %q needs a company and a board", key)
		case fetch.CheckBoard(b.Platform, b.Board) != nil:
			return nil, fmt.Errorf("boards: %w", fetch.CheckBoard(b.Platform, b.Board))
		case seen[key]:
			return nil, fmt.Errorf("boards: %q is listed twice", key)
		}
		seen[key] = true
	}
	return file.Boards, nil
}

// Run writes the day's snapshot, then imports every board at once and every interval, until ctx ends.
func (im *Importer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	im.snapshot(ctx)
	for {
		im.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunOnce imports every board in turn, unless another importer holds the lock. A board that fails is logged and
// skipped; the others still run. A platform paused after failures (fetch.ErrPaused) is logged once, and its remaining
// boards are skipped as partial, closing nothing. A run that reads every board then closes the jobs of boards no longer
// listed or followed; a board followed during the run is kept. Every run closes the jobs whose last day to apply has
// passed. A run that ends writes the day's snapshot.
func (im *Importer) RunOnce(ctx context.Context) []Result {
	unlock, ok, err := im.lock(ctx)
	if err != nil || !ok {
		if err != nil {
			slog.Error("job import could not take its lock", "error", err)
		}
		return nil
	}
	defer unlock()
	im.relabel(ctx)
	if l, ok := im.lister.(interface{ NewRun() }); ok {
		l.NewRun()
	}
	boards, complete := im.allBoards(ctx)
	im.oldestFirst(ctx, boards)
	results := []Result{}
	paused := map[string]bool{}
	for i, b := range boards {
		if paused[b.Platform] {
			results = append(results, Result{Board: b, Partial: true, Err: fetch.ErrPaused})
			continue
		}
		if i > 0 && !sleep(ctx, im.pause) {
			return results
		}
		r := im.board(ctx, b)
		if errors.Is(r.Err, fetch.ErrPaused) {
			paused[b.Platform] = true
			slog.Warn("job platform stopped answering; its boards wait for the next run", "platform", b.Platform, "board", b.Board, "error", r.Err)
		} else {
			logResult(r)
		}
		results = append(results, r)
	}
	if complete {
		origins, names := make([]string, len(boards)), make([]string, len(boards))
		for i, b := range boards {
			origins[i], names[i] = b.Platform, b.Board
		}
		if closed, err := im.store.CloseUnlisted(ctx, origins, names); err != nil {
			slog.Error("jobs of boards no longer listed could not be closed", "error", err)
		} else if closed > 0 {
			slog.Info("jobs of boards no longer listed closed", "closed", closed)
		}
	}
	if closed, err := im.store.CloseExpired(ctx, im.now()); err != nil {
		slog.Error("jobs past their deadline could not be closed", "error", err)
	} else if closed > 0 {
		slog.Info("jobs past their deadline closed", "closed", closed)
	}
	if closed, err := im.store.CloseStale(ctx, im.now().Add(-StaleAfter), slices.Sorted(maps.Keys(dated))); err != nil {
		slog.Error("jobs no list showed for long could not be closed", "error", err)
	} else if closed > 0 {
		slog.Info("jobs no list showed for long closed", "closed", closed, "after", StaleAfter)
	}
	im.checkLinks(ctx)
	im.snapshot(ctx)
	return results
}

// oldestFirst orders the boards by when a list last showed one of their jobs, the oldest and the never shown first, so
// the boards a paused platform skipped come first in the next run.
func (im *Importer) oldestFirst(ctx context.Context, boards []Board) {
	seen, err := im.store.LastSeen(ctx)
	if err != nil {
		slog.Error("when the boards were last read could not be read; they run in the listed order", "error", err)
		return
	}
	slices.SortStableFunc(boards, func(a, b Board) int {
		return seen[repositories.BoardKey{Platform: a.Platform, Board: a.Board}].Compare(seen[repositories.BoardKey{Platform: b.Platform, Board: b.Board}])
	})
}

// relabel puts the open imported jobs under the current title rules at the start of each run, so a rule fixed later
// reaches the jobs kept before without waiting for every board: a job the rules put in no domain closes, one whose field changed takes the new one. A public-sector post
// whose field only its announcement names keeps what the announcement gave it.
func (im *Importer) relabel(ctx context.Context) {
	open, err := im.store.OpenImported(ctx)
	if err != nil {
		slog.Error("imported jobs could not be read to label again", "error", err)
		return
	}
	changes := Relabels(open)
	if len(changes) == 0 {
		return
	}
	if closed, err := im.store.Relabel(ctx, changes); err != nil {
		slog.Error("imported jobs could not be labelled again", "error", err)
	} else {
		slog.Info("imported jobs labelled again under the current title rules", "changed", len(changes)-int(closed), "closed", closed)
	}
}

// Relabels are the changes the current title rules make to open imported jobs.
func Relabels(open []repositories.ImportedTitle) []repositories.Relabel {
	changes := []repositories.Relabel{}
	for _, job := range open {
		c, maybe := Classified(job.Origin, job.Title)
		if maybe || (slices.Equal(c.Domains, job.Domains) && slices.Equal(c.Areas, job.Areas)) {
			continue
		}
		changes = append(changes, repositories.Relabel{ID: job.ID, Domains: c.Domains, Areas: c.Areas})
	}
	return changes
}

// checkLinks opens the links of the jobs people added that were not checked within CheckEvery, at most CheckBatch,
// and closes the ones that are gone. A link that fails otherwise is recorded as checked, so it waits for the next
// round instead of holding up the others.
func (im *Importer) checkLinks(ctx context.Context) {
	checker, ok := im.lister.(Checker)
	if !ok {
		return
	}
	links, err := im.store.Unchecked(ctx, im.now().Add(-CheckEvery), CheckBatch)
	if err != nil {
		slog.Error("links of added jobs could not be listed", "error", err)
		return
	}
	closed := 0
	for i, link := range links {
		if i > 0 && !sleep(ctx, im.pause/4) {
			return
		}
		gone, err := checker.Gone(ctx, link.URL)
		if err != nil {
			slog.Warn("link of an added job could not be checked", "job_id", link.ID, "error", err)
		}
		if err := im.store.Checked(ctx, link.ID, gone); err != nil {
			slog.Error("check of an added job could not be recorded", "job_id", link.ID, "error", err)
			return
		}
		if gone {
			closed++
		}
	}
	if len(links) > 0 {
		slog.Info("links of added jobs checked", "checked", len(links), "closed", closed)
	}
}

func logResult(r Result) {
	b := r.Board
	if r.Err != nil {
		slog.Warn("job board import failed", "company", b.Company, "platform", b.Platform, "error", r.Err)
		return
	}
	slog.Info("job board imported", "company", b.Company, "listed", r.Listed, "kept", r.Kept, "new", r.New, "unread", r.Unread,
		"partial", r.Partial, "closed", r.Closed)
}

// board lists and imports one board. A dated platform's board reads back its whole window until a run of it completes.
func (im *Importer) board(ctx context.Context, b Board) Result {
	back := dated[b.Platform]
	lister, ok := im.lister.(Days)
	if back == 0 || !ok {
		l, err := im.List(ctx, b)
		if err != nil {
			return Result{Board: b, Err: err}
		}
		return im.imports(ctx, l)
	}
	done, err := im.store.Backfilled(ctx, b.Platform, b.Board)
	if err != nil {
		return Result{Board: b, Err: err}
	}
	days := back
	if done {
		days = fetch.PosturiRecent
	}
	postings, complete, err := lister.ListDays(ctx, b.Platform, b.Board, Romania, days)
	if err != nil {
		return Result{Board: b, Err: err}
	}
	r := im.imports(ctx, Listing{Board: b, Postings: postings, Complete: complete})
	if !done && r.Err == nil && !r.Partial {
		r.Err = im.store.MarkBackfilled(ctx, b.Platform, b.Board, im.now())
	}
	return r
}

// imports keeps a board's listed jobs. The description of a job whose list has none is read only for the jobs the
// list already shows as wanted, and not again within Refresh; a job whose description could not be read is still
// listed, so it stays open. A job the list shows cancelled, or whose page says it closed (fetch.ErrClosed), closes. A
// board that lists no jobs, whose list was cut short or whose platform paused (fetch.ErrPaused) closes nothing else:
// the jobs missing from its answer may still be open; a dated platform's board never closes the jobs it missed.
// A job is matched by its id or, where the list knows only its link, its URL.
func (im *Importer) imports(ctx context.Context, l Listing) Result {
	b, postings := l.Board, l.Postings
	r := Result{Board: b, Partial: !l.Complete, Listed: len(postings)}
	seen := im.now().UTC()
	fresh, err := im.store.Fresh(ctx, b.Platform, b.Board, seen.Add(-Refresh))
	if err != nil {
		r.Err = err
		return r
	}
	described, unchanged := 0, 0
	var paused error
	var passed map[string]string
	listed, ended := []string{}, []string{}
	for _, posting := range postings {
		if posting.Closed {
			ended = append(ended, keys(b, posting)...)
			continue
		}
		maybe, ok := wanted(b, posting)
		if !ok {
			continue
		}
		reread, listing, before := posting.NeedsDescribe(), "", keys(b, posting)
		if maybe {
			listing = listingOf(posting)
		}
		if reread {
			if slices.ContainsFunc(before, func(key string) bool { return fresh[key] }) {
				listed = append(listed, before...)
				unchanged++
				continue
			}
			if maybe && passed == nil {
				if passed, err = im.store.Passed(ctx, b.Platform, b.Board, seen.Add(-repositories.PassedFor)); err != nil {
					r.Err = err
					return r
				}
			}
			if maybe && slices.ContainsFunc(before, func(key string) bool { return passed[key] == listing }) {
				continue
			}
			if described > 0 && !sleep(ctx, im.pause/4) {
				r.Err = ctx.Err()
				return r
			}
			described++
		}
		if err := im.lister.Describe(ctx, &posting); errors.Is(err, fetch.ErrClosed) {
			ended = append(ended, keys(b, posting)...)
			continue
		} else if errors.Is(err, fetch.ErrPaused) {
			paused = err
			break
		} else if err != nil {
			r.Unread++
			listed = append(listed, keys(b, posting)...)
			continue
		}
		if announcer, can := im.lister.(Announcer); public[b.Platform] && can {
			if err := announcer.Announce(ctx, &posting); errors.Is(err, fetch.ErrPaused) {
				paused = err
				break
			}
		}
		job, ok := Job(b, posting)
		if !ok {
			if maybe {
				passedKeys := slices.Compact(slices.Sorted(slices.Values(append(before, keys(b, posting)...))))
				if err := im.store.Pass(ctx, b.Platform, b.Board, passedKeys, listing, seen); err != nil {
					slog.Warn("a public-sector job passed over could not be kept", "board", b.Board, "error", err)
				}
			}
			continue
		}
		job.Reread = reread
		result, err := im.store.Import(ctx, job, seen)
		if err != nil {
			r.Err = err
			return r
		}
		r.Kept++
		switch result {
		case repositories.Created:
			r.New++
		case repositories.Unchanged:
			listed = append(listed, keys(b, posting)...)
		}
	}
	if len(listed) > 0 {
		if r.Err = im.store.Seen(ctx, b.Platform, b.Board, listed, seen); r.Err != nil {
			return r
		}
		r.Kept += unchanged
	}
	if len(ended) > 0 {
		if r.Closed, r.Err = im.store.CloseJobs(ctx, b.Platform, b.Board, ended); r.Err != nil {
			return r
		}
	}
	if paused != nil {
		r.Partial, r.Err = true, paused
		return r
	}
	if r.Listed > 0 && !r.Partial && dated[b.Platform] == 0 {
		var closed int64
		closed, r.Err = im.store.Close(ctx, b.Platform, b.Board, seen)
		r.Closed += closed
	}
	return r
}

// keys are the keys a listed job is matched by: its id, and on a dated platform its URL too, since an id read from the
// job's page replaces the one its list gave.
func keys(b Board, p fetch.Posting) []string {
	if dated[b.Platform] > 0 && p.URL != "" {
		return []string{p.ID, p.URL}
	}
	return []string{p.ID}
}

// public are the platforms whose titles are public-sector posts (extract.Public): a function and its department.
var public = map[string]bool{"posturi-gov": true, "bnr": true}

// romanian are the other platforms whose titles are in Romanian (extract.ClassifyRomanian).
var romanian = map[string]bool{"anofm": true}

// Classified is what a board's job title says under the current rules; maybe is a public-sector post whose field only
// its announcement names.
func Classified(platform, title string) (c extract.Classification, maybe bool) {
	switch {
	case public[platform]:
		post := extract.Public(title)
		return post.Classification, post.Maybe
	case romanian[platform]:
		return extract.ClassifyRomanian(title), false
	}
	return extract.Classify(title), false
}

// wanted reports whether a listed job may be kept, before its description is
// read: its title names a domain, or it is a public-sector maybe whose
// announcement decides, and it is in Romania or the platform kept the list to
// Romania.
func wanted(b Board, p fetch.Posting) (maybe, ok bool) {
	c, maybe := Classified(b.Platform, p.Page.Title)
	ok = maybe || len(c.Domains) > 0
	_, country := extract.Place(strings.Join(append(slices.Clone(p.Places), p.Page.Location, p.Page.City), " · "))
	return maybe, ok && (p.InCountry || country == "Romania" || extract.IsRomania(p.Page.Country))
}

// Job turns a posting into the job to keep, or reports false when the job is
// not based in Romania or its title names none of the domains. A public-sector
// post shows its kept posts and department as its title and its grade as its
// level; a maybe is in the domains its announcement names (Page.Announcement,
// else the page's text). The ad is read from the longer of the announcement and
// the page's text.
func Job(b Board, p fetch.Posting) (models.ImportedJob, bool) {
	where := strings.Join(append(slices.Clone(p.Places), p.Page.Location, p.Page.City), " · ")
	city, country := extract.Place(where)
	city = extract.FirstOf(extract.Locality(where), city)
	if country == "" && (p.InCountry || extract.IsRomania(p.Page.Country)) {
		country = "Romania"
	}
	c, _ := Classified(b.Platform, p.Page.Title)
	title := p.Page.Title
	if public[b.Platform] {
		post := extract.Public(p.Page.Title).Announced(extract.FirstOf(p.Page.Announcement, p.Page.Text))
		c, title = post.Classification, post.Title
	}
	if country != "Romania" || len(c.Domains) == 0 || p.ID == "" {
		return models.ImportedJob{}, false
	}
	ad := p.Page.Text
	if len(p.Page.Announcement) > len(ad) {
		ad = p.Page.Announcement
	}
	read := extract.Read(ad, extract.Hints{Title: title, Company: b.Company})
	level := extract.FirstOf(read.Level, p.Page.Level)
	if public[b.Platform] {
		level = extract.FirstOf(p.Page.Level, read.Level)
	}
	return models.ImportedJob{
		JobInput: models.JobInput{
			Title: read.Title, Company: extract.FirstOf(p.Employer, b.Company), City: city, Country: country,
			WorkMode: extract.FirstOf(p.Page.WorkMode, extract.WorkMode(where+" "+p.Page.Title), read.WorkMode),
			Level:    level, YearsRequired: read.YearsRequired, MustHave: read.MustHave, NiceToHave: read.NiceToHave,
			Responsibilities: read.Responsibilities, Qualifications: read.Qualifications, Bonuses: read.Bonuses, About: read.About,
			AboutCompany: read.AboutCompany, Perks: read.Perks, URL: p.URL, Source: "import", ReadFrom: p.Page.ReadFrom,
		},
		Areas: c.Areas, Domains: c.Domains, Origin: b.Platform, ExternalID: p.ID, FormerID: p.FormerID, Board: b.Board,
		PostedAt: p.PostedAt, ClosesAt: p.Page.ClosesAt, AdHash: AdHash(ad),
	}, true
}

// AdHash is the digest of an ad's text the store compares to tell a changed ad.
func AdHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// PgLock is a Postgres advisory lock, held on one pooled connection.
func PgLock(pool *pgxpool.Pool) Lock {
	const key = 0x686f706c79 // "hoply"
	return func(ctx context.Context) (func(), bool, error) {
		conn, err := pool.Acquire(ctx)
		if err != nil {
			return nil, false, err
		}
		var ok bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&ok); err != nil || !ok {
			conn.Release()
			return nil, false, err
		}
		return func() {
			if _, err := conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", key); err != nil {
				// Closing the session releases its locks.
				_ = conn.Conn().Close(context.Background())
			}
			conn.Release()
		}, true, nil
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
