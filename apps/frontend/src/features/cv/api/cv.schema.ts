import { z } from 'zod'
import { ROUNDS } from '@/features/applications/api/applications.schema'

export const cvRequestSchema = z.object({
  job_id: z.string(),
  /** The roles left out of this CV. */
  skip_roles: z.array(z.string()),
  /** The matched skills to put up front, at most 3; empty takes the first three. */
  focus: z.array(z.string()).max(3),
  /** The key responsibilities the person confirmed for this job (indexes into the job's responsibilities). */
  confirmed: z.array(z.number().int().nonnegative()),
  /** The CV's language: English (the default) or Romanian. */
  language: z.enum(['en', 'ro']).default('en'),
})

export type CvRequest = z.infer<typeof cvRequestSchema>

const section = z.object({ meta: z.string(), bullets: z.array(z.string()) })

export const cvDocumentSchema = z.object({
  name: z.string(),
  headline: z.string(),
  contact: z.array(z.string()),
  links: z.array(z.string()),
  summary: z.string(),
  skills: z.array(z.string()),
  experience: z.array(section.extend({ role: z.string() })),
  projects: z.array(section.extend({ name: z.string() })),
  education: z.array(z.object({ degree: z.string(), meta: z.string() })),
  certifications: z.array(z.string()),
  languages: z.string(),
  additional: z.array(z.string()),
  /** A CV written before the choice existed has none, and is English. */
  language: z.enum(['en', 'ro']).catch('en'),
  /** The order of the sections as the person set it; empty is the usual order (sectionOrder). */
  sections: z.array(z.string()).default([]),
  /** Whether the CV shows the person's photo. */
  photo: z.boolean().default(false),
})

export type CvDocument = z.infer<typeof cvDocumentSchema>

/** The roles, projects and education of the person's current profile, as a CV writes them. */
export const profileEntriesSchema = z.object({
  experience: z.array(section.extend({ id: z.string(), role: z.string() })).default([]),
  projects: z.array(section.extend({ id: z.string(), name: z.string() })).default([]),
  education: z.array(z.object({ id: z.string(), degree: z.string(), meta: z.string() })).default([]),
})

export type ProfileEntries = z.infer<typeof profileEntriesSchema>

/** A screening check: `id` names it, so the app words it in its language from `n`, `of` and `title`; `label` and `hint` are the service's English, for a check the app does not know. */
export const atsCheckSchema = z.object({
  id: z.string().default(''),
  ok: z.boolean(),
  label: z.string(),
  hint: z.string(),
  n: z.number().default(0),
  of: z.number().default(0),
  title: z.string().default(''),
  /** The requirements a check names: the ones the CV leaves out, or the profile does not show. */
  items: z.array(z.string()).default([]),
})

export type AtsCheck = z.infer<typeof atsCheckSchema>

export const CV_STATUSES = ['queued', 'writing', 'checking', 'ready', 'failed'] as const
export type CvStatus = (typeof CV_STATUSES)[number]

const atsSchema = z.object({ passed: z.number(), total: z.number(), checks: z.array(atsCheckSchema) })
const previewSchema = z.object({ from: z.string(), to: z.string() })

/** A CV as the cv service returns it: written asynchronously, so the written parts are null until it is ready. */
export const cvSchema = z.object({
  id: z.string(),
  job_id: z.string(),
  status: z.enum(CV_STATUSES),
  created_at: z.string(),
  updated_at: z.string(),
  job_title: z.string(),
  company: z.string(),
  file_name: z.string(),
  highlights: z.array(z.string()).nullable(),
  profile: cvDocumentSchema.nullable(),
  tailored: cvDocumentSchema.nullable(),
  ats: atsSchema.nullable(),
  /** The first highlight before and after the rewrite, from the checking step on. */
  preview: previewSchema.nullable(),
  /** How Claude tailored it: the angle, the job's priorities and how strongly the person's facts prove each, the review's changes. */
  tailoring: z.object({
    positioning: z.string(),
    priorities: z.array(z.object({ theme: z.string(), strength: z.enum(['direct', 'partial', 'transferable', 'none']) })),
    close: z.array(z.object({ skill: z.string(), via: z.array(z.string()), category: z.string().default('') })).default([]),
    changes: z.array(z.string()),
  }).nullable().default(null),
  /** Who wrote it, once it is ready: Claude, or the rules engine (and then `rules_reason` says why). */
  written_by: z.enum(['claude', 'rules']).nullable(),
  model: z.string(),
  /** How many of Claude's sentences the checks replaced. */
  refused: z.number().int(),
  rules_reason: z.enum(['', 'off', 'no_token', 'login_needed', 'usage_limit', 'claude_failed']).catch(''),
  limit_until: z.string().nullable(),
  /** When the person last edited the tailored version by hand; null for a CV as it was written. */
  edited_at: z.string().nullish().transform(value => value ?? null),
})

