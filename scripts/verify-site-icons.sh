#!/usr/bin/env bash
# Requires pnpm install in bookmark_front, Firefox and disposable PostgreSQL images.
set -euo pipefail
cd "$(dirname "$0")/.."
export TMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
export GOTMPDIR="$TMPDIR"
work=$(mktemp -d "$TMPDIR/icons.XXXXXXXX")
container=
pid=
cleanup() {
    if [[ -n $pid ]]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" || true
    fi
    if [[ -n $container ]]; then docker rm -f "$container" >/dev/null; fi
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
go build -o "$work/bookmark" ./cmd/bookmark
export BOOKMARK_ICON_ALLOW_PRIVATE=true BOOKMARK_LISTEN=127.0.0.1:0
export BOOKMARK_BING_HOST="" BOOKMARK_FILE_SAVE_PATH="$work/uploads"
unset GITHUB_CLIENT_ID GITHUB_SECRET PROXY_IP PROXY_PORT SMTP_HOST SMTP_PORT SMTP_USERNAME SMTP_PASSWORD
export JWT_SECRET=isolated-tree-only INITIAL_ADMIN_PASSWORD=Admin_123 BOOKMARK_HOST=http://127.0.0.1
for image in 16-alpine 17-alpine 18; do
    volume=/var/lib/postgresql/data
    if [[ $image == 18 ]]; then volume=/var/lib/postgresql; fi
    container=$(docker run -d --rm --tmpfs "$volume" -p 127.0.0.1::5432 \
        -e POSTGRES_DB=bookmark -e POSTGRES_PASSWORD=local-only "postgres:$image")
    endpoint=$(docker port "$container" 5432/tcp)
    export BOOKMARK_DATABASE_URL="postgres://postgres:local-only@$endpoint/bookmark?sslmode=disable"
    for ((i=0; i<150; i++)); do
        if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d bookmark >/dev/null; then break; fi
        sleep 0.2
    done
    BOOKMARK_TEST_ICON_DB="$BOOKMARK_DATABASE_URL" go test -count=1 -run '^TestPostgresIcons$' ./internal/siteicons
    : > "$work/server.log"
    "$work/bookmark" >> "$work/server.log" 2>&1 &
    pid=$!
    for ((i=0; i<150; i++)); do
        origin=$(sed -n 's/.*已监听 //p' "$work/server.log")
        [[ -n $origin ]] && break
        kill -0 "$pid" || exit 1
        sleep 0.1
    done
    echo "PostgreSQL $image"
    if [[ $image == 18 ]]; then node scripts/verify-site-icons.mjs "$origin"; fi
    kill "$pid"
    wait "$pid"
    pid=
    docker rm -f "$container" >/dev/null
    container=
done
