# FLAIS Console

The console currently serves two HTTP probes. Entra ID sign-in, team management
and repository deployment permissions are planned. Local development needs no
cloud credentials, Docker or database.

## Run locally

Install [mise](https://mise.jdx.dev/) and review `mise.toml` before trusting
it. The formatting check requires a POSIX `sh` on PATH (Git Bash on Windows).
From the repository root run

```sh
mise trust
mise install
mise run check
mise run dev
```

In a second terminal, try both probes.

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
```

Both return HTTP 200 with `application/json` and `{"status":"ok"}`.
Press Ctrl+C to stop. The server handles SIGINT and SIGTERM and allows
up to 10 seconds for active requests to finish.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `HTTP_ADDR` | `127.0.0.1:8080` | Listen address with a numeric port. Use port 0 to let the OS choose. |
| `LOG_LEVEL` | `info` | Minimum level for JSON logs on stdout. Choose debug, info, warn or error. |

Mise pins Go and sets `GOTOOLCHAIN=local` for this project.

## Tasks

| Command | Purpose |
| --- | --- |
| `mise run dev` | Run the server in the foreground. |
| `mise run fmt` | Format Go files in place. |
| `mise run fmt-check` | List unformatted files and fail without editing them. |
| `mise run vet` | Run Go vet on all packages. |
| `mise run test` | Run all Go tests. |
| `mise run build` | Build the native executable in `bin/`. |
| `mise run check` | Run fmt-check, vet, test and build. |
