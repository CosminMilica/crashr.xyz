# Plan: an agents service

Status: phases 0 and 1 on feat/agents-service, 2026-11-30: cv writes every CV through `services/agents`.

Only the cv service talked to Claude. Any other service that needed AI would have had to copy its Claude client, token
and usage-limit handling, and Claude has no tools: every call is one prompt filled with data cv gathered first.

## Before

| Claude call | Where | Result |
| --- | --- | --- |
| analyze | `cv/internal/writer` | a job's priorities and terms; its requirements are written back to jobs (`SetRequirements`) |
| plan, summary, entry, repair, review | `cv/internal/pipeline` | the CV, one step at a time |
| probe | `cv/internal/writer` | questions for facts missing from the profile |
| letter | `cv/internal/writer` | the cover letter |
| judge, audit, compare | `cv/internal/eval` | the eval only, never at runtime |

The client was in `cv/internal/claude`: the Claude Code CLI with the owner's subscription token, no tools.

## Target

```text
services/agents/
├── internal/claude/   the Claude Code CLI runner: token, model, effort, deadline, failures
├── internal/services/ runs, and their record per tenant (table runs)
├── internal/routes/   POST /api/v1/runs, GET /api/v1/runs, GET /api/v1/runs/claude (docs/api/agents.md)
├── internal/agent/    phase 2: the agent loop, Claude with tools, one conversation per person
└── internal/tools/    phase 2: one tool per service call (jobs, profile, cv, applications)
```

| Caller | Calls | For |
| --- | --- | --- |
| cv | agents `POST /runs` | every Claude step it runs; cv keeps the pipeline, prompts, grounding check, rules fallback and PDF |
| frontend | agents `/conversations` (phase 2) | the assistant chat |
| agent (phase 2) | jobs, profile, cv, applications APIs | as the person: a tenant-scoped gatekeeper token, the way `cv/internal/upstream` calls today |

Services talk over HTTP only; Forge has no event bus here (`events.bus = "none"`).

## Phases

| Phase | Work | Done when |
| --- | --- | --- |
| 0 | generate `services/agents` with Forge; gatekeeper client `svc-agents`, compose, CI | done |
| 1 | the CLI runner moves to agents; `cv/internal/claude` is an HTTP client with the same API, so the writer and pipeline are unchanged | done |
| 2 | agent with read-only tools: search jobs, read a job and its match, read the profile, list applications and CVs; chat page and its Traefik route | "which jobs fit me and what am I missing" is answered from real data |
| 3 | write tools, each confirmed by the person in the chat: write a CV, save an application, add a profile note | nothing changes without a click |

## Decisions

1. **API key.** The subscription token is for the owner only (`docs/claude-setup.md`). An agent other people use
   needs an API key; the CLI stays as the owner's fallback. The agent loop needs tool use, which the CLI with no tools
   cannot do.
2. **Prompts stay with their owner.** cv keeps its prompts and checks and names the model and effort; agents runs them.
3. **Services only.** Until the chat, agents has no Traefik route: a signed-in person cannot spend the subscription
   directly. A run needs a caller's own service token (`Callers`, `agents:write`).
4. **Long runs.** A CV step can take up to 180 s; cv waits for the deadline plus 10 s.
