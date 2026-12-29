# FLAIS Console

Keep this service in one Go module with one application binary. Keep
`README.md` focused on what works today and how to start the service.
Put contributor workflows, configuration and troubleshooting in `DEVELOPMENT.md`.

## Structure

- `cmd/flais-console/` handles configuration, logging, startup and shutdown.
- `internal/httpserver/` contains HTTP handlers and their tests.
- `internal/database/` configures pgxpool.
- `internal/database/migrations/` is the shared schema for Goose and sqlc.
- Each feature owns its SQL. Put named queries in
  `internal/<feature>/queries/` and configure `sqlc.yaml` to generate
  `internal/<feature>/<feature>sql/`. Use generated methods directly.
  Keep test-only SQL in the relevant package's `testdata/` directory.
- `internal/user/` owns user lookups and profile updates.
- `internal/usersync/` contains the worker in `usersyncer/`, the Graph
  adapter in `entra/` and its own sync queries and generated package.
- `mise/config.toml` pins tools and defines simple tasks and dependencies.
  Put larger tasks in executable shell scripts under `mise/tasks/`.
  Keep local database tasks under `mise/tasks/dev/` and shared functions
  in `mise/lib/`.

## Commands

Run Go and project tools through mise. Keep `GOTOOLCHAIN=local`.

```sh
mise install
mise run fmt
mise run check
mise run test-integration
```

`check` covers formatting, generated code, vet, unit tests and build without
Docker. Run `test-integration` for changes affecting PostgreSQL, readiness,
migrations or database tasks. It requires Docker Compose and uuidgen.

## Workflow

- Check the branch and working tree before editing. Preserve unrelated changes.
  Read the relevant implementation and tests before changing behavior.
- Add sequential Goose SQL migrations with Up and Down sections. Leave
  applied migrations intact. After SQL changes, run `mise run generate` and
  include the generated files with the SQL. Never edit generated Go by hand.
- After changing tool pins, run `mise lock` and review `mise/mise.lock`.
- Review the diff and `git status --short` before delivery. Report checks
  that failed or could not run. Commit or push only when requested.

## Safety and behavior

- Identify users by the Entra tenant and object IDs together. Email and
  display name can change or be null. Never use either to grant access.
- Only sync provisions users. Delete ineligible accounts after a complete
  snapshot. Check freshness using the tenant's last successful sync.
- Keep team membership separate from repository deployment permissions.
  Namespaces represent municipalities. Never derive them from team names
  or include system namespaces in deployment access.
- Preserve database-free startup when `DATABASE_URL` is absent. Reject empty
  or malformed values. Require a configured database for persistent features.
- Keep migrations explicit and outside server startup. Local tasks must
  ignore external database URLs. Limit rollback and destructive test cleanup
  to the disposable integration project.
- Keep liveness independent of PostgreSQL. Use only the pool ping for
  database readiness. Bound it by two seconds
  or the earlier request deadline. Propagate cancellation and close the
  shared pool after HTTP shutdown.
- Keep credentials, connection URLs, profile data and raw database errors
  out of logs and probe responses. Preserve TLS settings for remote connections.
