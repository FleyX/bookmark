#!/bin/bash
set -eu

port=${BOOKMARK_PORT:-8080}
if [[ ! $port =~ ^[1-9][0-9]{0,4}$ ]] || ((port > 65535)); then
    echo "BOOKMARK_PORT 必须在 1 到 65535 之间" >&2
    exit 1
fi
backend_port=8088
if ((port == backend_port)); then
    backend_port=8089
fi
: "${JWT_SECRET:?请设置 JWT_SECRET}" "${MYSQL_PASSWORD:?请设置 MYSQL_PASSWORD}"
export INITIAL_ADMIN_PASSWORD="${INITIAL_ADMIN_PASSWORD:-}"
export BOOKMARK_HOST="${BOOKMARK_HOST:-http://localhost:$port}"
# Redisson 会把空字符串当作已配置的密码并发出 AUTH。
if [[ -n ${REDIS_PASSWORD:-} ]]; then
    export SPRING_DATA_REDIS_PASSWORD="$REDIS_PASSWORD"
fi

bash scripts/package-plugin.sh bookmark_front/public/static/bookmarkBrowserPlugin.zip "$BOOKMARK_HOST"
sed -e "s/@PORT@/$port/g" -e "s/@BACKEND_PORT@/$backend_port/g" nginx.conf.template > /etc/nginx/nginx.conf
nginx -t

# 任一进程意外退出就停止另一个，由容器重启策略负责恢复。
stop() {
    trap - TERM INT
    kill -QUIT "$nginx_pid" 2>/dev/null || true
    kill -TERM "$java_pid" 2>/dev/null || true
    wait
}
java -Dspring.profiles.active=prd -Dserver.address=127.0.0.1 -Dserver.port="$backend_port" -jar service.jar &
java_pid=$!
nginx -g 'daemon off;' &
nginx_pid=$!
trap 'stop; exit 0' TERM INT
wait -n || true
stop
exit 1
