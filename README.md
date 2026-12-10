<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
    <img src="docs/images/logo-light.svg" alt="crashr.xyz" width="300">
  </picture>
</p>

<p align="center"><strong>Job search with a CV tailored to each job, written only from what you have done.</strong></p>

<p align="center">
  <a href="https://github.com/CosminMilica/crashr.xyz/actions/workflows/ci.yml"><img src="https://github.com/CosminMilica/crashr.xyz/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/CosminMilica/crashr.xyz/actions/workflows/quality.yml"><img src="https://github.com/CosminMilica/crashr.xyz/actions/workflows/quality.yml/badge.svg" alt="Quality gates"></a>
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27">
  <img src="https://img.shields.io/badge/Vue-3-42b883?logo=vuedotjs&logoColor=white" alt="Vue 3">
  <img src="https://img.shields.io/badge/CV%20writer-Claude-2A4BFF" alt="CV writer: Claude">
</p>

---

Most CVs are sent as they are, or stuffed with keywords. crashr does what a good career coach would: it reads the
job ad, works out what the company really needs, picks the strongest proof from your experience, and writes a
one-page CV around it, in the company's own words. It never invents a skill, a number or a result.

<p align="center">
  <a href="docs/images/crashr-demo.mp4"><img src="docs/images/crashr-demo.gif" alt="crashr demo: find jobs, prepare a tailored CV, track applications and read the market" width="880"></a>
  <br><sub>Click for the full 1:37 video.</sub>
</p>

## What it does

| | |
| --- | --- |
| **Profile** | Everything a recruiter or a screening system asks for: roles with highlights and results, projects, education, certifications, languages, work preferences. |
| **Add a job** | Paste a link or the ad's text. crashr reads it, from the public APIs of Greenhouse, Lever, Ashby, SmartRecruiters, BambooHR and Workable, from structured data, or from the page itself, and finds the requirements, the responsibilities, the place and the level. |
| **Match** | Every requirement is matched, close or missing. Matching understands other names and umbrella terms (GitHub Actions proves CI/CD) and tools of the same kind (FluxCD and Argo CD are both GitOps). |
| **Prepare your CV** | Asks only what the job needs and your profile does not show yet. Your answers become notes that the CV is written from. |
| **Tailored CV** | Claude analyzes the job, plans the evidence for each of its priorities, writes the CV and then reviews it as the hiring manager. Every sentence cites the facts it rests on, and code checks them, its verb included: "led" needs a fact that says led. |
| **ATS check** | Fourteen checks a screening system cares about: the held requirements named and the ones left out, the must-haves in the top third, keywords in sentences, mirrored responsibilities, action verbs, numbers, dates, length. The requirements you don't hold are listed apart and never count against the score. |
| **Cover letter and messages** | From the tailored CV: a cover letter, a LinkedIn note, a message for after you apply and a follow-up a week later, checked against your facts like the CV, editable, and exported in the CV's template. |
| **Export** | A one-column PDF and a Word DOCX with standard headings and real text, readable by any applicant tracking system. |

## How a CV is written

```mermaid
flowchart LR
    ad[Job ad] --> analyze["1. Analyze<br/>priorities, real duties,<br/>traits, terms"]
    profile[Your profile<br/>and notes] --> facts[Numbered facts]
    analyze --> write["2. Plan and write<br/>evidence per priority,<br/>positioning, CV"]
    facts --> write
    write --> review["3. Review<br/>as the hiring manager"]
    review --> check{"Every sentence<br/>checked against<br/>its facts"}
    check -->|passes| cv[Tailored CV]
    check -->|fails| rules[Rewritten from<br/>the cited fact]
    rules --> cv
    cv --> files[PDF · DOCX]
```

A sentence is thrown away when it names a number its facts do not hold, a requirement you do not have, or the
company you are applying to as your employer. A tool you have not used is never named: when the job asks for Argo
CD and you use FluxCD, the CV shows the kind of work instead ("GitOps delivery with FluxCD"). Without Claude, a rules
engine writes the CV, and the page says so. The rules behind the prompts, and their sources, are in
[docs/cv-writing.md](docs/cv-writing.md).

## Architecture

```mermaid
flowchart LR
    web[Web app<br/>Vue 3 · Nuxt UI] --> traefik[Traefik]
    traefik --> profile[profile]
    traefik --> jobs[jobs]
    traefik --> applications[applications]
    traefik --> cv[cv]
    cv --> profile
    cv --> jobs
    cv --> agents[agents]
    agents --> claude[Claude Code CLI]
    cv --> gotenberg[Gotenberg<br/>PDF]
    profile & jobs & applications & cv & agents --> pg[(PostgreSQL)]
```

