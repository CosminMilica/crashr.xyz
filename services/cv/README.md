# Cv

crashr: job search with a CV tailored to each job

## Quick Start

```bash
# Apply database migrations
go run ./cmd/migrate

# Start the development server
go run ./cmd/server
```

The server starts on [http://localhost:5040](http://localhost:5040).

## API Endpoints

| Method | Path | Description |
| ------ | ---- | ----------- |
| GET | `/api/v1` | Welcome message |
| GET | `/api/v1/info` | Service info |
| GET | `/api/v1/health/live` | Liveness probe |
| GET | `/api/v1/health/ready` | Readiness probe |
| GET | `/api/v1/cvs` | List items |
| POST | `/api/v1/cvs` | Create item |
| GET | `/api/v1/cvs/{id}` | Get item |
| PATCH | `/api/v1/cvs/{id}` | Update item |
| DELETE | `/api/v1/cvs/{id}` | Delete item |
| GET | `/api/v1/jobs/{job_id}/interview-prep` | The job's interview prep |
| POST | `/api/v1/jobs/{job_id}/interview-prep` | Write the job's interview prep |
| PUT | `/api/v1/interview-prep/{id}` | Save edits to an interview prep |
| GET | `/api/v1/interview-prep/{id}/file` | Interview prep as PDF or DOCX |
| DELETE | `/api/v1/interview-prep/{id}` | Delete an interview prep |

## Layout

| Path | Contents |
| ---- | -------- |
| `cmd/server`, `cmd/migrate` | Entry points |
| `internal/app` | Composition root: routes, services and middleware |
| `internal/routes`, `internal/services`, `internal/data/repositories` | HTTP, business rules, persistence |
| `internal/middleware`, `internal/ports` | Generated runtime and port contracts |
| `migrations` | Embedded goose SQL migrations: `00001`–`00099` belong to forge, project migrations start at `00100`; never delete an applied one (see `OPERATIONS.md`) |
| `tests/unit`, `tests/integration`, `tests/e2e` | Native suites |

## Commands

| Command | Description |
| ------- | ----------- |
| `go run ./cmd/server` | Start server |
| `go test ./tests/unit/...` | Unit tests |
| `DATABASE_URL=... go test ./tests/integration/... ./tests/e2e/...` | Integration and E2E tests |
| `go vet ./...` | Static checks |
| `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...` | Lint |
| `go run ./cmd/migrate` | Apply pending migrations (same as `up`) |
| `go run ./cmd/migrate status` | List migrations and their state (read-only) |
| `go run ./cmd/migrate version` | Print the highest applied version (read-only) |
| `go run ./cmd/migrate down` | Roll back the most recently applied migration |

## Docker

```bash
docker compose up -d
```

Starts the app, its migrations, PostgreSQL, and optionally pgAdmin (`--profile tools`).
