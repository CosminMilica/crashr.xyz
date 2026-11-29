import { describe, expect, it } from 'vitest'
import { knownSkills } from '@/features/profile/skills'
import jobs from '@/test/match-eval/jobs.json' with { type: 'json' }
import profile from '@/test/match-eval/profile.json' with { type: 'json' }
import ratings from '@/test/match-eval/ratings.json' with { type: 'json' }
import cases from '@/test/match-eval/match-cases.json' with { type: 'json' }
import { ranks, report, spearman, type Rated } from '@/test/match-eval/metrics'
import { matchJob, personOf, requirementsOf } from './match'

// 50 catalog jobs frozen on 2026-11-29, the owner's profile without personal details, and the owner's ratings
// (docs/plans/2026-11-29-match-score.md, phase 0). The eval prints how well the score ranks the jobs as rated.
const NOW = new Date('2026-11-29T12:00:00Z')

type EvalJob = Parameters<typeof matchJob>[0] & { id: string }
type EvalProfile = Parameters<typeof knownSkills>[0] & Parameters<typeof personOf>[0]

function scored(): Rated[] {
  const owner = profile as unknown as EvalProfile
  const skills = knownSkills(owner)
  const person = personOf(owner, NOW)
  const rating = new Map(ratings.map(entry => [entry.id, entry.rating as number | null]))
  return (jobs as unknown as EvalJob[]).map(job => ({
    id: job.id,
    score: matchJob(job, skills, person).score,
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
})

describe('match cases shared with the cv service', () => {
  // services/cv/tests/unit/score_test.go reads the same file: both formulas must give these scores.
  it('scores every frozen and rule-made job for each profile as the cases say', () => {
    const all = [...jobs, ...cases.jobs] as unknown as EvalJob[]
    const scores = cases.scores as Record<string, Record<string, number>>
    for (const { name, patch } of cases.profiles) {
      const person = { ...profile, ...patch } as unknown as EvalProfile
      const got = Object.fromEntries(all.map(job => [job.id, matchJob(job, knownSkills(person), personOf(person, new Date(cases.now))).score]))
      expect([name, got]).toEqual([name, scores[name]])
    }
  })
})

describe('match eval', () => {
  it('scores the frozen jobs and reports how the score ranks them against the ratings', () => {
    const jobs = scored()
    const result = report(jobs)
    console.info(`match eval: ${JSON.stringify(result)}`)
    expect(result.thinHigh).toBeGreaterThanOrEqual(0)
    expect(jobs.every(job => job.score >= 0 && job.score <= 100)).toBe(true)
  })
})
