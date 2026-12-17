# Jobs API

Service: `services/jobs` (Go). The browser calls `/api/jobs/v1/...`; Traefik and the Vite proxy rewrite it to
`/api/v1/...` on the service. JSON is `snake_case`. Errors use the service's existing error envelope, with
`context.field` on validation errors. Every request is signed in through the gatekeeper (Keycloak); a person is a tenant, and row-level security keeps each tenant's rows from every other. The jobs a person adds are theirs; the catalog is everyone's.

The service holds three kinds of jobs: the **catalog** (empty for now), the jobs it **imports** from company job
boards (see Importing below), and the jobs a person **adds** from a link or pasted text. It reads job ads with rules
and a skills dictionary only, never with an LLM. Matching against the profile stays in the web app for now.

## Endpoints

| Method | Path (service side) | Body | Response |
| --- | --- | --- | --- |
| GET | `/api/v1/jobs` | query: `q`, `city`, `country`, `include_remote`, `area`, `domain`, `level`, `romanian`, `ids`, `limit`, `offset`, `role` | 200 `{ items: [JobCard], total }` |
| GET | `/api/v1/jobs/{id}` | query: `role` | 200 `Job` |
| POST | `/api/v1/jobs/read` | `{ url }` or `{ text, title?, company?, url? }` | 200 `JobDraft` |
| POST | `/api/v1/jobs/skills` | `{ texts }`: at most 400 texts of at most 4000 characters | 200 `{ mentions: [{ skill, text }] }`; 422 past the limits |
| POST | `/api/v1/jobs` | `JobInput` | 201 `Job` |
| POST | `/api/v1/jobs/batch` | `{ urls: [string] }` | 202 `Batch`; 409 while one runs; 422 `urls` (see Batches of links) |
| GET | `/api/v1/jobs/batch` | | 200 `Batch`, the caller's latest; 404 when there is none |
| DELETE | `/api/v1/jobs/batch` | | 204, also when there is none |
| PUT | `/api/v1/jobs/{id}/requirements` | `{ must_have, nice_to_have }` | 200 `Job`; 403 for any caller but the cv service |
| GET | `/api/v1/jobs/unread` | query: `limit` (1–50, 10 by default) | 200 `{ items: [Job] }`; 403 for any caller but the cv service |
| PUT | `/api/v1/jobs/{id}/read-tried` | | 204; 403 for any caller but the cv service; 404 for a job that is not a catalog job |
| DELETE | `/api/v1/jobs/{id}` | | 204 |
| GET | `/api/v1/boards/of` | query: `url` | 200 `BoardOf`; 404 when the link is on no board crashr reads |
| POST | `/api/v1/boards` | `{ url, company }` | 201 `Board`; 409 past 20 boards; 422 when the board's list does not read |
| GET | `/api/v1/insights` | query: `area`, `days` | 200 `Insights` |

- `GET /jobs` returns the catalog, the imported jobs still open and the caller's own jobs (`added_by_me: true`),
  newest first (by `posted_at`, else `created_at`, then by `id`, so the order is stable for paging), at most `limit`
  (1–2000, 2000 by default), after skipping the first `offset` (a whole number from 0, 0 by default; 422 on `offset`
  otherwise); other people's added jobs are never visible. To read every job, ask with `limit` and `offset` until
  `items` adds up to `total`; a job that closes between two pages can be missed until the next read. Filters: `q` matches title, company and requirements (case- and diacritics-insensitive: `contabil sef` finds
  `Contabil şef`); `city` matches the city
  (case- and diacritics-insensitive: `Iasi` finds `Iași`); `include_remote=true` also keeps remote jobs when `city` is
  set; `country` matches the country; `area` may repeat; `domain` may repeat, each one of `it`, `banking`, `accounting`,
  `finance`, `insurance`, `hr`, and keeps the jobs in any of them plus the caller's added jobs in none; `level` is one of
  the level values; `romanian=true` keeps the jobs imported from the companies `boards.yaml` marks `romanian` (founded in
  Romania, whoever owns them now). `ids` (comma-separated, at
  most 200) returns those jobs only, closed ones included: Saved uses it. `total` is how many jobs the filters find,
  whatever `limit` and `offset` (also when `items` stops at `limit`, and on an empty page past the end). Each item is a `JobCard`: a `Job` without the whole ad (`qualifications`,
  `bonuses`, `about_company`, `product`, `perks`, `read_from`), with its first 3 `responsibilities` and the first 300
  characters of `about`; `GET /jobs/{id}` has the whole ad. The response is gzip-compressed when the client accepts it.
  `role` (on `GET /jobs` and `GET /jobs/{id}`; may repeat, up to 8 of up to 80 characters) names the roles the person
  wants: each job comes back with `role_similarity`, how close its ad reads to the closest of them (see below).
- `GET /jobs/{id}` and `DELETE /jobs/{id}`: an unknown id, a non-UUID id or another person's job is 404; deleting a
  catalog job is 404 too.
- `PUT /jobs/{id}/requirements` replaces the requirements of a job the caller sees with the cv service's analysis of
  the ad, cleaned by the same rules as `POST /jobs`, and sets `requirements_from: analysis`. A catalog or imported
  job's ad is the same for everyone, so its analysis is shared. Only the cv service's own service token may call it:
  a gatekeeper `client_credentials` token whose `sub` and `azp` are `svc-cv`, with no `act` chain and the `jobs:write`
  scope. Any other signed-in caller, a person or another service, is 403 `PERMISSION_DENIED`; without a token it is
  401. Another person's job is 404.
