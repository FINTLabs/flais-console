# FLAIS Console

Keep this service in one Go module with one application binary. Keep
`README.md` focused on what works today and how to start the service.
Put contributor workflows, configuration and troubleshooting in `DEVELOPMENT.md`.

## Structure

- `cmd/flais-console/` handles configuration, logging, startup and shutdown.
- `internal/httpserver/` contains console HTTP handlers, public probes and their tests.
- `internal/database/` configures pgxpool.
- `internal/database/migrations/` is the shared schema for Goose and sqlc.
- Each feature owns its SQL. Put named queries in
  `internal/<feature>/queries/` and configure `sqlc.yaml` to generate
  `internal/<feature>/<feature>sql/`. Use generated methods directly.
  Keep test-only SQL in the relevant package's `testdata/` directory.
- `internal/auth/` follows nais/api (`internal/auth` there). `authn/` owns
  the OIDC login, callback and logout handlers and the cookies.
  `middleware/` attaches the actor (`Oauth2Authentication`) and requires
  one (`RequireAuthenticatedUser`). `authz/` owns the actor types and the
  Cedar authorizer, which reads the actor from the context.
  `internal/session/` owns session rows.
- `internal/user/` owns user lookups and profile updates. `*user.User`
  implements `authz.AuthenticatedUser`.
- Request-scoped database access uses `NewLoaderContext(ctx, pool)` per
  feature, applied by the router's context dependencies.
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

`check` covers formatting, generated code, Cedar validation, vet, unit tests and build without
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

- Sync identifies users by the Entra tenant and object IDs together. Browser
  sign-in maps the ID token's `email` claim to exactly one synced user,
  ignoring case, as nais/api does. Never use display name to grant access.
- Only sync provisions users. Delete ineligible accounts after a complete
  snapshot. Sync freshness does not gate sign-in or sessions.
- Keep team membership separate from repository deployment permissions.
  Namespaces represent municipalities. Never derive them from team names
  or include system namespaces in deployment access.
- Preserve database-free startup when `DATABASE_URL` is absent. Reject empty
  or malformed values. Require a configured database for persistent features.
- Keep migrations explicit and outside server startup. Local tasks must
  ignore external database URLs. Limit rollback and destructive test cleanup
  to the disposable integration project.
- Keep liveness independent of PostgreSQL. Use a pool ping for
  database readiness. Bound readiness by two seconds
  or the earlier request deadline. Propagate cancellation and close the
  shared pool after HTTP shutdown.
- Keep credentials, tokens, cookies, connection URLs and profile data out of
  logs, and raw database errors out of probe responses. Preserve TLS settings for remote connections.
