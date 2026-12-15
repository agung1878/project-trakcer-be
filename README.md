# Project Tracker 2027

Go CRUD API and PostgreSQL persistence for `Tracker project 2027.html`.

This milestone implements projects, people, stakeholders, ordered stages, team membership, and RACI assignments. The existing HTML page still uses browser storage; frontend integration, legacy imports/exports, and OAuth 2.0/OIDC are later milestones described in [PLAN.md](PLAN.md).

The API currently has **no login** and enforces loopback-only listening and clients. Keep it on your development machine; OAuth and role enforcement must be implemented before shared deployment. No fictional projects or personal profiles are inserted automatically.

## Requirements & Setup

Use Go 1.25 or later and PostgreSQL 18. Docker Compose is an optional way to run the database.

```sh
cp .env.example .env
set -a
source .env
set +a
docker compose up -d --wait db
go run ./cmd/migrate
go run ./cmd/server
```

The server defaults to `http://127.0.0.1:8080`. Database migrations are explicit: startup checks their checksums and refuses an uninitialized or modified schema. Applied migrations are append-only; add a new numbered SQL file for future changes.

For an existing PostgreSQL installation, create an empty `project_tracker` database, set `DATABASE_URL` to its connection string, then run the migration and server commands above. The database user must own the schema and be able to create tables.

The application reads environment variables; it does not load `.env` itself. Compose's sample credentials are for local development. Configuration:

| Variable | Purpose |
| --- | --- |
| `DATABASE_URL` | Required PostgreSQL connection string |
| `HTTP_ADDR` | Literal loopback IP and port; default `127.0.0.1:8080` |
| `REPORT_TIMEZONE` | Completion-date timezone; default `Asia/Jakarta` |
| `TEST_DATABASE_URL` | Optional dedicated test database, with a name ending in `_test` |

```sh
curl http://127.0.0.1:8080/healthz
curl http://127.0.0.1:8080/readyz
```

## API Usage

See [docs/api.md](docs/api.md) for all endpoints, payloads, pagination, and conflict handling.

Create a project:

```sh
curl -i http://127.0.0.1:8080/api/v1/projects \
  -H 'Content-Type: application/json' \
  --data '{"kode":"PRJ-01","nama":"Contoh","klien":"Klien fiktif","mulai":"2027-01-04","selesai":"2027-03-31","status":"Belum mulai","catatan":""}'
```

Read its returned `id` and `ETag`. For example, updating project `1` at version `1`:

```sh
curl -i -X PUT http://127.0.0.1:8080/api/v1/projects/1 \
  -H 'Content-Type: application/json' -H 'If-Match: "1"' \
  --data '{"kode":"PRJ-01","nama":"Contoh","klien":"Klien fiktif","mulai":"2027-01-04","selesai":"2027-03-31","status":"Berjalan","catatan":"Kick-off selesai"}'
```

`PUT` replaces the complete writable representation. Updates and deletes require the current version. Child writes, including stage creation, use the owning project's ETag and increment that project's version.

## Structure & Development

```text
cmd/server/              HTTP server and graceful shutdown
cmd/migrate/             Explicit migration command
internal/config/         Environment validation and local binding rules
internal/database/       PostgreSQL connection pool
internal/domain/         Models and completion-date rules
internal/service/        Input validation and normalization
internal/repository/     Parameterized SQL and aggregate transactions
internal/httpapi/        Routes, HTTP errors, unit/integration tests
migrations/              Embedded SQL and migration checksums
docs/api.md              Implemented API contract
```

Format Go code with `gofmt`; use `*_test.go` and `TestBehavior` names. `make run`, `make migrate`, `make build`, `make fmt`, `make test`, and `make check` wrap the corresponding Go commands. Preserve the HTML's Indonesian labels and legacy storage formats until the migration milestone.

## Tests

```sh
go test ./...
go vet ./...
go build ./...
```

Unit tests exercise validation, stage completion history, HTTP errors, payload limits, concurrency-header requirements, and the local access boundary. PostgreSQL integration tests are **skipped** unless `TEST_DATABASE_URL` is set.

Create the dedicated integration database once:

```sh
docker compose exec db createdb -U tracker project_tracker_test
```

Then run:

```sh
TEST_DATABASE_URL='postgres://tracker:tracker_local@127.0.0.1:5438/project_tracker_test?sslmode=disable' \
  go test ./internal/httpapi -run TestCRUDIntegration -count=1 -v
```

The integration suite creates and removes its own schema. It verifies CRUD, migrations, constraints, weighted progress, reference protection, rollback, stage ordering, completion dates, RACI membership cleanup, and simultaneous stale writes. It never truncates existing schemas. Use fictional data only.

## Database Lifecycle

For server setup, see [DEPLOYMENT.md](DEPLOYMENT.md). It uses Git checkouts, Docker Compose for Go/PostgreSQL, and a React build copied to `/var/www/` and served by host Nginx. It also covers private SSH access and the remaining OAuth requirements for public deployment.

`docker compose down` stops the local database while retaining its named volume. Reuse that volume when restarting. Treat volume deletion and restore operations as explicit data-management tasks.

Before schema changes, take a PostgreSQL backup of the target database. Do not treat the tracker's existing browser JSON export as a backup of this new database: those stores remain separate until frontend integration and migration are implemented.
