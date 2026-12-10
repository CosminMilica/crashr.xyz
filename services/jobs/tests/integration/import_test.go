package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"jobs/internal/app"
	"jobs/internal/config"
	"jobs/internal/data/repositories"
	"jobs/internal/identity"
	"jobs/internal/importer"
	"jobs/internal/models"
	"jobs/tests/testutil"
)

func importedJob(id, title string) models.ImportedJob {
	posted := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	return models.ImportedJob{
		JobInput: models.JobInput{Title: title, Company: "Northwind", City: "Iași", Country: "Romania", WorkMode: "hybrid",
			MustHave: []string{"Kubernetes"}, URL: "https://example.com/" + id, ReadFrom: "ats_api",
			Qualifications: []string{"3+ years running Kubernetes"}, Bonuses: []string{"Terraform"}, AboutCompany: "We build payments.",
			Perks: []string{"Learning budget"}, About: strings.Repeat("Payments for shops. ", 30),
			Responsibilities: []string{"Run clusters", "Write Terraform", "Mind the alerts", "Mentor"}},
		Areas: []string{"DevOps"}, Origin: "greenhouse", ExternalID: id, Board: "northwind", PostedAt: &posted,
	}
}

func TestImportedJobsAgainstPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgJobRepository(pool)
	me := identity.New(uuid.New(), uuid.NewString())
	first := time.Now().Add(-time.Hour)

	for _, job := range []models.ImportedJob{importedJob("1", "DevOps Engineer"), importedJob("2", "SRE")} {
		if created, err := repo.Import(ctx, job, first); err != nil || !created {
			t.Fatalf("a new job: %v %v", created, err)
		}
	}
	jobs, err := repo.List(ctx, me, models.JobFilter{Areas: []string{"devops"}})
	if err != nil || len(jobs) != 2 || jobs[0].Source != "import" || jobs[0].Origin != "greenhouse" || jobs[0].PostedAt == nil ||
		jobs[0].ClosedAt != nil || jobs[0].AddedByMe {
		t.Fatalf("imported jobs are listed for everyone: %+v %v", jobs, err)
	}
	card := jobs[slices.IndexFunc(jobs, func(j models.JobCard) bool { return j.Title == "DevOps Engineer" })]
	if len([]rune(card.About)) != models.CardAbout || len(card.Responsibilities) != models.CardResponsibilities {
		t.Fatalf("the list holds a card, not the whole ad: %+v", card)
	}
	devops, err := repo.Get(ctx, me, card.ID)
	if err != nil || len(devops.Responsibilities) != 4 || !slices.Equal(devops.Qualifications, []string{"3+ years running Kubernetes"}) || !slices.Equal(devops.Bonuses, []string{"Terraform"}) ||
		devops.AboutCompany != "We build payments." || !slices.Equal(devops.Perks, []string{"Learning budget"}) {
		t.Fatalf("the ad's own lines are kept: %+v", devops)
	}
	if set, err := repo.SetRequirements(ctx, me, devops.ID, models.RequirementsInput{MustHave: []string{"Terraform"}}); err != nil || set == nil {
		t.Fatalf("an imported job's analysis is kept on the job: %+v %v", set, err)
	}

	second := time.Now()
	changed := importedJob("1", "Senior DevOps Engineer")
	changed.PostedAt = nil
	if created, err := repo.Import(ctx, changed, second); err != nil || created {
		t.Fatalf("a known job is updated: %v %v", created, err)
	}
	updated, _ := repo.Get(ctx, me, devops.ID)
	if updated.Title != "Senior DevOps Engineer" || !slices.Equal(updated.MustHave, []string{"Terraform"}) || updated.RequirementsFrom != "analysis" || updated.PostedAt == nil {
		t.Fatalf("the update keeps the analysis and the posting date: %+v", updated)
	}

	if closed, err := repo.Close(ctx, "greenhouse", "northwind", second); err != nil || closed != 1 {
		t.Fatalf("the job the board stopped listing closes: %d %v", closed, err)
	}
	open, _ := repo.List(ctx, me, models.JobFilter{})
	if len(open) != 1 || open[0].Title != "Senior DevOps Engineer" {
		t.Fatalf("closed jobs leave the list: %q", titles(open))
	}
	all, _ := repo.List(ctx, me, models.JobFilter{IDs: []uuid.UUID{devops.ID, jobs[0].ID, jobs[1].ID}})
	if len(all) != 2 || !slices.ContainsFunc(all, func(j models.JobCard) bool { return j.ClosedAt != nil }) {
		t.Fatalf("asked by id, closed jobs are still there: %+v", all)
	}
	if limited, _ := repo.List(ctx, me, models.JobFilter{IDs: []uuid.UUID{jobs[0].ID, jobs[1].ID}, Limit: 1}); len(limited) != 1 {
		t.Fatalf("limit: %q", titles(limited))
	}
	reopened := importedJob("2", "SRE")
	if created, err := repo.Import(ctx, reopened, time.Now()); err != nil || created {
		t.Fatalf("a job listed again: %v %v", created, err)
	}
	if open, _ := repo.List(ctx, me, models.JobFilter{}); len(open) != 2 {
		t.Fatalf("a job listed again opens again: %q", titles(open))
	}

	samePath := importedJob("2", "Another company's SRE")
	samePath.Board = "another"
	if created, err := repo.Import(ctx, samePath, time.Now()); err != nil || !created {
		t.Fatalf("the same job id on another company's board is another job: %v %v", created, err)
	}
	if closed, err := repo.Close(ctx, "greenhouse", "another", time.Now().Add(time.Minute)); err != nil || closed != 1 {
		t.Fatalf("closing one board leaves the other's job open: %d %v", closed, err)
	}
	other := importedJob("9", "Data Engineer")
	other.Origin, other.Board = "lever", "elsewhere"
	if _, err := repo.Import(ctx, other, time.Now()); err != nil {
		t.Fatal(err)
	}
	fromBoards, err := repo.List(ctx, me, models.JobFilter{Platforms: []string{"lever", "greenhouse"}, Boards: []string{"elsewhere", "another"}})
	if err != nil || !slices.Equal(titles(fromBoards), []string{"Data Engineer"}) {
		t.Fatalf("the jobs of these boards only, pair by pair: %q %v", titles(fromBoards), err)
	}
	if none, err := repo.List(ctx, me, models.JobFilter{Platforms: []string{}, Boards: []string{}}); err != nil || len(none) != 0 {
		t.Fatalf("no boards keep no jobs: %q %v", titles(none), err)
	}
	followedMeanwhile := importedJob("10", "Platform Engineer")
	followedMeanwhile.Origin, followedMeanwhile.Board = "ashby", "followed"
	if _, err := repo.Import(ctx, followedMeanwhile, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repositories.NewPgBoardRepository(pool).Follow(ctx, models.Board{Company: "F", Platform: "ashby", Board: "followed"}, me.TenantID, 20); err != nil {
		t.Fatal(err)
	}
	if closed, err := repo.CloseUnlisted(ctx, []string{"greenhouse"}, []string{"northwind"}); err != nil || closed != 1 {
		t.Fatalf("the jobs of a board no longer listed close, a board followed since the run began stays: %d %v", closed, err)
	}
	if open, _ := repo.List(ctx, me, models.JobFilter{}); !slices.ContainsFunc(open, func(j models.JobCard) bool { return j.Title == "Platform Engineer" }) {
		t.Fatalf("a followed board's jobs stay open: %q", titles(open))
	}
	if _, err := pool.Exec(ctx, "UPDATE jobs SET closed_at = now() WHERE board = 'followed'"); err != nil {
		t.Fatal(err)
	}
	if open, _ := repo.List(ctx, me, models.JobFilter{}); len(open) != 2 || slices.ContainsFunc(open, func(j models.JobCard) bool { return j.Title == "Data Engineer" }) {
		t.Fatalf("open after closing the unlisted: %q", titles(open))
	}

	fresh, err := repo.Fresh(ctx, "greenhouse", "northwind", time.Now().Add(-time.Hour))
	if err != nil || !fresh["1"] || !fresh["2"] || !fresh["https://example.com/1"] || len(fresh) != 4 {
		t.Fatalf("the jobs read in the last hour, by id and link: %v %v", fresh, err)
	}
	if stale, _ := repo.Fresh(ctx, "greenhouse", "northwind", time.Now().Add(time.Hour)); len(stale) != 0 {
		t.Fatalf("none read after now: %v", stale)
	}
	later := time.Now().Add(2 * time.Hour)
	if err := repo.Seen(ctx, "greenhouse", "northwind", []string{"1"}, later); err != nil {
		t.Fatal(err)
	}
	seen, err := repo.LastSeen(ctx)
	if err != nil || !seen[repositories.BoardKey{Platform: "greenhouse", Board: "northwind"}].Equal(later.Truncate(time.Microsecond)) ||
		seen[repositories.BoardKey{Platform: "lever", Board: "elsewhere"}].IsZero() {
		t.Fatalf("when a list last showed each board's jobs: %v %v", seen, err)
	}
	if closed, err := repo.Close(ctx, "greenhouse", "northwind", later); err != nil || closed != 1 {
		t.Fatalf("a job marked seen stays open, the other closes: %d %v", closed, err)
	}
	if _, err := repo.Import(ctx, models.ImportedJob{JobInput: models.JobInput{Title: "No key"}}, time.Now()); err == nil {
		t.Fatal("an imported job needs its origin, id and board")
	}
}

