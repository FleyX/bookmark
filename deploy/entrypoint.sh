#!/bin/bash
set -eu

: "${JWT_SECRET:?请填写 jwt-secret}" "${MYSQL_PASSWORD:?请填写 mysql-password}" "${REDIS_PASSWORD:?请填写 redis-password}"
export INITIAL_ADMIN_PASSWORD="${INITIAL_ADMIN_PASSWORD:-}"
export BOOKMARK_HOST="${BOOKMARK_HOST:-http://localhost:8080}"

bash scripts/package-plugin.sh bookmark_front/public/static/bookmarkBrowserPlugin.zip "$BOOKMARK_HOST"
nginx -t

# 内置服务和外部服务均可能晚于应用启动。连接超时后交由容器重启策略重试。
wait_for_port() {
    local service=$1 host=$2 port=$3
    echo "等待 $service 就绪"
    local deadline=$((SECONDS + 120))
    until timeout 3 bash -c 'exec 3<>"/dev/tcp/$1/$2"' _ "$host" "$port" 2>/dev/null; do
        if ((SECONDS >= deadline)); then
            echo "$service 连接超时，请检查地址和端口" >&2
            exit 1
        fi
        sleep 2
    done
}
mysql_address=${MYSQL_ADDRESS:-mysql:3306}
wait_for_port MySQL "${mysql_address%:*}" "${mysql_address##*:}"
wait_for_port Redis "${REDIS_HOST:-redis}" "${REDIS_PORT:-6379}"

# 任一进程意外退出就停止另一个，由容器重启策略负责恢复。
stop() {
    trap - TERM INT
    kill -QUIT "$nginx_pid" 2>/dev/null || true
    kill -TERM "$java_pid" 2>/dev/null || true
    wait
}
java -Dspring.profiles.active=prd -Dserver.address=127.0.0.1 -Dserver.port=8088 -jar service.jar &
java_pid=$!
nginx -g 'daemon off;' &
nginx_pid=$!
trap 'stop; exit 0' TERM INT
wait -n || true
stop
exit 1