- `GET /jobs/unread` lists the catalog and imported jobs whose requirements the cv service should read
  (docs/plans/2026-12-10-catalog-requirements.md): open, with no owner, `requirements_from: rules` with empty
  `must_have` and `nice_to_have`, an ad text of at least 300 characters (`about`, `responsibilities` and
  `qualifications` together), and no try to read them within the last 7 days. Newest first (by `posted_at`, jobs
  without one last, then `created_at`), at most `limit`, each the whole `Job`. `PUT /jobs/{id}/read-tried` records a
  try now, whatever its outcome; an import that brings a changed ad (`ad_hash`) clears it. Both take the same token as
  `PUT /jobs/{id}/requirements`.
- `POST /jobs/skills` saves nothing. It reads a person's own texts (their summary, highlights and notes) with the same skills dictionary as the ads, and returns each skill once with the first sentence that names it. A sentence that says the person has not done something ("I haven't used Jenkins", "nu am folosit") names nothing. The web app offers the skills the profile does not show yet; the person adds them or sets them aside.
- `POST /jobs/read` saves nothing. It returns what the rules read, for the person to check and edit.
- `POST /boards` follows the board of a job link (company required, at most 120 characters; a link on no board crashr
  reads is 422 on `url`). Following a listed or followed board again returns it as it is and imports nothing. A person
  may follow at most 20 boards (the boards they followed first); past that it is 409
  `{ code: CONSTRAINT_VIOLATION, context: { reason: "too_many_boards", limit: 20 } }`. With the importer on, the
  board's list is read before the board is kept: a list that does not read is 422 `PAGE_UNREADABLE` with
  `context.reason`, and nothing is kept. The board takes the company its jobs name (the board's own data), and the
  request's `company` only when they name none. A newly followed board is then imported in the background by one
  worker, a board at a time, under the importer's lock. Followed boards are shared, like the jobs imported from them.
- `GET /insights` sums up the job market from the catalog and imported jobs; the jobs people add are never counted.
  Its counts are read in one snapshot; where the importer runs, a summary is kept in memory, by `area`, `days` and UTC
  day, until the importer writes jobs or a snapshot, and at most 10 minutes (`as_of` is when it was counted).
  `area` may repeat and matches like `GET /jobs`'s (case- and diacritics-insensitive, any of them); `days` is the
  trend window, 1–365, 90 by default (422 on `days` otherwise). `open`, `new_7d` (open jobs posted in the last 7 days:
  `posted_at`, else `created_at`), `closed_7d`, `skills` and `trend` are over the jobs in the areas asked, or all of them; `areas` is always
  every area of the open jobs, most open first, whatever the filter. `skills` are the 40 skills most open jobs ask for
  (ties by name), grouped case-insensitively under their most common spelling: `must` counts the open jobs with the
  skill in `must_have`, `nice` the ones with it only in `nice_to_have`, `open` is `must + nice`, `share` is `open`
  over the scope's open jobs, to 3 decimals (0 when there are none), and `new_7d` counts the open jobs with it posted
  in the last 7 days. `change_7d` and `change_30d` are `open` minus the skill's `open` in the latest snapshot at least 7 and 30 days
  old, from the skill rows of the one `area` asked or of every job without `area`; `null` with several areas, without
  such a snapshot, or when that snapshot has no row for the skill (fewer than 3 open jobs then). `trend` is one point per snapshot day in the last `days` days (today included), oldest first: the
  `all` rows without `area`, else the areas' rows summed (a job in two areas asked counts twice). Lists are `[]` when
  empty, never `null`. `titles` are the 8 most common titles of the
  scope's open jobs, case-insensitively, without a leading seniority word ("Senior", "Lead", "Staff"), a trailing grade
  ("II") or what follows a dash, an `@`, a `|`, a comma or a bracket, most open first. With exactly one `area` that has role families
  (`extract.AreaRoles`: DevOps, Backend by language, Data, AI, QA, Security), `roles` counts its open jobs by family, the
  first family whose pattern matches the title, most open first, and `roles_other` the jobs in none; otherwise `[]`
  and 0. `levels` counts the scope's open jobs by level (junior, mid, senior, lead, then `""` for
  the ones that do not say; only the levels present), `work_modes` by work mode (`""` the same) and `cities` by city,
  the 8 with most open jobs (the canonical name, jobs without a city left out); both most open first. `postings` is one point per
  day of the `days` window, oldest first, zero days included: the scope's catalog jobs posted that day (`posted_at`,
  else `created_at`, in UTC), open or closed.

## Shapes

```text
Job       { id, title, company, city, country, work_mode, level, years_required,
            must_have: [string], nice_to_have: [string], responsibilities: [string],
            qualifications: [string], bonuses: [string],
            about, about_company, product, perks: [string], areas: [string], domains: [string],
            url, source, read_from, requirements_from, sample, added_by_me, created_at,
            origin, posted_at, closed_at, closes_at, role_similarity }
JobInput  { title, company, city, country, work_mode, level, years_required, must_have, nice_to_have,
            responsibilities, qualifications?, bonuses?, about, about_company?, perks?, url, source, read_from }
JobDraft  JobInput + { host }
Batch     { id, status, created_at, finished_at, counts: { queued, reading, added, exists, failed }, links: [BatchLink] }
BatchLink { position, url, status, reason, job_id }
BoardOf   { platform, board, company, imported }
Board     { company, platform, board, followed_at }
Insights  { as_of, open, new_7d, closed_7d,
            areas: [{ name, open, new_7d }],
            skills: [{ name, open, must, nice, share, new_7d, change_7d, change_30d }],
            titles: [{ name, open }],
            roles: [{ name, open }], roles_other,
            levels: [{ name, open }], work_modes: [{ name, open }], cities: [{ name, open }],
            postings: [{ day, new }],
            trend: [{ day, open, new, closed }] }
```

