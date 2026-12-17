import type { ProfileDraft } from '@/features/cv/api/cv.schema'
import { profileApi } from './api/profileApi'
import {
  cleanList,
  EDUCATION_LEVELS,
  LANGUAGE_LEVELS,
  type CertificationInput,
  type EducationInput,
  type ExperienceInput,
  type LanguageInput,
  type Profile,
  type ProfilePatch,
  type ProjectInput,
} from './api/profile.schema'

export const IMPORT_SECTIONS = ['about', 'contact', 'skills', 'experience', 'projects', 'education', 'certifications', 'languages'] as const
export type ImportSection = (typeof IMPORT_SECTIONS)[number]

export const ABOUT_FIELDS = ['name', 'headline', 'about'] as const
export const CONTACT_FIELDS = ['email', 'phone', 'github', 'linkedin', 'city', 'country'] as const
export type ImportField = (typeof ABOUT_FIELDS)[number] | (typeof CONTACT_FIELDS)[number]

export type ImportWrite =
  | { kind: 'field', field: ImportField, value: string }
  | { kind: 'skill', value: string }
  | { kind: 'experience', body: ExperienceInput }
  | { kind: 'project', body: ProjectInput }
  | { kind: 'education', body: EducationInput }
  | { kind: 'certification', body: CertificationInput }
  | { kind: 'language', body: LanguageInput, replaces?: string }

/** One thing the CV has that the profile does not: new, or a value that differs from the profile's (`current`). */
export interface ImportItem {
  key: string
  section: ImportSection
  state: 'new' | 'differs'
  title: string
  detail: string
  current?: string
  write: ImportWrite
}

export interface ImportPlan {
  items: ImportItem[]
  /** How many things the CV has that the profile already has, per section. */
  known: Record<ImportSection, number>
}

/** Lower-cased, without diacritics, every run of other characters than letters and digits as one space. */
export function fold(value: string) {
  return value.normalize('NFD').replace(/\p{Mn}/gu, '').toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean).join(' ')
}

const span = (start: string, end: string) => (start || end ? `${start || '…'} – ${end || '…'}` : '')
const joined = (...parts: string[]) => parts.filter(Boolean).join(' · ')
const bullets = (list: ProfileDraft['experience'][number]['bullets']) => list.map(b => ({ text: b.text, result: b.result, skills: [] }))

