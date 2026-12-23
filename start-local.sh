#!/usr/bin/env bash
# Linux development only. Each checkout owns a separate PostgreSQL volume.
set -euo pipefail
cd "$(dirname "$0")"
umask 077
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
state="$TMPDIR/local"
mkdir -p "$state"
chmod 700 "$state"
exec 9>"$state/lock"
flock -n 9 || { echo "本工作树正在启动或停止" >&2; exit 1; }

if [[ ! -f $state/id ]]; then
    openssl rand -hex 12 > "$state/id"
fi
id="bookmark-dev-$(<"$state/id")"
[[ $id =~ ^bookmark-dev-[a-f0-9]{24}$ ]]
export BOOKMARK_LOCAL_ID="$id"
owned() {
    [[ $1 =~ ^[1-9][0-9]*$ && -r /proc/$1/environ ]] &&
        grep -zFxq "BOOKMARK_LOCAL_ID=$id" "/proc/$1/environ" 2>/dev/null
}
stop_apps() {
    local service pid
    for service in front app; do
        [[ -f $state/$service.pid ]] || continue
        pid=$(<"$state/$service.pid")
        if owned "$pid"; then
            kill -TERM "$pid"
            for ((i=0; i<150; i++)); do
                owned "$pid" || break
                sleep .1
            done
            if owned "$pid"; then echo "$service 未停止" >&2; return 1; fi
        fi
        rm -f "$state/$service.pid"
    done
}
docker info >/dev/null
if docker container inspect "$id" >/dev/null 2>&1; then
    [[ $(docker inspect -f '{{index .Config.Labels "bookmark.dev"}}' "$id") == "$PWD" ]] ||
        { echo "容器不属于当前工作树" >&2; exit 1; }
    exists=true
else
    exists=false
fi
case ${1:-start} in
    stop) stop_apps; if $exists; then docker stop "$id"; fi; exit ;;
    start) ;;
    *) echo '用法 bash start-local.sh [start|stop]' >&2; exit 2 ;;
esac
export BACKEND_PORT=${BACKEND_PORT:-8088} FRONTEND_PORT=${FRONTEND_PORT:-4531}
stop_apps
node <<'NODE'
const net = require("node:net");
for (const [port, host] of [[process.env.BACKEND_PORT, "127.0.0.1"], [process.env.FRONTEND_PORT, "0.0.0.0"]]) {
    if (!/^[1-9]\d{0,4}$/.test(port) || Number(port) > 65535) throw Error("端口无效");
    net.createServer().on("error", () => {
        console.error("端口不可用", port, "请设置 BACKEND_PORT 和 FRONTEND_PORT");
        process.exit(1);
    }).listen(Number(port), host).unref();
}
NODE
front="http://127.0.0.1:$FRONTEND_PORT"
lan_ip=$(node <<'NODE'
const interfaces = require("node:os").networkInterfaces();
for (const [name, addresses] of Object.entries(interfaces)) {
    if (/^(docker|br-[0-9a-f]{12}$|veth|virbr)/.test(name)) continue;
    const lan = addresses.find(({ family, internal, address }) =>
        family === "IPv4" && !internal && /^(10\.|172\.(1[6-9]|2\d|3[01])\.|192\.168\.)/.test(address)
    );
    if (lan) {
        console.log(lan.address);
        break;
    }
}
NODE
)
origin=${BOOKMARK_PLUGIN_ORIGIN:-http://${lan_ip:-127.0.0.1}:$FRONTEND_PORT}
(cd frontend && pnpm install --frozen-lockfile)
bash extension/scripts/package-plugin.sh frontend/public/static/bookmarkBrowserPlugin.zip "$origin"
go build -C backend -o "$state/bookmark" ./cmd/bookmark

if [[ ! -f $state/pg-password ]]; then
    if $exists || docker volume inspect "$id" >/dev/null 2>&1; then
        echo "已有开发库，请恢复原 pg-password" >&2; exit 1
    fi
    openssl rand -hex 32 > "$state/pg-password"
fi
[[ -f $state/jwt ]] || openssl rand -hex 32 > "$state/jwt"
[[ -f $state/admin-password ]] || openssl rand -hex 9 > "$state/admin-password"
if ! $exists; then
    POSTGRES_PASSWORD=$(<"$state/pg-password") docker create --name "$id" --label "bookmark.dev=$PWD" \
        -p 127.0.0.1::5432 -v "$id:/var/lib/postgresql" -e POSTGRES_DB=bookmark \
        -e POSTGRES_PASSWORD postgres:18 >/dev/null
fi
docker start "$id" >/dev/null
for ((i=0; i<60; i++)); do
    if docker exec "$id" pg_isready -h 127.0.0.1 -U postgres -d bookmark >/dev/null; then break; fi
    sleep 1
done
endpoint=$(docker port "$id" 5432/tcp)
[[ $endpoint =~ ^127\.0\.0\.1:[0-9]+$ && $i -lt 60 ]] || { echo "开发库未就绪" >&2; exit 1; }

trap stop_apps EXIT
(
    export BOOKMARK_DATABASE_URL="postgres://postgres@$endpoint/bookmark?sslmode=disable"
    export PGPASSWORD=$(<"$state/pg-password") JWT_SECRET=$(<"$state/jwt") INITIAL_ADMIN_PASSWORD=$(<"$state/admin-password")
    export BOOKMARK_LISTEN="127.0.0.1:$BACKEND_PORT" BOOKMARK_HOST="$origin"
    export BOOKMARK_FILE_SAVE_PATH="$state/uploads" BOOKMARK_BING_HOST=""
    exec nohup "$state/bookmark"
) 9>&- </dev/null >"$state/app.log" 2>&1 &
app=$!
echo "$app" > "$state/app.pid"
(
    cd frontend
    exec nohup node node_modules/vite/bin/vite.js
) 9>&- </dev/null >"$state/front.log" 2>&1 &
vite=$!
echo "$vite" > "$state/front.pid"
for ((i=0; i<60; i++)); do
    kill -0 "$app" "$vite" 2>/dev/null || break
    if curl -fs --max-time 2 "$front/" | grep -q 'id="app"' &&
       curl -fs --max-time 2 "$front/bookmark/api/common/config/global" | jq -e '.code == 1' >/dev/null; then
        trap - EXIT
        [[ -z $lan_ip ]] || echo "局域网 http://$lan_ip:$FRONTEND_PORT"
        echo "前端 $front，Go API http://127.0.0.1:$BACKEND_PORT，代理已就绪"
        echo "admin 初始密码文件 $state/admin-password"
        exit
    fi
    sleep 1
done
echo "启动失败，请检查 $state 下的 app.log 和 front.log" >&2
exit 1
