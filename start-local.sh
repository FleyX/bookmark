#!/bin/bash
# 本地调试启动脚本：先杀占用端口的进程，再先后启动后端(8088)、前端(4531)
# 可用 BOOKMARK_PLUGIN_ORIGIN=http://192.168.1.20:4531 指定开发包的站点地址。
set -e

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
LOG_DIR="$ROOT_DIR/.scratch"
BACKEND_LOG="$LOG_DIR/app.log"
FRONTEND_LOG="$LOG_DIR/front.log"
BACKEND_PORT=8088
FRONTEND_PORT=4531
BACKEND_URL="http://localhost:${BACKEND_PORT}/bookmark/api"
FRONTEND_URL="http://localhost:${FRONTEND_PORT}"
READY_TIMEOUT=60

get_lan_ip() {
    local ip=""
    if command -v ip >/dev/null 2>&1; then
        ip=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i <= NF; i++) if ($i == "src") {print $(i + 1); exit}}')
    fi
    if [ -z "$ip" ]; then
        ip=$(node -p 'Object.values(require("node:os").networkInterfaces()).flat().find(address => address.family === "IPv4" && !address.internal)?.address ?? ""')
    fi
    echo "$ip"
}

# 在临时目录配置开发包，打包成功后再替换前端下载文件。
package_local_plugin() {
    bash "$ROOT_DIR/scripts/package-plugin.sh" \
        "$ROOT_DIR/bookmark_front/public/static/bookmarkBrowserPlugin.zip" "$1"
}

# 直接杀死占用指定端口的进程
kill_port() {
    local port=$1
    local pids=""
    if command -v lsof >/dev/null 2>&1; then
        pids=$(lsof -ti:"$port" 2>/dev/null || true)
    elif command -v fuser >/dev/null 2>&1; then
        pids=$(fuser "$port"/tcp 2>/dev/null || true)
    fi
    pids=$(echo "$pids" | tr -s ' ' '\n' | sort -u | grep -E '^[0-9]+$' || true)
    if [ -z "$pids" ]; then
        echo "[端口 $port] 无占用"
        return
    fi
    for pid in $pids; do
        echo "[端口 $port] 杀死进程: $(ps -p "$pid" -o pid=,cmd= 2>/dev/null || echo "pid=$pid")"
        kill -9 "$pid" 2>/dev/null || true
    done
}

# 轮询等待 HTTP 服务就绪（任意响应即视为就绪）
wait_http() {
    local name=$1 url=$2 log=$3 pid=$4
    echo "[$name] 等待服务就绪: $url"
    for ((i = 1; i <= READY_TIMEOUT; i++)); do
        if ! kill -0 "$pid" 2>/dev/null; then
            echo "[$name] 进程已退出，启动失败，日志末尾如下:"
            tail -n 30 "$log"
            exit 1
        fi
        if curl -s -o /dev/null -m 2 "$url"; then
            echo "[$name] 服务已就绪（${i}s）"
            return
        fi
        sleep 1
    done
    echo "[$name] ${READY_TIMEOUT}s 内未就绪，日志末尾如下:"
    tail -n 30 "$log"
    exit 1
}

mkdir -p "$LOG_DIR/temp"

echo "==> 1/5 打包本地浏览器插件"
LAN_IP=$(get_lan_ip)
PLUGIN_ORIGIN="${BOOKMARK_PLUGIN_ORIGIN:-http://${LAN_IP:-localhost}:${FRONTEND_PORT}}"
package_local_plugin "$PLUGIN_ORIGIN"

echo "==> 2/5 检查端口占用"
kill_port $BACKEND_PORT
kill_port $FRONTEND_PORT

echo "==> 3/5 启动后端（端口 $BACKEND_PORT，日志 $BACKEND_LOG）"
cd "$ROOT_DIR/bookMarkService"
if ! ls web/target/*.jar >/dev/null 2>&1; then
    echo "[后端] 首次运行，先执行 mvn install -DskipTests"
    mvn install -DskipTests
fi
nohup mvn spring-boot:run -pl web >"$BACKEND_LOG" 2>&1 &
BACKEND_PID=$!
echo "[后端] 已启动，pid=$BACKEND_PID"
wait_http "后端" "$BACKEND_URL" "$BACKEND_LOG" "$BACKEND_PID"

echo "==> 4/5 启动前端（端口 $FRONTEND_PORT，日志 $FRONTEND_LOG）"
cd "$ROOT_DIR/bookmark_front"
if [ ! -d node_modules ]; then
    echo "[前端] node_modules 缺失，先执行 pnpm install"
    pnpm install
fi
nohup pnpm dev >"$FRONTEND_LOG" 2>&1 &
FRONTEND_PID=$!
echo "[前端] 已启动，pid=$FRONTEND_PID"
wait_http "前端" "$FRONTEND_URL" "$FRONTEND_LOG" "$FRONTEND_PID"

echo "==> 5/5 全部启动完成"
echo "前端访问地址: $FRONTEND_URL"
if [ -n "$LAN_IP" ]; then
    echo "局域网访问地址: http://${LAN_IP}:${FRONTEND_PORT}"
else
    echo "未检测到局域网 IP，请通过 ip addr 查看本机地址"
fi
echo "查看后端日志: tail -f \"$BACKEND_LOG\""
echo "查看前端日志: tail -f \"$FRONTEND_LOG\""
