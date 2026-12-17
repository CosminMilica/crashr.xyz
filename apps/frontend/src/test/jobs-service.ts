import { http, HttpResponse } from 'msw'
import { jobCardSchema } from '@/features/jobs/api/jobs.schema'
import skillMap from '@/features/jobs/skillmap.json' with { type: 'json' }
import { CATALOG_JOBS } from './jobs-seed'

type Job = (typeof CATALOG_JOBS)[number] & { qualifications?: string[], bonuses?: string[] }
interface Answer { status: number, body?: unknown }

/** A job as the list sends it, by docs/api/jobs.md: no whole ad, the first responsibilities and the start of about. */
const card = (job: Job) => ({
  ...Object.fromEntries(Object.keys(jobCardSchema.shape).map(field => [field, job[field as keyof Job]])),
  about: job.about.slice(0, 300),
  responsibilities: job.responsibilities.slice(0, 3),
})

/** The skill names the service's dictionary knows, as near as the web app can tell: every name in the skill map. */
const dictionary = [...new Set([
  ...skillMap.same.map(group => group[0]!),
  ...Object.entries(skillMap.covers).flatMap(([umbrella, tools]) => [umbrella, ...tools]),
  ...skillMap.close.flatMap(family => family.tools),
  ...skillMap.own,
])]
const escaped = (value: string) => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
const negated = /\b(haven't|have not|hasn't|has not|never|didn't|did not|don't|do not|not used|no experience|nu am|n-am|niciodată)\b/i

/** The skills texts name, each once with its first sentence, leaving out sentences that say it was not done. */
function mentionsIn(texts: string[]) {
  const seen = new Set<string>()
  const mentions: { skill: string, text: string }[] = []
  for (const sentence of texts.flatMap(text => text.split(/[.!?]+(?:\s+|$)|\n+/))) {
    const said = sentence.trim()
    if (!said || negated.test(said)) continue
    const named = dictionary
      .map(skill => ({ skill, at: said.search(new RegExp(`(?<![\\p{L}\\d])${escaped(skill)}(?![\\p{L}\\d])`, 'iu')) }))
      .filter(hit => hit.at >= 0)
      .sort((a, b) => a.at - b.at)
    for (const { skill } of named) {
      if (seen.has(skill.toLowerCase())) continue
      seen.add(skill.toLowerCase())
      mentions.push({ skill, text: said })
    }
  }
  return mentions
}

const plain = (value: string) => value.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()
const unreadable = (reason: string): Answer => ({
  status: 422,
  body: { error: { code: 'PAGE_UNREADABLE', message: 'The page could not be read', type: 'ValidationError', context: { reason } } },
})
const invalid = (field: string, message: string): Answer => ({
  status: 422,
  body: { error: { code: 'VALIDATION_ERROR', message, type: 'ValidationError', context: { field } } },
})

/** What a link reads as when the rules find a job: the prototype's Northwind ad. */
export const LINK_DRAFT = {
  title: 'Platform Engineer', company: 'Northwind Cloud', city: 'Cluj-Napoca', country: 'Romania', work_mode: 'hybrid', level: 'mid',
  years_required: 4, must_have: ['Kubernetes', 'AWS', 'CI/CD', 'GitHub Actions', 'Terraform', 'Linux', 'Docker', 'Python', 'Go'],
  nice_to_have: ['Helm', 'Kafka', 'PostgreSQL'],
  responsibilities: ['Run and evolve our Kubernetes clusters on AWS.', 'Build CI/CD pipelines with GitHub Actions and Terraform.',
    'Improve monitoring and on-call with Prometheus and Grafana.', 'Write runbooks and help developers ship safely.'],
  qualifications: ['4+ years running Kubernetes on AWS.', 'You write Go and PostgreSQL every week.'], bonuses: ['Kafka in production.'],
  about_company: 'Northwind Cloud runs payments for small shops across Europe.', perks: ['Learning budget'],
  about: 'We run the infrastructure behind Northwind payment products and we want releases to be boring.',
  url: 'https://careers.northwind.example/jobs/platform-engineer', source: 'link', read_from: 'json_ld', host: 'careers.northwind.example',
}

