package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"cv/internal/data/repositories"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/migrations"
	"cv/tests/testutil"
)

func bankStory(title string) models.Story {
	return models.Story{Title: title, Owner: "E1", About: "experience:r1", From: "DevOps Engineer at Verde Cloud", Situation: "S", Task: "T",
		Action: "A", Result: "R", Reflection: "F", Topics: []string{"delivery"}, Facts: []string{"E1.B1"},
		Sources: map[string]string{"E1.B1": "Built and maintained deployment pipelines for internal services."}}
}

func TestStoryBanksAndRefusedClaimsAreKeptPerPersonAndLanguage(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	me, other := identity.New(uuid.New(), uuid.NewString()), identity.New(uuid.New(), uuid.NewString())
	if bank, err := repo.StoryBank(ctx, me, "en"); err != nil || bank != nil {
		t.Fatalf("none yet: %+v %v", bank, err)
	}
	writing, err := repo.StartStoryBank(ctx, me, "en")
	if err != nil || writing.Status != models.InterviewWriting || writing.Language != "en" || len(writing.Stories) != 0 || writing.UpdatedAt == nil {
		t.Fatalf("writing: %+v %v", writing, err)
	}
	if err := repo.FinishStoryBank(ctx, me, models.StoryBank{Language: "en", Status: models.InterviewReady,
		Stories: []models.Story{bankStory("Pipelines"), bankStory("Backups"), {Title: "Lab", Situation: "S", Task: "T", Action: "A", Result: "R"}}}); err != nil {
		t.Fatal(err)
	}
	bank, err := repo.StoryBank(ctx, me, "en")
	if err != nil || bank.Status != models.InterviewReady || len(bank.Stories) != 3 {
		t.Fatalf("ready: %+v %v", bank, err)
	}
	first := bank.Stories[0]
	if first.Title != "Pipelines" || first.Owner != "E1" || first.About != "experience:r1" || first.From != "DevOps Engineer at Verde Cloud" ||
		first.Reflection != "F" || first.Topics[0] != "delivery" || first.Facts[0] != "E1.B1" || first.Sources["E1.B1"] == "" ||
		first.Status != models.StoryOK || first.EditedAt != nil || bank.Stories[2].Title != "Lab" || len(bank.Stories[2].Topics) != 0 {
		t.Fatalf("stories: %+v", bank.Stories)
	}
	if err := repo.FinishStoryBank(ctx, me, models.StoryBank{Language: "en", Status: models.InterviewFailed, Reason: "claude_failed"}); err != nil {
		t.Fatal(err)
	}
	if again, _ := repo.StoryBank(ctx, me, "en"); again.Status != models.InterviewReady {
		t.Fatalf("only a bank being written is finished: %+v", again)
	}

	edited, err := repo.EditStory(ctx, me, bank.Stories[1].ID, models.StoryEdit{Title: "Mine", Situation: "S2", Task: "T2", Action: "A2", Result: "R2", Reflection: "F2"})
	if err != nil || edited.Title != "Mine" || edited.Reflection != "F2" || edited.EditedAt == nil || edited.Status != models.StoryOK || edited.Facts[0] != "E1.B1" {
		t.Fatalf("edited: %+v %v", edited, err)
	}
	if err := repo.RewriteStories(ctx, me, []uuid.UUID{bank.Stories[0].ID, bank.Stories[1].ID}); err != nil {
		t.Fatal(err)
	}
	if err := repo.RewriteStories(ctx, me, nil); err != nil {
		t.Fatal(err)
	}
	marked, _ := repo.StoryBank(ctx, me, "en")
	if marked.Stories[0].Status != models.StoryRewrite || marked.Stories[1].Status != models.StoryOK {
		t.Fatalf("an unedited story is marked to write again, an edited one is not: %+v", marked.Stories)
	}

	if _, err := repo.StartStoryBank(ctx, me, "en"); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishStoryBank(ctx, me, models.StoryBank{Language: "en", Status: models.InterviewReady, Stories: []models.Story{bankStory("New")}}); err != nil {
		t.Fatal(err)
	}
	rewritten, _ := repo.StoryBank(ctx, me, "en")
	if len(rewritten.Stories) != 2 || rewritten.Stories[0].Title != "Mine" || rewritten.Stories[1].Title != "New" {
		t.Fatalf("writing again keeps the edited stories and replaces the others: %+v", rewritten.Stories)
	}
	until := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)
	if _, err := repo.StartStoryBank(ctx, me, "ro"); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishStoryBank(ctx, me, models.StoryBank{Language: "ro", Status: models.InterviewFailed, Reason: "usage_limit", LimitUntil: &until}); err != nil {
		t.Fatal(err)
	}
	if failed, _ := repo.StoryBank(ctx, me, "ro"); failed.Reason != "usage_limit" || !failed.LimitUntil.Equal(until) || len(failed.Stories) != 0 {
		t.Fatalf("one bank per language: %+v", failed)
	}

	if bank, err := repo.StoryBank(ctx, other, "en"); err != nil || bank != nil {
		t.Fatalf("another person's bank: %+v %v", bank, err)
	}
	if story, err := repo.EditStory(ctx, other, rewritten.Stories[0].ID, models.StoryEdit{Title: "Theirs"}); err != nil || story != nil {
		t.Fatalf("another person cannot edit it: %+v %v", story, err)
	}
	if removed, err := repo.DeleteStory(ctx, other, rewritten.Stories[0].ID); err != nil || removed {
		t.Fatalf("another person cannot delete it: %v %v", removed, err)
	}
	if removed, err := repo.DeleteStory(ctx, me, rewritten.Stories[0].ID); err != nil || !removed {
		t.Fatalf("delete: %v %v", removed, err)
	}

	if claims, err := repo.RefusedClaims(ctx, me); err != nil || len(claims) != 0 {
		t.Fatalf("no claims: %v %v", claims, err)
	}
	claim, err := repo.RefuseClaim(ctx, me, "I led a team of 20.")
	if err != nil || claim.Text != "I led a team of 20." || claim.CreatedAt.IsZero() {
		t.Fatalf("refused: %+v %v", claim, err)
	}
	if same, err := repo.RefuseClaim(ctx, me, "I LED A TEAM OF 20."); err != nil || same.ID != claim.ID || same.Text != claim.Text {
		t.Fatalf("the same claim is kept once: %+v %v", same, err)
	}
	if theirs, err := repo.RefuseClaim(ctx, other, "I led a team of 20."); err != nil || theirs.ID == claim.ID {
		t.Fatalf("each person refuses their own: %+v %v", theirs, err)
	}
	second, _ := repo.RefuseClaim(ctx, me, "I wrote Terraform modules.")
	if claims, err := repo.RefusedClaims(ctx, me); err != nil || len(claims) != 2 || claims[0].ID != claim.ID || claims[1].ID != second.ID {
		t.Fatalf("list: %+v %v", claims, err)
	}

	cv := newCv(t, repo, me)
	queue := repositories.NewPgCvRepository(pool)
	task, err := queue.Claim(ctx)
	if err != nil || task.ID != cv.ID || len(task.Refused) != 2 || task.Refused[0] != "I led a team of 20." {
		t.Fatalf("the worker writes the CV with the person's refused claims: %+v %v", task, err)
	}
	source, err := repo.Source(ctx, me, cv.ID)
	if err != nil || len(source.Refused) != 2 {
		t.Fatalf("a letter is written with them: %+v %v", source, err)
	}

	if removed, err := repo.DeleteRefusedClaim(ctx, other, claim.ID); err != nil || removed {
		t.Fatalf("another person cannot take it back: %v %v", removed, err)
	}
	if removed, err := repo.DeleteRefusedClaim(ctx, me, claim.ID); err != nil || !removed {
		t.Fatalf("delete claim: %v %v", removed, err)
	}
	pool.Close()
	for _, call := range []func() error{
		func() error { _, err := repo.StoryBank(ctx, me, "en"); return err },
		func() error { _, err := repo.StartStoryBank(ctx, me, "en"); return err },
		func() error { _, err := repo.EditStory(ctx, me, uuid.New(), models.StoryEdit{}); return err },
		func() error { _, err := repo.RefusedClaims(ctx, me); return err },
		func() error { _, err := repo.RefuseClaim(ctx, me, "x"); return err },
		func() error { _, err := queue.Claim(ctx); return err },
	} {
		if call() == nil {
			t.Fatal("a closed pool fails")
		}
	}
}

