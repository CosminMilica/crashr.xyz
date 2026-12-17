import { http, HttpResponse } from 'msw'
import { ROUNDS, type Round } from '@/features/applications/api/applications.schema'
import { cvRequestSchema, INTERVIEW_LIMITS, type Cv, type CvDocument, type CvImport, type InterviewPrep, type InterviewPrepEdit, type Letter, type PracticeSession, type Probe, type RefusedClaim, type StoryBank } from '@/features/cv/api/cv.schema'
import { jobSchema } from '@/features/jobs/api/jobs.schema'
import type { Profile } from '@/features/profile/api/profile.schema'
import { buildDocument, generateCv } from './cv-engine/cv'
import { toEngineJob } from './cv-engine/job'
import { claimKey, interviewPrep, storyBank } from './cv-engine/interview'
import { askScreen, createSurface, failedScreen, feedbackScreen, practiceFeedback, practiceSurface, summaryScreen, thinkingScreen, type PracticeFeedback, type PracticeQuestion, type Verdict } from './cv-engine/practice'
import { prepQuestions } from './cv-engine/questions'

interface Answer { status: number, body?: unknown }

/** Where the cv service reads the profile and a job; undefined when the service cannot answer or knows no such job. */
export interface CvSources {
  profile: () => Profile | undefined
  job: (id: string) => unknown
}

interface CvBackendOptions {
  now?: () => Date
  /** How many reads of a new CV answer that it is still being written. */
  writing?: number
  /** Every CV fails instead of being written. */
  failing?: boolean
  /** Claude's questions for every job; unavailable by default. */
  probe?: Probe
  /** Claude's questions for the whole profile; unavailable by default. */
  profileProbe?: Probe
  /** What every uploaded CV reads as; SAMPLE_CV_IMPORT by default. */
  cvImport?: CvImport
  /** How many reads of a letter asked for answer that it is still being written. */
  letterWriting?: number
  /** Why every letter fails, instead of being written. */
  letterFailure?: Letter['reason']
  /** How many reads of an interview prep asked for answer that it is still being written. */
  interviewWriting?: number
  /** Why every interview prep fails, instead of being written. */
  interviewFailure?: InterviewPrep['reason']
  /** How many reads of a story bank asked for answer that it is still being written. */
  storyWriting?: number
  /** Why every story bank fails, instead of being written. */
  storyFailure?: StoryBank['reason']
  /** How many reads of a practice session's messages answer that Claude is still reading the answer. */
  practiceThinking?: number
  /** Why the feedback on every practice answer fails, instead of being written. */
  practiceFailure?: PracticeSession['reason']
}

interface Practice {
  session: PracticeSession
  surfaceId: string
  questions: PracticeQuestion[]
  answers: { answer: string, verdict: Verdict | 'skipped', feedback: PracticeFeedback | null }[]
  messages: { seq: number, message: unknown }[]
  pending: number
  answer: string
}

/** The actions of the practice surface, and the statuses each one is taken in (docs/plans/2026-12-09-a2ui.md). */
const PRACTICE_ACTIONS: Record<string, PracticeSession['status'][]> = {
  submit_answer: ['asking'],
  skip: ['asking', 'failed'],
  next: ['feedback'],
  retry: ['failed'],
  finish: ['asking', 'feedback', 'failed'],
}

const problem = (status: number, code: string, message: string, field?: string): Answer =>
  ({ status, body: { error: { code, message, type: 'Error', context: field ? { field } : {} } } })

/** How many CVs a person can have queued or being written at once. */
export const CV_QUEUE_LIMIT = 2

/** The language a CV was written in. */
const languageOf = (cv: Cv) => cv.tailored?.language ?? 'en'

const unwritten = { highlights: null, profile: null, tailored: null, ats: null, preview: null, tailoring: null, written_by: null, model: '', refused: 0, rules_reason: '' as const, limit_until: null, edited_at: null }

/**
 * The cv service in memory, by docs/api/cv.md, writing with the web app's former rules engine (src/test/cv-engine).
 * A CV is queued, then answers `writing` for `writing` reads, then `ready` (or `failed`).
 */
/** What the sample CV says next to sampleProfile: some of it is in the profile, some new, some different. */
export const SAMPLE_CV_IMPORT: CvImport = {
  status: 'ready',
  draft: {
    name: 'Andrei Popescu', headline: 'Senior DevOps Engineer', about: '', email: 'andrei@example.com', phone: '', github: '', linkedin: '', city: 'Iași', country: '',
    skills: ['Python', 'Kubernetes', 'Terraform'],
    experience: [
      { role: 'DevOps Engineer', company: 'Verde Cloud', location: 'Iași', start: '', end: '', tools: [], bullets: [] },
      { role: 'Junior Sysadmin', company: 'Nord Data', location: 'Iași', start: '2018-07', end: '2020-08', tools: ['Linux'], bullets: [{ text: 'Kept 120 servers patched.', result: '' }] },
    ],
    projects: [{ name: 'kubetidy', role: 'Author', url: '', start: '', end: '', tools: ['Go'], bullets: [] }],
    education: [{ level: 'bachelor', field: 'Computer Science', degree: 'BSc Computer Science', school: 'University of Iași', start_year: '2016', end_year: '2020' }],
    certifications: [{ name: 'Certified Kubernetes Administrator', issuer: 'CNCF', issued: '2023-05', expires: '', credential_id: '', url: '' }],
    languages: [{ name: 'English', level: 'C2' }, { name: 'German', level: 'B1' }],
  },
}