/** A simpler reading of the service's role families: the first whose pattern the title or the must-haves match. */
const ROLE_FAMILIES: Record<string, [string, RegExp][]> = {
  DevOps: [['MLOps', /mlops/i], ['SRE', /\bsre\b|site reliability/i], ['Platform', /platform/i], ['Cloud', /cloud/i], ['DevOps', /devops/i], ['Infrastructure', /infrastructure/i]],
  Backend: [['Java', /\bjava\b/i], ['.NET', /\.net|c#/i], ['Node.js', /node/i], ['Python', /python/i], ['Go', /\bgo\b|golang/i]],
}

/** How many of the values are each name, in the names' order, the names none of them is left out. */
const counted = (names: string[], values: string[]) =>
  names.map(name => ({ name, open: values.filter(value => (value ?? '') === name).length })).filter(item => item.open > 0)

/** One point a day for the last `days` up to the summing up, oldest first: the postings of that day. */
function postingDays(days: number, posted: string[]) {
  const last = Date.parse(INSIGHTS_AS_OF.slice(0, 10))
  return Array.from({ length: days }, (_, index) => {
    const day = new Date(last - (days - 1 - index) * 86_400_000).toISOString().slice(0, 10)
    return { day, new: posted.filter(item => item === day).length }
  })
}

/** When the fake service sums up the catalog. */
export const INSIGHTS_AS_OF = '2026-11-28T17:00:00Z'

/** The catalog's companies the fake service counts as Romanian, as boards.yaml marks them for the real one. */
export const ROMANIAN_COMPANIES = ['Bitdefender']

/** How many boards a person can follow. */
export const BOARD_LIMIT = 20

interface BatchLink { position: number, url: string, status: 'queued' | 'reading' | 'added' | 'exists' | 'failed', reason: string | null, job_id: string | null }
interface LinkBatch { id: string, created_at: string, finished_at: string | null, links: BatchLink[] }
const BATCH_LIMIT = 50
const sameLink = (url: string) => url.replace(/#.*$/, '').replace(/\/+$/, '')
/** A job link's last path segment as a title, so the jobs of one batch tell apart: `.../site-reliability` is Site Reliability. */
const titleOf = (url: string) => (new URL(url).pathname.split('/').filter(Boolean).at(-1) ?? '').split('-').filter(Boolean)
  .map(word => word[0]!.toUpperCase() + word.slice(1)).join(' ')

/**
 * The jobs service in memory, by docs/api/jobs.md: the catalog, the jobs the person adds, and reading
 * an ad. A link's host decides how reading it fails: linkedin.com, empty., down., huge., or 10.0.0.1.
 */
export function createJobsBackend() {
  const jobs: Job[] = structuredClone(CATALOG_JOBS)
  let sequence = 0
  const find = (id: string) => jobs.find(job => job.id === id)

  const boards: { platform: string, board: string, company: string, followed_at: string }[] = []
  /** The daily snapshots the insights' trend reads; none until a test adds them. */
  const trend: { day: string, open: number, new: number, closed: number }[] = []
  /** Each skill's change against older snapshots, by name; none until a test sets one. */
  const skillChanges: Record<string, { change_7d?: number | null, change_30d?: number | null }> = {}
  /** The person's batch of links: each read of it reads two more, as the service does a few at a time. */
  const links: { batch: LinkBatch | null, batches: number } = { batch: null, batches: 0 }
  const running = (batch: LinkBatch) => batch.links.some(link => link.status === 'queued' || link.status === 'reading')
  const batchView = (batch: LinkBatch) => {
    const counts = { queued: 0, reading: 0, added: 0, exists: 0, failed: 0 }
    for (const link of batch.links) counts[link.status]++
    return { ...batch, status: running(batch) ? 'running' : 'done', counts, links: batch.links.map(link => ({ ...link })) }
  }

  return {
    jobs,
    boards,
    trend,
    skillChanges,
    /** The catalog summed up by docs/api/jobs.md: the areas ignore the area filter, the skills are the top 40 in it. */
    insights(params: URLSearchParams): Answer {
      const week = Date.parse(INSIGHTS_AS_OF) - 7 * 86_400_000
      const catalog = jobs.filter(job => !job.added_by_me)
      const picked = params.getAll('area')
      const scope = catalog.filter(job => !picked.length || job.areas.some(area => picked.includes(area)))
      const fresh = (job: Job) => Date.parse(job.created_at) >= week
      const areas = [...new Set(catalog.flatMap(job => job.areas))].map((name) => {
        const inArea = catalog.filter(job => job.areas.includes(name))
        return { name, open: inArea.length, new_7d: inArea.filter(fresh).length }
      })
      const skills = new Map<string, { name: string, open: number, must: number, nice: number, share: number, new_7d: number, change_7d: number | null, change_30d: number | null }>()
      for (const job of scope) {
        for (const [names, must] of [[job.must_have, true], [job.nice_to_have, false]] as const) {
          for (const name of names) {
            const skill = skills.get(name) ?? { name, open: 0, must: 0, nice: 0, share: 0, new_7d: 0, change_7d: null, change_30d: null, ...skillChanges[name] }
            skills.set(name, skill)
            skill.open++
            if (must) skill.must++
            else skill.nice++
            if (fresh(job)) skill.new_7d++
          }
        }
      }
      const top = [...skills.values()].map(skill => ({ ...skill, share: skill.open / Math.max(1, scope.length) }))
        .sort((a, b) => b.open - a.open || a.name.localeCompare(b.name)).slice(0, 40)
      const titles = new Map<string, number>()
      for (const job of scope) {
        const name = job.title.replace(/\(.*?\)|\s[-–|].*$/g, '').replace(/\b(senior|junior|mid|lead|sr\.?|jr\.?)\b/gi, '').replace(/\s+/g, ' ').trim()
        titles.set(name, (titles.get(name) ?? 0) + 1)
      }
      const common = [...titles].map(([name, open]) => ({ name, open })).sort((a, b) => b.open - a.open || a.name.localeCompare(b.name)).slice(0, 8)
      const families = picked.length === 1 ? ROLE_FAMILIES[picked[0]!] ?? [] : []
      const roles = new Map<string, number>()
      let other = 0
      for (const job of families.length ? scope : []) {
        const family = families.find(([, pattern]) => pattern.test(`${job.title} ${job.must_have.join(' ')}`))
        if (family) roles.set(family[0], (roles.get(family[0]) ?? 0) + 1)
        else other++
      }
      return {
        status: 200,
        body: {
          as_of: INSIGHTS_AS_OF, open: scope.length, new_7d: scope.filter(fresh).length, closed_7d: 0, areas, skills: top, titles: common, trend,
          postings: postingDays(Number(params.get('days') ?? 90) || 90, scope.map(job => job.created_at.slice(0, 10))),
          levels: counted(['junior', 'mid', 'senior', 'lead', ''], scope.map(job => job.level)),
          work_modes: counted(['remote', 'hybrid', 'onsite', ''], scope.map(job => job.work_mode)).sort((a, b) => b.open - a.open),
          cities: counted([...new Set(scope.map(job => job.city).filter(Boolean))], scope.map(job => job.city)).sort((a, b) => b.open - a.open || a.name.localeCompare(b.name)).slice(0, 8),
          roles: [...roles].map(([name, open]) => ({ name, open })).sort((a, b) => b.open - a.open || a.name.localeCompare(b.name)), roles_other: other,
        },
      }
    },
    list(params: URLSearchParams): Answer {
      const q = plain(params.get('q') ?? '')
      const city = plain(params.get('city') ?? '')
      const country = plain(params.get('country') ?? '')
      const remote = params.get('include_remote') === 'true'
      const areas = params.getAll('area')
      const domains = params.getAll('domain')
      const level = params.get('level') ?? ''
      const romanian = params.get('romanian') === 'true'
      const ids = (params.get('ids') ?? '').split(',').filter(Boolean)
      const limit = Math.min(2000, Math.max(1, Number(params.get('limit') ?? 2000) || 2000))
      const offset = Number(params.get('offset') ?? 0)
      if (!Number.isInteger(offset) || offset < 0) return invalid('offset', "'offset' must be a whole number, 0 or more")
      if (ids.length) {
        const picked = jobs.filter(job => ids.includes(job.id))
        return { status: 200, body: { items: picked.slice(offset, offset + limit).map(card), total: picked.length } }
      }
      const items = jobs.filter((job) => {
        const hay = plain(`${job.title} ${job.company} ${job.must_have.join(' ')} ${job.nice_to_have.join(' ')}`)
        return (!q || hay.includes(q))
          && (!city || plain(job.city) === city || (remote && job.work_mode === 'remote'))
          && (!country || plain(job.country) === country)
          && (!areas.length || job.areas.some(area => areas.includes(area)))
          && (!domains.length || job.domains.some(domain => domains.includes(domain)) || (job.added_by_me && !job.domains.length))
          && (!level || job.level === level)
          && (!romanian || ROMANIAN_COMPANIES.includes(job.company))
      }).sort((a, b) => b.created_at.localeCompare(a.created_at))
      return { status: 200, body: { items: items.slice(offset, offset + limit).map(card), total: items.length } }
    },
    get(id: string): Answer {
      const job = find(id)
      return job ? { status: 200, body: job } : { status: 404, body: { error: { code: 'NOT_FOUND', message: 'Job not found' } } }
    },
    findSkills(body: { texts?: string[] }): Answer {
      return { status: 200, body: { mentions: mentionsIn(body.texts ?? []) } }
    },
    read(body: { url?: string, text?: string, title?: string, company?: string }): Answer {
      if (body.text !== undefined) {
        if (body.text.trim().length < 80) return invalid('text', 'text must be at least 80 characters')
        const lines = body.text.split('\n').map(line => line.trim()).filter(Boolean)
        return {
          status: 200,
          body: {
            ...LINK_DRAFT, title: body.title || lines[0]!, company: body.company || '', city: /bra[sș]ov/i.test(body.text) ? 'Brașov' : '',
            work_mode: /hibrid|hybrid/i.test(body.text) ? 'hybrid' : '', must_have: ['Linux', 'Docker', 'Terraform'], nice_to_have: ['Kubernetes'],
            responsibilities: lines.filter(line => line.startsWith('-')).map(line => line.slice(1).trim()), years_required: null, level: '',
            url: body.url ?? '', source: 'text', read_from: 'text', host: '',
          },
        }
      }
      const url = body.url ?? ''
      if (!/^https?:\/\//i.test(url)) return invalid('url', 'url must be an http(s) link')
      const host = url.replace(/^https?:\/\//i, '').split('/')[0]!
      if (/linkedin\.com$|glassdoor\./i.test(host)) return unreadable('login_required')
      if (host.startsWith('empty.')) return unreadable('no_job_data')
      if (host.startsWith('down.')) return unreadable('fetch_failed')
      if (host.startsWith('huge.')) return unreadable('too_large')
      if (/^(10\.|127\.|localhost)/.test(host)) return unreadable('blocked_address')
      if (host.startsWith('odd.')) return unreadable('something_new')
      return { status: 200, body: { ...LINK_DRAFT, url, host } }
    },
    create(body: Record<string, unknown>): Answer {
      if (!String(body.title ?? '').trim()) return invalid('title', 'title is required')
      if (body.source === 'catalog') return invalid('source', 'source must be link or text')
      sequence += 1
      const input = body as Partial<Job>
      const job = {
        ...(body as unknown as Job), about_company: input.about_company ?? '', perks: input.perks ?? [], qualifications: input.qualifications ?? [],
        bonuses: input.bonuses ?? [], id: `00000000-0000-4000-9000-${String(sequence).padStart(12, '0')}`, product: '', areas: [], domains: [],
        sample: false, added_by_me: true, created_at: `2026-12-0${sequence}T08:00:00Z`,
      }
      jobs.unshift(job)
      return { status: 201, body: job }
    },
    boardOf(link: string): Answer {
      const found = boardOfLink(link)
      if (!found) return { status: 404, body: { error: { code: 'NOT_FOUND', message: 'Board not found' } } }
      const followed = boards.find(item => item.platform === found.platform && item.board === found.board)
      return { status: 200, body: { ...found, company: followed?.company ?? '', imported: Boolean(followed) } }
    },
    follow(body: { url?: string, company?: string }): Answer {
      const found = boardOfLink(body.url ?? '')
      if (!found) return invalid('url', "'url' must be a job link on a board crashr reads")
      const followed = boards.find(item => item.platform === found.platform && item.board === found.board)
      if (followed) return { status: 201, body: followed }
      if (boards.length >= BOARD_LIMIT) {
        return { status: 409, body: { error: { code: 'CONSTRAINT_VIOLATION', message: 'too many boards followed', type: 'Error', context: { reason: 'too_many_boards', limit: BOARD_LIMIT } } } }
      }
      const board = { ...found, company: (body.company ?? '').trim(), followed_at: new Date().toISOString() }
      boards.push(board)
      return { status: 201, body: board }
    },
    links,
    startBatch(body: { urls?: unknown }): Answer {
      const urls = (Array.isArray(body.urls) ? body.urls : []).map(url => String(url).trim()).filter(Boolean)
      if (!urls.length || urls.length > BATCH_LIMIT) return invalid('urls', `'urls' holds 1 to ${BATCH_LIMIT} links`)
      const bad = urls.findIndex(url => !/^https?:\/\/\S+$/i.test(url) || url.length > 2000)
      if (bad >= 0) {
        return { status: 422, body: { error: { code: 'VALIDATION_ERROR', message: `'urls' item ${bad} is not an http(s) link`, type: 'ValidationError', context: { field: 'urls', index: bad } } } }
      }
      if (links.batch && running(links.batch)) {
        return { status: 409, body: { error: { code: 'CONSTRAINT_VIOLATION', message: 'a batch is running', type: 'Error', context: { reason: 'batch_running' } } } }
      }
      const kept = urls.filter((url, index) => urls.findIndex(other => sameLink(other) === sameLink(url)) === index)
      links.batches += 1
      links.batch = {
        id: `00000000-0000-4000-b000-${String(links.batches).padStart(12, '0')}`, created_at: new Date().toISOString(), finished_at: null,
        links: kept.map((url, position) => ({ position, url, status: 'queued', reason: null, job_id: null })),
      }
      return { status: 202, body: batchView(links.batch) }
    },
    getBatch(): Answer {
      const batch = links.batch
      if (!batch) return { status: 404, body: { error: { code: 'NOT_FOUND', message: 'Batch not found' } } }
      for (const link of batch.links.filter(item => item.status === 'queued' || item.status === 'reading').slice(0, 2)) {
        const known = jobs.find(job => job.url && sameLink(job.url) === sameLink(link.url))
        if (known) {
          Object.assign(link, { status: 'exists', job_id: known.id })
          continue
        }
        const read = this.read({ url: link.url })
        if (read.status !== 200) {
          const reason = (read.body as { error?: { context?: { reason?: string } } }).error?.context?.reason ?? 'fetch_failed'
          Object.assign(link, { status: 'failed', reason })
          continue
        }
        const { host: _host, ...draft } = read.body as typeof LINK_DRAFT
        const added = this.create({ ...draft, title: titleOf(link.url) || draft.title }).body as Job
        Object.assign(link, { status: 'added', job_id: added.id })
      }
      batch.links.filter(item => item.status === 'queued').slice(0, 2).forEach((link) => {
        link.status = 'reading'
      })
      if (!running(batch)) batch.finished_at ??= new Date().toISOString()
      return { status: 200, body: batchView(batch) }
    },
    clearBatch(): Answer {
      links.batch = null
      return { status: 204 }
    },
    remove(id: string): Answer {
      const job = find(id)
      if (!job || !job.added_by_me) return { status: 404, body: { error: { code: 'NOT_FOUND', message: 'Job not found' } } }
      jobs.splice(jobs.indexOf(job), 1)
      return { status: 204 }
    },
  }
}

/** The board platforms the service reads, by the link's host: a simpler reading of the service's rules. */
function boardOfLink(link: string): { platform: string, board: string } | null {
  let url: URL
  try {
    url = new URL(link)
  }
  catch {
    return null
  }
  const first = url.pathname.split('/').filter(Boolean)[0] ?? ''
  const platform = /greenhouse\.io$/.test(url.hostname) ? 'greenhouse'
    : url.hostname === 'jobs.lever.co' ? 'lever'
      : url.hostname === 'jobs.ashbyhq.com' ? 'ashby'
        : url.hostname === 'jobs.smartrecruiters.com' ? 'smartrecruiters'
          : /\.myworkdayjobs\.com$/.test(url.hostname) ? 'workday'
            : /^[^.]+\.bamboohr\.com$/.test(url.hostname) ? 'bamboohr' : ''
  if (!platform || (!first && platform !== 'bamboohr')) return null
  const board = platform === 'workday' ? `${url.hostname}/${first}` : platform === 'bamboohr' ? url.hostname.split('.')[0]! : first
  return { platform, board }
}

export type JobsBackend = ReturnType<typeof createJobsBackend>

const reply = ({ status, body }: Answer) => (body === undefined ? new HttpResponse(null, { status }) : HttpResponse.json(body as object, { status }))

/** The jobs backend behind MSW, for unit and integration tests. */
export function jobsServiceHandlers(backend: JobsBackend = createJobsBackend()) {
  const BASE = '*/api/jobs/v1/jobs'
  return {
    backend,
    handlers: [
      http.get(BASE, ({ request }) => reply(backend.list(new URL(request.url).searchParams))),
      http.post(`${BASE}/read`, async ({ request }) => reply(backend.read(await request.json() as never))),
      http.post(`${BASE}/skills`, async ({ request }) => reply(backend.findSkills(await request.json() as never))),
      http.get(`${BASE}/batch`, () => reply(backend.getBatch())),
      http.post(`${BASE}/batch`, async ({ request }) => reply(backend.startBatch(await request.json() as never))),
      http.delete(`${BASE}/batch`, () => reply(backend.clearBatch())),
      http.get(`${BASE}/:id`, ({ params }) => reply(backend.get(String(params.id)))),
      http.post(BASE, async ({ request }) => reply(backend.create(await request.json() as never))),
      http.delete(`${BASE}/:id`, ({ params }) => reply(backend.remove(String(params.id)))),
      http.get('*/api/jobs/v1/insights', ({ request }) => reply(backend.insights(new URL(request.url).searchParams))),
      http.get('*/api/jobs/v1/boards/of', ({ request }) => reply(backend.boardOf(new URL(request.url).searchParams.get('url') ?? ''))),
      http.post('*/api/jobs/v1/boards', async ({ request }) => reply(backend.follow(await request.json() as never))),
    ],
  }
}