export type Cv = z.infer<typeof cvSchema>

/** The person's own wording of a tailored CV: the bullets of each role and project in their order, the rest as it reads. */
/** One role, project or education line of an edited CV: kept from the CV (`cv`, its index there) or taken from the profile (`profile`, its id). */
export interface EntryEdit {
  cv?: number
  profile?: string
  bullets?: string[]
}

export interface TailoredEdit {
  headline: string
  summary: string
  skills: string[]
  /** The bullets of each role and project in the CV's order; left out when the section's entries are sent. */
  experience?: string[][]
  projects?: string[][]
  additional: string[]
  /** A section's whole list in its final order: the CV's entries kept, the profile's added; an empty list removes them all. */
  experience_entries?: EntryEdit[]
  project_entries?: EntryEdit[]
  education_entries?: EntryEdit[]
  /** The order of the sections; omitted keeps it. */
  sections?: string[]
  /** The roles and projects in a new order, by their index in the CV; omitted keeps it. */
  experience_order?: number[]
  projects_order?: number[]
  /** Turns the person's photo on or off for this CV; omitted keeps it. */
  photo?: boolean
  /** The CV's contact lines (email, phone, place) and links; omitted keeps them. */
  contact?: string[]
  links?: string[]
}

/** A CV whose writing has finished. */
export type ReadyCv = Cv & { status: 'ready', highlights: string[], profile: CvDocument, tailored: CvDocument, ats: NonNullable<Cv['ats']> }

export const isReady = (cv: Cv | null | undefined): cv is ReadyCv => cv?.status === 'ready'

export const cvListSchema = z.object({ items: z.array(cvSchema) })

/** A CV as `GET /cvs?view=summary` lists it: which job it is for and how far its writing is, without what it says. */
export const cvSummarySchema = cvSchema.pick({ id: true, job_id: true, status: true, created_at: true, updated_at: true, job_title: true, company: true })
export type CvSummary = z.infer<typeof cvSummarySchema>
export const cvSummaryListSchema = z.object({ items: z.array(cvSummarySchema) })

export const prepQuestionsSchema = z.object({
  job_id: z.string(),
  base_score: z.number(),
  base_fit: z.number().nullable().optional(),
  /** The job's similarity to the target roles that base_score was made with; the answers are scored with it too. */
  role_similarity: z.number().nullable().optional(),
  covered: z.array(z.string()),
  gaps: z.array(z.object({ skill: z.string(), ask: z.string(), example: z.string() })),
  /** Requirements the person has not used but knows a close equivalent of: the CV mentions them as transferable. */
  related: z.array(z.object({ skill: z.string(), via: z.array(z.string()), category: z.string().default(''), note: z.string() })).default([]),
  responsibilities: z.array(z.object({
    index: z.number().int().nonnegative(),
    text: z.string(),
    question: z.string(),
    prefill: z.string(),
  })),
})

export type PrepQuestions = z.infer<typeof prepQuestionsSchema>

export const probeQuestionSchema = z.object({
  theme: z.string(),
  question: z.string(),
  why: z.string(),
  example: z.string(),
  /** The fact or the role the question is about, as the person wrote it; empty for the person as a whole. */
  about: z.string(),
  /** Where the answer goes: `experience:<id>`, `projects:<id>` or `other`. */
  place: z.string(),
  /** Answers to pick instead of typing: ranges for a count, a size or a frequency. */
  choices: z.array(z.string()).nullish().transform(value => value ?? []),
})

export type ProbeQuestion = z.infer<typeof probeQuestionSchema>

/** What Claude asks to make the CV stronger for one job: ready, still being asked for, or unavailable. */
export const probeSchema = z.object({
  /** `incomplete`: the profile says too little for Claude to ask anything (readyForClaude). */
  status: z.enum(['ready', 'pending', 'unavailable', 'incomplete']),
  questions: z.array(probeQuestionSchema),
})

export type Probe = z.infer<typeof probeSchema>

