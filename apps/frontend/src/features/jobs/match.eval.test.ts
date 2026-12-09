import { writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { matchingSkills } from '@/features/profile/skills'
import jobs from '@/test/match-eval/jobs.json' with { type: 'json' }
import profile from '@/test/match-eval/profile.json' with { type: 'json' }
import ratings from '@/test/match-eval/ratings.json' with { type: 'json' }
import cases from '@/test/match-eval/match-cases.json' with { type: 'json' }
import decisions from '@/test/match-eval/decisions.json' with { type: 'json' }
import vectors from '@/test/match-eval/fit-vectors.json' with { type: 'json' }
import { ranks, report, savedByBand, spearman, type Decision, type Rated } from '@/test/match-eval/metrics'
import { fitOf } from './fit'
import { matchJob, personOf, requirementsOf, SCORE_VERSION } from './match'

// 50 catalog jobs frozen on 2026-11-29, the owner's profile without personal details, and the owner's ratings
// (docs/plans/2026-11-29-match-score.md, phase 0). The eval prints how well the score ranks the jobs as rated.
const NOW = new Date('2026-11-29T12:00:00Z')

type EvalJob = Parameters<typeof matchJob>[0] & { id: string }
type EvalProfile = Parameters<typeof matchingSkills>[0] & Parameters<typeof personOf>[0]

const cosine = (a: number[], b: number[]) => {
  const dot = a.reduce((sum, value, index) => sum + value * b[index]!, 0)
  return dot / Math.sqrt(a.reduce((sum, value) => sum + value * value, 0) * b.reduce((sum, value) => sum + value * value, 0))
}

/** How close the ad reads to the target roles: the highest cosine of the ad's embedding and a role's (fit-vectors.json). */
const similarityOf = (id: string) => Math.max(...Object.values(vectors.roles as Record<string, number[]>).map(role => cosine((vectors.jobs as Record<string, number[]>)[id]!, role)))

function scored(withMeaning = false): Rated[] {
  const owner = profile as unknown as EvalProfile
  const skills = matchingSkills(owner)
  const person = personOf(owner, NOW)
  const rating = new Map(ratings.map(entry => [entry.id, entry.rating as number | null]))
  return (jobs as unknown as EvalJob[]).map(job => ({
    id: job.id,
    score: matchJob(withMeaning ? { ...job, role_similarity: similarityOf(job.id) } : job, skills, person).score,
    requirements: requirementsOf(job).length,
    rating: rating.get(job.id) ?? null,
  }))
}

describe('match eval fixtures', () => {
  it('rates each of the 50 jobs once, 1 to 5 or not yet', () => {
    expect(jobs).toHaveLength(50)
    expect(new Set(ratings.map(entry => entry.id))).toEqual(new Set(jobs.map(job => job.id)))
    expect(ratings).toHaveLength(50)
    for (const entry of ratings as { rating: unknown }[]) {
      expect(entry.rating === null || [1, 2, 3, 4, 5].includes(entry.rating as number)).toBe(true)
    }
  })

  it('keeps no personal details in the profile', () => {
    const personal = ['name', 'email', 'phone', 'github', 'linkedin', 'about']
    expect(Object.keys(profile).filter(key => personal.includes(key))).toEqual([])
    expect([...profile.experience, ...profile.projects].flatMap(Object.keys).filter(key => ['company', 'name', 'url'].includes(key))).toEqual([])
    expect(JSON.stringify(profile)).not.toMatch(/@|"text": "[^"]/)
  })
})

describe('match eval metrics', () => {
  it('ranks ties at their average rank', () => {
    expect(ranks([10, 30, 20, 20])).toEqual([1, 4, 2.5, 2.5])
  })

  it('correlates ranks: 1 in the same order, -1 reversed, 0 when one side is constant', () => {
    expect(spearman([1, 2, 3], [10, 20, 40])).toBe(1)
    expect(spearman([1, 2, 3], [3, 2, 1])).toBe(-1)
    expect(spearman([1, 2, 3], [4, 4, 4])).toBe(0)
  })

  it('reports the top ten, thin ads scoring high and the mean score per rating', () => {
    const jobs: Rated[] = [
      { id: 'a', score: 90, requirements: 3, rating: 5 },
      { id: 'b', score: 50, requirements: 10, rating: 2 },
      { id: 'c', score: 70, requirements: 8, rating: 4 },
      { id: 'd', score: 88, requirements: 2, rating: null },
    ]
    expect(report(jobs)).toEqual({ rated: 3, spearman: 1, topTen: 2, thinHigh: 2, meanByRating: [null, 50, null, 70, 90] })
  })

  it('counts saves and skips per score band, for one version of the formula only', () => {
    const decided = (decision: 'saved' | 'skipped', score: number | null, version: number | null = 1): Decision => ({ job_id: 'x', decision, score, score_version: version })
    expect(savedByBand([decided('saved', 85), decided('skipped', 81), decided('saved', 80), decided('skipped', 12), decided('saved', 70, 2), decided('saved', null, null)], 1))
      .toEqual([
        { band: '0-39', saved: 0, skipped: 1, share: 0 },
        { band: '40-59', saved: 0, skipped: 0, share: null },
        { band: '60-79', saved: 0, skipped: 0, share: null },
        { band: '80-100', saved: 2, skipped: 1, share: 0.67 },
      ])
  })
})

