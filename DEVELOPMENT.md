# Developing FLAIS Console

## Run locally

Install [mise](https://mise.jdx.dev/) and review `mise/config.toml` and the
shell scripts under `mise/` before trusting the project.
Use a POSIX shell with sh, diff and mktemp (for example Git Bash on Windows).
From the repository root run

```sh
mise trust
mise install
mise run check
mise run dev
```

With `DATABASE_URL` unset this needs no Docker, database or cloud credentials.
Mise pins Go, sqlc and Goose and sets `GOTOOLCHAIN=local`. CI uses
`mise install --locked`. Locally, that flag also checks globally configured
tools, which may have their own unlocked versions. Go downloads module
dependencies on first use.

For local persistence, start Docker with Compose v2 or newer supporting
`up --wait --wait-timeout`, then use `mise run dev:db` in place of `mise run dev`.
It waits up to 60 seconds for PostgreSQL, applies migrations and runs the server.
The server itself never runs migrations. In a second terminal try

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
```

Both normally return HTTP 200 with `application/json` and `{"status":"ok"}`.
Press Ctrl+C to stop Go. SIGINT and SIGTERM allow up to 10 seconds to drain
HTTP requests. Run `mise run dev:db-stop` separately to stop local PostgreSQL.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `HTTP_ADDR` | `127.0.0.1:8080` | Listen address with a numeric port. Use port 0 for a free port. |
| `LOG_LEVEL` | `info` | Minimum level for JSON logs on stdout. Choose debug, info, warn or error. |
| `DATABASE_URL` | Unset | Optional postgres:// or postgresql:// URL with a host. Empty or malformed values fail startup. |

When `DATABASE_URL` is unset, persistence is disabled and both probes stay healthy.
With a URL, one pool uses at most five connections and a two-second connect
timeout. Remote connections retain their configured TLS settings. Keep
credentials out of source control.

Liveness never contacts PostgreSQL. Readiness checks access to `public.users`
within two seconds or the earlier request deadline. An outage or missing schema
returns 503 with `{"status":"unavailable"}`. Readiness recovers automatically.

## Troubleshooting

For local 503s, run `mise run dev:db-up`, `mise run dev:db-status` and
`mise run dev:db-migrate`. If startup fails, check Docker is running and host port
55432 is free. Unset an empty `DATABASE_URL` for database-free development.

## Tasks

Run `mise tasks` to list available commands. Keep simple commands and task
dependencies in `mise/config.toml`. Put multi-step tasks in executable
`mise/tasks/<name>.sh` files and shared shell functions in `mise/lib/`.
After changing tool versions, run `mise lock` and include `mise/mise.lock`
with the configuration change.

| Command | Purpose |
| --- | --- |
| `mise run dev` | Run the server with the current environment. |
| `mise run fmt` | Format Go files in place. |
| `mise run fmt-check` | List unformatted files and fail without editing them. |
| `mise run vet` | Run Go vet on all packages. |
| `mise run test` | Run unit tests. |
| `mise run build` | Build the native executable in `bin/`. |
| `mise run generate` | Generate Go from migrations and queries offline. |
| `mise run generate-check` | Generate into a temporary directory and compare every file. |
| `mise run check` | Check formatting and generation, vet, test and build. |

Only the following tasks require Docker Compose. They ignore any external
`DATABASE_URL`. The development project `flais-console-dev` uses PostgreSQL
17.9 on `127.0.0.1:55432`, database and user `console`, password `local-only`.
These credentials and disabled TLS are for local use only.

| Command | Purpose |
| --- | --- |
| `mise run dev:db-up` | Start local PostgreSQL and wait for health. |
| `mise run dev:db-migrate` | Apply pending local migrations. |
| `mise run dev:db-status` | Show local migration status. |
| `mise run dev:db-stop` | Stop PostgreSQL and keep the named volume. |
| `mise run dev:db` | Start PostgreSQL, migrate, then run Go against it. |
| `mise run test-integration` | Run uncached PostgreSQL tests using a unique project, random loopback port and disposable volume. Requires uuidgen. |

Integration tests apply migrations twice, test the generated queries, roll
back and reapply. Cleanup removes the test containers, network and volume on
success or failure. Goose rollback runs the Down SQL and can delete data.
`dev:db-stop` preserves both schema and data.

## Change the schema

The tenant and object UUID pair identifies an Entra user. Email and display
name are nullable profile fields. An upsert replaces both fields, including
nulls, while preserving the user ID and creation time.

Create the next sequential migration from the repository root, for example

```sh
mise exec -- goose -env=none -dir db/migrations -s create add_user_preferences sql
```

Use zero-padded sequential names such as `00002_add_user_preferences.sql`.
Fill in both Up and Down sections. Keep applied migrations intact. Update
named queries in `db/queries/` and run

```sh
mise run generate
mise run check
mise run test-integration
```

Commit the migration, queries and generated `internal/database/dbgen/` files
together. If generation drifts, regenerate and inspect any obsolete files
reported by `generate-check`. Never edit generated Go by hand.
