#!/bin/bash
# 用正式部署模板启动待发布的 OCI 镜像，隔离项目、端口和数据卷。
set -euo pipefail
cd "$(dirname "$0")/.."
arch=${1:?指定 amd64 或 arm64}
[[ $arch == amd64 || $arch == arm64 ]]
id="bookmark-ci-$arch-$(openssl rand -hex 6)"
origin="https://$arch.example.org:9443"
image="$id:local"
work=$(mktemp -d "$PWD/.scratch/temp/$id.XXXXXXXX")

compose() {
    (cd "$work" && docker compose -p "$id" "$@")
}

cleanup() {
    compose down -v >/dev/null 2>&1 || true
    docker image rm "$image" >/dev/null 2>&1 || true
    rm -rf -- "$work"
}
trap cleanup EXIT
regctl image export "ocidir://$PWD/.scratch/temp/image" --platform "linux/$arch" --name "$image" | docker load

# 在临时副本填写四项，使用匿名卷。仅应用使用待测架构。
umask 077
admin=$(openssl rand -hex 9)
sed -E \
    -e "s|image: ghcr.io/fleyx/bookmark:latest|image: $image\\n    platform: linux/$arch\\n    pull_policy: never|" \
    -e 's|"8080:8080"|"127.0.0.1::8080"|' \
    -e "s|http://localhost:8080|$origin|" \
    -e 's|\./storage/[a-z]+:||' \
    -e "s/(&jwt-secret )\"\"/\\1\"$(openssl rand -hex 32)\"/" \
    -e "s/(&admin-password )\"\"/\\1\"$admin\"/" \
    -e "s/(&mysql-password )\"\"/\\1\"$(openssl rand -hex 32)\"/" \
    -e "s/(&redis-password )\"\"/\\1\"$(openssl rand -hex 32)\"/" \
    deploy/docker-compose.java.yml > "$work/docker-compose.yml"
# QEMU 模拟 ARM64 时 Java 冷启动较慢，仅延长测试副本的健康检查等待时间。
if [[ $arch == arm64 && $(uname -m) == x86_64 ]]; then
    cat > "$work/docker-compose.override.yml" <<'YAML'
services:
  app:
    healthcheck:
      start_period: 420s
      timeout: 20s
YAML
fi
# 模板变化导致替换失效时，禁止误测已发布镜像或挂载工作区。
compose config --format json | jq -e --arg image "$image" --arg platform "linux/$arch" '
    .services.app.image == $image and .services.app.platform == $platform and
    all(.services[].volumes[]?; .type == "volume")
' >/dev/null
if ! compose up -d --wait --wait-timeout 540 app mysql redis; then
    compose logs --tail 60 app >&2
    exit 1
fi
base="http://$(compose port app 8080)"
bash scripts/verify-integrated-site.sh "$base" "$origin"
curl -fsS --max-time 15 "$base/bookmark/api/user/login" -H 'Content-Type: application/json' \
    -d "{\"str\":\"admin\",\"password\":\"$admin\"}" | jq -e '.code == 1' >/dev/null
