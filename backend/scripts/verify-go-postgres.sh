#!/usr/bin/env bash
# Isolated black-box checks. Never use a caller's database or Compose project.
set -euo pipefail
cd "$(dirname "$0")/../.."
export TMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
export GOTMPDIR="$TMPDIR"
work=$(mktemp -d "$TMPDIR/verify-go.XXXXXXXX")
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
go build -C backend -o "$work/bookmark" ./cmd/bookmark
export BOOKMARK_LISTEN=127.0.0.1:0
export BOOKMARK_BING_HOST="" BOOKMARK_FILE_SAVE_PATH="$work/uploads"
unset BOOKMARK_TEST_TOKEN GITHUB_CLIENT_ID GITHUB_SECRET PROXY_IP PROXY_PORT SMTP_HOST SMTP_PORT SMTP_USERNAME SMTP_PASSWORD
export JWT_SECRET=isolated-matrix-only INITIAL_ADMIN_PASSWORD=Admin_123 BOOKMARK_HOST=http://127.0.0.1

sql() {
    docker exec -i "$container" psql -X -v ON_ERROR_STOP=1 -U postgres -d bookmark -Atq "$@"
}

start_server() {
    : > "$work/server.log"
    "$work/bookmark" > "$work/server.log" 2>&1 &
    pid=$!
    for ((attempt=0; attempt<150; attempt++)); do
        origin=$(sed -n 's/.*已监听 //p' "$work/server.log")
        if [[ -n $origin ]] && curl -fsS "$origin/bookmark/api/common/config/global" > "$work/global.json"; then
            grep -q '"code":1' "$work/global.json"
            return
        fi
        kill -0 "$pid" 2>/dev/null || break
        sleep 0.1
    done
    cat "$work/server.log" >&2
    exit 1
}

stop_server() {
    kill -TERM "$pid"
    wait "$pid"
    pid=
}

reject_start() {
    local result=0
    timeout 10 "$work/bookmark" > "$work/server.log" 2>&1 || result=$?
    if [[ $result != 1 ]] || grep -q '已监听' "$work/server.log" || ! grep -q "$1" "$work/server.log"; then
        cat "$work/server.log" >&2
        exit 1
    fi
}

