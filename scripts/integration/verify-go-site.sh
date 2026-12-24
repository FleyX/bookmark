#!/usr/bin/env bash
# Verify a prebuilt standalone binary or local image in a disposable site.
set -euo pipefail
cd "$(dirname "$0")/../.."
export TMPDIR="$PWD/.scratch/temp"
mkdir -p "$TMPDIR"
image=
target=${1:?指定 binary、amd64 或 arm64}
case "$target" in
    binary) binary=$(realpath "${2:-$TMPDIR/bookmark}") ;;
    amd64|arm64) image=${2:-bookmark-go:local}
        [[ $(docker image inspect -f '{{.Os}}/{{.Architecture}}' "$image") == linux/"$target" ]] ;;
    *) exit 2 ;;
esac
umask 077
work=$(mktemp -d "$TMPDIR/go-site.XXXXXXXX")
id="bookmark-$(openssl rand -hex 8)"
origin="https://$target.example.org:9443"
uploads="$work/storage/uploads"
pid=
compose() {
    (cd "$work" && docker compose --env-file /dev/null -p "$id" -f docker-compose.yml "$@")
}
stop_binary() {
    if [[ -n $pid ]]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" || true
        pid=
    fi
}
cleanup() {
    stop_binary
    compose down -v >/dev/null 2>&1 || true
    rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

JWT_SECRET=$(openssl rand -hex 32)
INITIAL_ADMIN_PASSWORD=$(openssl rand -hex 9)
PGPASSWORD=$(openssl rand -hex 32)
export JWT_SECRET INITIAL_ADMIN_PASSWORD PGPASSWORD
export BOOKMARK_BING_HOST="" BOOKMARK_HOST="$origin" BOOKMARK_LISTEN=127.0.0.1:0 BOOKMARK_FILE_SAVE_PATH="$uploads"
unset GITHUB_CLIENT_ID GITHUB_SECRET PROXY_IP PROXY_PORT SMTP_HOST SMTP_PORT SMTP_USERNAME SMTP_PASSWORD
mkdir -p "$uploads/files/public/site-icons"
cp frontend/public/static/img/bookmarkLogo.png "$uploads/files/public/site-icons/old.png"
echo private > "$uploads/files/private"
ln -s ../private "$uploads/files/public/escape"
sed -E \
    -e 's|"8080:8080"|"127.0.0.1::8080"|' \
    -e "s|http://localhost:8080|$origin|" \
    -e "s/(&jwt-secret )\"\"/\\1\"$JWT_SECRET\"/" \
    -e "s/(&admin-password )\"\"/\\1\"$INITIAL_ADMIN_PASSWORD\"/" \
    -e "s/(&postgres-password )\"\"/\\1\"$PGPASSWORD\"/" \
    -e 's|\./storage/postgres:|pgdata:|' \
    -e '/image: postgres:18/a\    ports: ["127.0.0.1::5432"]' \
    -e '/BOOKMARK_HOST:/a\      BOOKMARK_BING_HOST: ""' \
    docker-compose.yml > "$work/docker-compose.yml"
echo 'volumes: {pgdata: {}}' >> "$work/docker-compose.yml"
# 定版模板固定为网页版版本。替换测试镜像前先核对原模板，避免掩盖版本错误。
template_image=$(compose config --format json | jq -er '.services.app.image')
release_image="ghcr.io/fleyx/bookmark:$(jq -er '.appVersion' backend/version.json)"
if [[ $template_image != ghcr.io/fleyx/bookmark:latest && $template_image != "$release_image" ]]; then
    echo "Compose 应用镜像与网页版版本不一致" >&2
    exit 1
fi
if [[ $target != binary ]]; then
    sed -i -e "s|image: $template_image|image: $image\n    pull_policy: never\n    platform: linux/$target\n    user: \"$(id -u):$(id -g)\"|" "$work/docker-compose.yml"
    # Optional static user-mode emulator, without global binfmt changes.
    if [[ -n ${BOOKMARK_TEST_QEMU:-} ]]; then
        cp "$BOOKMARK_TEST_QEMU" "$work/qemu"
        sed -i -e '/^  app:$/a\    entrypoint: ["/qemu", "/bookmark"]\n    healthcheck: {test: ["CMD", "/qemu", "/bookmark", "healthcheck"]}' \
            -e '/storage\/uploads/a\      - ./qemu:/qemu:ro' "$work/docker-compose.yml"
    fi
fi
compose config --format json | jq -e --arg image "${image:-$template_image}" '
    (.services | keys) == ["app","postgres"] and .services.app.image == $image and
    .services.postgres.image == "postgres:18" and
    all(.services[].ports[]; .host_ip == "127.0.0.1" and .published == null)
' >/dev/null

start() {
    if [[ $target == binary ]]; then
        compose up -d --wait postgres
        endpoint=$(compose port postgres 5432)
        [[ $endpoint =~ ^127\.0\.0\.1:[0-9]+$ ]]
        export BOOKMARK_DATABASE_URL="postgres://bookmark@$endpoint/bookmark?sslmode=disable"
        : > "$work/server.log"
        (cd "$work" && exec "$binary") > "$work/server.log" 2>&1 &
        pid=$!
        base=
    else
        compose up -d --wait --wait-timeout 120
        base="http://$(compose port app 8080)"
    fi
    for ((attempt=0; attempt<300; attempt++)); do
        if [[ -n $pid ]]; then
            base=$(sed -n 's/.*已监听 //p' "$work/server.log")
            kill -0 "$pid" 2>/dev/null || break
        fi
        if [[ -n $base ]] && curl -fs --max-time 2 "$base/bookmark/api/common/config/global" | jq -e '.code == 1' >/dev/null; then
            return
        fi
        sleep 0.1
    done
    if [[ $target == binary ]]; then tail -5 "$work/server.log" >&2; else compose logs --tail 5 app >&2; fi
    echo "站点未就绪" >&2
    exit 1
}

start
bash scripts/integration/verify-integrated-site.sh "$base" "$origin"
curl -fsS -D "$work/headers" "$base/" > "$work/index"
grep -Eiq '^Cache-Control: no-cache[[:space:]]*$' "$work/headers"
grep -oE '/assets/[^"]+\.(js|css)' "$work/index" > "$work/assets"
grep -q '\.js$' "$work/assets"
grep -q '\.css$' "$work/assets"
while read -r asset; do
    for encoding in identity gzip; do
        curl -fsS -H "Accept-Encoding: $encoding" -D "$work/headers" "$base$asset" -o "$work/$encoding"
        grep -Eiq '^Vary: Accept-Encoding[[:space:]]*$' "$work/headers"
        grep -Eiq '^Cache-Control: public, max-age=31536000, immutable[[:space:]]*$' "$work/headers"
        if [[ $encoding == identity ]]; then
            if grep -iq '^Content-Encoding:' "$work/headers"; then exit 1; fi
        else
            grep -Eiq '^Content-Encoding: gzip[[:space:]]*$' "$work/headers"
        fi
    done
    [[ -s $work/identity ]] && ! cmp -s "$work/index" "$work/identity" || exit 1
    gzip -dc "$work/gzip" | cmp - "$work/identity"
done < "$work/assets"
curl -fsS "$base/static/img/homeBg.jpg" | cmp - frontend/public/static/img/homeBg.jpg
curl -fsS "$base/static/img/default-website-icon.svg" | cmp - backend/internal/siteicons/handler/default-website-icon.svg
for route in files/private files/public/ files/public/escape files/public/%2e%2e/private assets/missing.js static/missing; do
    [[ $(curl -sS -o /dev/null -w '%{http_code}' "$base/$route") == 404 ]]
done
token=$(curl -fsS "$base/bookmark/api/user/login" -H 'Content-Type: application/json' \
    -d "{\"str\":\"admin\",\"password\":\"$INITIAL_ADMIN_PASSWORD\"}" | jq -er '.data')
if [[ $target == binary ]]; then
    # A protected request below must be flushed before the pool is closed.
    compose exec -T postgres psql -U bookmark -d bookmark -v ON_ERROR_STOP=1 \
        -c "UPDATE users SET last_active_time='2000-01-01' WHERE username='admin'" >/dev/null
fi
avatar=$(curl -fsS "$base/bookmark/api/user/icon" -H "jwt-token: $token" \
    -F file=@frontend/public/static/img/bookmarkLogo.png | jq -er '.data')
[[ $avatar == /files/public/icon/*.png ]]
cmp "$uploads$avatar" frontend/public/static/img/bookmarkLogo.png
stop_binary
if [[ $target == binary ]]; then
    compose exec -T postgres psql -U bookmark -d bookmark -At -v ON_ERROR_STOP=1 \
        -c "SELECT last_active_time > '2000-01-01' FROM users WHERE username='admin'" | grep -qx t
fi
compose down
start
curl -fsS "$base/bookmark/api/user/currentUserInfo" -H "jwt-token: $token" | jq -e --arg avatar "$avatar" '.data.icon == $avatar' >/dev/null
for route in "$avatar" /files/public/site-icons/old.png; do
    curl -fsS "$base$route" | cmp - frontend/public/static/img/bookmarkLogo.png
done
bash scripts/integration/verify-integrated-site.sh "$base" "$origin"
echo "$target 重启、挂载文件与会话验证通过"
if [[ ${3:-} == --clients ]]; then
    [[ $target == binary ]]
    node scripts/integration/verify-plugin-clients.mjs "$base" "$work"
fi
