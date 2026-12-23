#!/bin/bash
# 用正式部署模板启动待发布的 OCI 镜像，隔离项目、端口和数据卷。
set -euo pipefail
cd "$(dirname "$0")/../.."
arch=${1:?指定 amd64 或 arm64}
[[ $arch == amd64 || $arch == arm64 ]]
id="bookmark-ci-$arch-$(openssl rand -hex 6)"
image="$id:local"
trap 'docker image rm "$image" >/dev/null 2>&1 || true' EXIT
regctl image export "ocidir://$PWD/.scratch/temp/image" --platform "linux/$arch" --name "$image" | docker load
bash scripts/integration/verify-go-site.sh "$arch" "$image"
