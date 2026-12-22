# 本地开发

[贡献指南](../CONTRIBUTING.md) · [术语](../CONTEXT.md) · [架构决策](adr/) · [正式发布](release-workflow.md)

在 Linux 上准备 Git、Bash、Go 1.25+、Node.js 24+、pnpm（CI 使用 12.21.0）、Docker、flock、OpenSSL、curl、jq、zip 和 unzip。集成验证还要 Docker Compose v2 和 Buildx。以下命令在仓库根目录执行。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
go test -count=1 ./...
go vet ./...
(cd bookmark_front && pnpm install --frozen-lockfile && pnpm build && pnpm lint)
bash start-local.sh
```

## 启动开发环境

脚本安装锁定的前端依赖、生成开发 ZIP、编译 Go API，并为当前工作树创建独立 PostgreSQL 18 容器和同名卷。Go API 和数据库只监听回环地址，数据库端口随机。Vite 监听所有 IPv4 接口，仅在可信网络使用。可访问 [本机网页](http://127.0.0.1:4531) 或启动时打印的局域网地址。脚本跳过常见容器网卡，默认使用检测到的第一个私有 IPv4 地址作为插件和后端的站点地址，未检测到时使用回环地址。Vite 代理 API、公开文件及默认网站图标到 Go 的 8088。脚本要求首页和经代理的全局配置均就绪。使用 admin 登录，初始密码见 `.scratch/temp/local/admin-password`。同目录保存 JWT 密钥、数据库密码、容器标识、上传目录、PID 和日志，仅当前用户可读。不要共享、提交或在保留开发库时清空该目录。

```bash
# 换一对空闲端口，Vite、API 和开发插件地址一起调整
BACKEND_PORT=18088 FRONTEND_PORT=14531 bash start-local.sh
# 停止当前工作树启动的进程和开发库，保留数据
bash start-local.sh stop
```

重跑只替换带有本工作树标识的进程，复用原开发库和凭据。已改过的登录密码保持不变。端口被其他程序占用时请更换端口。默认关闭外部背景请求。自建本地反向代理时用 `BOOKMARK_PLUGIN_ORIGIN` 指定浏览器实际访问地址。手动配置独立 PostgreSQL、直接运行二进制、验证各业务与数据库版本见 [Go 开发说明](go-development.md)。

## 插件和集成验证

```bash
bash scripts/package-plugin.sh "$TMPDIR/plugin.zip" http://127.0.0.1:4531
unzip -q "$TMPDIR/plugin.zip" -d "$TMPDIR/plugin"
bash scripts/build-go-site.sh
bash scripts/verify-go-site.sh binary "$TMPDIR/bookmark"
bash scripts/build-go-site.sh --image amd64 bookmark-go:local
bash scripts/verify-go-site.sh amd64 bookmark-go:local
```

ARM64 主机将 amd64 换为 arm64。集成镜像只接收编译后的程序，构建入口是上述脚本。验证脚本在临时目录使用 Compose 副本和随机端口。按[插件指南](../HELP.md#chrome-插件)验证登录、右键收藏和侧栏，保护 `/noHead/addBookmark`、`/manage/sso/auth` 及旧版消息流程。配有 Chrome for Testing 和 Git 标签 1.4 时，二进制验证可追加 `--clients`。

## 可选的历史对照

普通构建、测试、运行及真实迁移命令均无需 Java。仅复现[兼容性报告](compatibility-rehearsal.md)、[性能对照](backend-performance.md)或生成旧库测试样本时准备 JDK 25、Maven 3.9、GNU tar、Git 标签 v1.6.0 和报告所列工具。相关脚本自动调用 `bash scripts/java-baseline.sh`，核对标签提交，从该标签提取旧源码和版本文件，在 `.scratch/temp/java-提交号` 缓存测试通过的 JAR。清理该缓存后可重建。性能脚本默认只测 Go，显式传入 java 才使用旧版。
