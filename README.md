# FLAIS Console

FLAIS Console is a Go service for managing teams and deployment permissions.
It currently provides health and readiness probes and PostgreSQL storage for
Entra identities. Sign-in and team management are still in development.

## Run locally

Install [mise](https://mise.jdx.dev/), review [the project setup](mise/), then run

```sh
mise trust
mise install
mise run dev
```

With `DATABASE_URL` unset, no database or cloud credentials are needed.
Check [health](http://127.0.0.1:8080/healthz) and
[readiness](http://127.0.0.1:8080/readyz). Press Ctrl+C to stop the server.

To run with local PostgreSQL, start Docker and use `mise run dev:db`.

## More information

- [Configuration](DEVELOPMENT.md#configuration) and [troubleshooting](DEVELOPMENT.md#troubleshooting)
- [Development and testing](DEVELOPMENT.md) and [database migrations](DEVELOPMENT.md#change-the-schema)