func TestAChangedAdDropsTheAnalysisAgainstPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgJobRepository(pool)
	me := identity.New(uuid.New(), uuid.NewString())
	job := importedJob("1", "DevOps Engineer")
	job.AdHash = importer.AdHash("Run clusters.")
	if _, err := repo.Import(ctx, job, time.Now()); err != nil {
		t.Fatal(err)
	}
	listed, _ := repo.List(ctx, me, models.JobFilter{})
	analysed := func() {
		t.Helper()
		if set, err := repo.SetRequirements(ctx, me, listed[0].ID, models.RequirementsInput{MustHave: []string{"Terraform"}}); err != nil || set.RequirementsFrom != "analysis" {
			t.Fatalf("analysis: %+v %v", set, err)
		}
	}
	analysed()
	if _, err := repo.Import(ctx, job, time.Now()); err != nil {
		t.Fatal(err)
	}
	if same, _ := repo.Get(ctx, me, listed[0].ID); same.RequirementsFrom != "analysis" || !slices.Equal(same.MustHave, []string{"Terraform"}) {
		t.Fatalf("the same ad keeps the analysis: %+v", same)
	}
	job.AdHash = importer.AdHash("Run clusters and write Go.")
	if _, err := repo.Import(ctx, job, time.Now()); err != nil {
		t.Fatal(err)
	}
	if changed, _ := repo.Get(ctx, me, listed[0].ID); changed.RequirementsFrom != "rules" || !slices.Equal(changed.MustHave, []string{"Kubernetes"}) {
		t.Fatalf("a changed ad drops the analysis: %+v", changed)
	}
	analysed()
	if _, err := pool.Exec(ctx, "UPDATE jobs SET ad_hash = NULL"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Import(ctx, job, time.Now()); err != nil {
		t.Fatal(err)
	}
	if before, _ := repo.Get(ctx, me, listed[0].ID); before.RequirementsFrom != "analysis" {
		t.Fatalf("an ad read before its digest was kept keeps the analysis: %+v", before)
	}
}

func TestImportLockAgainstPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	lock := importer.PgLock(pool)
	unlock, ok, err := lock(ctx)
	if err != nil || !ok {
		t.Fatalf("lock: %v %v", ok, err)
	}
	if _, ok, err := lock(ctx); err != nil || ok {
		t.Fatalf("a second importer waits for the next run: %v %v", ok, err)
	}
	unlock()
	again, ok, err := lock(ctx)
	if err != nil || !ok {
		t.Fatalf("free again: %v %v", ok, err)
	}
	again()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, ok, err := lock(cancelled); err == nil || ok {
		t.Fatalf("no lock without a connection: %v %v", ok, err)
	}
}

func TestFollowedBoardsAgainstPostgres(t *testing.T) {
	handler, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgBoardRepository(pool)
	if boards, err := repo.Followed(ctx); err != nil || len(boards) != 0 {
		t.Fatalf("none followed yet: %v %v", boards, err)
	}
	me, other := uuid.New(), uuid.New()
	if found, err := repo.Find(ctx, "lever", "northwind"); err != nil || found != nil {
		t.Fatalf("not followed yet: %+v %v", found, err)
	}
	first, created, err := repo.Follow(ctx, models.Board{Company: "Northwind", Platform: "lever", Board: "northwind"}, me, 20)
	if err != nil || !created || first.FollowedAt == nil || first.Company != "Northwind" {
		t.Fatalf("follow: %+v %v %v", first, created, err)
	}
	again, created, err := repo.Follow(ctx, models.Board{Company: "Renamed", Platform: "lever", Board: "northwind"}, other, 20)
	if err != nil || created || again.Company != "Northwind" || !again.FollowedAt.Equal(*first.FollowedAt) {
		t.Fatalf("a board followed again stays as it was: %+v %v %v", again, created, err)
	}
	if boards, _ := repo.Followed(ctx); len(boards) != 1 {
		t.Fatalf("followed: %+v", boards)
	}
	if found, err := repo.Find(ctx, "lever", "northwind"); err != nil || found == nil || found.Company != "Northwind" {
		t.Fatalf("find: %+v %v", found, err)
	}
	if _, _, err := repo.Follow(ctx, models.Board{Company: "Contoso", Platform: "lever", Board: "contoso"}, me, 20); err != nil {
		t.Fatal(err)
	}
	if mine, err := repo.FollowedBy(ctx, me); err != nil || mine != 2 {
		t.Fatalf("the boards I followed first: %d %v", mine, err)
	}
	if theirs, err := repo.FollowedBy(ctx, other); err != nil || theirs != 0 {
		t.Fatalf("following a board someone followed first does not count: %d %v", theirs, err)
	}
	if _, _, err := repo.Follow(ctx, models.Board{Company: "Fabrikam", Platform: "lever", Board: "fabrikam"}, me, 2); !errors.Is(err, repositories.ErrFollowLimit) {
		t.Fatalf("a new board past the limit is refused: %v", err)
	}
	if kept, created, err := repo.Follow(ctx, models.Board{Company: "Northwind", Platform: "lever", Board: "northwind"}, me, 2); err != nil || created || kept.Company != "Northwind" {
		t.Fatalf("a board followed already is returned past the limit: %+v %v %v", kept, created, err)
	}
	racers, errs := uuid.New(), make(chan error, 6)
	for i := range 6 {
		go func() {
			_, _, err := repo.Follow(ctx, models.Board{Company: "Race", Platform: "lever", Board: fmt.Sprintf("race-%d", i)}, racers, 3)
			errs <- err
		}()
	}
	refused := 0
	for range 6 {
		if err := <-errs; errors.Is(err, repositories.ErrFollowLimit) {
			refused++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if mine, err := repo.FollowedBy(ctx, racers); err != nil || mine != 3 || refused != 3 {
		t.Fatalf("follows at once stop at the limit: %d followed, %d refused, %v", mine, refused, err)
	}

	status, body := testutil.Do(t, handler, http.MethodPost, "/api/v1/boards", map[string]any{"url": "https://jobs.ashbyhq.com/linear/1", "company": "Linear"})
	if status != http.StatusCreated || body["board"] != "linear" {
		t.Fatalf("follow through the API: %d %v", status, body)
	}
	if status, body := testutil.Do(t, handler, http.MethodGet, "/api/v1/boards/of?url=https://jobs.ashbyhq.com/linear/2", nil); status != http.StatusOK || body["imported"] != true {
		t.Fatalf("of: %d %v", status, body)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := repo.Followed(cancelled); err == nil {
		t.Fatal("a cancelled read fails")
	}
	if _, _, err := repo.Follow(cancelled, models.Board{Company: "X", Platform: "lever", Board: "x"}, me, 20); err == nil {
		t.Fatal("a cancelled follow fails")
	}
	if _, err := repo.Find(cancelled, "lever", "x"); err == nil {
		t.Fatal("a cancelled find fails")
	}
	if _, err := repo.FollowedBy(cancelled, me); err == nil {
		t.Fatal("a cancelled count fails")
	}
}

func TestBuildStartsTheImporterOnlyWhenAsked(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	cfg := config.Defaults()
	t.Setenv("JOBS_IMPORT", "")
	if service, err := app.Build(&cfg, pool); err != nil || service.Importer != nil || service.Handler == nil {
		t.Fatalf("off: %+v %v", service, err)
	}
	t.Setenv("JOBS_IMPORT", "on")
	service, err := app.Build(&cfg, pool)
	if err != nil || service.Importer == nil || service.Interval != importer.Interval || len(service.Importer.Listed()) == 0 {
		t.Fatalf("on: %+v %v", service, err)
	}
	t.Setenv("JOBS_IMPORT_INTERVAL", "soon")
	if _, err := app.Build(&cfg, pool); err == nil {
		t.Fatal("a bad interval fails")
	}
}

func TestPosturiJobsCloseByDeadlineAgainstPostgres(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgJobRepository(pool)
	me := identity.New(uuid.New(), uuid.NewString())
	posturi := func(id, slug string) models.ImportedJob {
		job := importedJob(id, "Contabil")
		job.Origin, job.Board, job.URL = "posturi-gov", "iasi", "https://posturi.gov.ro/joburi/"+slug+"/"
		return job
	}

	legacy := posturi("contabil-sef", "contabil-sef")
	if _, err := repo.Import(ctx, legacy, time.Now()); err != nil {
		t.Fatal(err)
	}
	listed, _ := repo.List(ctx, me, models.JobFilter{})
	if set, err := repo.SetRequirements(ctx, me, listed[0].ID, models.RequirementsInput{MustHave: []string{"SAP"}}); err != nil || set == nil {
		t.Fatal(err)
	}
	fresh, err := repo.Fresh(ctx, "posturi-gov", "iasi", time.Now().Add(-time.Hour))
	if err != nil || !fresh["contabil-sef"] || !fresh["https://posturi.gov.ro/joburi/contabil-sef/"] {
		t.Fatalf("a job is fresh by its id and its link: %v %v", fresh, err)
	}

	closes := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	rekeyed := posturi("59648", "contabil-sef")
	rekeyed.FormerID, rekeyed.ClosesAt = "contabil-sef", &closes
	if created, err := repo.Import(ctx, rekeyed, time.Now()); err != nil || created {
		t.Fatalf("the job kept under its slug moves to its post id: %v %v", created, err)
	}
	moved, _ := repo.Get(ctx, me, listed[0].ID)
	if moved.ClosesAt == nil || !moved.ClosesAt.Equal(closes) || moved.RequirementsFrom != "analysis" {
		t.Fatalf("the same job, with its deadline and its analysis: %+v", moved)
	}
	if cards, _ := repo.List(ctx, me, models.JobFilter{}); len(cards) != 1 || cards[0].ClosesAt == nil {
		t.Fatalf("one card, with closes_at: %+v", cards)
	}
	if _, err := repo.Import(ctx, rekeyed, time.Now()); err != nil {
		t.Fatal(err)
	}
	again := posturi("contabil-sef", "contabil-sef")
	if created, err := repo.Import(ctx, again, time.Now()); err != nil || !created {
		t.Fatalf("a slug no job holds any more is another job: %v %v", created, err)
	}
	clash := posturi("59648", "contabil-sef")
	clash.FormerID = "contabil-sef"
	if created, err := repo.Import(ctx, clash, time.Now()); err != nil || created {
		t.Fatalf("a post id a job holds already is not taken twice: %v %v", created, err)
	}

	past := time.Now().Add(-time.Minute)
	expired := posturi("59700", "economist")
	expired.ClosesAt = &past
	if _, err := repo.Import(ctx, expired, time.Now()); err != nil {
		t.Fatal(err)
	}
	if closed, err := repo.CloseExpired(ctx, time.Now()); err != nil || closed != 1 {
		t.Fatalf("only the job past its deadline closes: %d %v", closed, err)
	}
	if err := repo.Seen(ctx, "posturi-gov", "iasi", []string{"https://posturi.gov.ro/joburi/economist/"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if closed, err := repo.CloseJobs(ctx, "posturi-gov", "iasi", []string{"59648", "https://posturi.gov.ro/joburi/contabil-sef/", "other"}); err != nil || closed != 2 {
		t.Fatalf("jobs close by id or link: %d %v", closed, err)
	}
	if open, _ := repo.List(ctx, me, models.JobFilter{}); len(open) != 0 {
		t.Fatalf("all closed: %q", titles(open))
	}

	if done, err := repo.Backfilled(ctx, "posturi-gov", "iasi"); err != nil || done {
		t.Fatalf("not backfilled yet: %v %v", done, err)
	}
	for range 2 {
		if err := repo.MarkBackfilled(ctx, "posturi-gov", "iasi", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if done, err := repo.Backfilled(ctx, "posturi-gov", "iasi"); err != nil || !done {
		t.Fatalf("backfilled: %v %v", done, err)
	}
	if done, _ := repo.Backfilled(ctx, "posturi-gov", "cluj"); done {
		t.Fatal("another county is not")
	}
}
