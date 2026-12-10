# Agents API

Service: `services/agents` (Go). It runs the other services' calls to a model and keeps a record of each run. A call
runs on Claude, through the Claude Code CLI and the owner's subscription token (docs/claude-setup.md), or on a local
model the owner hosts (docs/local-llm-setup.md). Only services call it: it has no Traefik route and no Vite proxy, and a
run needs a caller's own service token. JSON is `snake_case`.

## Endpoints

| Method | Path | Body | Response |
| --- | --- | --- | --- |
| POST | `/api/v1/runs` | `RunInput` | 200 `{ output, model, provider }`; a failure below |
| POST | `/api/v1/embeddings` | `{ input: [text] }` | 200 `{ vectors: [[number]], model }`, one vector per text, in order; local only |
| GET | `/api/v1/runs/claude` | | 200 `{ has_token, model }`: whether a token is installed, and the model of a run that names none |
| GET | `/api/v1/runs/local` | | 200 `{ configured, reachable, model, embed_model }`: whether a local gateway is set and answers now |
| GET | `/api/v1/runs` | | 200 `{ items: [Run] }`: the tenant's last 50 runs, the newest first |

```text
RunInput { task, system, prompt, schema, provider?, model?, effort? }
Run      { id, caller, task, provider, model, outcome, duration_ms, created_at }
```

`task` names what the run is for (cv sends its step: `analyze`, `write`, `review`, `probe`, `letter`, a pipeline step);
`schema` is the JSON schema the answer must match; `output` is that answer. A missing `task`, `system`, `prompt` or
`schema` is 422.

## Providers

`provider` is `claude` or `local`. A call that names none runs on its task's provider from `AGENTS_PROVIDERS`
(`requirements=local,analyze=claude`), else on Claude: with no setting, nothing changes for a caller. For a local run
`model` is an alias of the gateway (`fast`, `fast-alt`, `tiny`; the default is `LOCAL_LLM_MODEL`), `effort` is ignored,
and the gateway holds the answer to `schema`. A call moved to local by `AGENTS_PROVIDERS` runs on `LOCAL_LLM_MODEL`:
the `model` it names is Claude's. An embedding takes at most 256 texts of at most 8,000 bytes each.

## Callers

A run needs a client_credentials token from the gatekeeper whose `sub` and `azp` name a client in `Callers`
(`internal/routes/runs.go`: `svc-cv` for its runs, `svc-jobs` for the embeddings of the jobs' ads), with no `act` chain and the `agents:write` scope; anything else is 403
`PERMISSION_DENIED`. The token's tenant is the tenant the run is recorded for.

## Failures

| Status | Body | Meaning |
| --- | --- | --- |
| 503 | `{ "error": "no_token" }` | no token installed |
| 503 | `{ "error": "login_needed" }` | the token was refused: expired or revoked |
| 429 | `{ "error": "usage_limit", "until" }` | the subscription's limit, until `until` |
| 503 | `{ "error": "local_unavailable" }` | a local run or an embedding found no model: no gateway set, or it is off, out of reach, timed out or erroring; it fails within seconds, so the caller keeps its rules or asks Claude |
| 502 | `{ "error": "failed" }` | anything else: a crash, the deadline, no structured output; worth one retry |

Every run is recorded with its provider, outcome (`ok` or one of the errors above) and duration; no prompt and no answer
are kept. An embedding is recorded as task `embed`.
