# 本地开发

[贡献指南](../CONTRIBUTING.md) · [术语](../CONTEXT.md) · [架构决策](adr/) · [正式发布](release-workflow.md)

Go 集成站点与 API 的独立构建、启动、PostgreSQL 矩阵和 HTTP 对照见 [Go 后端本地开发](go-development.md)。以下步骤适用于 Java 对照站点和前端。

准备 Git、Bash、JDK 25、Maven 3.9、Node.js 24、pnpm（工作流使用 12.21.0）、zip 和 unzip。临时文件放在项目内，以下命令从仓库根目录运行。

```bash
mkdir -p .scratch/temp
export TMPDIR="$PWD/.scratch/temp"
export MAVEN_OPTS="$MAVEN_OPTS -Djava.io.tmpdir=$TMPDIR"
(cd bookMarkService && mvn clean install)
(cd bookmark_front && pnpm install --frozen-lockfile && pnpm build && pnpm lint)
```

## 启动开发环境

- 准备专用 MySQL 8.0（`localhost:3306`，初始化时设置 `lower_case_table_names=1`，创建 utf8mb4 的 `bookmark` 库）、Redis（`localhost:6379`）以及 IconServer（`http://localhost:11001`）。不要使用真实部署数据。后端启动时自动执行 Flyway。
- 默认 Spring profile 为 `dev`。按[应用配置](../bookMarkService/web/src/main/resources/application.yml)用进程环境变量覆盖本地连接信息，如 `SPRING_DATASOURCE_USERNAME`、`SPRING_DATASOURCE_PASSWORD`、`SPRING_DATA_REDIS_HOST`、`SPRING_DATA_REDIS_PASSWORD`。不要将凭据写入源码。空库开发账号为 `admin`，密码为 `123456`，仅限隔离开发环境。
- **启动脚本会结束占用 8088 和 4531 的进程**，请先确认两个端口空闲。Vite 监听所有接口，请限制网络访问。

```bash
BOOKMARK_PLUGIN_ORIGIN=http://localhost:4531 bash start-local.sh
```

打开 [本地网页](http://localhost:4531)。Vite 将 `/bookmark/api` 代理到 8088。检查 [全局配置](http://localhost:8088/bookmark/api/common/config/global) 的 `code` 为 1，再登录验证。日志在 `.scratch/app.log` 和 `.scratch/front.log`。也可在两个终端分别运行 `cd bookMarkService && mvn spring-boot:run -pl web` 与 `cd bookmark_front && pnpm dev`。

## 插件和集成验证

Chrome 扩展使用原生 JS 和 Manifest V3。启动脚本会生成下载包；单独调试时可执行以下命令，解压后按[安装指南](../HELP.md#chrome-插件)加载。

```bash
bash scripts/package-plugin.sh "$TMPDIR/plugin.zip" http://localhost:4531
unzip -q "$TMPDIR/plugin.zip" -d "$TMPDIR/plugin"
```

修改登录、路由或插件时，一起验证 `/noHead/addBookmark`、`/manage/sso/auth`、旧版消息流程、右键收藏和本站插件版本。保留源码中的站点默认值。

需要检查集成镜像时，在上述构建完成后执行 `docker build -t bookmark:local .`。在独立空目录将 [Java 模板](../deploy/docker-compose.java.yml) 复制为 `docker-compose.yml`，按[部署样例](../DEPLOY.md)填写，将 `app.image` 改为 `bookmark:local`，跳过拉取应用镜像，使用隔离数据和空闲端口。站点就绪后在仓库根目录运行 `bash scripts/verify-integrated-site.sh http://localhost:8080 http://localhost:8080`，两个参数依次为实际连接地址与浏览器公开地址。