describe('match cases shared with the cv service', () => {
  // services/cv/tests/unit/score_test.go reads the same file: both formulas must give these scores. After a change to
  // the score, bump SCORE_VERSION and write the file again: UPDATE_MATCH_CASES=1 npx vitest run match.eval
  it('scores every frozen and rule-made job for each profile as the cases say, with this version of the score', () => {
    const all = [...jobs, ...cases.jobs] as unknown as EvalJob[]
    const scores: Record<string, Record<string, number>> = {}
    const fits: Record<string, Record<string, number>> = {}
    for (const { name, patch } of cases.profiles) {
      const owner = { ...profile, ...patch } as unknown as EvalProfile
      const person = personOf(owner, new Date(cases.now))
      const matches = all.map(job => [job, matchJob(job, matchingSkills(owner), person)] as const)
      scores[name] = Object.fromEntries(matches.map(([job, match]) => [job.id, match.score]))
      fits[name] = Object.fromEntries(matches.map(([job, match]) => [job.id, fitOf(job, match, person).fit]))
    }
    if (process.env.UPDATE_MATCH_CASES === '1') {
      const file = resolve(process.cwd(), 'src/test/match-eval/match-cases.json')
      writeFileSync(file, `${JSON.stringify({ ...cases, version: SCORE_VERSION, scores, fits }, null, 2)}\n`)
      return
    }
    expect(cases.version).toBe(SCORE_VERSION)
    expect(scores).toEqual(cases.scores)
    expect(fits).toEqual((cases as { fits?: unknown }).fits)
  })
})

describe('match eval', () => {
  it('scores the frozen jobs and reports how the score ranks them against the ratings', () => {
    const jobs = scored()
    const result = report(jobs)
    console.info(`match eval: ${JSON.stringify(result)}`)
    // The saves and skips exported from the applications service (docs/plans/2026-11-29-match-score.md, phase 4).
    console.info(`match decisions (score version ${SCORE_VERSION}): ${JSON.stringify(savedByBand(decisions as Decision[], SCORE_VERSION))}`)
    expect(result.thinHigh).toBeGreaterThanOrEqual(0)
    expect(jobs.every(job => job.score >= 0 && job.score <= 100)).toBe(true)
  })
})

describe('match eval with the ad read by meaning', () => {
  // docs/plans/2026-12-02-local-llm.md, phase 3: the ad's embedding against the person's target roles scales the score.
  // fit-vectors.json holds the embeddings (bge-m3, from the local model) of the 50 frozen jobs and of the target roles.
  it('has a vector for every job and role, all of one size', () => {
    expect(Object.keys(vectors.jobs).sort()).toEqual(jobs.map(job => job.id).sort())
    expect(Object.keys(vectors.roles).sort()).toEqual([...profile.target_roles].sort())
    for (const vector of [...Object.values(vectors.jobs), ...Object.values(vectors.roles)] as number[][]) expect(vector).toHaveLength(vectors.dimensions)
  })

  it('ranks the frozen jobs closer to the ratings, and keeps the jobs rated 1 or 2 under 70', () => {
    const before = scored()
    const after = scored(true)
    console.info(`match eval by meaning: ${JSON.stringify({ today: report(before), withMeaning: report(after) })}`)
    expect(report(after).spearman).toBeGreaterThan(report(before).spearman)
    expect(report(after).spearman).toBeGreaterThanOrEqual(0.8)
    const unrelated = after.filter(job => job.rating !== null && job.rating <= 2 && job.score >= 70)
    expect(unrelated).toEqual([])
  })
})

describe('fit eval', () => {
  // docs/plans/2026-12-09-fit-score.md: the fit from 1 to 5 against the owner's ratings, with the ad read by meaning
  // (as the curve was fitted) and without. The floors below are what the fit reached when it was fitted.
  function fits(withMeaning: boolean) {
    const owner = profile as unknown as EvalProfile
    const skills = matchingSkills(owner)
    const person = personOf(owner, NOW)
    const rating = new Map(ratings.map(entry => [entry.id, entry.rating as number]))
    return (jobs as unknown as EvalJob[]).map((job) => {
      const read = withMeaning ? { ...job, role_similarity: similarityOf(job.id) } : job
      return { fit: fitOf(read, matchJob(read, skills, person), person).fit, rating: rating.get(job.id)! }
    })
  }
  const summary = (rows: { fit: number, rating: number }[]) => ({
    spearman: Math.round(spearman(rows.map(row => row.fit), rows.map(row => row.rating)) * 100) / 100,
    mae: Math.round((rows.reduce((sum, row) => sum + Math.abs(row.fit - row.rating), 0) / rows.length) * 100) / 100,
    topAtFour: rows.filter(row => row.rating >= 4 && row.fit >= 4).length,
    lowAtFour: rows.filter(row => row.rating <= 2 && row.fit >= 4).length,
  })

  it('ranks and places the rated jobs close to the ratings when the ad is read by meaning', () => {
    const withMeaning = summary(fits(true))
    console.info(`fit eval: ${JSON.stringify({ withMeaning, withoutMeaning: summary(fits(false)) })}`)
    expect(withMeaning.spearman).toBeGreaterThanOrEqual(0.8)
    expect(withMeaning.mae).toBeLessThanOrEqual(0.85)
    expect(withMeaning.topAtFour).toBeGreaterThanOrEqual(6)
    expect(withMeaning.lowAtFour).toBeLessThanOrEqual(1)
  })
})