/** Compares what the CV says with the profile: what is new, what differs and how much is already there. */
export function importPlan(profile: Profile, draft: ProfileDraft): ImportPlan {
  const items: ImportItem[] = []
  const known = Object.fromEntries(IMPORT_SECTIONS.map(s => [s, 0])) as Record<ImportSection, number>
  const add = (item: ImportItem) => items.push(item)

  for (const field of [...ABOUT_FIELDS, ...CONTACT_FIELDS]) {
    const section: ImportSection = (ABOUT_FIELDS as readonly string[]).includes(field) ? 'about' : 'contact'
    const value = draft[field].trim()
    const current = profile[field].trim()
    if (!value) continue
    if (fold(current) === fold(value)) {
      known[section]++
      continue
    }
    add({ key: `field:${field}`, section, state: current ? 'differs' : 'new', title: field, detail: value, current: current || undefined, write: { kind: 'field', field, value } })
  }

  const skills = new Set(profile.skills.map(fold))
  for (const skill of draft.skills) {
    if (skills.has(fold(skill))) known.skills++
    else add({ key: `skill:${fold(skill)}`, section: 'skills', state: 'new', title: skill, detail: '', write: { kind: 'skill', value: skill } })
  }

  draft.experience.forEach((e, i) => {
    const same = profile.experience.some(p => e.company && fold(p.company) === fold(e.company)
      && (fold(p.role) === fold(e.role) || (e.start !== '' && p.start === e.start)))
    if (same) return void known.experience++
    add({
      key: `experience:${i}`, section: 'experience', state: 'new', title: joined(e.role, e.company), detail: joined(span(e.start, e.end), e.location),
      write: { kind: 'experience', body: { role: e.role, company: e.company, location: e.location, employment_type: '', industry: '', team_size: null, people_managed: null, start: e.start, end: e.end, tools: e.tools, bullets: bullets(e.bullets) } },
    })
  })

  draft.projects.forEach((p, i) => {
    if (profile.projects.some(q => fold(q.name) === fold(p.name))) return void known.projects++
    add({
      key: `project:${i}`, section: 'projects', state: 'new', title: p.name, detail: joined(p.role, span(p.start, p.end)),
      write: { kind: 'project', body: { name: p.name, role: p.role, url: p.url, start: p.start, end: p.end, tools: p.tools, bullets: bullets(p.bullets) } },
    })
  })

  draft.education.forEach((e, i) => {
    if (profile.education.some(q => fold(q.school) === fold(e.school) && fold(q.degree) === fold(e.degree))) return void known.education++
    const level = (EDUCATION_LEVELS as readonly string[]).includes(e.level) ? e.level as EducationInput['level'] : 'other'
    add({
      key: `education:${i}`, section: 'education', state: 'new', title: joined(e.degree || e.field, e.school), detail: span(e.start_year, e.end_year),
      write: { kind: 'education', body: { level, field: e.field, degree: e.degree, school: e.school, start_year: e.start_year, end_year: e.end_year } },
    })
  })

  draft.certifications.forEach((c, i) => {
    if (profile.certifications.some(q => fold(q.name) === fold(c.name))) return void known.certifications++
    add({ key: `certification:${i}`, section: 'certifications', state: 'new', title: c.name, detail: joined(c.issuer, c.issued), write: { kind: 'certification', body: c } })
  })

  for (const l of draft.languages) {
    if (!(LANGUAGE_LEVELS as readonly string[]).includes(l.level)) continue
    const body = { name: l.name, level: l.level as LanguageInput['level'] }
    const current = profile.languages.find(q => fold(q.name) === fold(l.name))
    if (current?.level === l.level) known.languages++
    else add({ key: `language:${fold(l.name)}`, section: 'languages', state: current ? 'differs' : 'new', title: l.name, detail: l.level, current: current?.level, write: { kind: 'language', body, replaces: current?.id } })
  }
  return { items, known }
}

/** New things are picked at first; a value that differs from the profile's is not, so nothing is overwritten unasked. */
export const pickedAtFirst = (plan: ImportPlan) => new Set(plan.items.filter(item => item.state === 'new').map(item => item.key))

/**
 * Writes the picked things through the profile's own endpoints, one at a time: the about and contact fields in one
 * patch, the skills added to the profile's, then each entry. Entries the service lists newest first are added oldest
 * first. Returns how many writes failed.
 */
export async function applyImport(profile: Profile, picked: ImportItem[]): Promise<number> {
  const writes: (() => Promise<unknown>)[] = []
  const of = <K extends ImportWrite['kind']>(kind: K) =>
    picked.map(item => item.write).filter((w): w is Extract<ImportWrite, { kind: K }> => w.kind === kind)

  const patch: ProfilePatch = {}
  for (const w of of('field')) patch[w.field] = w.value
  if (Object.keys(patch).length) writes.push(() => profileApi.patch(patch))
  const skills = of('skill').map(w => w.value)
  if (skills.length) writes.push(() => profileApi.putSkills(cleanList([...profile.skills, ...skills]).slice(0, 100)))
  for (const w of of('experience').reverse()) writes.push(() => profileApi.experience.add(w.body))
  for (const w of of('project').reverse()) writes.push(() => profileApi.projects.add(w.body))
  for (const w of of('education')) writes.push(() => profileApi.education.add(w.body))
  for (const w of of('certification')) writes.push(() => profileApi.certifications.add(w.body))
  for (const w of of('language')) {
    writes.push(async () => {
      if (w.replaces) await profileApi.languages.remove(w.replaces)
      await profileApi.languages.add(w.body)
    })
  }

  let failed = 0
  for (const write of writes) {
    try {
      await write()
    }
    catch {
      failed++
    }
  }
  return failed
}
