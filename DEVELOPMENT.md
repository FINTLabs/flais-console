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
Mise pins Go, sqlc, Goose and the Cedar CLI and sets `GOTOOLCHAIN=local`. CI uses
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

Liveness never contacts PostgreSQL. When configured, readiness pings PostgreSQL
within two seconds or the earlier request deadline. A failed ping returns 503
with `{"status":"unavailable"}`. Neither probe calls the identity provider
or checks sync freshness.

## Before deployment

Run Goose once against the target database before rolling out the application.
Provide `GOOSE_DRIVER=postgres` and inject `GOOSE_DBSTRING` from the deployment
secret store. Require a successful exit before starting the rollout.

```sh
goose -env=none -dir internal/database/migrations up
```

## Troubleshooting

For local 503s, run `mise run dev:db-up` and check connectivity. For missing
tables, run `mise run dev:db-status` and `mise run dev:db-migrate`.
If startup fails, check Docker is running and host port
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
| `mise run policy-check` | Validate Cedar in strict mode and reject a schema mismatch. |
| `mise run check` | Check policies, formatting and generation, vet, test and build. |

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

## SQL layout

Goose and sqlc share the schema in `internal/database/migrations/`.
Each feature owns its named SQL queries and generated Go package.

| Feature | Handwritten SQL | Generated Go |
| --- | --- | --- |
| Browser sessions | `internal/session/queries/` | `internal/session/sessionsql/` |
| User profiles | `internal/user/queries/` | `internal/user/usersql/` |
| User synchronization | `internal/usersync/queries/` | `internal/usersync/usersyncsql/` |

For a new feature, add a block in `sqlc.yaml` that maps
`internal/<feature>/queries/` to `internal/<feature>/<feature>sql/`.
Keep test-only SQL files in the test package's `testdata/` directory.

`internal/user/model.go` defines the application user. The database row also
tracks creation and last material change. Sync freshness is stored once per
tenant in `user_sync_state.last_success_at`.

Migration 00003 deletes every inactive row, including never-synced profiles.
Review those rows and back up any needed data before upgrading. Stop older
sync workers before applying the migration. Rolling back restores the columns
and uses the last tenant snapshot for surviving users. It cannot recover
deleted accounts.

## Change the schema

The tenant and object UUID pair identifies an Entra user. Email and display
name are nullable profile fields. An upsert replaces both fields, including
nulls, while preserving the user ID and creation time.

Create the next sequential migration from the repository root, for example

```sh
mise exec -- goose -env=none -dir internal/database/migrations -s create add_user_preferences sql
```

Use zero-padded sequential names such as `00005_add_user_preferences.sql`.
Fill in both Up and Down sections. Keep applied migrations intact. Update
named queries in the affected features and run

```sh
mise run generate
mise run check
mise run test-integration
```

Commit the migration, queries and generated Go packages
together. If generation drifts, regenerate and inspect any obsolete files
reported by `generate-check`. Never edit generated Go by hand.

## Browser sign-in

The authentication code follows the structure of
[nais/api](https://github.com/nais/api/tree/main/internal/auth). Only the
authorization layer differs: it evaluates the embedded Cedar policies.

| Package | Responsibility |
| --- | --- |
| `internal/auth/authn/` | OIDC client and `/oauth2/login`, `/oauth2/callback` and `/oauth2/logout` handlers. |
| `internal/auth/middleware/` | `Oauth2Authentication` loads the session cookie and attaches the actor. `RequireAuthenticatedUser` rejects requests without one. |
| `internal/auth/authz/` | The `Actor`, `AuthenticatedUser` and `AuthMethod` types, plus the Cedar `Authorizer`. |
| `internal/session/` | Session rows: create, get, extend and delete. |
| `internal/user/` | Lookups by ID and email. `*user.User` implements `authz.AuthenticatedUser`. |

Apply migrations through 00004 and configure [user sync](README.md#entra-user-sync).
Sign-in never provisions users, so the signed-in person must already be synced.
Leave all `OAUTH_*` settings unset to run without sign-in or the console API.
Setting any of them enables sign-in, which then requires `DATABASE_URL`.

```dotenv
OAUTH_ISSUER=https://login.microsoftonline.com/<tenant-uuid>/v2.0
OAUTH_CLIENT_ID=<web-application-uuid>
OAUTH_CLIENT_SECRET=<secret-store-reference-resolved-at-runtime>
OAUTH_REDIRECT_URL=https://console.example.org/oauth2/callback
# Optional, comma-separated.
OAUTH_ADDITIONAL_SCOPES=
```

The client requests `openid profile email` and registers the redirect URL
exactly as configured. For Entra, use a confidential Web registration and
make sure ID tokens include the `email` claim.

### Flow

1. `GET /oauth2/login` stores a random `state` in the `oauthstate` cookie and
   an optional relative `redirect_uri` in the `redirecturi` cookie, then
   redirects to the issuer with `prompt=select_account`.
2. `GET /oauth2/callback` checks `state`, exchanges the code, verifies the ID
   token and looks up the user by its `email` claim, ignoring case. If no
   user or more than one user has that email, it redirects to
   `/?error=unknown-user`. Otherwise it creates a session, sets the
   `session_id` cookie and redirects to the stored path or `/`.
3. On `/api/`, `Oauth2Authentication` reads `session_id`. It deletes an
   expired session, extends a valid one by 30 minutes up to eight hours
   after creation, and attaches the user as the actor.
   `RequireAuthenticatedUser` then returns a JSON 401 if there is no actor.
4. Handlers call `Authorizer.Check(ctx, action, resource)`. `/api/me`
   requires `ConsoleAccess` and reports `PlatformAdmin` as `isAdmin`.
5. `GET /oauth2/logout` deletes the session and redirects to `/`.

All cookies are `Secure`, `HttpOnly` and `SameSite=Lax`.

Deleting a user during sync cascades to that user's sessions. To revoke sessions
immediately, run the following statement with the user's local UUID:

```sql
DELETE FROM public.sessions WHERE user_id = $1;
```

### Adding an authentication method

Follow nais/api: add a constructor in `internal/auth/middleware/` that
attaches an actor with its own `authz.AuthMethod`. Add a typed config block
in `cmd/flais-console/` and append the middleware to the `/api/` chain in
`cmd/flais-console/http.go`, before `RequireAuthenticatedUser`.
