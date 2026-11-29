# Plan: an honest match score

Status: phase 0 merged (#35), ratings still to do; phase 1 built on feat/match-honest, 2026-11-29.

The match percentage on a job card says how many of the skills we *recognized* in the ad the person has, not how
well they fit the job. "Network Engineering Operations Engineer" shows 100% because the extractor found three
dictionary skills (Incident management, Networking, Linux), the profile has all three, three is not a thin ad, the ad
gives no level, and Sysadmin counts as near DevOps. Whatever else the ad asks for is invisible to the score.

## Today

| Part | Where | Problem |
| --- | --- | --- |
| Requirements | `extract` reads `must_have` / `nice_to_have` from a 316-skill dictionary | anything outside the dictionary (BGP, CCNP, "5 years in a NOC", German) never counts against the person |
| Skill score | `matchJob` in `apps/frontend/src/features/jobs/match.ts`: must = 4, nice = 2, related = half | the denominator is only what was recognized; 3 of 3 is 100% |
| Thin ads | pulled toward 50% only below 3 requirements | 3 requirements is trusted as fully as 15 |
| Seniority | `seniorityGap`: −10% per missing year, floor 50% | silent when the ad gives no level or years; overqualified never counts |
| Role | `roleGap`: ×0.5 when no area is equal or `NEAR` | yes/no; a near area counts in full |
| Knockouts | `knockoutFor` (work mode, city) | shown as a note, never lowers the score; languages, certifications and degree are not checked |
| Prepare CV | `services/cv/internal/cvdoc/match.go` `MatchJob` | a second formula, skills only: the same job shows a different number in Find jobs and in Prepare |
| Feedback | `applications` stores saved jobs and skips | the score shown at the time is not stored, so nothing tells us whether high scores get saved |

## Phases

| Phase | What | Done when |
| --- | --- | --- |
| 0. Baseline | 50 real catalog jobs, frozen as fixtures with the owner's profile; the owner rates each 1–5; an eval reports Spearman correlation of score vs rating, how many of the top 10 are rated 4 or 5, and how many thin ads score 85% or more | the eval runs in the frontend unit suite and prints today's numbers |
| 1. Honest score | coverage, a prior, confidence on the card (below) | no job with fewer than 6 requirements scores over 85%; the eval beats the baseline |
| 2. Fit signals | depth of experience, title fit, seniority both ways, hard requirements | the eval beats phase 1; the Network Engineering Operations card scores below 70% for a DevOps profile |
| 3. One formula | the cv service scores like Find jobs | a parity test runs the same fixtures through both and gets the same numbers |
| 4. Feedback | store the score shown with each save and skip; a calibration view | after two weeks: share saved per score band, shown in the eval output |

Each phase is its own pull request, branched from main.

### Phase 0: baseline

The 761 open IT jobs of 2026-11-29 scored with today's formula for the owner (2 years, DevOps / Full stack /
Backend): 573 under 40%, 140 at 40–59%, 41 at 60–79%, 5 at 80–99%, and 2 at 100%, both with fewer than 6
requirements. The score runs low more often than high, so the eval also has to catch good jobs that score low.

