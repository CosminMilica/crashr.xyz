import { describe, expect, it } from 'vitest'
import { jobSchema } from '@/features/jobs/api/jobs.schema'
import { languagesFor, roleGaps, techTopics } from './interviewCard'

const role = (company: string, start: string, end: string) => ({ role: 'Engineer', company, start, end })
const job = (change: object) => jobSchema.parse({ id: 'j', title: 'Engineer', ...change })

describe('roleGaps', () => {
  it('finds the months without a role, longer than three, whatever order the roles are in', () => {
    const gaps = roleGaps([role('C', '2023-01', ''), role('A', '2018-01', '2019-02'), role('B', '2019-06', '2022-06')])
    expect(gaps).toHaveLength(1)
    expect(gaps[0]).toMatchObject({ months: 6, before: { company: 'B' }, after: { company: 'C' } })
    expect(gaps[0]!.from).toEqual(new Date(2022, 6, 1))
    expect(gaps[0]!.to).toEqual(new Date(2022, 11, 1))
  })

  it('counts overlapping roles and roles without dates as no gap', () => {
    expect(roleGaps([role('A', '2018-01', ''), role('B', '2019-06', '2020-01'), role('C', '', '')])).toEqual([])
    expect(roleGaps([role('A', '2018-01', '2018-12'), role('B', '2019-04', '2020-01')])).toEqual([])
  })
})

describe('languagesFor', () => {
  it('reads the languages the ad names, in English and Romanian, against the profile\'s', () => {
    const ad = job({ must_have: ['Romanian'], qualifications: ['Fluent English required', 'Polish your UI skills'], about: 'Limba germană e un avantaj.' })
    const languages = languagesFor(ad, { languages: [{ id: '1', name: 'Engleză', level: 'C1' }, { id: '2', name: 'Romanian', level: '' }] })
    expect(languages).toEqual([{ key: 'romanian', level: '' }, { key: 'english', level: 'C1' }, { key: 'german', level: null }])
  })
})

describe('techTopics', () => {
  it('keeps the must-haves before the nice-to-haves within each kind', () => {
    const ad = job({ must_have: ['Go', 'SQL'], nice_to_have: ['Rust', 'Git'], about: 'We write Go. Some Rust.' })
    expect(techTopics(ad, ['SQL', 'Git']).map(topic => [topic.skill, topic.kind, topic.line])).toEqual([
      ['Go', 'missing', 'We write Go.'], ['Rust', 'missing', 'Some Rust.'], ['SQL', 'have', ''], ['Git', 'have', ''],
    ])
  })
})
