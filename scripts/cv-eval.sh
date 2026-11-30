#!/usr/bin/env bash
# Runs the CV writer's evaluation (services/cv/eval/README.md) on this machine. Claude runs in the local stack's agents
# service (docker compose up agents), called on its loopback port as cv's dev service client
# (deploy/infra/gatekeeper/secrets/service_registry.yaml lists the dev secrets).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

export AGENTS_SERVICE_URL="${AGENTS_SERVICE_URL:-http://localhost:5060}"
export GATEKEEPER_TOKEN_ENDPOINT="${GATEKEEPER_TOKEN_ENDPOINT:-http://localhost:15000/auth/token}"
export GATEKEEPER_CLIENT_ID="${GATEKEEPER_CLIENT_ID:-svc-cv}"
export GATEKEEPER_CLIENT_SECRET="${GATEKEEPER_CLIENT_SECRET:-e7962cdae244ce9d1f5b5166605dc02e}"
export PROFILE_SERVICE_URL="${PROFILE_SERVICE_URL:-http://localhost:5010}"
export JOBS_SERVICE_URL="${JOBS_SERVICE_URL:-http://localhost:5020}"
cd "$root/services/cv"
GOTOOLCHAIN=local exec go run ./cmd/eval "$@"