| Service | Owns | Contract |
| --- | --- | --- |
| `profile` | the person's profile and notes | [docs/api/profile.md](docs/api/profile.md) |
| `jobs` | the jobs a person adds, and reading ads from links and text | [docs/api/jobs.md](docs/api/jobs.md) |
| `applications` | saved, CV ready, applied, skipped | [docs/api/applications.md](docs/api/applications.md) |
| `cv` | questions, job analyses, CVs written asynchronously, PDF and DOCX | [docs/api/cv.md](docs/api/cv.md) |
| `agents` | every call to Claude, for the other services, and the record of each run | [docs/api/agents.md](docs/api/agents.md) |

The services are Go 1.27 with chi, pgx and goose migrations. The web app is Vue 3 with Vite, Nuxt UI, TanStack Query
and zod. The project is generated and kept up to date with [forge](https://github.com/cchifor/forge)
(`deploy/forge/stack.yaml`).

## Run it

You need Docker and, for development, Go 1.27 and Node 26.

```bash
git clone https://github.com/CosminMilica/crashr.xyz.git
cd crashr.xyz
docker compose -f docker-compose.yml -f docker-compose.dev.yaml up --build -d --wait
```

Open http://app.localhost. Without a Claude token the rules engine writes the CVs.

### Sign in

Keycloak (http://auth.localhost, admin console at http://auth.localhost/admin, `admin` / `admin` locally) holds the
accounts, and the gatekeeper signs the web app in. A person is a Keycloak organization of their own: its id is their
tenant, and row-level security keeps every tenant's profile, saved jobs and CVs from the others. The realm starts
with the organization `hoply` (tenant `00000000-0000-0000-0000-000000000001`) and its user `dev@localhost` /
`devpass`.

Anyone can sign up from the sign-in page ("Create an account", in English or Romanian). On their first sign-in the
gatekeeper creates their own organization (`auth.keycloak_self_registration: own_organization`), and the app takes them
through onboarding: the app's language, then the fields of work whose jobs they want. Emails are not verified for now:
the realm keeps `verifyEmail` off and the `gatekeeper` client's `email-verified-without-verification` mapper marks every
email verified, because the gatekeeper creates organizations only for verified emails. To verify emails, configure the
realm's SMTP server, turn `verifyEmail` on and delete that mapper.

Passwords need at least 10 characters and may not be the email; wrong passwords (five, or two within a second) lock an
account for a minute, growing to 15. Only the browser sign-in is allowed: no client accepts a password grant. Every port the stack publishes
listens on 127.0.0.1 only, so other machines on the network cannot reach the services, Keycloak or the gatekeeper.

A new person's first sign-in callback fails once in forge's gatekeeper, after it has created their organization: its
lock release calls Redis `WATCH`, which the gatekeeper's Redis wrapper does not have. Until forge fixes it, Traefik
sends that failure to `apps/frontend/public/signing-in.html`, which starts the sign-in once more (at most twice a
minute); the second callback finds the organization and passes. The same page restarts a sign-in whose callback came
back expired or was loaded twice; the gatekeeper keeps a sign-in for 30 minutes (`OIDC_STATE_ENVELOPE_TTL_SECONDS`),
as long as Keycloak's own login.

An administrator can still add a person like this:

```bash
kc() { docker compose exec -T keycloak /opt/keycloak/bin/kcadm.sh "$@"; }
kc config credentials --server http://localhost:8080 --realm master --user admin --password admin
org=$(kc create organizations -r hoply -s name=ana -s alias=ana -s enabled=true -i)
user=$(kc create users -r hoply -s username=ana@example.com -s email=ana@example.com -s emailVerified=true \
  -s enabled=true -s firstName=Ana -s lastName=Pop -i)
kc set-password -r hoply --userid "$user" --new-password 'a-first-password' --temporary
kc create "organizations/$org/members" -r hoply -b "\"$user\""
```

### Connect Claude

crashr runs Claude through the Claude Code CLI with a subscription token, the way you use Claude yourself:

```bash
npx -y @anthropic-ai/claude-code@2.1.322 setup-token
(umask 077 && pbpaste > deploy/compose/secrets/claude_oauth_token)
curl -s http://app.localhost/api/cv/v1/writer    # "state": "ok"
```

The token file is gitignored and read on every CV, so nothing needs a restart. A subscription token is for its
owner's own use: before anyone else uses crashr, switch to an API key. See [docs/claude-setup.md](docs/claude-setup.md).

## Develop

```text
apps/frontend/        the web app (features: profile, jobs, applications, cv)
services/profile/     Go service: the profile
services/jobs/        Go service: jobs and reading ads
services/applications/ Go service: what you did with each job
services/cv/          Go service: questions, analysis, writing, checks, export
services/agents/      Go service: runs Claude for the other services
  internal/grounding/prompts/   the prompts and the answer schemas
deploy/               compose, the forge stack, secrets (gitignored)
docs/                 contracts, plans, design, CV writing rules
scripts/forge.sh      runs the pinned forge build
```

Every change passes the same gates locally and in CI: architecture, unit, integration and end-to-end suites in
every service and in the web app, and coverage above 80% on the changed lines.

```bash
scripts/forge.sh --quality architecture --project-path .
scripts/forge.sh --quality test --project-path .
scripts/forge.sh --quality coverage --project-path . --base-ref origin/main
```

Tests never call Claude: a fake CLI returns recorded answers, including the real envelopes of the pinned CLI
version in `services/agents/tests/testdata/claude/`.

## Status

| Done | Next |
| --- | --- |
| Profile, adding jobs from links and text, matching, saved jobs and applications | Search by meaning, and ranking by Claude's reading of each ad |
| A fit score from 1 to 5 on every job, with its reasons, sorting, a fit filter and a skip suggestion under the person's own bar that they can overrule. A job whose ad gives no requirements is not scored; Claude reads in the background the catalog ads the rules could not (up to 40 a day), and keeps a requirement only when its quote is in the ad | Calibration on more rated jobs from the 3–5 range |
| Finding tech and finance jobs in Romania from the job boards of 93 companies (Greenhouse, Lever, Ashby, Workday, SmartRecruiters, BambooHR, Recruitee, Workable), and of the companies people follow | |
| A Send to crashr bookmarklet that brings a job from LinkedIn, eJobs or any site into Add a job | |
| CVs tailored by Claude in three steps, checked sentence by sentence, verbs no stronger than the facts | An evaluation set to tune the prompts on more people and jobs |
| PDF and DOCX export, ATS checks | CVs in Romanian |
| Interview prep per round (HR, technical, manager, final): likely questions marked as from the ad or usual for the round, each with an answer drafted result first from the profile's facts; a bank of STAR stories with a reflection, written once and reused, mapped to the questions as strong or partial; an HR card (pitch, notice, salary, place, languages, gaps) and a technical checklist from the ad; "I can't defend this" on any sentence, never written again in a CV, letter or prep. Editable, with PDF and DOCX export, in English or Romanian | A debrief after the interview, a prep plan up to its date |
| Interview practice per round: the prep's questions one at a time, the person's answer, then feedback checked against the profile (what landed, what to sharpen, a stronger answer from their facts, strong, solid or gap), skip, retry and a summary. The screen is A2UI v1.0 built by the cv service from checked data and drawn by the app's own renderer | The same surface for the debrief |
| Follow-ups a week after applying or after the last interview, recorded with a reminder day; stats on the funnel, the time to an answer, how applications ended and what got answers, from the person's own applications | |
| Adding up to 50 job links at once: read in the background, two at a time, with each link's progress, its job and fit, or why it could not be read. Claude reads a job when it is saved, one at a time per person and at most 30 a day | |
| Saved jobs as a table: fit against the person's bar, must-haves met, what is missing, and the skills most saved jobs miss. Every page built from one set of components, shown at `/components` | |

The design lives in [docs/design/](docs/design/), the plan for the cv service in
[docs/plans/2026-11-25-cv-service.md](docs/plans/2026-11-25-cv-service.md), the fit score's in
[docs/plans/2026-12-09-fit-score.md](docs/plans/2026-12-09-fit-score.md), the interview prep's in
[docs/plans/2026-12-09-interview-prep.md](docs/plans/2026-12-09-interview-prep.md) and
[docs/plans/2026-12-10-interview-prep-v2.md](docs/plans/2026-12-10-interview-prep-v2.md), the follow-ups' and stats' in
[docs/plans/2026-12-09-follow-ups-and-stats.md](docs/plans/2026-12-09-follow-ups-and-stats.md), adding many links' in
[docs/plans/2026-12-09-batch-links.md](docs/plans/2026-12-09-batch-links.md), the UI components' in
[docs/plans/2026-12-10-ui-kit.md](docs/plans/2026-12-10-ui-kit.md), practice on A2UI in
[docs/plans/2026-12-09-a2ui.md](docs/plans/2026-12-09-a2ui.md), reading the catalog's requirements in
[docs/plans/2026-12-10-catalog-requirements.md](docs/plans/2026-12-10-catalog-requirements.md), and the CV's verbs and requirement checks in
[docs/plans/2026-12-10-cv-trust.md](docs/plans/2026-12-10-cv-trust.md).

## Licence

Free for personal and other noncommercial use, under the [PolyForm Noncommercial License 1.0.0](LICENSE). Commercial
use needs a separate agreement with the author. Code generated by forge and third-party packages keep their own
licences: see [NOTICE.md](NOTICE.md).
