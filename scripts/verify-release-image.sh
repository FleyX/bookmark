#!/bin/bash
# 只在临时网络运行待发布的 OCI 镜像，不挂载工作区，不复用部署数据库。
set -euo pipefail
cd "$(dirname "$0")/.."
arch=${1:?指定 amd64 或 arm64}
[[ $arch == amd64 || $arch == arm64 ]]
id="bookmark-ci-$arch-$(openssl rand -hex 6)"
origin="https://$arch.example.org:9443"
image="$id:local"

cleanup() {
    docker rm -fv "$id-app" "$id-mysql" "$id-redis" >/dev/null 2>&1 || true
    docker network rm "$id" >/dev/null 2>&1 || true
    docker image rm "$image" >/dev/null 2>&1 || true
}
trap cleanup EXIT
regctl image export "ocidir://$PWD/.scratch/temp/image" --platform "linux/$arch" --name "$image" | docker load
docker network create "$id"
docker run -d --name "$id-mysql" --network "$id" --network-alias mysql \
    -e MYSQL_DATABASE=bookmark -e MYSQL_USER=bookmark -e MYSQL_PASSWORD=ci-only \
    -e MYSQL_ROOT_PASSWORD=ci-root mysql:8.0 --lower-case-table-names=1
docker run -d --name "$id-redis" --network "$id" --network-alias redis redis:7-alpine
timeout 150 bash -c 'until docker exec "$1" mysqladmin ping -h127.0.0.1 --silent; do sleep 2; done' _ "$id-mysql"

docker run -d --name "$id-app" --network "$id" --platform "linux/$arch" --pull never \
    -p 127.0.0.1::8080 -e BOOKMARK_HOST="$origin" -e MYSQL_USERNAME=bookmark \
    -e MYSQL_PASSWORD=ci-only -e JWT_SECRET="$(openssl rand -hex 32)" \
    -e INITIAL_ADMIN_PASSWORD="$(openssl rand -hex 8)" "$image"
base="http://$(docker port "$id-app" 8080/tcp)"
for ((i=0; i<180; i++)); do
    if curl -fs --max-time 4 "$base/bookmark/api/common/config/global" | jq -e '.code == 1' >/dev/null; then
        bash scripts/verify-integrated-site.sh "$base" "$origin"
        exit 0
    fi
    [[ $(docker inspect -f '{{.State.Running}}' "$id-app") == true ]] || break
    sleep 3
done
echo "$arch 集成站点未就绪" >&2
docker logs --tail 60 "$id-app" >&2
exit 1
