import { describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { jobSchema } from '@/features/jobs/api/jobs.schema'
import { askedLine, skillGaps, skillUnlocks } from './gaps'

const job = (id: string, must_have: string[], nice_to_have: string[]) => jobSchema.parse({ id, title: `Job ${id}`, company: 'Acme', must_have, nice_to_have })

describe('skillGaps', () => {
  it('counts each skill once per job under any of its names, must-haves first', () => {
    const jobs = [
      job('a', ['Argo CD', 'Terraform', 'Docker'], ['GCP', 'Azure']),
      job('b', ['ArgoCD'], ['terraform', 'Snowflake']),
      job('c', ['Terraform', 'Snowflake'], ['Snowflake']),
    ]
    const { missing, close } = skillGaps(jobs, ['FluxCD', 'Docker', 'Git'])
    expect(missing.map(gap => [gap.skill, gap.jobs.map(item => item.id).join(''), gap.must])).toEqual([
      ['Terraform', 'abc', 2],
      ['Snowflake', 'bc', 1],
      ['Azure', 'a', 0],
      ['GCP', 'a', 0],
    ])
    expect(close).toEqual([{
      skill: 'Argo CD',
      via: ['FluxCD'],
      category: 'GitOps',
      must: 2,
      jobs: [{ id: 'a', title: 'Job a', company: 'Acme', must: true }, { id: 'b', title: 'Job b', company: 'Acme', must: true }],
    }])
    expect(missing[1]!.jobs.map(item => item.must)).toEqual([false, true])

    expect(askedLine(missing[0]!, 3)).toBe('Asked in 3 of 3 saved jobs, a must-have in 2.')
    expect(askedLine(close[0]!, 3)).toBe('Asked in 2 of 3 saved jobs, always a must-have.')
    expect(askedLine(missing[3]!, 3)).toBe('Asked in 1 of 3 saved jobs, as a plus.')
    expect(askedLine({ jobs: missing[3]!.jobs, must: 1 }, 1)).toBe('Asked in 1 of 1 saved job, always a must-have.')
  })

  it('says how often a skill is asked in Romanian', () => {
    setLocale('ro')
    const jobs = [{ id: 'a', title: 'A', company: 'Acme', must: true }, { id: 'b', title: 'B', company: 'Acme', must: false }]
    expect(askedLine({ jobs, must: 1 }, 3)).toBe('Cerută în 2 din 3 joburi salvate, obligatorie în 1.')
    expect(askedLine({ jobs, must: 2 }, 20)).toBe('Cerută în 2 din 20 de joburi salvate, mereu obligatorie.')
    expect(askedLine({ jobs: jobs.slice(0, 1), must: 0 }, 1)).toBe('Cerută în 1 din 1 job salvat, ca avantaj.')
  })
})

describe('skillUnlocks', () => {
  it('ranks the missing must-haves by how many jobs ask for them, then by the jobs each alone would open', () => {
    const jobs = [
      job('a', ['Go', 'Docker'], ['Rust']),
      job('b', ['golang', 'Kafka'], []),
      job('c', ['Kafka', 'Go'], []),
      job('d', ['Terraform'], []),
      job('e', ['Infrastructure as Code', 'Argo CD'], ['Snowflake']),
      job('f', ['Docker'], []),
      { ...job('g', ['Go', 'Docker'], []), title: 'job a', company: 'ACME ' },
    ]
    const { jobs: total, skills } = skillUnlocks(jobs, ['Docker', 'Terraform', 'FluxCD'])
    expect(total).toBe(6)
    expect(skills.map(item => [item.skill, item.unlocks, item.must, item.jobs.map(entry => entry.id).join('')])).toEqual([
      ['Go', 1, 3, 'abc'],
      ['Kafka', 0, 2, 'bc'],
    ])
    expect(skills[0]!.jobs[0]).toEqual({ id: 'a', title: 'Job a', company: 'Acme', must: true })
  })

  it('keeps the top ones and a few jobs for each', () => {
    const jobs = ['a', 'b', 'c', 'd', 'e'].map(id => job(id, ['Go', `Skill ${id}`], []))
    const { skills } = skillUnlocks(jobs, [], 3)
    expect(skills.map(item => item.skill)).toEqual(['Go', 'Skill a', 'Skill b'])
    expect(skills[0]!.jobs.map(item => item.id)).toEqual(['a', 'b', 'c'])
    expect(skillUnlocks([], ['Go'])).toEqual({ jobs: 0, skills: [] })
  })

  it('names a skill by its usual name, whatever an ad calls it', () => {
    const { skills } = skillUnlocks([job('a', ['k8s'], []), job('b', ['Kubernetes', 'Go'], [])], ['Go'])
    expect(skills.map(item => [item.skill, item.must])).toEqual([['Kubernetes', 2]])
  })

  it('leaves kinds of work out, while they still keep a job closed', () => {
    const jobs = [
      job('a', ['Agile', 'Go'], []),
      job('b', ['Testing'], []),
      job('c', ['Testing', 'Figma'], []),
      job('d', ['Kafka'], []),
      job('e', ['Go', 'Python'], []),
    ]
    const { skills } = skillUnlocks(jobs, ['Python'])
    expect(skills.map(item => [item.skill, item.must, item.unlocks])).toEqual([
      ['Go', 2, 1],
      ['Kafka', 1, 1],
      ['Figma', 1, 0],
    ])
  })
})