// A person's stories, story banks and refused claims are theirs alone: row-level security keeps them from every other
// tenant.
func TestRLSKeepsEachTenantsStoriesBanksAndRefusedClaims(t *testing.T) {
	ctx := context.Background()
	pool := asAppRole(t, migrated(t))
	repo := repositories.NewPgCvRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	if _, err := repo.StartStoryBank(ctx, ana, "en"); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishStoryBank(ctx, ana, models.StoryBank{Language: "en", Status: models.InterviewReady, Stories: []models.Story{bankStory("Pipelines")}}); err != nil {
		t.Fatal(err)
	}
	claim, err := repo.RefuseClaim(ctx, ana, "I led a team of 20.")
	if err != nil {
		t.Fatal(err)
	}
	bank, _ := repo.StoryBank(ctx, ana, "en")
	if found, err := repo.StoryBank(ctx, bob, "en"); err != nil || found != nil {
		t.Fatalf("bob cannot read ana's bank: %+v %v", found, err)
	}
	if claims, err := repo.RefusedClaims(ctx, bob); err != nil || len(claims) != 0 {
		t.Fatalf("bob cannot read ana's claims: %+v %v", claims, err)
	}
	if removed, err := repo.DeleteStory(ctx, bob, bank.Stories[0].ID); err != nil || removed {
		t.Fatalf("bob cannot delete ana's story: %v %v", removed, err)
	}
	if removed, err := repo.DeleteRefusedClaim(ctx, bob, claim.ID); err != nil || removed {
		t.Fatalf("bob cannot delete ana's claim: %v %v", removed, err)
	}
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO stories (customer_id, language, title, situation, task, action, result) VALUES ($1, 'en', 'T', 'S', 'T', 'A', 'R')", []any{ana.TenantID}},
		{"INSERT INTO story_banks (customer_id, language, status) VALUES ($1, 'ro', 'writing')", []any{ana.TenantID}},
		{"INSERT INTO refused_claims (customer_id, text) VALUES ($1, 'Mine.')", []any{ana.TenantID}},
	} {
		if !refused(t, pool, bob.TenantID, statement.sql, statement.args...) {
			t.Fatalf("the database refuses %q for another tenant", statement.sql)
		}
	}
	for _, table := range []string{"stories", "story_banks", "refused_claims"} {
		var seen int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&seen); err != nil || seen != 0 {
			t.Fatalf("without a tenant no row of %s is visible: %d %v", table, seen, err)
		}
	}
	if found, err := repo.StoryBank(ctx, ana, "en"); err != nil || len(found.Stories) != 1 {
		t.Fatalf("ana reads her own: %+v %v", found, err)
	}
}

