import { describe, expect, it } from 'vitest'
import { server } from '@/shared/mocks/node'
import { jobsServiceHandlers } from '@/test/jobs-service'
import { insightsSchema } from './insights.schema'
import { insightsApi, insightsSearchParams } from './insightsApi'

const answer = {
  as_of: '2026-11-28T17:00:00Z',
  open: 763, new_7d: 234, closed_7d: 12,
  areas: [{ name: 'Backend', open: 218, new_7d: 40 }],
  skills: [{ name: 'Python', open: 238, must: 200, nice: 38, share: 0.31, new_7d: 40, change_30d: null }],
  titles: [{ name: 'DevOps Engineer', open: 30 }],
  trend: [{ day: '2026-11-28', open: 763, new: 12, closed: 3 }],
}

describe('insights', () => {
  it('reads the contract, a 30-day change not sent yet as null', () => {
    expect(insightsSchema.parse(answer)).toEqual({ ...answer, skills: [{ ...answer.skills[0]!, change_7d: null }], roles: [], roles_other: 0, levels: [], work_modes: [], cities: [], postings: [] })
    const { change_30d: _change, ...skill } = answer.skills[0]!
    expect(insightsSchema.parse({ ...answer, skills: [skill] }).skills[0]!.change_30d).toBeNull()
    expect(insightsSchema.parse({ ...answer, skills: [{ ...skill, change_30d: -0.2 }] }).skills[0]!.change_30d).toBe(-0.2)
    expect(insightsSchema.safeParse({ ...answer, open: -1 }).success).toBe(false)
    expect(insightsSchema.safeParse({ ...answer, skills: [{ ...skill, share: 1.5 }] }).success).toBe(false)
    expect(insightsSchema.safeParse({ ...answer, trend: undefined }).success).toBe(false)
    expect(insightsSchema.parse({ ...answer, titles: undefined }).titles).toEqual([])
    expect(insightsSchema.parse({ ...answer, roles: [{ name: 'Cloud', open: 20 }], roles_other: 12 })).toMatchObject({ roles: [{ name: 'Cloud', open: 20 }], roles_other: 12 })
    expect(insightsSchema.parse(answer)).toMatchObject({ roles: [], roles_other: 0 })
    const levels = [{ name: 'mid', open: 3 }, { name: '', open: 1 }]
    expect(insightsSchema.parse({ ...answer, levels, work_modes: levels, cities: levels })).toMatchObject({ levels, work_modes: levels, cities: levels })
    expect(insightsSchema.parse({ ...answer, skills: [{ ...skill, change_7d: 4 }] }).skills[0]!.change_7d).toBe(4)
  })

  it('asks for the areas picked over 90 days', async () => {
    expect(insightsSearchParams({}).toString()).toBe('days=90')
    expect(insightsSearchParams({ areas: ['Backend', 'Data'], days: 30 }).toString()).toBe('area=Backend&area=Data&days=30')
    server.use(...jobsServiceHandlers().handlers)
    const all = await insightsApi.get()
    expect(all).toMatchObject({ open: 4, new_7d: 3, closed_7d: 0, trend: [] })
    expect(all.postings).toHaveLength(90)
    expect(all.postings.at(-1)).toEqual({ day: '2026-11-28', new: 0 })
    expect(all.postings.filter(point => point.new)).toEqual([2, 3, 4, 1].map(n => ({ day: `2026-11-2${n}`, new: 1 })).sort((a, b) => a.day.localeCompare(b.day)))
    expect(insightsSchema.parse({ ...answer, postings: [{ day: '2026-11-29', new: 4 }] }).postings).toEqual([{ day: '2026-11-29', new: 4 }])
    expect(all.titles).toHaveLength(4)
    expect(all.areas).toContainEqual({ name: 'DevOps', open: 2, new_7d: 1 })
    const backend = await insightsApi.get({ areas: ['Backend'] })
    expect(backend.open).toBe(1)
    expect(backend.areas).toEqual(all.areas)
    expect(backend.skills.map(skill => skill.name)).toContain('Java')
    expect(backend).toMatchObject({ roles: [{ name: 'Java', open: 1 }], roles_other: 0, levels: [{ name: 'mid', open: 1 }], work_modes: [{ name: 'hybrid', open: 1 }], cities: [{ name: 'Bucharest', open: 1 }] })
    expect(all.levels).toEqual([{ name: 'mid', open: 3 }, { name: 'senior', open: 1 }])
    expect(all.work_modes).toEqual([{ name: 'hybrid', open: 2 }, { name: 'onsite', open: 2 }])
    expect(all).toMatchObject({ roles: [], roles_other: 0 })
  })
})