/** Whether Claude started reading a job's ad; `limited` past the person's analyses for a day, until `until`. */
export const analysisStartSchema = z.object({
  status: z.enum(['pending', 'unavailable', 'incomplete', 'limited']),
  until: z.string().nullish().transform(value => value ?? null),
})

/** The looks a CV is shown and exported in, the default first (render.Templates in the cv service). */
export const CV_TEMPLATES = { classic: 'Classic', modern: 'Modern', elegant: 'Elegant' } as const
export type CvTemplate = keyof typeof CV_TEMPLATES

const messageSchema = z.object({ subject: z.string(), body: z.string() })

/** A CV's cover letter and messages to the recruiter: none until asked for, then writing, ready or failed. */
export const letterSchema = z.object({
  status: z.enum(['none', 'writing', 'ready', 'failed']),
  recruiter: z.string().nullish().transform(value => value ?? ''),
  texts: z.object({
    cover_letter: z.string(),
    connection_note: z.string(),
    message: messageSchema,
    follow_up: messageSchema,
  }).nullish().transform(value => value ?? null),
  model: z.string().nullish().transform(value => value ?? ''),
  refused: z.number().nullish().transform(value => value ?? 0),
  reason: z.enum(['', 'off', 'no_token', 'login_needed', 'usage_limit', 'claude_failed']).catch(''),
  limit_until: z.string().nullish().transform(value => value ?? null),
})

export type Letter = z.infer<typeof letterSchema>

export const INTERVIEW_KINDS = ['role', 'technical', 'behavioral', 'gap'] as const
export const STORY_FITS = ['strong', 'partial', 'none'] as const
export type StoryFit = (typeof STORY_FITS)[number]

const textOf = z.string().nullish().transform(value => value ?? '')
const ids = z.array(z.string()).nullish().transform(value => value ?? [])
const reasonOf = z.enum(['', 'off', 'no_token', 'login_needed', 'usage_limit', 'claude_failed']).catch('')
const when = z.string().nullish().transform(value => value ?? null)

/** What to prepare for one round of an interview, written by Claude from the profile's facts (docs/plans/2026-12-10-interview-prep-v2.md). */
export const interviewPrepSchema = z.object({
  id: z.string().nullish().transform(value => value ?? null),
  job_id: z.string(),
  language: z.enum(['en', 'ro']).catch('en'),
  round: z.enum(ROUNDS).catch('other'),
  status: z.enum(['none', 'writing', 'ready', 'failed']),
  reason: reasonOf,
  limit_until: when,
  model: textOf,
  refused: z.number().nullish().transform(value => value ?? 0),
  pitch: ids,
  questions: z.array(z.object({
    id: z.string(),
    kind: z.enum(INTERVIEW_KINDS).catch('role'),
    source: z.enum(['ad', 'round']).nullish().catch(null).transform(value => value ?? null),
    text: z.string(),
    why: textOf,
    answer: ids,
    story: z.string().nullish().transform(value => value ?? null),
    fit: z.enum(STORY_FITS).catch('none'),
    facts: ids,
  })).nullish().transform(value => value ?? []),
  /** Only in a version 1 prep: its own stories, written for this job. */
  stories: z.array(z.object({
    id: z.string(),
    title: z.string(),
    from: textOf,
    about: textOf,
    situation: textOf,
    task: textOf,
    action: textOf,
    result: textOf,
    facts: ids,
  })).nullish().transform(value => value ?? []),
  ask: ids,
  missing: z.array(z.object({ question: z.string(), about: textOf, hint: textOf })).nullish().transform(value => value ?? []),
  sources: z.record(z.string(), z.string()).nullish().transform(value => value ?? {}),
  edited_at: when,
  updated_at: when,
})

export type InterviewPrep = z.infer<typeof interviewPrepSchema>
export type InterviewQuestion = InterviewPrep['questions'][number]
export type InterviewStory = InterviewPrep['stories'][number]

/** The person's own wording of a ready prep: ids kept, items left out are removed. */
export interface InterviewPrepEdit {
  questions: { id: string, text: string, why: string, answer: string[] }[]
  ask: string[]
  pitch: string[]
}

/** A STAR story of the person's bank, written once from the profile and reused by every prep. */
export const storySchema = z.object({
  id: z.string(),
  title: z.string(),
  from: textOf,
  about: textOf,
  situation: textOf,
  task: textOf,
  action: textOf,
  result: textOf,
  reflection: textOf,
  topics: ids,
  facts: ids,
  /** `rewrite` when the facts it cites changed and it no longer passes the check. */
  status: z.enum(['ok', 'rewrite']).catch('ok'),
  edited_at: when,
})

