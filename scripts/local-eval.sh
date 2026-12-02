#!/usr/bin/env bash
# Measures a model at reading the requirement lines the skills dictionary leaves unread
# (docs/plans/2026-12-02-local-llm.md, phase 2). It runs through the agents service of the local stack
# (docker compose up agents) on its loopback port, as cv's dev service client, the way scripts/cv-eval.sh does; the
# agents service needs LOCAL_LLM_URL set (docs/local-llm-setup.md). Every flag goes to cmd/localeval.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

export AGENTS_SERVICE_URL="${AGENTS_SERVICE_URL:-http://localhost:5060}"
export AGENTS_TENANT_ID="${AGENTS_TENANT_ID:-00000000-0000-0000-0000-00000000e0a1}"
export GATEKEEPER_TOKEN_ENDPOINT="${GATEKEEPER_TOKEN_ENDPOINT:-http://localhost:15000/auth/token}"
export GATEKEEPER_CLIENT_ID="${GATEKEEPER_CLIENT_ID:-svc-cv}"
export GATEKEEPER_CLIENT_SECRET="${GATEKEEPER_CLIENT_SECRET:-e7962cdae244ce9d1f5b5166605dc02e}"
cd "$root/services/jobs"
GOTOOLCHAIN=local exec go run ./cmd/localeval "$@"
