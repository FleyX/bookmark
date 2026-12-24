# 本地开发

[贡献指南](../../CONTRIBUTING.md) · [术语](../../CONTEXT.md) · [架构决策](../adr/) · [正式发布](../deployment/release.md)

在 Linux 上准备 Git、Bash、Go 1.25+、Node.js 24+、pnpm（CI 使用 12.21.0）、Docker、flock、OpenSSL、curl、jq、zip 和 unzip。集成验证还要 Docker Compose v2 和 Buildx。以下命令在仓库根目录执行。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
go test -C backend -count=1 ./...
go vet -C backend ./...
(cd frontend && pnpm install --frozen-lockfile && pnpm build && pnpm lint)
bash start-local.sh
```

开发指南见 [Go 后端](backend.md)、[Vue 前端](frontend.md)和[浏览器插件](extension.md)。

## 启动开发环境

脚本安装锁定的前端依赖、生成开发 ZIP、编译 Go API，并为当前工作树创建独立 PostgreSQL 18 容器和同名卷。Go API 和数据库只监听回环地址，数据库端口随机。Vite 监听所有 IPv4 接口，仅在可信网络使用。可访问 [本机网页](http://127.0.0.1:4531) 或启动时打印的局域网地址。脚本跳过常见容器网卡，默认使用检测到的第一个私有 IPv4 地址作为插件和后端的站点地址，未检测到时使用回环地址。Vite 代理 API、公开文件及默认网站图标到 Go 的 8088。脚本要求首页和经代理的全局配置均就绪。使用 admin 登录，初始密码见 `.scratch/temp/local/admin-password`。同目录保存 JWT 密钥、数据库密码、容器标识、上传目录、PID 和日志，仅当前用户可读。不要共享、提交或在保留开发库时清空该目录。

```bash
# 换一对空闲端口，Vite、API 和开发插件地址一起调整
BACKEND_PORT=18088 FRONTEND_PORT=14531 bash start-local.sh
# 停止当前工作树启动的进程和开发库，保留数据
bash start-local.sh stop
```

重跑只替换带有本工作树标识的进程，复用原开发库和凭据。已改过的登录密码保持不变。端口被其他程序占用时请更换端口。默认关闭外部背景请求。自建本地反向代理时用 `BOOKMARK_PLUGIN_ORIGIN` 指定浏览器实际访问地址。独立构建和服务配置见 [Go 开发说明](backend.md)。

## 按改动范围验证

以下检查使用隔离站点和合成数据。Python 脚本需要 Python 3，网页回归需要 Firefox，插件联调需要 Chrome for Testing（可用 `CHROME` 指定路径）。

| 改动范围 | 在仓库根目录执行 |
|---|---|
| API、权限、会话 | `python3 -u scripts/integration/verify-compatibility.py` |
| 个人资料、偏好、公告与反馈 | `python3 -u backend/scripts/verify-go-profile.py` |
| 书签树、搜索与缓存 | `bash scripts/integration/verify-bookmarks.sh tree` |
| 导入导出、Pin 与访问计数 | `bash scripts/integration/verify-bookmarks.sh extras` |
| 网站图标 | `bash scripts/integration/verify-bookmarks.sh icons` |
| 同步目录对、重启与重放 | `(set -e; for pg in 16-alpine 17-alpine 18; do bash scripts/integration/verify-sync-pairing.sh "$pg"; done)` |
| PostgreSQL 初始化与升级 | `bash backend/scripts/verify-go-postgres.sh` |
| [1.x 迁移](../deployment/upgrade-from-1x.md) | `bash backend/scripts/verify-migration-preflight.sh && bash backend/scripts/verify-migration-transfer.sh` |

## 插件和集成验证

```bash
bash extension/scripts/package-plugin.sh "$TMPDIR/plugin.zip" http://127.0.0.1:4531
unzip -q "$TMPDIR/plugin.zip" -d "$(mktemp -d "$TMPDIR/plugin.XXXXXXXX")"
bash scripts/build/build-go-site.sh
bash scripts/integration/verify-go-site.sh binary "$TMPDIR/bookmark"
bash scripts/build/build-go-site.sh --image amd64 bookmark-go:local
bash scripts/integration/verify-go-site.sh amd64 bookmark-go:local
```

ARM64 主机将 amd64 换为 arm64。验证脚本使用隔离的 Compose 副本和随机端口。二进制验证追加 `--clients` 即可在 Chrome for Testing 中验证本站下载的当前插件。
