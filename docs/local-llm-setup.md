# A local model beside Claude

The agents service can run a call on a model the owner hosts instead of Claude (docs/plans/2026-12-02-local-llm.md). It
talks to an OpenAI-compatible gateway (LiteLLM) on the home network that serves the aliases `embed`, `tiny`, `fast`
and `fast-alt`. Claude stays the default; the local model runs only the tasks set to it, or the calls that ask for it.

## Set it up

| Step | How |
| --- | --- |
| The gateway's key | put it in `deploy/compose/secrets/local_llm_key` (one line; the folder is not committed) |
| The gateway's address | `export LOCAL_LLM_URL=http://<host>/v1` before `docker compose up` |
| Which tasks run locally | `export AGENTS_PROVIDERS=requirements=local` (`task=provider`, comma separated); a task not listed runs on Claude |
| Restart | `docker compose -p hoply up -d --force-recreate agents` |
| Check | `curl localhost:5060/api/v1/runs/local` with a service token: `reachable` is true when the gateway answers |

| Variable | Default | |
| --- | --- | --- |
| `LOCAL_LLM_URL` | none | the gateway's `/v1` address; without it every local call fails as `local_unavailable` |
| `LOCAL_LLM_KEY_FILE` | `/run/secrets/hoply/local_llm_key` in compose | the key file; read for each call |
| `LOCAL_LLM_MODEL` | `fast-alt` | the alias a local run gets when it names none |
| `LOCAL_LLM_EMBED_MODEL` | `embed` | the alias for embeddings |
| `LOCAL_LLM_DEADLINE` | `90s` | how long a local run may take |
| `LOCAL_LLM_MAX_TOKENS` | `2048` | a cap on the answer, so a model that loops stops |
| `AGENTS_PROVIDERS` | none | `task=claude` or `task=local` for each task |

## When the laptops are off

A local call fails as `local_unavailable` (503) within two seconds of the gateway not answering. The caller keeps its
rules, or asks Claude; nothing waits on the laptops.

## Who calls it

`svc-cv` runs its tasks through it. `svc-jobs` asks it for embeddings (`POST /api/v1/embeddings`) to read how close each ad is
to the roles a person wants, which scales the match score; the jobs service needs `AGENTS_SERVICE_URL` and its own
gatekeeper credentials, which the compose file sets. Without the local model every such request answers without
`role_similarity` and the score is what it was.

## What it is for

The local models invent what they cannot know and state no usable confidence (measured in the `llm-lab` repo), so they
take work with a closed answer: a schema, a list of allowed values, text the call already holds. Claude keeps the CV
writing, the review and the letters.

## Measure a model

`scripts/local-eval.sh` reads the requirement lines of the 50 frozen jobs that the skills dictionary leaves unread with
a gateway alias (`-aliases fast-alt`, or `-provider claude -aliases claude-sonnet-5-5`) and prints precision, recall and
the lines understood against the labels in `services/jobs/tests/unit/testdata/local-llm`. Results are kept per line
under `services/jobs/eval/runs`, so a run that stops resumes. `-part train` and `-part val` split the lines for tuning a
prompt (`-system file`) and measuring it on lines it has not seen. The agents service needs `LOCAL_LLM_URL`.
