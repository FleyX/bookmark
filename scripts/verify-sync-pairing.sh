#!/usr/bin/env bash
# Requires Docker, Node 22+, Chrome for Testing, and (with --java) the
# unmodified v1.6.0 jar from scripts/java-baseline.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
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

if [[ ${1:-} == --java ]]; then
    mysql=$(docker run --rm -d --tmpfs /var/lib/mysql -p 127.0.0.1::3306 \
        -e MYSQL_DATABASE=bookmark -e MYSQL_ROOT_PASSWORD=test-root -e MYSQL_ROOT_HOST=% \
        mysql:8.0 --lower-case-table-names=1)
    containers+=("$mysql")
    redis=$(docker run --rm -d -p 127.0.0.1::6379 redis:7-alpine)
    containers+=("$redis")
    for ((i=0; i<150; i++)); do
        if docker exec -e MYSQL_PWD=test-root "$mysql" mysql -h127.0.0.1 -uroot -e 'SELECT 1' >/dev/null 2>&1; then break; fi
        sleep 0.2
    done
    jar=("$(bash scripts/java-baseline.sh)"/bookMarkService/web/target/bookmark-web-*.jar)
    (cd "$work" && exec java -Djava.io.tmpdir="$work" -jar "${jar[0]}" \
        --server.address=127.0.0.1 --server.port=0 --fileSavePath="$work/uploads/" \
        --spring.datasource.url="jdbc:mysql://$(docker port "$mysql" 3306/tcp)/bookmark?sslMode=DISABLED&allowPublicKeyRetrieval=true&serverTimezone=UTC" \
        --spring.datasource.username=root --spring.datasource.password=test-root \
        --spring.data.redis.host=127.0.0.1 --spring.data.redis.port="$(docker port "$redis" 6379/tcp | cut -d: -f2)" \
        --urlIconAddress=http://127.0.0.1:0 --bing.host=http://127.0.0.1:0) > "$work/server.log" 2>&1 &
    pid=$!
else
    go build -o "$work/bookmark" ./cmd/bookmark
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
fi
wait_site() {
    for ((i=0; i<400; i++)); do
        origin=$(sed -nE 's/.*已监听 //p;s/.*Tomcat started on port ([0-9]+).*/http:\/\/127.0.0.1:\1/p' "$work/server.log" | tail -1)
        [[ -n $origin ]] && break
        kill -0 "$pid" || exit 1
        sleep 0.1
    done
    [[ $origin =~ ^http://127\.0\.0\.1:[0-9]+$ ]]
}
wait_site
if [[ ${1:-} != --java ]]; then
    BOOKMARK_TEST_PAIR_DB="$BOOKMARK_DATABASE_URL" go test -count=1 -run "^TestPairing(Rollback|IconQueue|Scope|StorageFailures)$" ./cmd/bookmark/wiring
fi
node scripts/verify-sync-pairing.mjs "$origin" "${1:-18}" "$work/replay.json"
if [[ ${1:-} != --java ]]; then
    kill "$pid"
    wait "$pid" || true
    : > "$work/server.log"
    "$work/bookmark" > "$work/server.log" 2>&1 &
    pid=$!
    wait_site
    node scripts/verify-sync-pairing.mjs "$origin" --restart "$work/replay.json"
fi
node scripts/verify-sync-extension.mjs "$origin" "$work"