| Field | Values |
| --- | --- |
| `work_mode` | `""`, `remote`, `hybrid`, `onsite` |
| `level` | `""`, `junior`, `mid`, `senior`, `lead` |
| `years_required` | `null` or 0–40 |
| `source` | `catalog`, `import`, `link`, `text` |
| `origin` | the job board platform of an imported job (`greenhouse`, `lever`, `lever-eu`, `ashby`, `workday`, `smartrecruiters`, `bamboohr`, `recruitee`, `workable`, `anofm`, `posturi-gov`, `posta-romana`, `bnr`, `sitemap`, `avature`, `mingle`, `banca-transilvania`, `libra`, `raiffeisen`, `patria`, `procredit`, `dedeman`, `digi`), else `""` |
| `posted_at` | when the board published an imported job, else `null` |
| `closed_at` | when an imported job closed (its board stopped listing it, no list showed it for 14 days, its last day to apply passed, or its board shows it cancelled), or a job added from a link closed (its link answered 404 or 410), else `null` |
| `role_similarity` | with `role`: the cosine, 0 to 1 (to four decimals), of the embedding of the ad (title, requirements, the first 8 responsibilities) and of the embedding of each named role, the highest. The embeddings are the local model's (`bge-m3`, through the agents service); a catalog job's vector is made once, in the background, from the first request that meets it, and kept (`job_embeddings`), and made again when its `ad_hash` changes. A role's vector is the person's and is kept too (`role_embeddings`), so a restart or a model that is off later keeps the similarity of the roles already embedded. A job with no vector yet, no `role` in the request, or no model running (`AGENTS_SERVICE_URL` unset or the model off) has `null`; a later request has the vector. A request never waits for the model: roles and ads with no vector yet are embedded in the background (each job once, whoever asked), every job is `null` until the roles have theirs, and after a failure the model is left alone for a minute. The web app and the cv service scale the match score by it |
| `closes_at` | the end of the last day to apply for an imported job, where its board states one (`posturi-gov`), else `null`; `GET /jobs` cards carry it too |
| `read_from` | `ats_api` (the job board's public API, see below), `json_ld` (the page's schema.org `JobPosting`), `page_text` (the page's main text), `text` (pasted), `""` for catalog jobs |
| `requirements_from` | `rules` (read when the job was added) or `analysis` (Claude's reading of the ad, through the cv service) |
| `host` | the link's host name, or `""` |

Strings are never null (`""` when unset), arrays never null (`[]`).

## Rules for `POST /jobs` (422 otherwise)

| Field | Rule |
| --- | --- |
| `title` | required, at most 160 characters |
| `company`, `city`, `country` | at most 120 characters |
| `must_have`, `nice_to_have` | trimmed, empty and case-insensitive duplicates dropped (also across the two lists, `must_have` wins), at most 40 each, each at most 60 characters |
| `responsibilities` | trimmed, empty dropped, at most 30, each at most 400 characters |
| `about` | at most 4000 characters |
| `url` | empty or an `http(s)` URL, at most 2000 characters |
| `source` | `link` or `text` (`catalog` is refused) |

## Reading a job (`POST /jobs/read`)

| Input | Rule |
| --- | --- |
| `url` | required for a link; `http`/`https` only, at most 2000 characters |
| `text` | at least 80 characters, at most 50000 |
| `title`, `company` | optional hints; when set they win over what the rules read |

**Fetching a link** (server side): at most 3 redirects, 10 s, `text/html` (or `application/json` for the board APIs)
only; at most 2 MB for a page and 10 MB for a board API answer (Ashby returns the whole board). Every hop resolves the host and refuses loopback, private, link-local, multicast and unspecified
addresses (no SSRF). The link is read in this order:

1. **A known job board's public API** (`read_from: ats_api`), chosen from the link's shape; no key needed:

   | Link | API call |
   | --- | --- |
   | `boards.greenhouse.io/{board}/jobs/{id}`, `job-boards.greenhouse.io/{board}/jobs/{id}` (also their `.eu.` hosts), any URL with `gh_jid={id}` and a known board | `boards-api.greenhouse.io/v1/boards/{board}/jobs/{id}` |
   | `jobs.lever.co/{site}/{id}` (also `jobs.eu.lever.co`) | `api.lever.co/v0/postings/{site}/{id}` (`api.eu.lever.co` for the EU host) |
   | `jobs.ashbyhq.com/{board}/{id}` | `api.ashbyhq.com/posting-api/job-board/{board}`, the posting with that id |
   | `jobs.smartrecruiters.com/{company}/{id}` | `api.smartrecruiters.com/v1/companies/{company}/postings/{id}` |
   | `{company}.bamboohr.com/careers/{id}` | `{company}.bamboohr.com/careers/{id}/detail` |
   | `{company}.recruitee.com/o/{slug}` | `{company}.recruitee.com/api/offers/`, the offer with that slug |
   | `apply.workable.com/{slug}/j/{shortcode}` | `apply.workable.com/api/v1/widget/accounts/{slug}?details=true`, the job with that shortcode |

   Title, company, location and remote flags come from the API's fields; the description HTML (with its section
   headings) goes through the text rules below. If the API call fails, fall back to the page.
2. The page's schema.org `JobPosting` JSON-LD (title, `hiringOrganization.name`, `jobLocation.address`,
   `jobLocationType: TELECOMMUTE` → `remote`, `description` HTML turned into lines, list items kept as lines).
