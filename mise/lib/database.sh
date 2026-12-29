# Always select the project and file explicitly, including during cleanup.
project=flais-console-dev
export CONSOLE_PORT=55432
unset DATABASE_URL PGSERVICE PGSERVICEFILE PGHOST PGHOSTADDR PGPORT PGDATABASE PGUSER PGPASSWORD PGOPTIONS
unset GOOSE_DBSTRING GOOSE_DRIVER GOOSE_MIGRATION_DIR GOOSE_TABLE

compose() {
    docker compose -f compose.yaml -p "$project" "$@"
}

start() {
    compose up -d --wait --wait-timeout 60 postgres
}

connect() {
    address=$(compose port postgres 5432)
    case "$address" in
        127.0.0.1:*) ;;
        *) echo "Expected a local PostgreSQL port. Run mise run dev:db-up." >&2; exit 1 ;;
    esac
    local_url="postgres://console:local-only@$address/console?sslmode=disable"
}

migrate() {
    GOOSE_DRIVER=postgres GOOSE_DBSTRING="$local_url" goose -env=none -dir internal/database/migrations "$1"
}
