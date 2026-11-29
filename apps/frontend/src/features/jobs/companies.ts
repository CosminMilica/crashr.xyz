import type { JobCard } from './api/jobs.schema'

/** A company without case or extra spaces: "Bit  Defender " and "bit defender" are one company. */
export const companyKey = (company: string) => company.trim().replace(/\s+/g, ' ').toLowerCase()

export interface CompanyOption { value: string, label: string, count: number }

/**
 * The companies of the jobs, each with how many of them it has, the most first, then by name. A company picked
 * that none of the jobs has stays, at 0, so changing another filter never drops the person's choice.
 */
export function companyOptions(jobs: Pick<JobCard, 'company'>[], picked: string[] = []): CompanyOption[] {
  const counts = new Map<string, { name: string, count: number }>()
  for (const job of jobs) {
    const key = companyKey(job.company)
    if (!key) continue
    const entry = counts.get(key) ?? { name: job.company.trim().replace(/\s+/g, ' '), count: 0 }
    entry.count++
    counts.set(key, entry)
  }
  for (const name of picked) {
    if (!counts.has(companyKey(name))) counts.set(companyKey(name), { name, count: 0 })
  }
  return [...counts.values()]
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
    .map(({ name, count }) => ({ value: name, label: `${name} · ${count}`, count }))
}

/** The jobs of the companies picked; every job when none is. */
export function byCompany<T extends Pick<JobCard, 'company'>>(jobs: T[], picked: string[]): T[] {
  if (!picked.length) return jobs
  const keys = new Set(picked.map(companyKey))
  return jobs.filter(job => keys.has(companyKey(job.company)))
}