3. The main text of the page (scripts, styles, nav, header, footer and forms removed). Title from `<h1>`, else
   `og:title`, else `<title>`; company from `og:site_name`, else a `<title>` of the form `… at {Company}`. Bold lines
   (`<strong>`, `<b>`) and `<h2>`–`<h4>` become heading lines.

The result then goes through the same rules as pasted text.

Failures are 422 with `code: PAGE_UNREADABLE` and `context.reason`:

| `reason` | When |
| --- | --- |
| `login_required` | known login-walled hosts (`linkedin.com`, `glassdoor.*`), or a login page answered |
| `no_job_data` | no `JobPosting` and less than 300 characters of main text |
| `fetch_failed` | network error, timeout, a status other than 2xx, or not HTML |
| `too_large` | more than 2 MB |
| `blocked_address` | the host resolves to a refused address |

**The rules** (English and Romanian):

- Text is normalised first: curly quotes and apostrophes become straight ones, non-breaking spaces become spaces.
- Sections by their heading line (shorter than 60 characters, optional `#`, `*` or trailing `:`), matched on the start
  of the line, case-insensitive:
  - requirements: `Requirements`, `Minimum qualifications`, `Qualifications`, `What we look for`, `What we're looking
    for`, `What you bring`, `What you'll bring`, `What you'll need`, `What you need`, `What we require`, `What makes you a great fit`, `Who you are`, `About you`, `You have`,
    `Skills and experience`, `Must have`, `Cerințe`, `Ce căutăm`, `Profilul candidatului`, `Ce aduci`, `Ce ai nevoie`,
    `Competențe necesare`
  - nice to have: `Nice to have`, `Bonus`, `Preferred`, `Preferred qualifications`, `It's a plus`, `Extra points`,
    `Ar fi un plus`
  - responsibilities: `Responsibilities`, `Key responsibilities`, `What you will do`, `What you'll do`, `What you'll be
    doing`, `What you will be doing`, `Your role`, `Your responsibilities`, `In this role`, `The role`,
    `Responsabilități`, `Ce vei face`, `Sarcini`
  - about the company (`about_company`): `About us`, `About the company`, `About {company}`, `Company description`,
    `Who we are`, `Despre noi`, `Despre companie`
  - perks (`perks`): `Benefits`, `What we offer`, `Perks`, `Why you'll`, `Why join`, `Ce oferim`, `Ceea ce oferim`,
    `Ce îți oferim`, `Beneficii`
  - ignored: `Our culture`, `Equal opportunity`, `Apply for this job`, `How to apply`

  - strong headings of Romanian and public-sector ads (posturi.gov.ro), which open a section even as a list item, up to
    120 characters long, and also where, capitalised, they start a clause inside a long line (`… post unic)Condiții
    specifice: …`): requirements `Condiții generale`, `Condiții specifice`, `Condiții de participare`, `Condiții de
    studii`, `Alte cerințe`; nice to have `Constituie (un) avantaj`, `Reprezintă (un) avantaj`; responsibilities
    `Atribuții`, `Sarcini de serviciu`, `Sarcinile postului`; ignored `Calendarul …`, `Bibliografie`, `Tematică`,
    `Dosarul de concurs`, `Dosarul de înscriere`, `Acte necesare`, `Documentele necesare`, `Date de contact`, `Probele
    de concurs`
  - a heading followed by a colon and text on the same line (`Cerințe: studii superioare, Excel`) is split into the
    heading and its first line

  Lines about the company and its perks feed no other field: a city or a skill named there is not the job's.
- Skills come from a dictionary with aliases (`K8s` → `Kubernetes`, `IaC` → `Infrastructure as Code`, `Postgres` →
  `PostgreSQL`, `golang` → `Go` and a case-sensitive `Go`, Romanian terms such as `rețele` → `Networking`). Skills found
  in the nice-to-have section are `nice_to_have`; skills found in the requirements and responsibilities sections are
  `must_have`; with no sections at all, every skill in the text is `must_have`; when the headings open no requirements
  or responsibilities section, the skills of the ad's prose (its `about` lines) are `must_have`. The dictionary also
  covers accounting, finance, banking and HR (`contabilitate de gestiune` → `Cost accounting`, `Revisal`, `legislația
  muncii` → `Labour law`, `achiziții publice` → `Public procurement`) and languages and office skills (`limba engleză`
  → `English`, `Microsoft Office` → `MS Office`, `permis de conducere categoria B` → `Driving licence B`). An entry
  marked `label` matches only its aliases, for a name that is also a common word (`Sales`, `Compliance`).
- The rules are measured on about 40 real ads in `services/jobs/tests/unit/testdata/extraction/`, each labelled with the
  requirements a person read in it; `TestExtractionQuality` logs precision and recall overall, per source and per
  language, fails below `testdata/extraction_baseline.json`, and logs the most missed skills and the unknown
  candidates `extract.Candidates` finds (phrases after `experiență în`, `cunoștințe de`, `knowledge of`,
  `experience with`, and tokens spelled like a product) so the dictionary grows from real ads. Raise the baseline when a
  change reads better.
- `responsibilities`, `qualifications`, `bonuses`, `perks`: the lines of the responsibilities, requirements,
  nice-to-have and perks sections, list markers removed, at most 30 each, each at most 400 characters. The job page
  shows `qualifications` as "What we look for" when an ad has them, else a line per skill.
- `years_required`: the first `N years`, `N+ years`, `N yrs` or `N ani`.
- `city`: from a list of Romanian cities with and without diacritics (Iași, București/Bucharest, Cluj-Napoca,
  Timișoara, Brașov, Constanța, Craiova, Galați, Oradea, Sibiu, Arad, Ploiești, Târgu Mureș) named anywhere in the
  ad; `country` is `Romania` when a Romanian city or the word Romania/România appears. A job's own location field
  also knows the other towns (below).