export type Story = z.infer<typeof storySchema>

export const storyBankSchema = z.object({
  language: z.enum(['en', 'ro']).catch('en'),
  status: z.enum(['none', 'writing', 'ready', 'failed']),
  reason: reasonOf,
  limit_until: when,
  stories: z.array(storySchema).nullish().transform(value => value ?? []),
})

export type StoryBank = z.infer<typeof storyBankSchema>

export type StoryEdit = Pick<Story, 'title' | 'situation' | 'task' | 'action' | 'result' | 'reflection'>

/** A sentence the person said they cannot defend: never written for them again. */
export const refusedClaimSchema = z.object({ id: z.string(), text: z.string(), created_at: textOf })

export type RefusedClaim = z.infer<typeof refusedClaimSchema>

export const PRACTICE_STATUSES = ['none', 'asking', 'thinking', 'feedback', 'failed', 'done'] as const
export type PracticeStatus = (typeof PRACTICE_STATUSES)[number]
const practiceStatus = z.enum(PRACTICE_STATUSES)
const count = z.number().int().nullish().transform(value => value ?? 0)

/** The latest practice session of a job's round in a language; `status: none` and no id before one is started. */
export const practiceSessionSchema = z.object({
  id: z.string().nullish().transform(value => value ?? null),
  job_id: z.string(),
  round: z.enum(ROUNDS).catch('other'),
  language: z.enum(['en', 'ro']).catch('en'),
  status: practiceStatus,
  reason: reasonOf,
  current: count,
  total: count,
  last_seq: count,
  created_at: when,
  updated_at: when,
})

export type PracticeSession = z.infer<typeof practiceSessionSchema>

/** The A2UI messages of a session after a number; each is checked against the catalog when it is applied. */
export const practiceMessagesSchema = z.object({
  status: practiceStatus,
  reason: reasonOf,
  last_seq: count,
  messages: z.array(z.object({ seq: z.number().int(), message: z.unknown() })).nullish().transform(value => value ?? []),
})

export type PracticeMessages = z.infer<typeof practiceMessagesSchema>

export const practiceActedSchema = z.object({ status: practiceStatus, last_seq: count })

/** The edit limits of docs/api/cv.md; `sentence` is one sentence of an answer or of the pitch. */
export const INTERVIEW_LIMITS = {
  question: 300, why: 500, title: 120, part: 1000, ask: 300, questions: 12, stories: 6, asks: 6, sentence: 500, sentences: 8, pitch: 5,
} as const

/** LinkedIn's limit for the note of a connection request. */
export const CONNECTION_NOTE_LIMIT = 300

const draftBulletSchema = z.object({ text: z.string(), result: z.string() })
const draftTimedSchema = { start: z.string(), end: z.string(), tools: z.array(z.string()), bullets: z.array(draftBulletSchema) }

/** What an uploaded CV says, in the profile's input shapes (docs/api/cv.md, POST /cv-imports); nothing of it is kept. */
export const profileDraftSchema = z.object({
  name: z.string(),
  headline: z.string(),
  about: z.string(),
  email: z.string(),
  phone: z.string(),
  github: z.string(),
  linkedin: z.string(),
  city: z.string(),
  country: z.string(),
  skills: z.array(z.string()),
  experience: z.array(z.object({ role: z.string(), company: z.string(), location: z.string(), ...draftTimedSchema })),
  projects: z.array(z.object({ name: z.string(), role: z.string(), url: z.string(), ...draftTimedSchema })),
  education: z.array(z.object({ level: z.string(), field: z.string(), degree: z.string(), school: z.string(), start_year: z.string(), end_year: z.string() })),
  certifications: z.array(z.object({ name: z.string(), issuer: z.string(), issued: z.string(), expires: z.string(), credential_id: z.string(), url: z.string() })),
  languages: z.array(z.object({ name: z.string(), level: z.string() })),
})
export type ProfileDraft = z.infer<typeof profileDraftSchema>

export const cvImportSchema = z.object({
  status: z.enum(['ready', 'failed']),
  reason: z.string().optional(),
  until: z.string().optional(),
  draft: profileDraftSchema.optional(),
})
export type CvImport = z.infer<typeof cvImportSchema>