export function createCvBackend(sources: CvSources, {
  now = () => new Date('2026-11-25T10:00:00Z'),
  writing = 0,
  failing = false,
  probe = { status: 'unavailable', questions: [] },
  letterWriting = 0,
  letterFailure = '',
  interviewWriting = 0,
  interviewFailure = '',
  storyWriting = 0,
  storyFailure = '',
  practiceThinking = 0,
  practiceFailure = '',
  profileProbe = { status: 'unavailable', questions: [] },
  cvImport = SAMPLE_CV_IMPORT,
}: CvBackendOptions = {}) {
  const cvs: { cv: Cv, pending: number }[] = []
  const imports: number[] = []
  const letters = new Map<string, { recruiter: string, pending: number }>()
  const letterFiles: { id: string, format: string, template: string, text: string }[] = []
  const files: { id: string, format: string, version: string, template: string }[] = []
  const preps = new Map<string, { prep: InterviewPrep, pending: number }>()
  const prepFiles: { id: string, format: string, template: string }[] = []
  const banks = new Map<'en' | 'ro', { bank: StoryBank, pending: number }>()
  const refusedClaims: RefusedClaim[] = []
  let prepIds = 0
  const practices: Practice[] = []
  let practiceIds = 0
  const blankPractice = (jobId: string, language: 'en' | 'ro', round: Round): PracticeSession => ({
    id: null, job_id: jobId, round, language, status: 'none', reason: '', current: 0, total: 0, last_seq: 0, created_at: null, updated_at: null,
  })
  const post = (practice: Practice, list: unknown[]) => {
    list.forEach((message) => {
      practice.session.last_seq += 1
      practice.messages.push({ seq: practice.session.last_seq, message })
    })
    practice.session.updated_at = now().toISOString()
  }
  const place = (practice: Practice) => [practice.surfaceId, practice.questions[practice.session.current - 1]!, practice.session.current, practice.session.total] as const
  const move = (practice: Practice) => {
    const session = practice.session
    if (session.current >= session.total) return end(practice)
    session.current += 1
    session.status = 'asking'
    session.reason = ''
    post(practice, askScreen(...place(practice)))
  }
  const end = (practice: Practice) => {
    practice.session.status = 'done'
    post(practice, summaryScreen(practice.surfaceId, practice.questions.map((item, index) => ({ number: index + 1, text: item.text, verdict: practice.answers[index]?.verdict ?? 'skipped' }))))
  }
  const think = (practice: Practice) => {
    practice.session.status = 'thinking'
    practice.session.reason = ''
    practice.pending = practiceThinking
    post(practice, thinkingScreen(...place(practice), practice.answer))
    if (!practice.pending) answerBack(practice)
  }
  const answerBack = (practice: Practice) => {
    const profile = sources.profile()
    const feedback = profile && !practiceFailure ? practiceFeedback(practice.answer, profile, practice.session.language) : null
    if (!feedback || !feedback.stronger.length) {
      practice.session.status = 'failed'
      practice.session.reason = practiceFailure || 'claude_failed'
      post(practice, failedScreen(...place(practice), practice.answer, practice.session.reason))
      return
    }
    practice.answers[practice.session.current - 1] = { answer: practice.answer, verdict: feedback.verdict, feedback }
    practice.session.status = 'feedback'
    post(practice, feedbackScreen(...place(practice), practice.answer, feedback))
  }
  let claimIds = 0
  const blankPrep = (jobId: string, language: 'en' | 'ro', round: Round): InterviewPrep => ({
    id: null, job_id: jobId, language, round, status: 'none', reason: '', limit_until: null, model: '', refused: 0,
    pitch: [], questions: [], stories: [], ask: [], missing: [], sources: {}, edited_at: null, updated_at: null,
  })
  const blankBank = (language: 'en' | 'ro'): StoryBank => ({ language, status: 'none', reason: '', limit_until: null, stories: [] })
  const prepLanguage = (value: unknown) => (value === undefined || value === null || value === '' ? 'en' : value === 'en' || value === 'ro' ? value : null)
  const prepRound = (value: unknown): Round | null => (value === undefined || value === null || value === '' ? 'other' : ROUNDS.find(round => round === value) ?? null)
  const prepKey = (jobId: string, language: 'en' | 'ro', round: Round) => `${jobId}:${language}:${round}`
  const prepById = (id: string) => [...preps.values()].find(entry => entry.prep.id === id)
  const storyOf = (id: string) => [...banks.values()].map(entry => entry.bank).find(bank => bank.stories.some(story => story.id === id))
  const refusedKeys = () => new Set(refusedClaims.map(claim => claimKey(claim.text)))
  const writeBank = (language: 'en' | 'ro', profile: Profile) => {
    const before = banks.get(language)?.bank.stories ?? []
    const edited = before.filter(story => story.edited_at)
    const written = storyBank(profile, language).filter(story => !edited.some(item => item.id === story.id))
    const bank: StoryBank = storyFailure
      ? { ...blankBank(language), status: 'failed', reason: storyFailure, stories: before }
      : { ...blankBank(language), status: 'ready', stories: [...edited, ...written] }
    banks.set(language, { bank, pending: storyFailure ? 0 : storyWriting })
    return bank
  }
  const none: Letter = { status: 'none', recruiter: '', texts: null, model: '', refused: 0, reason: '', limit_until: null }
  const readyCv = (id: string) => {
    const entry = cvs.find(item => item.cv.id === id)
    return entry && view(entry).status === 'ready' ? entry.cv : null
  }
  const written = (cv: Cv, recruiter: string): Letter => {
    const name = cv.tailored?.name ?? ''
    const first = recruiter.split(' ')[0]
    const hello = first ? `Hi ${first},` : 'Hello,'
    const signed = (closing: string) => (name ? `${closing}\n${name}` : closing)
    return {
      ...none,
      status: 'ready',
      recruiter,
      model: 'claude-sonnet-5-5',
      texts: {
        cover_letter: [`Dear ${recruiter || `${cv.company} hiring team`},`, `You need someone for the ${cv.job_title} role, and I have done this work.`,
          'I would welcome a conversation.', signed('Kind regards,')].join('\n\n'),
        connection_note: `${first ? `Hi ${first}, ` : ''}I applied for the ${cv.job_title} role and would like to connect.`,
        message: { subject: `Application for ${cv.job_title}`, body: `${hello}\n\nI applied for the ${cv.job_title} role today.\n\n${signed('Best regards,')}` },
        follow_up: { subject: `Following up on my application for ${cv.job_title}`, body: `${hello}\n\nI applied last week.\n\n${signed('Best regards,')}` },
      },
    }
  }
  const analyses: string[] = []
  let sequence = 0
  const view = (entry: { cv: Cv, pending: number }): Cv => {
    if (entry.pending > 0) return { ...entry.cv, ...unwritten, status: 'writing' }
    return failing ? { ...entry.cv, ...unwritten, status: 'failed' } : entry.cv
  }
  const readJob = (id: string) => {
    const job = sources.job(id)
    return job ? toEngineJob(jobSchema.parse(job)) : null
  }

  return {
    cvs,
    questions(jobId: string): Answer {
      const job = readJob(jobId)
      if (!job) return problem(404, 'NOT_FOUND', 'Job not found')
      const profile = sources.profile()
      if (!profile) return problem(503, 'DEPENDENCY_UNAVAILABLE', 'profile is unavailable')
      return { status: 200, body: prepQuestions(job, profile) }
    },
    analyses,
    analyze(jobId: string): Answer {
      if (!readJob(jobId)) return problem(404, 'NOT_FOUND', 'Job not found')
      analyses.push(jobId)
      return { status: 202, body: { status: probe.status === 'unavailable' ? 'unavailable' : 'pending' } }
    },
    imports,
    /** Reads an uploaded CV of size bytes: an empty file has no text. */
    importCv(size: number): Answer {
      if (!size) return problem(422, 'VALIDATION_FAILED', 'Upload the CV as a PDF or a DOCX')
      imports.push(size)
      return { status: 200, body: cvImport }
    },
    profileProbe(): Answer {
      return sources.profile() ? { status: 200, body: profileProbe } : problem(503, 'DEPENDENCY_UNAVAILABLE', 'profile is unavailable')
    },
    probe(jobId: string): Answer {
      return readJob(jobId) ? { status: 200, body: probe } : problem(404, 'NOT_FOUND', 'Job not found')
    },
    create(body: unknown): Answer {
      const parsed = cvRequestSchema.safeParse(body)
      if (!parsed.success) return problem(422, 'VALIDATION_FAILED', parsed.error.issues[0]?.message ?? 'Invalid request', String(parsed.error.issues[0]?.path[0] ?? ''))
      const job = readJob(parsed.data.job_id)
      if (!job) return problem(404, 'NOT_FOUND', 'Job not found')
      const profile = sources.profile()
      if (!profile) return problem(503, 'DEPENDENCY_UNAVAILABLE', 'profile is unavailable')
      // A CV already being written for the job is the answer; the person cannot have more than CV_QUEUE_LIMIT in the works.
      const working = cvs.filter(entry => entry.pending > 0)
      const same = working.find(entry => entry.cv.job_id === parsed.data.job_id)
      if (same) return { status: 202, body: view(same) }
      if (working.length >= CV_QUEUE_LIMIT) {
        return { status: 409, body: { error: { code: 'CONSTRAINT_VIOLATION', message: 'too many CVs are being written', type: 'Error', context: { reason: 'cv_queue_full', limit: CV_QUEUE_LIMIT } } } }
      }
      const at = now().toISOString()
      sequence += 1
      const id = `00000000-0000-4000-9000-${String(sequence).padStart(12, '0')}`
      const cv: Cv = { id, created_at: at, updated_at: at, ...generateCv(structuredClone(profile), job, parsed.data, now()) }
      cvs.unshift({ cv, pending: writing })
      return { status: 202, body: { ...cv, ...unwritten, status: 'queued' } }
    },
    get(id: string): Answer {
      const entry = cvs.find(item => item.cv.id === id)
      if (!entry) return problem(404, 'NOT_FOUND', 'CV not found')
      const answer = view(entry)
      entry.pending = Math.max(0, entry.pending - 1)
      return { status: 200, body: answer }
    },
    /** GET /cvs; `view=summary` sends each CV's id, job, status, dates, title and company only. */
    list(jobId: string | null, summary = false): Answer {
      const items = cvs.filter(entry => !jobId || entry.cv.job_id === jobId).map(view)
      return {
        status: 200,
        body: { items: summary ? items.map(({ id, job_id, status, created_at, updated_at, job_title, company }) => ({ id, job_id, status, created_at, updated_at, job_title, company })) : items },
      }
    },
    letters,
    letterFiles,
    files,
    letter(id: string): Answer {
      const cv = cvs.find(item => item.cv.id === id)?.cv
      if (!cv) return problem(404, 'NOT_FOUND', 'CV not found')
      const entry = letters.get(id)
      if (!entry) return { status: 200, body: none }
      if (entry.pending > 0) {
        entry.pending -= 1
        return { status: 200, body: { ...none, status: 'writing', recruiter: entry.recruiter } }
      }
      if (letterFailure) return { status: 200, body: { ...none, status: 'failed', recruiter: entry.recruiter, reason: letterFailure } }
      return { status: 200, body: written(cv, entry.recruiter) }
    },
    writeLetter(id: string, body: unknown): Answer {
      if (!cvs.some(item => item.cv.id === id)) return problem(404, 'NOT_FOUND', 'CV not found')
      if (!readyCv(id)) return problem(409, 'CONSTRAINT_VIOLATION', 'the CV is not ready yet')
      const recruiter = String((body as { recruiter?: unknown } | null)?.recruiter ?? '').trim().split(/\s+/).filter(Boolean).join(' ')
      if (recruiter.length > 80) return problem(422, 'VALIDATION_FAILED', "'recruiter' must be at most 80 characters", 'recruiter')
      letters.set(id, { recruiter, pending: letterWriting })
      return { status: 202, body: { ...none, status: 'writing', recruiter } }
    },
    letterFile(id: string, format: string, template: string, body: unknown): Answer {
      const cv = readyCv(id)
      if (!cv) return problem(404, 'NOT_FOUND', 'CV not found')
      const text = String((body as { text?: unknown } | null)?.text ?? '').trim()
      if (!text) return problem(422, 'VALIDATION_FAILED', "'text' must be 1 to 8000 characters", 'text')
      letterFiles.push({ id, format, template, text })
      return { status: 200, body: { name: cv.file_name.replace('_CV_', '_Cover_Letter_').replace(/\.pdf$/, `.${format}`) } }
    },
    preps,
    prepFiles,
    interviewPrep(jobId: string, languageParam: unknown, roundParam: unknown = null): Answer {
      const language = prepLanguage(languageParam)
      if (!language) return problem(422, 'VALIDATION_FAILED', "'language' must be en or ro", 'language')
      const round = prepRound(roundParam)
      if (!round) return problem(422, 'VALIDATION_FAILED', "'round' must be hr, technical, manager, final or other", 'round')
      const entry = preps.get(prepKey(jobId, language, round))
      if (!entry) return { status: 200, body: blankPrep(jobId, language, round) }
      if (entry.pending > 0) {
        entry.pending -= 1
        return { status: 200, body: { ...entry.prep, status: 'writing' } }
      }
      return { status: 200, body: entry.prep }
    },
    writeInterviewPrep(jobId: string, body: unknown): Answer {
      const language = prepLanguage((body as { language?: unknown } | null)?.language)
      if (!language) return problem(422, 'VALIDATION_FAILED', "'language' must be en or ro", 'language')
      const round = prepRound((body as { round?: unknown } | null)?.round)
      if (!round) return problem(422, 'VALIDATION_FAILED', "'round' must be hr, technical, manager, final or other", 'round')
      const raw = sources.job(jobId)
      if (!raw) return problem(404, 'NOT_FOUND', 'Job not found')
      const profile = sources.profile()
      if (!profile) return problem(503, 'DEPENDENCY_UNAVAILABLE', 'profile is unavailable')
      const bank = banks.get(language)?.bank.status === 'ready' ? banks.get(language)!.bank : interviewFailure ? blankBank(language) : writeBank(language, profile)
      const at = now().toISOString()
      const id = `00000000-0000-4000-9000-${String(prepIds += 1).padStart(12, '0')}`
      const base = { ...blankPrep(jobId, language, round), id, updated_at: at }
      const prep: InterviewPrep = interviewFailure
        ? { ...base, status: 'failed', reason: interviewFailure }
        : { ...base, status: 'ready', model: 'claude-sonnet-5-5', ...interviewPrep(jobSchema.parse(raw), profile, language, round, bank.stories, refusedKeys()) }
      preps.set(prepKey(jobId, language, round), { prep, pending: interviewFailure ? 0 : interviewWriting })
      return { status: 202, body: interviewFailure ? prep : { ...prep, status: 'writing' } }
    },
    editInterviewPrep(id: string, body: unknown): Answer {
      const entry = prepById(id)
      if (!entry) return problem(404, 'NOT_FOUND', 'Interview prep not found')
      if (entry.prep.status !== 'ready' || entry.pending > 0) return problem(409, 'CONSTRAINT_VIOLATION', 'the interview prep is not ready yet')
      const edit = body as InterviewPrepEdit
      const limits = INTERVIEW_LIMITS
      const sentences = (list: unknown, most: number) => Array.isArray(list) && list.length <= most && list.every(item => typeof item === 'string' && item.length <= limits.sentence)
      if (!Array.isArray(edit?.questions) || !Array.isArray(edit.ask) || !Array.isArray(edit.pitch)) return problem(422, 'VALIDATION_FAILED', 'questions, ask and pitch are lists', 'questions')
      if (edit.questions.length > limits.questions || edit.questions.some(item => !entry.prep.questions.some(question => question.id === item.id) || item.text.length > limits.question || item.why.length > limits.why
        || !sentences(item.answer, limits.sentences))) {
        return problem(422, 'VALIDATION_FAILED', 'a question is unknown or too long', 'questions')
      }
      if (edit.ask.length > limits.asks || edit.ask.some(item => item.length > limits.ask)) return problem(422, 'VALIDATION_FAILED', 'a question to ask is too long', 'ask')
      if (!sentences(edit.pitch, limits.pitch) || (edit.pitch.length && entry.prep.round !== 'hr' && entry.prep.round !== 'final')) return problem(422, 'VALIDATION_FAILED', 'the pitch is only for hr and final rounds', 'pitch')
      entry.prep = {
        ...entry.prep,
        questions: edit.questions.map(item => ({ ...entry.prep.questions.find(question => question.id === item.id)!, text: item.text, why: item.why, answer: item.answer })),
        ask: edit.ask,
        pitch: edit.pitch,
        edited_at: now().toISOString(),
      }
      return { status: 200, body: entry.prep }
    },
    banks,
    refusedClaims,
    stories(languageParam: unknown): Answer {
      const language = prepLanguage(languageParam)
      if (!language) return problem(422, 'VALIDATION_FAILED', "'language' must be en or ro", 'language')
      const entry = banks.get(language)
      if (!entry) return { status: 200, body: blankBank(language) }
      if (entry.pending > 0) {
        entry.pending -= 1
        return { status: 200, body: { ...entry.bank, status: 'writing' } }
      }
      return { status: 200, body: entry.bank }
    },
    writeStories(body: unknown): Answer {
      const language = prepLanguage((body as { language?: unknown } | null)?.language)
      if (!language) return problem(422, 'VALIDATION_FAILED', "'language' must be en or ro", 'language')
      const profile = sources.profile()
      if (!profile) return problem(503, 'DEPENDENCY_UNAVAILABLE', 'profile is unavailable')
      const bank = writeBank(language, profile)
      return { status: 202, body: storyFailure ? bank : { ...bank, status: 'writing' } }
    },
    editStory(id: string, body: unknown): Answer {
      const bank = storyOf(id)
      if (!bank) return problem(404, 'NOT_FOUND', 'Story not found')
      const edit = body as Record<string, unknown> | null
      const parts = ['situation', 'task', 'action', 'result', 'reflection'] as const
      if (typeof edit?.title !== 'string' || !edit.title.trim() || edit.title.length > INTERVIEW_LIMITS.title) return problem(422, 'VALIDATION_FAILED', "'title' must be 1 to 120 characters", 'title')
      const long = parts.find(part => typeof edit[part] !== 'string' || (edit[part] as string).length > INTERVIEW_LIMITS.part)
      if (long) return problem(422, 'VALIDATION_FAILED', `'${long}' must be at most 1000 characters`, long)
      const at = bank.stories.findIndex(story => story.id === id)
      const story = { ...bank.stories[at]!, title: edit.title, ...Object.fromEntries(parts.map(part => [part, edit[part] as string])), status: 'ok' as const, edited_at: now().toISOString() }
      bank.stories.splice(at, 1, story)
      return { status: 200, body: story }
    },
    deleteStory(id: string): Answer {
      const bank = storyOf(id)
      if (!bank) return problem(404, 'NOT_FOUND', 'Story not found')
      bank.stories.splice(bank.stories.findIndex(story => story.id === id), 1)
      return { status: 204 }
    },
    listRefusedClaims(): Answer {
      return { status: 200, body: refusedClaims }
    },
    refuseClaim(body: unknown): Answer {
      const input = body as { text?: unknown, interview_prep_id?: unknown } | null
      const text = typeof input?.text === 'string' ? input.text.trim() : ''
      if (!text || text.length > INTERVIEW_LIMITS.sentence) return problem(422, 'VALIDATION_FAILED', "'text' must be 1 to 500 characters", 'text')
      const prepId = input?.interview_prep_id
      const entry = typeof prepId === 'string' ? prepById(prepId) : undefined
      if (prepId !== undefined && !entry) return problem(404, 'NOT_FOUND', 'Interview prep not found')
      const key = claimKey(text)
      const claim = refusedClaims.find(item => claimKey(item.text) === key)
        ?? { id: `00000000-0000-4000-a000-${String(claimIds += 1).padStart(12, '0')}`, text, created_at: now().toISOString() }
      if (!refusedClaims.includes(claim)) refusedClaims.push(claim)
      if (entry) {
        const kept = (sentences: string[]) => sentences.filter(sentence => claimKey(sentence) !== key)
        entry.prep = { ...entry.prep, pitch: kept(entry.prep.pitch), questions: entry.prep.questions.map(question => ({ ...question, answer: kept(question.answer) })) }
      }
      return { status: 201, body: claim }
    },
    deleteRefusedClaim(id: string): Answer {
      const at = refusedClaims.findIndex(claim => claim.id === id)
      if (at < 0) return problem(404, 'NOT_FOUND', 'Refused claim not found')
      refusedClaims.splice(at, 1)
      return { status: 204 }
    },
    interviewPrepFile(id: string, format: string, template: string): Answer {
      const entry = prepById(id)
      if (!entry) return problem(404, 'NOT_FOUND', 'Interview prep not found')
      if (entry.prep.status !== 'ready') return problem(409, 'CONSTRAINT_VIOLATION', 'the interview prep is not ready yet')
      if (format !== 'pdf' && format !== 'docx') return problem(422, 'VALIDATION_FAILED', "'format' must be pdf or docx", 'format')
      prepFiles.push({ id, format, template })
      const name = (sources.profile()?.name ?? '').replace(/[^\p{L}\p{N}]+/gu, '_')
      return { status: 200, body: { name: `${name ? `${name}_` : ''}Interview.${format}` } }
    },
    practices,
    practice(jobId: string, languageParam: unknown, roundParam: unknown): Answer {
      const language = prepLanguage(languageParam)
      if (!language) return problem(422, 'VALIDATION_FAILED', "'language' must be en or ro", 'language')
      const round = prepRound(roundParam)
      if (!round) return problem(422, 'VALIDATION_FAILED', "'round' must be hr, technical, manager, final or other", 'round')
      const latest = practices.filter(item => item.session.job_id === jobId && item.session.language === language && item.session.round === round).at(-1)
      return { status: 200, body: latest?.session ?? blankPractice(jobId, language, round) }
    },
    startPractice(jobId: string, body: unknown): Answer {
      const language = prepLanguage((body as { language?: unknown } | null)?.language)
      if (!language) return problem(422, 'VALIDATION_FAILED', "'language' must be en or ro", 'language')
      const round = prepRound((body as { round?: unknown } | null)?.round)
      if (!round) return problem(422, 'VALIDATION_FAILED', "'round' must be hr, technical, manager, final or other", 'round')
      const entry = preps.get(prepKey(jobId, language, round))
      if (!entry || entry.prep.status !== 'ready' || entry.pending > 0 || !entry.prep.questions.length) {
        return problem(409, 'CONSTRAINT_VIOLATION', 'write the interview prep for this round first')
      }
      const id = `00000000-0000-4000-b000-${String(practiceIds += 1).padStart(12, '0')}`
      const questions = entry.prep.questions.slice(0, 8).map(item => ({ text: item.text, why: item.why, source: item.source ?? undefined }))
      const started = now().toISOString()
      const practice: Practice = {
        session: { ...blankPractice(jobId, language, round), id, status: 'asking', current: 0, total: questions.length, created_at: started, updated_at: started },
        surfaceId: practiceSurface(id), questions, answers: [], messages: [], pending: 0, answer: '',
      }
      practices.push(practice)
      post(practice, [createSurface(practice.surfaceId)])
      move(practice)
      return { status: 201, body: practice.session }
    },
    practiceMessages(id: string, afterParam: unknown): Answer {
      const practice = practices.find(item => item.session.id === id)
      if (!practice) return problem(404, 'NOT_FOUND', 'Practice session not found')
      if (practice.session.status === 'thinking') {
        if (practice.pending > 0) practice.pending -= 1
        else answerBack(practice)
      }
      const after = Number(afterParam ?? 0) || 0
      const { status, reason, last_seq } = practice.session
      return { status: 200, body: { status, reason, last_seq, messages: practice.messages.filter(item => item.seq > after) } }
    },
    practiceAction(id: string, body: unknown): Answer {
      const practice = practices.find(item => item.session.id === id)
      if (!practice) return problem(404, 'NOT_FOUND', 'Practice session not found')
      const input = body as { version?: unknown, action?: { name?: unknown, surfaceId?: unknown, context?: Record<string, unknown> } } | null
      if (input?.version !== '1.0') return problem(422, 'VALIDATION_FAILED', "'version' must be 1.0", 'version')
      if (input.action?.surfaceId !== practice.surfaceId) return problem(422, 'VALIDATION_FAILED', "'surfaceId' is not this session's surface", 'surfaceId')
      const name = String(input.action.name ?? '')
      const allowed = PRACTICE_ACTIONS[name]
      if (!allowed) return problem(422, 'VALIDATION_FAILED', `'name' must be one of ${Object.keys(PRACTICE_ACTIONS).join(', ')}`, 'name')
      if (!allowed.includes(practice.session.status)) return problem(409, 'CONSTRAINT_VIOLATION', `${name} is not taken while the session is ${practice.session.status}`)
      if (name === 'submit_answer') {
        const answer = input.action.context?.answer
        if (typeof answer !== 'string' || !answer.trim() || answer.length > 3000) return problem(422, 'VALIDATION_FAILED', "'answer' must be 1 to 3000 characters", 'answer')
        practice.answer = answer.trim()
        think(practice)
      }
      else if (name === 'retry') think(practice)
      else if (name === 'finish') end(practice)
      else {
        if (name === 'skip') practice.answers[practice.session.current - 1] = { answer: '', verdict: 'skipped', feedback: null }
        move(practice)
      }
      return { status: 202, body: { status: practice.session.status, last_seq: practice.session.last_seq } }
    },
    /** GET /cvs/{id}/profile-entries: the current profile's roles, projects and education as a CV writes them. */
    profileEntries(id: string): Answer {
      const entry = cvs.find(item => item.cv.id === id)
      if (!entry) return problem(404, 'NOT_FOUND', 'CV not found')
      if (entry.pending > 0 || !entry.cv.tailored) return problem(409, 'CONSTRAINT_VIOLATION', 'the CV is not ready yet')
      const job = readJob(entry.cv.job_id)
      const profile = sources.profile()
      if (!profile || !job) return problem(503, 'DEPENDENCY_UNAVAILABLE', 'profile is unavailable')
      const plain = buildDocument(structuredClone(profile), job, { job_id: entry.cv.job_id, skip_roles: [], focus: [], confirmed: [], language: languageOf(entry.cv) }, false, now()).document
      return { status: 200, body: {
        experience: plain.experience.map((item, at) => ({ id: profile.experience[at]!.id, ...item })),
        projects: plain.projects.map((item, at) => ({ id: profile.projects[at]!.id, ...item })),
        education: plain.education.map((item, at) => ({ id: profile.education[at]!.id, ...item })),
      } }
    },
    /** PUT /cvs/{id}/tailored: the person's wording in place of the tailored text. */
    edit(id: string, body: unknown): Answer {
      const entry = cvs.find(item => item.cv.id === id)
      if (!entry) return problem(404, 'NOT_FOUND', 'CV not found')
      const tailored = entry.cv.tailored
      type Entry = { cv?: number, profile?: string, bullets?: string[] }
      const edit = body as { headline: string, summary: string, skills: string[], experience?: string[][], projects?: string[][], additional: string[],
        sections?: string[], experience_order?: number[], projects_order?: number[], photo?: boolean, contact?: string[], links?: string[],
        experience_entries?: Entry[], project_entries?: Entry[], education_entries?: Entry[] } | null
      if (entry.pending > 0 || !tailored || !edit) return problem(409, 'CONSTRAINT_VIOLATION', 'the CV is not ready yet')
      if ((!edit.experience_entries && edit.experience?.length !== tailored.experience.length) || (!edit.project_entries && edit.projects?.length !== tailored.projects.length)) {
        return problem(422, 'VALIDATION_FAILED', 'an edit keeps every role and project of the CV, in its order')
      }
      const clean = (lines: string[]) => lines.map(line => line.trim()).filter(Boolean)
      const fresh = this.profileEntries(id).body as { experience: (CvDocument['experience'][number] & { id: string })[], projects: (CvDocument['projects'][number] & { id: string })[], education: (CvDocument['education'][number] & { id: string })[] } | undefined
      function pick<T extends object>(field: string, entries: Entry[], kept: T[], profiled: (T & { id: string })[] | undefined): (T | null)[] | Answer {
        const seen = new Set<string>()
        const picked = entries.map((item) => {
          const key = item.cv !== undefined ? `cv-${item.cv}` : `profile-${item.profile}`
          if ((item.cv === undefined) === (item.profile === undefined) || seen.has(key)) return null
          seen.add(key)
          const found = item.cv !== undefined ? kept[item.cv] : profiled?.find(candidate => candidate.id === item.profile)
          if (!found) return null
          const { id: _id, ...rest } = found as T & { id?: string }
          return rest as unknown as T
        })
        return picked.includes(null) ? problem(422, 'VALIDATION_FAILED', `'${field}' names an entry that is not there`, field) : picked
      }
      const failed = (value: unknown): value is Answer => !Array.isArray(value)
      let experience = (edit.experience_order ?? tailored.experience.map((_, index) => index)).map(index => ({ ...tailored.experience[index]!, bullets: clean(edit.experience?.[index] ?? []) }))
      if (edit.experience_entries) {
        const picked = pick('experience_entries', edit.experience_entries, tailored.experience, fresh?.experience)
        if (failed(picked)) return picked
        experience = picked.map((item, at) => ({ ...item!, bullets: clean(edit.experience_entries![at]!.bullets ?? []) }))
      }
      let projects = (edit.projects_order ?? tailored.projects.map((_, index) => index)).map(index => ({ ...tailored.projects[index]!, bullets: clean(edit.projects?.[index] ?? []) }))
      if (edit.project_entries) {
        const picked = pick('project_entries', edit.project_entries, tailored.projects, fresh?.projects)
        if (failed(picked)) return picked
        projects = picked.map((item, at) => ({ ...item!, bullets: clean(edit.project_entries![at]!.bullets ?? []) }))
      }
      let education = tailored.education
      if (edit.education_entries) {
        const picked = pick('education_entries', edit.education_entries, tailored.education, fresh?.education)
        if (failed(picked)) return picked
        education = picked.map(item => item!)
      }
      entry.cv = { ...entry.cv, edited_at: now().toISOString(), tailored: { ...tailored, headline: edit.headline.trim(), summary: edit.summary.trim(),
        skills: clean(edit.skills), additional: clean(edit.additional), experience, projects, education,
        contact: edit.contact ? clean(edit.contact) : tailored.contact, links: edit.links ? clean(edit.links) : tailored.links,
        sections: edit.sections ?? tailored.sections, photo: edit.photo ?? tailored.photo } }
      return { status: 200, body: entry.cv }
    },
    remove(id: string): Answer {
      const at = cvs.findIndex(item => item.cv.id === id)
      if (at < 0) return problem(404, 'NOT_FOUND', 'CV not found')
      cvs.splice(at, 1)
      return { status: 204 }
    },
  }
}