- `work_mode`: `hybrid`/`hibrid` → `hybrid`, else `on-site`/`la birou`/`office-based` → `onsite`, else `remote`/`de
  acasă` → `remote`.
- `level`: from the title (`Senior`/`Sr` → `senior`, `Junior`/`Jr`/`Entry` → `junior`, `Lead`/`Principal`/`Staff`/`Head`
  → `lead`), else from `years_required` (≥ 5 → `senior`, ≤ 1 → `junior`, otherwise `mid`); `""` when neither exists.
- `title`: the hint, else the JSON-LD title, else the first line. `company`: the hint, else the JSON-LD organisation,
  else a `Company:` / `Firma:` / `Angajator:` line.
- `about`: the body lines before the first section, longer than 40 characters, joined, at most 4000 characters.
  `about_company`: the lines of the about-the-company section, joined, at most 4000 characters.

## Batches of links (`/jobs/batch`)

A person pastes many job links at once; the service reads them in the background, one row per link, and adds each
job as `POST /jobs/read` and `POST /jobs` would. A person has at most one batch: starting one replaces the finished
one, and it is kept until the next one or `DELETE`.

- `POST /jobs/batch` trims each link, drops blank ones and repeats (the same link with another `#fragment` or a
  trailing `/` counts once), and answers 202 with the batch, every link `queued`. 422 `VALIDATION_FAILED` with
  `context.field: urls` when no link is left, more than 50 are, or a link is not an `http`/`https` link of at most 2000
  characters (then `context.index` is its position in the request). 409 `CONSTRAINT_VIOLATION` with
  `context: { reason: "batch_running" }` while the person's batch still has links `queued` or `reading`.
- `DELETE /jobs/batch` deletes the batch. The links being read finish, but their outcome is dropped and they add no
  job; a job already added stays.
- Links are read in `position` order, at most 2 at once for a person and 4 in the whole service. Each link:
  1. a job the person sees (the catalog, the imported jobs or their own) with the same link, compared without
     `#fragment` and trailing `/`, makes it `exists` with that `job_id`, without reading it;
  2. else it is read as `POST /jobs/read` reads a link: a page that does not read is `failed` with the read's `reason`
     (`login_required`, `no_job_data`, `fetch_failed`, `too_large`, `blocked_address`), and a draft that breaks the
     rules of `POST /jobs` is `failed` with `no_job_data`;
  3. the same link is looked up again (a job added meanwhile is `exists`), else the draft is added as the person's
     own job (`source: link`) and the link is `added` with its `job_id`. Any other failure is `failed` with
     `fetch_failed`.
- `status` is `running` while a link is `queued` or `reading`, then `done`; `finished_at` is when the last link
  ended, else `null`. `reason` is set only on `failed`, `job_id` only on `added` and `exists`; both are `null`
  otherwise. `links` are in `position` order (from 0); `counts` counts them by status.
- A restart puts the links left `reading` back in the queue and reads every unfinished batch again
  (`link_batches_recover()`, migration `00118_link_batches.sql`). Batches are kept in `link_batches` and
  `batch_links`, each person's rows theirs alone under row-level security.

## Catalog

Migration `00100_jobs.sql` creates the table and seeds nothing, so the catalog is empty; Find jobs shows the imported
jobs. The sample jobs exist only in the web app's test doubles.

## Importing

With `JOBS_IMPORT=on` (Docker Compose sets it), the service reads the boards listed in
`services/jobs/internal/importer/boards.yaml` at start, then every `JOBS_IMPORT_INTERVAL` (6 h by default, at least
1 m), one board after another with a second between them. A Postgres advisory lock keeps it to one replica.