| File | What |
| --- | --- |
| `apps/frontend/src/test/match-eval/jobs.json` | 50 of those jobs: all 7 at 80% or more, then 14, 15 and 14 from the lower bands, 12 of them thin |
| `apps/frontend/src/test/match-eval/profile.json` | the owner's skills, roles, dates, tools and target roles; no name, contacts, employers or bullet text (the repo is public) |
| `apps/frontend/src/test/match-eval/ratings.json` | the same jobs shuffled, without scores; `rating` 1 (wrong for me) to 5 (I'd apply today) |
| `apps/frontend/src/test/match-eval/metrics.ts` | Spearman, top ten, thin-high, mean score per rating |
| `apps/frontend/src/features/jobs/match.eval.test.ts` | checks the fixtures, tests the metrics, prints the report |

To rate, open each `url`, set `rating`, then read the report (vitest prints logs only outside the agent reporter):

```bash
cd /Users/milicacosmin-sergiu/work/crashr.xyz-match/apps/frontend
env -u CLAUDECODE -u AI_AGENT CI=true GITHUB_ACTIONS=true npx vitest run src/features/jobs/match.eval.test.ts | grep 'match eval:'
```

Unrated, it prints `{"rated":0,"spearman":0,"topTen":0,"thinHigh":3,...}`.

### Phase 1: honest score

Only for a person (Find jobs, the job page, Saved). Without one, `matchJob` stays the skills alone, as Prepare your
CV and the cv service count them, until phase 3.

- **Coverage.** `unreadLines`: every requirement line of the ad (`qualifications`) that names none of the
  requirements read from it, under any of their names (`skillmap.json` `same`), is an unread requirement, weight 3,
  met by half. Left out: lines under three words, headings ending in a colon, traits (communication, team player,
  fast-paced), English, and years of experience, which `seniorityGap` reads.
- **Prior.** The skill score is `(got + unread × 1.5 + 5) / (total + unread × 3 + 10)`: `k` is 10 weight units, not
  8, because with 8 an ad of five must-haves, all met, scores 86% and breaks the "under 85%" target. Three of three
  must-haves gives 77%. It replaces the `FEW_REQUIREMENTS` pull toward 50%.
- **Confidence.** A score is rough when fewer than 3 requirements were read or more lines were left unread than
  read: the tile shows `~64%` ("about 64% match" to screen readers), and the note says "Only 2 of 3 requirements in
  this ad could be checked, so this is a rough guess." The job page adds "Based on N of M requirements in the ad."
  The band colour on the tile is not done; it waits for a design pass.

Measured on the 761 open IT jobs of 2026-11-29, for the owner:

| | Before | After |
| --- | --- | --- |
| 100% / 80–99% / 60–79% / 40–59% / under 40% | 2 / 5 / 41 / 140 / 573 | 0 / 0 / 24 / 150 / 587 |
| Ads with fewer than 6 requirements at 85% or more | 3 | 0 |
| Highest score | 100 | 75 |
| Rough scores | | 162 |
| Network Engineering Operations Engineer | 100% | 74% (one unread line: Wireshark) |

No job reaches Strong (80%) for this profile now; the ratings will tell whether that is right or the prior is too
strong.

### Phase 2: fit signals

| Signal | Rule | Data |
| --- | --- | --- |
| Depth | a matched skill counts fully when it appears in a role of the last 3 years, 0.7 when only in the skills list or older roles | `experience[].tools`, `experience[].bullets[].skills`, `experience[].start/end` |
| Title fit | token overlap between the job title and target roles / past titles, after folding and dropping level words; factor 0.6–1.0, replacing the yes/no `roleGap` | `target_roles`, `experience[].role` |
| Seniority | the current gap rule, plus level inferred from `years_required` or the title when the ad gives none; two or more levels above the ad costs 10% | `levelOf`, `years_required` |
| Hard requirements | a required language the profile lacks, a named certification (CCNA, ACCA, CFA) the profile lacks, or an on-site job in another city without relocation caps the score at 40% | `languages`, `certifications`, `knockoutFor` |

Languages and certifications need extraction: a small list of language names and certification names in
`skills.json` (labelled entries), read from the requirement lines.

### Phase 3: one formula

The rules live in `match.ts` and `match.go` as a port with shared fixtures (`match-cases.json`), the way
`areas.json` is kept identical today. Prepare CV shows the same number as the card.

### Phase 4: feedback

- `applications` keeps `score` and `score_version` with each saved job and skip.
- The eval script reads them (exported as JSON, no live DB in tests) and prints the share saved per band.
- Weights are tuned against the owner's ratings and decisions; no per-person model.

## Decisions

| Question | Proposal |
| --- | --- |
| Show a number at all | yes, next to the band; the band is what the colour follows |
| Claude scoring for saved or opened jobs | not now; revisit after phase 4 if the eval stays weak (it costs a call per job) |
| Rating set | the owner rates 50 jobs once, about 20 minutes; a second person's profile later |
| Score stored per decision | yes, with a version, so later formula changes don't mix |

## Shape

```text
apps/frontend/src/features/jobs/match.ts            coverage, prior, depth, title fit, hard requirements
apps/frontend/src/features/jobs/match-cases.json    shared cases for the TS and Go formulas
apps/frontend/src/features/jobs/match.eval.test.ts  the baseline eval over the rated fixtures
apps/frontend/src/test/match-eval/                  50 frozen jobs, the profile snapshot, ratings.json
apps/frontend/src/features/common/components/ScoreTile.vue   band and confidence
services/jobs/internal/extract/skills.json          language and certification entries
services/cv/internal/cvdoc/match.go                 same rules as match.ts (phase 3)
services/applications/migrations/00102_decision_score.sql    score and score_version (phase 4)
```
