import { z } from 'zod'

const count = z.number().int().nonnegative()

/** The catalog's state in an area: its open jobs, and how many of them arrived in the last 7 days. */
export const areaInsightSchema = z.object({ name: z.string(), open: count, new_7d: count })

/**
 * A skill the open jobs ask for. `new_7d` counts the open jobs posted in the last 7 days that ask for it; a change is
 * the open jobs asking for it now minus in the snapshot that old, null until there is one.
 */
export const skillInsightSchema = z.object({
  name: z.string(),
  open: count,
  must: count,
  nice: count,
  share: z.number().min(0).max(1),
  new_7d: count,
  change_7d: z.number().nullish().transform(value => value ?? null),
  change_30d: z.number().nullish().transform(value => value ?? null),
})

/** A job title, its seniority words and suffixes left out, and how many open jobs carry it. */
export const titleInsightSchema = z.object({ name: z.string(), open: count })

/** The jobs posted on a day, open or closed since. */
export const postingPointSchema = z.object({ day: z.string(), new: count })

export const trendPointSchema = z.object({ day: z.string(), open: count, new: count, closed: count })

/** The jobs crashr imports from company boards, as `GET /api/jobs/v1/insights` sums them up. */
export const insightsSchema = z.object({
  as_of: z.string(),
  open: count,
  new_7d: count,
  closed_7d: count,
  /** Every area, whatever the area filter. */
  areas: z.array(areaInsightSchema),
  skills: z.array(skillInsightSchema),
  /** The most common titles in scope. */
  titles: z.array(titleInsightSchema).nullish().transform(value => value ?? []),
  /** The role families of the one area asked, and the open jobs whose title is in none of them. */
  roles: z.array(titleInsightSchema).nullish().transform(value => value ?? []),
  roles_other: count.nullish().transform(value => value ?? 0),
  /** The one area's open jobs by level (junior, mid, senior, lead, then '' for not stated), by work mode and in its top cities. */
  levels: z.array(titleInsightSchema).nullish().transform(value => value ?? []),
  work_modes: z.array(titleInsightSchema).nullish().transform(value => value ?? []),
  cities: z.array(titleInsightSchema).nullish().transform(value => value ?? []),
  /** One point a day since the first snapshot. */
  trend: z.array(trendPointSchema),
  /** One point a day for the last `days`, oldest first, the days without postings included. */
  postings: z.array(postingPointSchema).nullish().transform(value => value ?? []),
})

export type Insights = z.infer<typeof insightsSchema>
export type SkillInsight = z.infer<typeof skillInsightSchema>
export type TitleInsight = z.infer<typeof titleInsightSchema>
export type TrendPoint = z.infer<typeof trendPointSchema>

export interface InsightsFilters {
  areas?: string[]
  days?: number
}
