#!/usr/bin/env bash
# Requires Docker, Node 22+, Go and Chrome for Testing.
set -euo pipefail
cd "$(dirname "$0")/../.."
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
work=$(mktemp -d "$TMPDIR/pairing.XXXXXXXX")
containers=()
pid=
cleanup() {
    if [[ -n $pid ]]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" || true
    fi
    if (( ${#containers[@]} )); then docker rm -f "${containers[@]}" >/dev/null; fi
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
: > "$work/server.log"

go build -C backend -o "$work/bookmark" ./cmd/bookmark
image=${1:-18}
volume=/var/lib/postgresql/data
if [[ $image == 18 ]]; then volume=/var/lib/postgresql; fi
pg=$(docker run -d --rm --tmpfs "$volume" -p 127.0.0.1::5432 \
    -e POSTGRES_DB=bookmark -e POSTGRES_PASSWORD=local-only "postgres:$image")
containers+=("$pg")
export BOOKMARK_DATABASE_URL="postgres://postgres:local-only@$(docker port "$pg" 5432/tcp)/bookmark?sslmode=disable"
for ((i=0; i<150; i++)); do
    if docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres -d bookmark >/dev/null; then break; fi
    sleep 0.2
done
unset BOOKMARK_ICON_ALLOW_PRIVATE GITHUB_CLIENT_ID GITHUB_SECRET PROXY_IP PROXY_PORT SMTP_HOST SMTP_PORT SMTP_USERNAME SMTP_PASSWORD
export BOOKMARK_LISTEN=127.0.0.1:0 BOOKMARK_BING_HOST="" BOOKMARK_FILE_SAVE_PATH="$work/uploads"
export JWT_SECRET=isolated-pair-only INITIAL_ADMIN_PASSWORD=Admin_123 BOOKMARK_HOST=http://127.0.0.1
"$work/bookmark" > "$work/server.log" 2>&1 &
pid=$!
wait_site() {
    for ((i=0; i<400; i++)); do
        origin=$(sed -nE 's/.*已监听 //p' "$work/server.log" | tail -1)
        [[ -n $origin ]] && break
        kill -0 "$pid" || exit 1
        sleep 0.1
    done
    [[ $origin =~ ^http://127\.0\.0\.1:[0-9]+$ ]]
}
wait_site
BOOKMARK_TEST_PAIR_DB="$BOOKMARK_DATABASE_URL" go test -C backend -count=1 -run "^TestPairing(Rollback|IconQueue|Scope|StorageFailures)$" ./cmd/bookmark/wiring
node scripts/integration/verify-sync-pairing.mjs "$origin" "${1:-18}" "$work/replay.json"
kill "$pid"
wait "$pid" || true
: > "$work/server.log"
"$work/bookmark" > "$work/server.log" 2>&1 &
pid=$!
wait_site
node scripts/integration/verify-sync-pairing.mjs "$origin" --restart "$work/replay.json"
node scripts/integration/verify-sync-extension.mjs "$origin" "$work"
