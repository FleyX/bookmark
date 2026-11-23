#!/bin/bash
base=$(cd "$(dirname "$0")";pwd)
echo $base
cd $base

# 打包浏览器插件：统一走 scripts/package-plugin.sh，自托管部署可用 BOOKMARK_PLUGIN_ORIGIN 指定本站地址。
# 部署机不假定装有 Node，缺失时复用前端构建的 node:24-slim 容器。
if command -v node >/dev/null 2>&1; then
    plugin_node=node
else
    plugin_node_dir="$base/.scratch/temp/build-node-shim"
    mkdir -p "$plugin_node_dir"
    cat > "$plugin_node_dir/node" <<SHIM
#!/bin/bash
exec docker run --rm --user \$(id -u) -v "$base:$base" -w "$base" node:24-slim node "\$@"
SHIM
    chmod +x "$plugin_node_dir/node"
    plugin_node="$plugin_node_dir/node"
fi
NODE="$plugin_node" bash scripts/package-plugin.sh bookmark_front/public/static/bookmarkBrowserPlugin.zip || exit 1

# 前端打包
docker run  --rm --user ${UID} -v $base/bookmark_front:/opt/front node:24-slim  bash -c "cd /opt/front &&   npm install -g pnpm && pnpm install && pnpm build"
# 后端打包
docker run --rm --user "${UID}" \
    -v "$base/data/maven/mavenRep:/var/maven/.m2" \
    -v "$base/data/maven/settings.xml:/usr/share/maven/conf/settings.xml" \
    -v "$base/bookMarkService:/code" \
    -v "$base/bookmark_front/public/static/version.json:/bookmark_front/public/static/version.json:ro" \
    maven:3-eclipse-temurin-25-alpine bash -c "cd /code && mvn clean install"
