# Agents API

Service: `services/agents` (Go). It runs every call to Claude for the other services, through the Claude Code CLI and
the owner's subscription token (docs/claude-setup.md), and keeps a record of each run. Only services call it: it has
no Traefik route and no Vite proxy, and a run needs a caller's own service token. JSON is `snake_case`.

## Endpoints

| Method | Path | Body | Response |
| --- | --- | --- | --- |
| POST | `/api/v1/runs` | `RunInput` | 200 `{ output, model }`; a failure below |
| GET | `/api/v1/runs/claude` | | 200 `{ has_token, model }`: whether a token is installed, and the model of a run that names none |
| GET | `/api/v1/runs` | | 200 `{ items: [Run] }`: the tenant's last 50 runs, the newest first |

```text
RunInput { task, system, prompt, schema, model?, effort? }
Run      { id, caller, task, model, outcome, duration_ms, created_at }
```

`task` names what the run is for (cv sends its step: `analyze`, `write`, `review`, `probe`, `letter`, a pipeline step);
`schema` is the JSON schema the answer must match; `output` is that answer. A missing `task`, `system`, `prompt` or
`schema` is 422.

## Callers

A run needs a client_credentials token from the gatekeeper whose `sub` and `azp` name a client in `Callers`
(`internal/routes/runs.go`, today only `svc-cv`), with no `act` chain and the `agents:write` scope; anything else is 403
`PERMISSION_DENIED`. The token's tenant is the tenant the run is recorded for.

## Failures

| Status | Body | Meaning |
| --- | --- | --- |
| 503 | `{ "error": "no_token" }` | no token installed |
| 503 | `{ "error": "login_needed" }` | the token was refused: expired or revoked |
| 429 | `{ "error": "usage_limit", "until" }` | the subscription's limit, until `until` |
| 502 | `{ "error": "failed" }` | anything else: a crash, the deadline, no structured output; worth one retry |

Every run is recorded with its outcome (`ok` or one of the errors above) and duration; no prompt and no answer are
kept.
