#!/bin/bash
# 统一浏览器插件打包入口，本地 start-local.sh 与部署 build.sh 共用。
# 用法: package-plugin.sh <输出 zip 路径> [站点 origin]
#   origin 缺省时取环境变量 BOOKMARK_PLUGIN_ORIGIN，仍缺省则沿用插件源码配置的站点，
#   自托管部署可用 BOOKMARK_PLUGIN_ORIGIN 显式指定本站地址。
# 仓库内插件源码保持不变，先在仓库内临时目录暂存并注入版本与站点后再重新打 zip。
# 环境变量 NODE 可指定 node 可执行文件，供部署机复用 Node 容器。
set -e

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
SOURCE_DIR="$ROOT_DIR/浏览器插件/bookmarkBrowserPlugin"
VERSION_FILE="$ROOT_DIR/bookmark_front/public/static/version.json"
output=$1
origin="${2:-${BOOKMARK_PLUGIN_ORIGIN:-}}"

if [ -z "$output" ]; then
    echo "用法: package-plugin.sh <输出 zip 路径> [站点 origin]" >&2
    exit 1
fi

temp_dir="$ROOT_DIR/.scratch/temp"
mkdir -p "$temp_dir" "$(dirname "$output")"
staging=$(mktemp -d "$temp_dir/package-plugin.XXXXXXXX")
trap 'rm -rf -- "$staging"' EXIT

cp -R "$SOURCE_DIR" "$staging/plugin"
"${NODE:-node}" "$ROOT_DIR/scripts/package-plugin.mjs" "$staging/plugin" "$VERSION_FILE" "$origin"
(
    cd "$staging/plugin"
    zip -q -r "$staging/bookmarkBrowserPlugin.zip" .
)
mv -f "$staging/bookmarkBrowserPlugin.zip" "$output"
echo "[浏览器插件] 打包完成: $output"