| Platform | List call (public, no key) |
| --- | --- |
| `greenhouse` | `boards-api.greenhouse.io/v1/boards/{board}/jobs?content=true` (EU boards answer here too) |
| `lever`, `lever-eu` | `api.lever.co/v0/postings/{board}?mode=json` (`api.eu.lever.co` for `lever-eu`) |
| `ashby` | `api.ashbyhq.com/posting-api/job-board/{board}` (unlisted jobs skipped) |
| `smartrecruiters` | `api.smartrecruiters.com/v1/companies/{board}/postings?country=ro`, 100 a page to the total it reports; each wanted job's description from `/postings/{id}` |
| `bamboohr` | `{board}.bamboohr.com/careers/list`, the call the careers page makes (not a documented API), with each job's city and state; each wanted job's description, country and posting date from `/careers/{id}/detail` |
| `recruitee` | `{board}.recruitee.com/api/offers/`: every published offer with its description and requirements |
| `workable` | `apply.workable.com/api/v1/widget/accounts/{board}?details=true`, the widget its careers pages embed: every job with its description |
| `anofm` | ANOFM's job matching portal: `POST mediere.anofm.ro/api/entity/vw_public_job_posting` with the county's id, 100 a page, the call its public search makes (not a documented API); a wanted job's responsibilities, requirements and terms from its page `/app/module/mediere/job/{id}`, without the contact person, email, phone or address. A board is a county code (`IS`); each job keeps its own employer, and its level comes from the experience asked |
| `posturi-gov` | posturi.gov.ro, the Government's portal of public-sector vacancies (its REST API is closed): the HTML list `/toate-posturile/?pg_city={county}&pg_date_from={day}&pg_date_to={day}&pg_page={n}` by windows of posting days (ISO dates, Romanian time), since jobs of the same day come back in a random order and paging repeats and skips them. A window whose total ("40 anunțuri") is 12 or fewer is one page; a larger one is halved by date; a single day still larger is paged again, its cards counted once, until they reach the total, at most 5 passes (else the board is partial). A county's first complete run reads the last 45 days (`board_backfills` records it); later runs read today and yesterday. A wanted job's announcement from its page `/joburi/{slug}/` ("Despre acest post"), without the contact card, and its JSON-LD `JobPosting`: `identifier.value` (the WordPress post id) is the job's id, plus `datePosted`, `validThrough`, `addressRegion` and `hiringOrganization` where the card lacks them. A board is a county slug (`iasi`); each job keeps its institution as employer. Its title is read as public-sector posts (`extract.Public`): post counts, norms ("0,5 normă"), studies ("(S)", "(M)") and COR codes are dropped, a suspended ad is skipped, a title of several posts is split on `,` `;` `/` `și` and only the posts in the domains are kept, and the department comes from the title ("în cadrul / la / – Compartimentului, Serviciului, Biroului, Direcției …"), the smallest unit a rule names deciding: financiar-contabil, contabilitate, buget, economic → `accounting`; audit → `finance` `Audit`; tehnologia informației, informatică, IT, TIC → `it` `Sysadmin` unless the function names an IT area; resurse umane, RUNOS, RU, personal (not nedidactic or auxiliar), salarizare → `hr`; achiziții (public procurement) → none. Only office functions (consilier, inspector, referent, economist, șef …) take a field from their department. The function rules: administrator, responsabil, manager or director financiar, director economic, economist, contabil → `accounting`; informatician, analist IT, inginer de sistem → `it` `Sysadmin`; analist programator, programator → `Backend`; auditor → `finance` `Audit`. The job's title is its kept posts and the department ("Consilier IA · Compartiment Financiar-Contabil"); its level is its grade (civil servants: debutant, asistent → `junior`, principal → `mid`, superior → `senior`; contract staff: debutant, III, II → `junior`, I → `mid`, IA → `senior`), `lead` for a management post (Funcții de conducere). A generic office title without a department (consilier, inspector, referent, expert or specialist and a grade) is a maybe: after its page, the importer reads the announcement the page attaches (`wp-content/uploads/…/j_{id}_c_{inst}_anunt_{n}.docx`, its `word/document.xml`), else the page's text, and keeps the job when a department named on a line about the post (its duties first, never a line about filing papers) is in the domains or, with no department named, when the studies asked are economic or IT; words counted over the whole text never decide. Every other wanted job's announcement is read too, and the ad (requirements, duties, studies) is read from the longer of the announcement and the page's text; `00120_read_announcements.sql` reads the counties' 45 days and their open jobs again once, so the jobs kept before get theirs. The `.docx` goes through the same pacing and failure guard as the pages, and a maybe left out is not read again for 30 days while the list shows it the same way (title, place, posting date), across restarts (`passed_ads`). `closes_at` is the end (23:59:59, Bucharest time, summer or winter) of the last day to apply the announcement states ("ultima zi de înscriere", "data limită", "depunere dosare … – / până la", "se depun", "termenul de depunere"; the earliest between the posting date and `validThrough`'s day), else of `validThrough`'s day. A job closes when `closes_at` passes (checked every run), when its page shows it passed, or when its card shows it cancelled or suspended ("(Anunțul a fost suspendat)"), never because a list did not show it. The site blocks a fast reader: its requests go about 3 s apart, and two failures in a row (timeout, no connection, 403, 429, 5xx) or a Retry-After stop it for the rest of the run without closing anything |
| `posta-romana` | Poșta Română's recruitment site (WordPress with WP Job Manager): `recrutare.posta-romana.ro/wp-json/wp/v2/job-listings?per_page=100&page={n}&_fields=id,date_gmt,link,title,content,class_list`, the pages up to the total in `X-WP-Total`; every job with its ad (`content`). One board, `posta-romana`; the employer is Poșta Română. The id is the WordPress post id; the title is the job and its place without the post codes ("Economist · Departament Economico-Financiar – Contabilitate" from "ECONOMIST la Departament Economico-Financiar – Contabilitate (P1517617)"), read by `extract.Classify`; the county comes from the job's `job_listing_region-{slug}` class (`adm-centrala` is Bucharest). The REST answer has no expiry field: `closes_at` is the date of "nu mai târziu de data de {dd.mm.yyyy}" where the ad names one (the operational posts do, the office posts don't), and a listed job past it is closed. A filled or expired listing leaves the list, so a job the list no longer shows closes; a list whose ids fall short of the total (a job posted between two pages) is partial and closes nothing. Requests go about 3 s apart under the same failure guard as `posturi-gov` |
| `bnr` | Banca Națională a României's vacancies: `POST www.bnr.ro/blocks` with `bid=3974&currentSlug=3025-posturi-vacante`, the call its page `/3025-posturi-vacante` makes (not a documented API), one HTML block of rows: function, directorate, service, town, number of posts, last day to apply ("Termen limită pentru primirea aplicațiilor", `closes_at`) and a link `/{id}-{yyyy-mm-dd}-{slug}`, whose number is the id and date the posting date. One board, `bnr`; the employer is the bank. A wanted job's ad from its page: the page names its block (`div.block-wrapper` id), read with `POST /blocks` `bid={block}&currentSlug={id-slug}`, its `body-pv` (duties, studies, benefits, topics, reading list). The title is the function and its unit ("Referent de specialitate la Direcția audit intern, Serviciul Audit general 1"), read by the public-sector rules (`extract.Public`). The list keeps a job after its last day, so a job closes when `closes_at` passes (a listed job past it is closed); the list is one page (`data-total-pages="1"`, else partial), so a job it no longer shows closes too. Requests go about 3 s apart under the same failure guard as `posturi-gov` |
| `sitemap` | a career site with no job API (Société Générale for BRD, SG GSC and SG EBS; Erste's site for BCR; BNP Paribas): `https://{host}/sitemap.xml`, following a sitemap index (at most 20 sitemaps), keeps the links on the host that start with the board's path; the board is the host and that path (`erstegroup-careers.com/bcr/job/`). Links that differ only in their number parts (a site's Romanian and English copies of a job) count once, by the lowest link. The sitemap names no title or place, so each job's page is read (`PagePause` apart, at most 1,000 a list): its schema.org JobPosting in JSON-LD or microdata gives the title, place, `datePosted` and ad; a JSON-LD description run into one line (Société Générale's) is replaced by the page's lines it spans, a page with no JobPosting (BNP Paribas's) is read as its main text with its place from a short line among its first 20 ("RO-Bucureşti-Bucharest"), and a title that ends on the job's place drops it ("C++ Technical Leader - IT (Information Technology) - Bucuresti, Bucuresti, Romania"). A page is read once while the sitemap lists it, in memory, so a restart reads them again; a page outside the country, gone (404, 410) or without a job is remembered as such, and one that fails is read again next run with the list partial. `validThrough` is not read: Société Générale keeps jobs listed long after it. The id is the link's path after the board's path |
| `avature` | an Avature career site (UniCredit): `{portal}/SearchJobs/?search={country}&jobRecordsPerPage=15&jobOffset={n}`, the HTML search page, until a page has fewer than 15 results or none new; the board is the portal, the host and the path before `/SearchJobs` (`careers.unicredit.eu/en_GB/jobsuche`). Each result (`article.article--result`) gives the title, the link `{portal}/JobDetail/{slug}/{id}` (the id) and the country. A wanted job's page gives its ad (the page's main text, since its JobPosting has only a title and `datePosted`), its cities from the "City" field ("București, Iași") and its posting date |
| `mingle` | `{board}.mingle.ro/api/boards/careers-page/jobs?company={board}&page={n}&pageSize=100`, the call a Mingle career page makes (not a documented API), until `hasNext` is false: every job with its ad and cities. The id is the job's `uid`, its page `{board}.mingle.ro/ro/apply/{uid}`; a list whose jobs fall short of `totalCount` is partial |
| `banca-transilvania` | `cariere.bancatransilvania.ro/hrscapi/api/CareersSite/jobOpenings?currentPage=1&itemsPerPage=500`, the call its careers page makes (not a documented API): every job with its ad and cities, the total in `totalItems` (fewer read: partial). One board, `banca-transilvania`; the id is the `postSlug`, the page `/joburi-disponibile/{postSlug}`, and the jobs are in Romania |
| `libra` | Libra Internet Bank's careers page, `www.librabank.ro/Cariere`: one HTML page of cards, each a title ending on the job's city ("AI Solutions Architect - Bucuresti"), split off, linked to `/Cariere/{title}/{id}` (the id), and its work mode ("Hibrid"). One board, `libra`; the jobs are in Romania. A wanted job's ad is its page's `div.jobDescription` |
| `raiffeisen` | Raiffeisen Bank's careers site: `cariere.raiffeisen.ro/jobs/load?page={n}`, the call its page makes (not a documented API), 20 jobs a page to `data.pagination.last`, each with its ad (`description`, `experience_needed`), its cities, its career level and work mode (`overview`) and the time it was posted (`board.created_at`). A job that is closed, hidden, past its deadline or open only to the bank's staff is left out. One board, `raiffeisen`; the id is the job's `id`, the page its `url` (`/company/{company}/jobs/{slug}`), and the jobs are in Romania. Its robots.txt disallows every path; it is read anyway, as a bank's careers site, with requests about 3 s apart under the same failure guard as `posturi-gov` |
| `patria` | Patria Bank's careers page, `www.patriabank.ro/despre-patria/cariere`: one HTML page, each job a title linked to `/despre-patria/cariere/{id}-{slug}` (the id) and a line with its openings and towns ("5 posturi disponibile în Oradea, Sibiu, …"). One board, `patria`; the jobs are in Romania. A wanted job's ad is its page's `section.main-content` without the form to apply. Every request asks for an uncompressed answer (`Accept-Encoding: identity`): the site's compressed answers send Transfer-Encoding twice |
| `procredit` | ProCredit Bank's open jobs, `www.procreditbank.ro/cariere/pozitii-disponibile/`: each job a title (`h4`) and a "Citește anunțul complet" link to `/cariere/{slug}/` (the id). One board, `procredit`; the jobs are in Romania and name no town. A wanted job's ad is its page's lines after its title (`h1`), up to "Proces de aplicare online" |
| `workday` | `POST {host}/wday/cxs/{tenant}/{site}/jobs`, the call the career site makes (not a documented API): first to find the site's country facet named Romania (sites name it differently), else the values of its location facet that are in Romania ("Bucharest - Dacia One"), then 20 a page with them to the total it reports; a site with neither lists none; each wanted job's description from `{host}/wday/cxs/{tenant}/{site}{externalPath}`. Workday answers 429 to a caller too fast across its sites, so all of them share one guard: requests 2 s apart (`WorkdayPause`), and two failures in a row (timeout, no connection, 403, 429, 5xx) or a Retry-After stop Workday for the rest of the run without closing anything |

- An imported job's `city` is the first of its locations (split on `,` `·` `;` `/` `(` and ` - `) that names one of
  Romania's 319 municipalities and towns (`internal/extract/towns.json`, the 2021 census list), with or without
  diacritics, in the old spelling with î ("Rîmnicu Vîlcea") or after Mun., Oraș, Tg.; else the first of the cities
  above found anywhere in them. So "Lipova, Arad" is Lipova, not Arad. A town alone never makes a job Romanian.
- A job is kept when it is based in Romania (a Romanian city or the word Romania in any of its locations, the
  country code `RO`, or a list the platform kept to Romania) and its title names one of the domains (`extract.Classify`,
  on English and Romanian titles and shared-service process codes). A job's `domains` and `areas`:

  | Domain | Areas |
  | --- | --- |
  | `it` | `DevOps`, `Backend`, `Frontend`, `Full stack`, `Mobile`, `Data`, `AI`, `QA`, `Security`, `Embedded`, `Sysadmin`, `Product`, `Design` |
  | `banking` | `Front office`, `Lending`, `Bank operations`, `Corporate banking` |
  | `accounting` | `General accounting`, `Payables`, `Receivables`, `Payroll`, `Tax` |
  | `finance` | `FP&A & controlling`, `Treasury`, `Risk & compliance`, `Audit` |
  | `insurance` | `Underwriting`, `Claims`, `Insurance sales`, `Actuarial` |
  | `hr` | `Recruitment`, `HR generalist`, `Compensation & benefits`, `Training & development`, `HR administration` |

  A title is in IT when it names an IT area (a generic developer title is `Backend` unless it names a narrower area; an
  "administrator" title in another domain is not `Sysadmin`); in another domain when it names the domain, and then in
  the areas it names. An accounting or HR title that names none of its areas is `General accounting` or `HR generalist`;
  in the other domains it has the domain and no area. Payroll titles are in both `accounting` and `hr`. Romanian words
  that read as English are left out first: the genitive "ai" ("Membri ai Consiliului"), "asist. soc" (social) and a
  company's name ("SC … SRL"). `posturi-gov` and `bnr` titles go through the public-sector rules above. A job a person
  adds gets its domains and areas from its title the same way. Where the list has no descriptions,
  only those jobs are read, a quarter of a second apart, and a description read in the last 7 days is not read again
  (the job is only marked as still listed). Its text goes through the same rules as a link; the company is the one in `boards.yaml`.
- A job is keyed by its platform, its board and the platform's id: a later run updates it and keeps requirements Claude's
  analysis wrote while the ad's text stays the same (`ad_hash`); an open job listed with the same ad and fields is not
  written again, only marked as still listed (a job whose page was read again is written, so `read_at` moves); when the text changes, the requirements come from the
  rules again (`requirements_from: rules`). A job the board no longer lists is closed (`closed_at`); listed again, it
  opens again (`posturi-gov` jobs close by deadline instead, see above). A `posturi-gov` job kept under its slug before
  the post id became its id moves to the post id the next time its page is read (matched by the slug, so it keeps its
  row, its id and Claude's analysis), and a list matches its jobs by id or by link; the jobs read before `closes_at`
  existed close 45 days after they were posted unless a run reads them again (`00113_job_closes_at.sql`). A job whose description could not be read is still listed, so it stays open. A board that answers with
  no jobs, or whose list stopped at its cap (5,000 jobs for the paged Workday and SmartRecruiters lists, SmartRecruiters' pages
  read a fifth of a second apart), closes nothing. A run that read the followed boards also closes the jobs of every board no longer
  listed or followed; a board followed while the run went on is kept.
- A run reads the boards by when a list last showed one of their jobs (`last_seen_at`), the oldest and the never shown
  first, so the boards a paused platform skipped come first in the next run.
- Every run also closes the imported jobs no list showed for 14 days (`importer.StaleAfter`, by `last_seen_at`), but
  the `posturi-gov` ones, which close by deadline: the jobs of a list cut short or a board that keeps failing, which
  the rules above never close. Shown again, they open again.
- Every run opens again, one at a time, up to 50 links of jobs people added from a link (`source: link`) that were
  not checked for 7 days (`checked_at`, else `created_at`; oldest first). A link that answers 404 or 410 closes its
  job; anything else (a page that still answers, a timeout, a 5xx) keeps it open, and the link waits another week.
  The importer runs without a tenant, so it reaches these jobs only through `jobs_unchecked` and `jobs_checked`
  (`00115_link_checks.sql`), owned by the migrations' owner.
- A board that fails is logged and skipped; the others still run. Answers are capped at 32 MB and 30 s.

## Snapshots

Migration `00111_job_snapshots.sql` creates `job_snapshots`, the daily counts behind `trend` and `change_30d`. Like
`followed_boards`, it is shared: no tenant column and no row-level security.

| Column | Values |
| --- | --- |
| `day` | the UTC day (`date`) |
| `kind` | `all`, `area` or `skill` |
| `area` | `""`, or for a `skill` row the area its jobs are counted in |
| `name` | `""` for `all`, else the area or the skill (its most common spelling that day) |
| `open` | catalog jobs open when the row was written |
| `new` | open catalog jobs posted that day (`posted_at`, else `created_at`) |
| `closed` | catalog jobs closed (`closed_at`) that day |

The primary key is `(day, kind, area, name)`; skill rows are written over every job (area `""`) and per area, each with
at least 3 open jobs. The importer writes the day's rows when it starts and after every run, with
one `INSERT ... SELECT ... ON CONFLICT DO UPDATE` that also removes the day's rows it no longer counts, so writing
again the same day replaces them. A skill gets a row only with at least 3 open jobs that day; an area gets one when
any of its counts is above 0. A failed write is logged and never fails the import. Past days are not backfilled:
the trend starts on the day the importer first ran with this migration.
