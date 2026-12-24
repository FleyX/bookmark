#!/bin/bash
# 在构建用 checkout 校验已就绪的容器。连接地址可与浏览器实际访问的地址不同。
# 用法：bash scripts/integration/verify-integrated-site.sh http://127.0.0.1:18080 https://bookmarks.example.org:9443
set -euo pipefail
cd "$(dirname "$0")/../.."
base=${1:?请提供容器的 HTTP 访问地址}
base=${base%/}
origin=${2:-$base}
mkdir -p .scratch/temp
work=$(mktemp -d .scratch/temp/verify-site.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT

fetch() {
    curl -fsS --max-time 15 "$base$1" -o "$work/$2"
}

fetch / index.html
grep -q 'id="app"' "$work/index.html"
for route in /public/about /manage/sso/auth; do
    fetch "$route" route.html
    cmp "$work/index.html" "$work/route.html"
done

fetch /static/version.json version.json
fetch /bookmark/api/common/config/global global.json
node - "$work" <<'NODE'
const assert = require("node:assert/strict");
const fs = require("node:fs");
const read = file => JSON.parse(fs.readFileSync(file, "utf8"));
const version = read(process.argv[2] + "/version.json");
assert.deepEqual(version, read("backend/version.json"));
const globalConfig = read(process.argv[2] + "/global.json");
assert.equal(globalConfig.code, 1);
assert.equal(globalConfig.data.map.pluginVersion, version.pluginVersion);
NODE

# 与同一发布源码、目标站点的标准打包结果比对，忽略 zip 时间戳。
fetch /static/bookmarkBrowserPlugin.zip actual.zip
bash extension/scripts/package-plugin.sh "$work/expected.zip" "$origin"
for archive in actual expected; do
    unzip -Z1 "$work/$archive.zip" > "$work/$archive.list"
    if grep -Eq '(^|/)(AGENTS\.md$|scripts/)' "$work/$archive.list"; then
        echo "插件包包含开发文件" >&2
        exit 1
    fi
done
for file in manifest.json static/js/config.js static/js/content.js popup/index.js; do
    unzip -p "$work/actual.zip" "$file" > "$work/actual"
    unzip -p "$work/expected.zip" "$file" > "$work/expected"
    cmp "$work/actual" "$work/expected"
done
echo "集成站点验证通过"