export type CvBackend = ReturnType<typeof createCvBackend>

const reply = (answer: Answer) =>
  answer.body === undefined ? new HttpResponse(null, { status: answer.status }) : HttpResponse.json(answer.body as object, { status: answer.status })

/** MSW handlers for the in-memory cv service. */
export function cvServiceHandlers(sources: CvSources, options: CvBackendOptions = {}) {
  const backend = createCvBackend(sources, options)
  return {
    backend,
    handlers: [
      http.get('*/api/cv/v1/jobs/:jobId/questions', ({ params }) => reply(backend.questions(String(params.jobId)))),
      http.post('*/api/cv/v1/jobs/:jobId/analysis', ({ params }) => reply(backend.analyze(String(params.jobId)))),
      http.get('*/api/cv/v1/probe', () => reply(backend.profileProbe())),
      http.post('*/api/cv/v1/cv-imports', async ({ request }) => reply(backend.importCv((await request.arrayBuffer()).byteLength))),
      http.get('*/api/cv/v1/jobs/:jobId/probe', ({ params }) => reply(backend.probe(String(params.jobId)))),
      http.post('*/api/cv/v1/cvs', async ({ request }) => reply(backend.create(await request.json().catch(() => null)))),
      http.get('*/api/cv/v1/cvs', ({ request }) => {
        const params = new URL(request.url).searchParams
        return reply(backend.list(params.get('job_id'), params.get('view') === 'summary'))
      }),
      http.get('*/api/cv/v1/cvs/:id', ({ params }) => reply(backend.get(String(params.id)))),
      http.delete('*/api/cv/v1/cvs/:id', ({ params }) => reply(backend.remove(String(params.id)))),
      http.get('*/api/cv/v1/cvs/:id/profile-entries', ({ params }) => reply(backend.profileEntries(String(params.id)))),
      http.put('*/api/cv/v1/cvs/:id/tailored', async ({ params, request }) => reply(backend.edit(String(params.id), await request.json().catch(() => null)))),
      http.get('*/api/cv/v1/cvs/:id/letter', ({ params }) => reply(backend.letter(String(params.id)))),
      http.post('*/api/cv/v1/cvs/:id/letter', async ({ params, request }) => reply(backend.writeLetter(String(params.id), await request.json().catch(() => null)))),
      http.get('*/api/cv/v1/jobs/:jobId/interview-prep', ({ params, request }) => {
        const query = new URL(request.url).searchParams
        return reply(backend.interviewPrep(String(params.jobId), query.get('language'), query.get('round')))
      }),
      http.post('*/api/cv/v1/jobs/:jobId/interview-prep', async ({ params, request }) => reply(backend.writeInterviewPrep(String(params.jobId), await request.json().catch(() => null)))),
      http.put('*/api/cv/v1/interview-prep/:id', async ({ params, request }) => reply(backend.editInterviewPrep(String(params.id), await request.json().catch(() => null)))),
      http.get('*/api/cv/v1/stories', ({ request }) => reply(backend.stories(new URL(request.url).searchParams.get('language')))),
      http.post('*/api/cv/v1/stories', async ({ request }) => reply(backend.writeStories(await request.json().catch(() => null)))),
      http.put('*/api/cv/v1/stories/:id', async ({ params, request }) => reply(backend.editStory(String(params.id), await request.json().catch(() => null)))),
      http.delete('*/api/cv/v1/stories/:id', ({ params }) => reply(backend.deleteStory(String(params.id)))),
      http.get('*/api/cv/v1/jobs/:jobId/practice', ({ params, request }) => {
        const query = new URL(request.url).searchParams
        return reply(backend.practice(String(params.jobId), query.get('language'), query.get('round')))
      }),
      http.post('*/api/cv/v1/jobs/:jobId/practice', async ({ params, request }) => reply(backend.startPractice(String(params.jobId), await request.json().catch(() => null)))),
      http.get('*/api/cv/v1/practice/:id/messages', ({ params, request }) => reply(backend.practiceMessages(String(params.id), new URL(request.url).searchParams.get('after')))),
      http.post('*/api/cv/v1/practice/:id/actions', async ({ params, request }) => reply(backend.practiceAction(String(params.id), await request.json().catch(() => null)))),
      http.get('*/api/cv/v1/refused-claims', () => reply(backend.listRefusedClaims())),
      http.post('*/api/cv/v1/refused-claims', async ({ request }) => reply(backend.refuseClaim(await request.json().catch(() => null)))),
      http.delete('*/api/cv/v1/refused-claims/:id', ({ params }) => reply(backend.deleteRefusedClaim(String(params.id)))),
      http.get('*/api/cv/v1/interview-prep/:id/file', ({ params, request }) => {
        const query = new URL(request.url).searchParams
        const answer = backend.interviewPrepFile(String(params.id), query.get('format') ?? '', query.get('template') ?? '')
        if (answer.status !== 200) return reply(answer)
        return new HttpResponse('%PDF-interview', { status: 200, headers: { 'content-disposition': `attachment; filename=${(answer.body as { name: string }).name}` } })
      }),
      http.get('*/api/cv/v1/cvs/:id/file', ({ params, request }) => {
        const cv = backend.cvs.find(item => item.cv.id === String(params.id))?.cv
        if (!cv) return reply(problem(404, 'NOT_FOUND', 'CV not found'))
        const query = new URL(request.url).searchParams
        backend.files.push({ id: cv.id, format: query.get('format') ?? '', version: query.get('version') ?? '', template: query.get('template') ?? '' })
        return new HttpResponse('%PDF-cv', { status: 200, headers: { 'content-disposition': `attachment; filename=${cv.file_name}` } })
      }),
      http.post('*/api/cv/v1/cvs/:id/letter/file', async ({ params, request }) => {
        const query = new URL(request.url).searchParams
        const answer = backend.letterFile(String(params.id), query.get('format') ?? '', query.get('template') ?? '', await request.json().catch(() => null))
        if (answer.status !== 200) return reply(answer)
        return new HttpResponse('%PDF-letter', { status: 200, headers: { 'content-disposition': `attachment; filename=${(answer.body as { name: string }).name}` } })
      }),
    ],
  }
}