for image in 15-alpine 16-alpine 17-alpine 18; do
    echo "PostgreSQL $image"
    volume=/var/lib/postgresql/data
    if [[ $image == 18 ]]; then volume=/var/lib/postgresql; fi
    container=$(docker run -d --rm --tmpfs "$volume" -p 127.0.0.1::5432 \
        -e POSTGRES_DB=bookmark -e POSTGRES_PASSWORD=local-only "postgres:$image")
    endpoint=$(docker port "$container" 5432/tcp)
    export BOOKMARK_DATABASE_URL="postgres://postgres:local-only@$endpoint/bookmark?sslmode=disable"
    for ((attempt=0; attempt<150; attempt++)); do
        if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d bookmark >/dev/null; then break; fi
        sleep 0.2
    done
    sql -c 'SHOW server_version'
    if [[ $image == 15-alpine ]]; then
        reject_start '需要 PostgreSQL 16'
        [[ $(sql -c "SELECT to_regclass('site_state') IS NULL") == t ]]
    else
        # Without CREATE, even an otherwise empty site must remain closed.
        sql -c "CREATE ROLE restricted LOGIN PASSWORD 'test-only'; REVOKE CREATE ON SCHEMA public FROM PUBLIC"
        BOOKMARK_DATABASE_URL="postgres://restricted:test-only@$endpoint/bookmark?sslmode=disable" reject_start '执行 V1 失败'
        [[ $(sql -c "SELECT to_regclass('site_state') IS NULL") == t ]]
        INITIAL_ADMIN_PASSWORD=bad reject_start INITIAL_ADMIN_PASSWORD
        [[ $(sql -c "SELECT count(*) FROM users") == 0 ]]
        JWT_SECRET= reject_start JWT_SECRET
        start_server
        [[ $(sql -c "SELECT count(*) FROM users WHERE username='admin' AND is_admin") == 1 ]]
        [[ $(sql -c "SELECT count(*) FROM search_engine") == 3 ]]
        BOOKMARK_TEST_TRANSACTION_DB="$BOOKMARK_DATABASE_URL" go test -C backend -count=1 -run '^TestSharedTransaction$' ./internal/postgres
        BOOKMARK_TEST_MANAGEMENT="$origin" BOOKMARK_TEST_STATE="$work" \
          go test -C backend -count=1 -run '^TestLiveManagement$' ./internal/api
        BOOKMARK_TEST_MANAGE_DB="$BOOKMARK_DATABASE_URL" go test -C backend -count=1 -run '^TestManagementStorage$' ./internal/api
        BOOKMARK_TEST_ACCOUNTS="$origin" go test -C backend -count=1 -run '^TestLiveAccounts$' ./internal/api
        BOOKMARK_TEST_DB="$BOOKMARK_DATABASE_URL" BOOKMARK_TEST_STATE="$work" \
          go test -C backend -count=1 -run '^TestPostgresAccounts$' ./internal/api
        BOOKMARK_TEST_TOKEN=$(cat "$work/valid") BOOKMARK_TEST_ORIGIN="$origin" \
          go test -C backend -count=1 -run '^TestLiveContract$' ./internal/api
        stop_server
        latest=$(sql -c 'SELECT schema_version FROM site_state')
        [[ $latest -ge 3 ]]
        export INITIAL_ADMIN_PASSWORD=Changed_123
        sql -c "INSERT INTO global_config(code,value) VALUES ('saved','重启保留')"
        start_server
        grep -q '重启保留' "$work/global.json"
        for session in revoked reset disabled deleted managed-inactive managed-disabled managed-reset managed-deleted; do
            curl -fsS -H "jwt-token: $(cat "$work/$session")" "$origin/bookmark/api/user/loginStatus" | grep -q '"code":-1'
        done
        [[ $(sql -c "SELECT status FROM users WHERE username='Inactive09'") == 0 ]]
        curl -fsS -H "jwt-token: $(cat "$work/managed-valid")" "$origin/bookmark/api/user/loginStatus" | grep -q '"code":1'
        curl -fsS -H "jwt-token: $(cat "$work/valid")" "$origin/bookmark/api/user/loginStatus" | grep -q '"code":1'
        curl -fsS -H 'Content-Type: application/json' -d '{"str":"admin","password":"Admin_123"}' \
          "$origin/bookmark/api/user/login" | grep -q '"code":1'
        # Existing users, even an ordinary user named admin, must never be promoted.
        stop_server
        sql -c "UPDATE users SET is_admin=false; UPDATE site_state SET accounts_initialized=false"
        INITIAL_ADMIN_PASSWORD= start_server
        [[ $(sql -c "SELECT count(*) FROM users WHERE is_admin") == 0 ]]
        export INITIAL_ADMIN_PASSWORD=Admin_123
        stop_server

        # Create an actual V1 site, then interrupt before the upgrade.
        sql -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public'
        sql < backend/internal/postgres/migrations/V1__站点与全局配置.sql
        sql -c "INSERT INTO global_config VALUES ('saved','升级保留'); UPDATE site_state SET status='importing'"
        reject_start '迁移未完成'
        [[ $(sql -c 'SELECT schema_version FROM site_state') == 1 ]]
        sql -c "UPDATE site_state SET status='ready'; ALTER TABLE global_config ADD COLUMN description text"
        reject_start '执行 V2 失败'
        [[ $(sql -c 'SELECT schema_version FROM site_state') == 1 ]]
        # A post-migration failure must roll back both DDL and the version.
        sql -c 'ALTER TABLE global_config DROP COLUMN description; ALTER TABLE global_config RENAME COLUMN value TO broken'
        reject_start '全局配置表不完整'
        [[ $(sql -c 'SELECT schema_version FROM site_state') == 1 ]]
        sql -c 'ALTER TABLE global_config RENAME COLUMN broken TO value'
        start_server
        grep -q '升级保留' "$work/global.json"
        stop_server
        [[ $(sql -c 'SELECT schema_version FROM site_state') == "$latest" ]]
        start_server
        grep -q '升级保留' "$work/global.json"
        stop_server

        sql -c "UPDATE site_state SET schema_version=$((latest+1))"
        reject_start '高于程序支持'
        sql -c 'DELETE FROM site_state'
        reject_start '站点状态缺失'
        sql -c 'DROP TABLE site_state'
        reject_start '非空数据库'
        [[ $(sql -c 'SELECT value FROM global_config') == 升级保留 ]]
    fi
    docker rm -f "$container" >/dev/null
    container=
    echo "PostgreSQL $image OK"
done
