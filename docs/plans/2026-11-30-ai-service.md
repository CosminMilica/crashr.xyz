# Plan: an AI service with an agent

Status: proposed, 2026-11-30.

Only the cv service talks to Claude. Any other service that needs AI would have to copy its Claude client, token and
usage-limit handling, and Claude has no tools: every call is one prompt filled with data cv gathered first.

## Today

| Claude call | Where | Result |
| --- | --- | --- |
| analyze | `cv/internal/writer` | a job's priorities and terms; its requirements are written back to jobs (`SetRequirements`) |
| plan, summary, entry, repair, review | `cv/internal/pipeline` | the CV, one step at a time |
| probe | `cv/internal/writer` | questions for facts missing from the profile |
| letter | `cv/internal/writer` | the cover letter |
| judge, audit, compare | `cv/internal/eval` | the eval only, never at runtime |

The client is in `cv/internal/claude`: the Claude Code CLI with the owner's subscription token, no tools. The writer
remembers usage limits and dead logins for cv only. Jobs, profile and applications use rules, not AI.

## Target

```text
services/ai/
├── internal/model/    the one Claude client: model, effort, deadline, usage limit, login state
├── internal/runs/     POST /api/v1/runs: {task, system, schema, prompt} → JSON (what cv calls today)
├── internal/agent/    the agent loop: Claude with tools, one conversation per person
├── internal/tools/    one tool per service call (jobs, profile, cv, applications)
└── internal/routes/   runs, conversations, messages (streamed)
```

| Caller | Calls | For |
| --- | --- | --- |
| cv | ai `POST /runs` | every Claude step it runs today; cv keeps the pipeline, prompts, grounding check, rules fallback and PDF |
| frontend | ai `/conversations` | the assistant chat |
| ai agent | jobs, profile, cv, applications APIs | as the person: a tenant-scoped gatekeeper token, the way `cv/internal/upstream` calls today |

Services talk over HTTP only; Forge has no event bus here (`events.bus = "none"`).

## Phases

| Phase | Work | Done when |
| --- | --- | --- |
| 0 | generate `services/ai` with Forge; health, gatekeeper client, compose and deploy entries | the service runs next to the others |
| 1 | move `cv/internal/claude` to ai; cv gets an HTTP client that implements the writer's `Claude` interface | cv's writer, pipeline and tests are unchanged, CVs are written through ai |
| 2 | agent with read-only tools: search jobs, read a job and its match, read the profile, list applications and CVs; chat page | "which jobs fit me and what am I missing" is answered from real data |
| 3 | write tools, each confirmed by the person in the chat: write a CV, save an application, add a profile note | nothing changes without a click |

## Decisions

1. **API key.** The subscription token is for the owner only (`docs/claude-setup.md`). An agent other people use
   needs an API key; the CLI stays as the owner's fallback. The agent loop needs tool use, which the CLI with no tools
   cannot do.
2. **Prompts stay with their owner.** cv keeps its prompts and checks; ai runs them. The agent's own prompts and tools
   live in ai.
3. **Long runs.** A CV step can take up to 180 s, so cv's call to ai uses the same deadline; the conversation streams.