func TestTheInterviewRoundsMigrationRollsBackTo110AndAppliesAgain(t *testing.T) {
	schema := testutil.NewSchema(t)
	p := openMigrator(t, schema.URL, migrations.Embedded())
	ctx := context.Background()
	runMigrate(t, p, "up")
	latest := migrationVersion(t, p)
	for _, table := range []string{"stories", "story_banks", "refused_claims"} {
		if !schema.HasTable(t, table) {
			t.Fatalf("up creates %s", table)
		}
	}
	policies := func() int {
		var n int
		if err := schema.Admin.QueryRow(ctx, "SELECT count(*) FROM pg_policies WHERE schemaname = $1 AND tablename IN ('stories', 'story_banks', 'refused_claims')",
			schema.Name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if policies() != 3 {
		t.Fatal("each new table has its policy")
	}
	tenant, job := uuid.New(), uuid.New()
	for _, round := range []string{"other", "hr", "technical"} {
		if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".interview_preps (customer_id, subject, job_id, language, round, status) VALUES ($1, 's', $2, 'en', $3, 'ready')",
			tenant, job, round); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".interview_preps (customer_id, subject, job_id, language, round, status) VALUES ($1, 's', $2, 'en', 'panel', 'ready')",
		tenant, job); err == nil {
		t.Fatal("an unknown round is refused")
	}

	if _, err := p.DownTo(ctx, 110); err != nil {
		t.Fatal(err)
	}
	if migrationVersion(t, p) != 110 || schema.HasTable(t, "stories") || schema.HasTable(t, "story_banks") || schema.HasTable(t, "refused_claims") || policies() != 0 {
		t.Fatal("down to 110 removes the tables and their policies")
	}
	var preps, rounds int
	if err := schema.Admin.QueryRow(ctx, "SELECT count(*) FROM "+schema.Name+".interview_preps").Scan(&preps); err != nil || preps != 1 {
		t.Fatalf("only the other round's prep is kept: %d %v", preps, err)
	}
	if err := schema.Admin.QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema = $1 AND table_name = 'interview_preps' AND column_name = 'round'",
		schema.Name).Scan(&rounds); err != nil || rounds != 0 {
		t.Fatalf("the round column is dropped: %d %v", rounds, err)
	}
	if _, err := schema.Admin.Exec(ctx, "INSERT INTO "+schema.Name+".interview_preps (customer_id, subject, job_id, language, status) VALUES ($1, 's', $2, 'en', 'ready')",
		tenant, job); err == nil {
		t.Fatal("one prep per job and language again")
	}
	var forced bool
	if err := schema.Admin.QueryRow(ctx, "SELECT relforcerowsecurity FROM pg_class WHERE oid = $1::regclass", schema.Name+".interview_preps").Scan(&forced); err != nil || !forced {
		t.Fatalf("row-level security stays forced: %v %v", forced, err)
	}

	runMigrate(t, p, "up")
	if migrationVersion(t, p) != latest || !schema.HasTable(t, "stories") || policies() != 3 {
		t.Fatal("up again restores them")
	}
}
