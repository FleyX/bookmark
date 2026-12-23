# AGENTS.md — 签签世界

在子目录内优先遵守更近的 AGENTS.md。先读相邻代码、[术语](CONTEXT.md)和[相关 ADR](docs/adr/)，保持存量风格。线上地址 https://bm.fleyx.com，测试使用独立站点和合成数据。

## 代码与验证

- Go 1.25+ 单进程提供网页、API、公开文件、本站插件包、网站图标及后台任务。入口在 `cmd/bookmark`，HTTP 契约与权限表在 `internal/api/api.go`，业务在 `internal/accounts`、`internal/bookmarks`，文件、网页与图标在 `internal/site` 和 `internal/siteicons`。服务仅依赖 PostgreSQL 16+，Compose 默认 18。
- 后端用 gofmt。修改业务逻辑必须补 Go 单测，模拟外部依赖。保留 jwt-token、业务码 1、0、-1、-2、-3 和 JSON 空值契约。新增公共或管理员接口更新 permissions 和权限测试，其他接口要求登录。修改后在根目录跑 `go test -count=1 ./...` 和 `go vet ./...`。
- 数据库变更在 `internal/postgres/migrations` 追加连续的 `V数字__中文描述.sql`，同步升级版本与测试，不改已发布脚本。使用 PostgreSQL 16 可事务化语法，跑 `bash scripts/verify-go-postgres.sh`。跨库逻辑在 `internal/migration`，只允许网页版 2.0.0 手动读取 MySQL V33 并写入独立空库，禁止在普通启动时导入。
- [前端](bookmark_front/AGENTS.md)使用 Vue 3、ant-design-vue 4、Vite 和 pnpm。改动后在 bookmark_front 执行 `pnpm build` 与 `pnpm lint`。
- [浏览器插件](浏览器插件/AGENTS.md)使用 MV3 和原生 JS，无需编译。改动后运行 `bash scripts/package-plugin.sh "$TMPDIR/plugin.zip" http://127.0.0.1:4531`。涉及客户端契约、权限或同步时用隔离账号验证网页与插件。
- 不新增依赖，确需引入先确认并说明理由。所有相关验证必须全绿。开发完成后在根目录执行 `bash start-local.sh`，确认前后端及代理就绪。启动成功后，向用户报告访问地址时只展示脚本输出的局域网网址（含端口），不展示前端或 API 的回环地址。若脚本未输出局域网网址，说明未检测到局域网地址。不可结束无关端口进程。见[开发指南](docs/development.md)。

## 隔离与部署

临时文件仅在项目内操作，默认放在 `./.scratch/temp/`。开始时从根目录运行以下命令，工具可配置的临时目录均设在项目内。自动生成且位置不可配置的临时文件除外。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp" GOTMPDIR="$PWD/.scratch/temp"
```

严禁读取、打印或提交根目录 `.env` 内容，包括 Compose 隐式加载。不得在源码根目录执行 Compose。演练使用项目内独立目录中的模板副本、显式空环境文件、随机端口、测试凭据和独立数据。禁止操作真实部署数据。新增配置核对 Go 入口、Dockerfile、Compose、启动与验证脚本、[部署](DEPLOY.md)和[升级说明](docs/upgrade.md)。

## 分支与发布

日常 PR 面向 dev，提交信息使用中文，前缀如 `fix: `、`deploy: `，参考 git log。开发期间沿用上次正式版版本号。仅[正式发布](docs/release-workflow.md)时定版，插件独立定版。合入 master 后创建 vX.Y.Z 标签，由 GitHub Actions 校验双架构并发布双仓镜像和 Release。普通推送不发布，官网只部署已核验正式版。历史 Java 可通过 v1.6.0 追溯，仅供可选对照与迁移演练。
